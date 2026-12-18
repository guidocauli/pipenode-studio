// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ripresa dei run interrotti. Nel run completo il risultato di ogni nodo
// riuscito si salva nel checkpoint della pipeline; se il run si ferma (errore,
// annullamento, macchina spenta) il run successivo con Resume riusa i nodi già
// completati invece di rieseguirli. Quando un run completo finisce senza errori
// il checkpoint si cancella.
//
// Un nodo si riprende solo se la sua chiave di ripresa coincide con quella
// salvata e se anche tutti i nodi a monte sono stati ripresi: così un nodo a
// valle non usa mai dati calcolati da un input diverso. La chiave contiene la
// configurazione del nodo, i valori delle variabili che usa, le chiavi dei nodi
// a monte e, per gli input da file, dimensione e data del file.
package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Checkpoint è la cartella dei risultati salvati per una pipeline.
type Checkpoint struct {
	store *DiskCache
}

// CheckpointDir è la cartella del checkpoint di un file di pipeline, nella
// cache utente (~/.cache/pipenode/checkpoints/<impronta del percorso>).
func CheckpointDir(pipelinePath string) (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(pipelinePath)
	if err != nil {
		return "", err
	}
	return filepath.Join(AppDir(d), "checkpoints", hashString(abs)[:24]), nil
}

// OpenCheckpoint apre (o crea) il checkpoint di un file di pipeline.
func OpenCheckpoint(pipelinePath string) (*Checkpoint, error) {
	dir, err := CheckpointDir(pipelinePath)
	if err != nil {
		return nil, err
	}
	return OpenCheckpointDir(dir)
}

// OpenCheckpointDir apre un checkpoint in una cartella data (test, server).
func OpenCheckpointDir(dir string) (*Checkpoint, error) {
	// nessun tetto di spazio e una durata lunga: sono i risultati di un run da finire
	dc, err := OpenDiskCache(dir, 1<<62, 30*24*time.Hour)
	if err != nil {
		return nil, err
	}
	dc.durable = true // la ripresa deve funzionare anche dopo un arresto brusco
	return &Checkpoint{store: dc}, nil
}

func (c *Checkpoint) Dir() string { return c.store.Dir() }

// Info dice quanti nodi sono salvati e quando è stato salvato l'ultimo.
func (c *Checkpoint) Info() (nodes int, last time.Time) {
	for _, e := range c.store.scan() {
		if e.stale {
			continue
		}
		nodes++
		if e.used.After(last) {
			last = e.used
		}
	}
	return
}

// Clear cancella il checkpoint.
func (c *Checkpoint) Clear() error {
	entries, err := os.ReadDir(c.store.Dir())
	if err != nil {
		return err
	}
	for _, e := range entries {
		os.RemoveAll(filepath.Join(c.store.Dir(), e.Name()))
	}
	c.store.mu.Lock()
	c.store.size = 0
	c.store.mu.Unlock()
	return nil
}

// HasCheckpoint dice se c'è qualcosa da riprendere per un file di pipeline.
func HasCheckpoint(pipelinePath string) bool {
	dir, err := CheckpointDir(pipelinePath)
	if err != nil {
		return false
	}
	shards, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, sh := range shards {
		if sh.IsDir() && len(sh.Name()) == 2 {
			if sub, _ := os.ReadDir(filepath.Join(dir, sh.Name())); len(sub) > 0 {
				return true
			}
		}
	}
	return false
}

// resumeKey calcola (e memorizza) la chiave di ripresa del nodo. Va chiamata
// dopo inputs(), quando le chiavi dei nodi a monte sono già note.
func (r *Runner) resumeKey(n *Node, ins []inPkt) string {
	cp := *n
	cp.Pos, cp.Label = [2]float64{}, ""
	b, _ := json.Marshal(cp)
	var sb strings.Builder
	sb.Write(b)
	// variabili usate dal nodo, in ordine
	names := map[string]bool{}
	for _, m := range varRe.FindAllStringSubmatch(string(b), -1) {
		names[m[1]] = true
	}
	var vs []string
	for k := range names {
		vs = append(vs, k+"="+r.vars[k])
	}
	sort.Strings(vs)
	fmt.Fprintf(&sb, "|vars:%s", strings.Join(vs, "\x00"))
	// ingressi: porta, nodo e porta a monte, chiave del nodo a monte
	var up []string
	for _, ip := range ins {
		if !ip.connected {
			continue
		}
		k, _ := r.rkeys.Load(ip.upNode)
		ks, _ := k.(string)
		up = append(up, ip.port+"<"+ip.upNode+":"+ks)
	}
	sort.Strings(up)
	fmt.Fprintf(&sb, "|in:%s", strings.Join(up, ","))
	// file citati negli argomenti (come per la cache)
	if n.Type == TypeCommand || n.Type == TypeScript || n.HasBody() || (n.Type == TypeInput && n.Source == SourceCommand) {
		r.argFilesKey(&sb, n)
	}
	if n.Conda != "" {
		fmt.Fprintf(&sb, "|conda=%s", r.condaKey(n))
	}
	// file letti dal nodo: dimensione e data
	for _, f := range r.resumeFiles(n) {
		if st, err := os.Stat(f); err == nil {
			fmt.Fprintf(&sb, "|f:%s:%d:%d", f, st.Size(), st.ModTime().UnixNano())
		} else {
			fmt.Fprintf(&sb, "|f:%s:-", f)
		}
	}
	key := hashString(sb.String())
	r.rkeys.Store(n.ID, key)
	return key
}

// resumeFiles sono i file su cui si basa il risultato di un nodo senza passare
// da un arco: il file di un nodo Input e la sotto-pipeline.
func (r *Runner) resumeFiles(n *Node) []string {
	var out []string
	switch n.Type {
	case TypeInput:
		if n.Source == "" || n.Source == SourceFile {
			out = append(out, r.resolvePath(r.subst(n.Path, nil)))
		}
	case TypeSub, TypeForEach, TypeRepeat:
		if n.Pipeline != "" && (n.Type == TypeSub || n.Body == "pipeline") {
			if sp, err := r.subPath(n, nil); err == nil {
				out = append(out, sp)
			}
		}
		if n.Type == TypeForEach && n.Split == "files" {
			files, _ := r.globFiles(n)
			out = append(out, files...)
		}
	}
	return out
}

// checkpointable: i nodi con variabili segrete non si salvano su disco.
func (r *Runner) checkpointable(n *Node) bool {
	if r.opt.Checkpoint == nil || r.opt.Mode != ModeFull {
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

// tryResume restituisce il risultato salvato del nodo, se si può riprendere.
func (r *Runner) tryResume(n *Node, key string, ins []inPkt) *Outcome {
	if !r.opt.Resume || !r.checkpointable(n) {
		return nil
	}
	for _, ip := range ins {
		if !ip.connected || ip.upstream == nil {
			continue
		}
		// ogni nodo a monte dev'essere stato ripreso (o saltato, come allora)
		if !ip.upstream.Result.Resumed && ip.upstream.Result.Status != StSkipped {
			return nil
		}
	}
	if n.Type == TypeOutput {
		if _, err := os.Stat(r.resolvePath(r.subst(n.Path, nil))); err != nil {
			return nil // il file scritto allora non c'è più
		}
	}
	oc := r.opt.Checkpoint.store.Get(key)
	if oc == nil {
		return nil
	}
	// i file restano nel checkpoint, che si cancella a fine run: se ne fa
	// una copia (o un collegamento) nella cartella dei dati del processo
	for port, pk := range oc.Outputs {
		if pk == nil || pk.File == "" {
			continue
		}
		dir, err := SpoolDir()
		if err != nil {
			return nil
		}
		f, err := os.CreateTemp(dir, "resume-")
		if err != nil {
			return nil
		}
		name := f.Name()
		f.Close()
		os.Remove(name)
		if err := copyPacket(pk, name); err != nil {
			return nil
		}
		oc.Outputs[port] = &Packet{File: name, Size: pk.Size, Code: pk.Code, Sample: pk.Sample}
	}
	r.ckptKeep.Store(key, true)
	oc.Result.Resumed = true
	oc.Result.Cached = false
	// nel profilo del nuovo run il nodo ripreso non ha lavorato
	oc.Result.Start = float64(time.Since(r.t0).Microseconds()) / 1000
	oc.Result.Duration, oc.Result.CPU, oc.Result.MaxRSS, oc.Result.Cores = 0, 0, 0, 0
	oc.Result.Node = n.ID
	oc.Result.Mode = r.opt.Mode
	return oc
}

// saveCheckpoint salva il risultato di un nodo riuscito (best effort).
func (r *Runner) saveCheckpoint(n *Node, key string, oc *Outcome) {
	if !r.checkpointable(n) || oc.Result.Status != StOK || oc.Result.Resumed {
		return
	}
	if r.opt.Checkpoint.store.Put(key, oc) == nil {
		r.ckptKeep.Store(key, true)
	}
}

// finishCheckpoint cancella il checkpoint dopo un run completo riuscito: non
// c'è più niente da riprendere. Resta se un nodo è fallito o bloccato.
func (r *Runner) finishCheckpoint() {
	if r.opt.Checkpoint == nil || r.opt.Mode != ModeFull || r.opt.Until != "" || r.opt.depth > 0 {
		return
	}
	for _, oc := range r.outcomes {
		switch oc.Result.Status {
		case StOK, StSkipped:
		default:
			r.pruneCheckpoint()
			return
		}
	}
	r.opt.Checkpoint.Clear()
}

// pruneCheckpoint toglie i risultati salvati da run precedenti che questo run
// non ha né ripreso né salvato: non potranno più servire.
func (r *Runner) pruneCheckpoint() {
	for _, e := range r.opt.Checkpoint.store.scan() {
		if _, ok := r.ckptKeep.Load(filepath.Base(e.dir)); !ok {
			os.RemoveAll(e.dir)
		}
	}
}
