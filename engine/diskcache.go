// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Cache persistente su disco: i risultati dei nodi lenti sopravvivono alla
// chiusura del programma. Si affianca alla cache in memoria: a un mancato
// riscontro in memoria si guarda il disco, e i risultati nuovi dei nodi che
// hanno richiesto almeno MinPersistDuration vengono scritti anche qui.
//
// Struttura: <dir>/<k[:2]>/<chiave>/meta.json più un file per porta (p-out…).
// La chiave aggiunge a quella della cache in memoria l'impronta del programma
// (percorso, dimensione e data dell'eseguibile o dell'interprete), così un
// aggiornamento del programma invalida i risultati vecchi.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// MinPersistDuration: i nodi più veloci di così non vale la pena salvarli.
	MinPersistDuration = 250 * time.Millisecond
	diskCacheVersion   = 1
	// Le voci lette da poco non si cancellano: un pacchetto potrebbe usarle.
	diskKeepRecent = 10 * time.Minute
)

type DiskCache struct {
	dir string
	max int64
	ttl time.Duration
	// shared: cache condivisa tra gli utenti di un gruppo (cartelle 2775,
	// file 664: chi è nel gruppo legge e scrive i risultati degli altri).
	shared bool
	// durable: i file si scrivono su disco (fsync) prima di comparire nella
	// cache, così un arresto brusco non lascia risultati troncati (checkpoint).
	durable bool

	mu   sync.Mutex
	size int64
	busy bool // pulizia in corso
}

type diskMeta struct {
	Version int                 `json:"v"`
	Created time.Time           `json:"created"`
	Node    string              `json:"node"`
	Result  Result              `json:"result"`
	Ports   map[string]diskPort `json:"ports"`
	Size    int64               `json:"size"`
}

type diskPort struct {
	Inactive bool  `json:"inactive,omitempty"`
	Code     int   `json:"code"`
	Sample   bool  `json:"sample,omitempty"`
	Size     int64 `json:"size"`
}

// DefaultDiskCacheDir è la cartella della cache nella cache utente del sistema
// (~/.cache/pipenode/risultati su Linux).
func DefaultDiskCacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(AppDir(d), "results"), nil
}

// OpenDiskCache apre (o crea) la cache. max è il tetto in byte (0 = 2 GB),
// ttl la durata delle voci (0 = 7 giorni).
func OpenDiskCache(dir string, max int64, ttl time.Duration) (*DiskCache, error) {
	if max <= 0 {
		max = 2 << 30
	}
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	d := &DiskCache{dir: dir, max: max, ttl: ttl}
	d.size, _ = d.Stats()
	return d, nil
}

func (d *DiskCache) Dir() string { return d.dir }

// Shared dice se la cache è condivisa tra più utenti.
func (d *DiskCache) Shared() bool { return d.shared }

// SharedCacheDir è la cache condivisa indicata da PNS_SHARED_CACHE ("" = nessuna).
func SharedCacheDir() string { return os.Getenv("PNS_SHARED_CACHE") }

// OpenSharedDiskCache apre una cache condivisa tra gli utenti di un gruppo:
// la cartella va creata con il gruppo giusto (chgrp) e il bit setgid, così le
// voci nuove ereditano il gruppo. I risultati di un utente valgono per gli
// altri solo con lo stesso programma (percorso, dimensione e data identici).
func OpenSharedDiskCache(dir string, max int64, ttl time.Duration) (*DiskCache, error) {
	if max <= 0 {
		max = 20 << 30
	}
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	if err := os.MkdirAll(dir, 0o2775); err != nil {
		return nil, err
	}
	d := &DiskCache{dir: dir, max: max, ttl: ttl, shared: true}
	d.size, _ = d.Stats()
	return d, nil
}

func (d *DiskCache) dirMode() os.FileMode {
	if d.shared {
		return 0o2775
	}
	return 0o700
}

func (d *DiskCache) fileMode() os.FileMode {
	if d.shared {
		return 0o664
	}
	return 0o600
}

func (d *DiskCache) entry(key string) string {
	return filepath.Join(d.dir, key[:2], key)
}

func portFile(port string) string { return "p-" + sanitize(port) }

// Get carica un risultato, o nil se manca o è scaduto.
func (d *DiskCache) Get(key string) *Outcome {
	if len(key) < 3 {
		return nil
	}
	dir := d.entry(key)
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil
	}
	var m diskMeta
	if json.Unmarshal(b, &m) != nil || m.Version != diskCacheVersion || time.Since(m.Created) > d.ttl {
		return nil
	}
	oc := &Outcome{Result: m.Result, Outputs: map[string]*Packet{}}
	for port, dp := range m.Ports {
		if dp.Inactive {
			oc.Outputs[port] = nil
			continue
		}
		f := filepath.Join(dir, portFile(port))
		st, err := os.Stat(f)
		if err != nil || st.Size() != dp.Size {
			return nil // voce incompleta
		}
		pk := &Packet{Code: dp.Code, Sample: dp.Sample}
		if dp.Size > int64(SpoolThreshold) {
			pk.File, pk.Size = f, dp.Size
		} else if pk.Data, err = os.ReadFile(f); err != nil {
			return nil
		}
		oc.Outputs[port] = pk
	}
	now := time.Now()
	os.Chtimes(filepath.Join(dir, "meta.json"), now, now)
	return oc
}

// Put salva un risultato. Scrive in una cartella temporanea e la rinomina,
// così un'altra istanza non vede mai una voce a metà.
func (d *DiskCache) Put(key string, oc *Outcome) error {
	if len(key) < 3 {
		return errors.New(i18n.T("eng.err.short_key"))
	}
	final := d.entry(key)
	if _, err := os.Stat(final); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(final), d.dirMode()); err != nil {
		return err
	}
	if d.shared {
		os.Chmod(filepath.Dir(final), d.dirMode()) // la umask toglie i permessi di gruppo
	}
	tmp, err := os.MkdirTemp(filepath.Dir(final), ".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if d.shared {
		os.Chmod(tmp, d.dirMode())
	}
	m := diskMeta{Version: diskCacheVersion, Created: time.Now(), Node: oc.Result.Node, Result: oc.Result, Ports: map[string]diskPort{}}
	m.Result.Cached = false
	for port, pk := range oc.Outputs {
		if pk == nil {
			m.Ports[port] = diskPort{Inactive: true}
			continue
		}
		if err := d.copyIn(pk, filepath.Join(tmp, portFile(port))); err != nil {
			return err
		}
		m.Ports[port] = diskPort{Code: pk.Code, Sample: pk.Sample, Size: pk.Len()}
		m.Size += pk.Len()
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "meta.json"), b, d.fileMode()); err != nil {
		return err
	}
	if d.shared {
		os.Chmod(filepath.Join(tmp, "meta.json"), d.fileMode())
	}
	if d.durable {
		if err := syncTree(tmp); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		if _, e := os.Stat(final); e == nil {
			return nil // scritta nel frattempo da un'altra istanza
		}
		return err
	}
	if d.durable {
		syncPath(filepath.Dir(final))
	}
	d.mu.Lock()
	d.size += m.Size + int64(len(b))
	over := d.size > d.max && !d.busy
	if over {
		d.busy = true
	}
	d.mu.Unlock()
	if over {
		go func() {
			d.Prune()
			d.mu.Lock()
			d.busy = false
			d.mu.Unlock()
		}()
	}
	return nil
}

// copyIn salva un pacchetto nella cache: nella cache condivisa si copia
// sempre (un collegamento condividerebbe i permessi del file originale).
func (d *DiskCache) copyIn(pk *Packet, dst string) error {
	if !d.shared {
		return copyPacket(pk, dst)
	}
	rc, err := pk.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, d.fileMode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rc); err != nil {
		f.Close()
		return err
	}
	f.Chmod(d.fileMode())
	return f.Close()
}

func copyPacket(pk *Packet, dst string) error {
	// un file intero si collega invece di copiarlo (stesso filesystem)
	if pk.File != "" && pk.wholeFile() && os.Link(pk.File, dst) == nil {
		return nil
	}
	rc, err := pk.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rc); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

type diskEntry struct {
	dir   string
	size  int64
	used  time.Time
	stale bool
}

func (d *DiskCache) scan() []diskEntry {
	var out []diskEntry
	shards, _ := os.ReadDir(d.dir)
	for _, sh := range shards {
		if !sh.IsDir() || len(sh.Name()) != 2 {
			continue
		}
		items, _ := os.ReadDir(filepath.Join(d.dir, sh.Name()))
		for _, it := range items {
			p := filepath.Join(d.dir, sh.Name(), it.Name())
			if strings.HasPrefix(it.Name(), ".tmp-") {
				// avanzi di scritture interrotte
				if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Hour {
					out = append(out, diskEntry{dir: p, stale: true})
				}
				continue
			}
			e := diskEntry{dir: p}
			mf := filepath.Join(p, "meta.json")
			st, err := os.Stat(mf)
			if err != nil {
				e.stale = true
				out = append(out, e)
				continue
			}
			e.used = st.ModTime()
			var m diskMeta
			if b, err := os.ReadFile(mf); err == nil && json.Unmarshal(b, &m) == nil {
				e.size = m.Size + st.Size()
				e.stale = m.Version != diskCacheVersion || time.Since(m.Created) > d.ttl
			} else {
				e.stale = true
			}
			out = append(out, e)
		}
	}
	return out
}

// Stats restituisce la dimensione e il numero di voci valide.
func (d *DiskCache) Stats() (bytes int64, entries int) {
	for _, e := range d.scan() {
		if !e.stale {
			bytes += e.size
			entries++
		}
	}
	return
}

// Prune elimina le voci scadute e, oltre il tetto, le meno usate di recente.
func (d *DiskCache) Prune() (removed int) {
	entries := d.scan()
	var live []diskEntry
	var total int64
	for _, e := range entries {
		if e.stale {
			if !e.used.IsZero() && time.Since(e.used) < diskKeepRecent {
				live = append(live, e)
				total += e.size
				continue
			}
			if os.RemoveAll(e.dir) == nil {
				removed++
			}
			continue
		}
		live = append(live, e)
		total += e.size
	}
	sort.Slice(live, func(i, j int) bool { return live[i].used.Before(live[j].used) })
	target := d.max * 9 / 10
	for _, e := range live {
		if total <= target {
			break
		}
		if time.Since(e.used) < diskKeepRecent {
			continue
		}
		if os.RemoveAll(e.dir) == nil {
			total -= e.size
			removed++
		}
	}
	d.mu.Lock()
	d.size = total
	d.mu.Unlock()
	return removed
}

// Clear svuota la cache.
func (d *DiskCache) Clear() error {
	shards, err := os.ReadDir(d.dir)
	if err != nil {
		return err
	}
	var first error
	for _, sh := range shards {
		if sh.IsDir() && len(sh.Name()) == 2 {
			if err := os.RemoveAll(filepath.Join(d.dir, sh.Name())); err != nil && first == nil {
				first = err
			}
		}
	}
	d.mu.Lock()
	d.size = 0
	d.mu.Unlock()
	return first
}

// SetDisk collega una cache persistente alla cache in memoria (nil = nessuna).
func (c *Cache) SetDisk(d *DiskCache) {
	c.mu.Lock()
	c.disk = d
	c.mu.Unlock()
}

func (c *Cache) Disk() *DiskCache {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.disk
}

// getDisk cerca sul disco e, se trova, copia in memoria.
func (c *Cache) getDisk(memKey, diskKey string) *Outcome {
	d := c.Disk()
	if d == nil || diskKey == "" {
		return nil
	}
	oc := d.Get(diskKey)
	if oc == nil {
		return nil
	}
	c.Put(memKey, oc)
	c.mu.Lock()
	c.hits++
	c.diskHits++
	c.mu.Unlock()
	return c.Get(memKey)
}

// DiskHits restituisce i risultati serviti dalla cache su disco.
func (c *Cache) DiskHits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.diskHits
}

// Clear svuota la cache in memoria.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = map[string]*list.Element{}
	c.lru.Init()
	c.size = 0
}

// persistable dice se il risultato di un nodo può finire sul disco: niente
// nodi remoti o in container (dipendono da uno stato che da qui non si vede),
// niente sotto-pipeline e niente nodi che usano variabili segrete.
func (r *Runner) persistable(n *Node) bool {
	if n.Host != "" || n.Container != "" {
		return false
	}
	switch n.Type {
	case TypeCommand, TypeScript:
	case TypeForEach, TypeRepeat:
		if n.Body == "pipeline" {
			return false
		}
	default:
		return false
	}
	b, _ := json.Marshal(n)
	for _, m := range varRe.FindAllStringSubmatch(string(b), -1) {
		if r.secretVar[m[1]] {
			return false
		}
	}
	return true
}

// diskKey aggiunge alla chiave l'impronta dell'eseguibile usato dal nodo.
func (r *Runner) diskKey(n *Node, key string) string {
	var path string
	var err error
	if n.BodyIsScript() {
		path, err = ResolveInterpreter(n)
	} else {
		path, err = r.lookProgram(n.Program)
	}
	if err != nil {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return hashString(fmt.Sprintf("%s|%s|%d|%d", key, path, st.Size(), st.ModTime().UnixNano()))
}

func hashString(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// syncTree scrive su disco i file di una cartella e la cartella stessa.
func syncTree(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.Type().IsRegular() {
			if err := syncPath(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	syncPath(dir)
	return nil
}

// syncPath esegue fsync su un file o una cartella (le cartelle non si
// sincronizzano su tutti i sistemi: l'errore si ignora).
func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.IsDir() {
		f.Sync()
		return nil
	}
	return f.Sync()
}
