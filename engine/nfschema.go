// PipeNode Studio — Guido Cauli
//
// Pipeline nf-core (e Nextflow in genere) usate come nodi: riferimento alla
// pipeline (nf-core/<nome>, repository qualsiasi o cartella locale), catalogo
// di nf-co.re, parametri da nextflow_schema.json e copia per l'esecuzione
// offline. L'esecuzione è in nfcorenode.go.

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// NfCoreCatalogURL è l'elenco delle pipeline di nf-co.re.
var NfCoreCatalogURL = "https://nf-co.re/pipelines.json"

// NfRawURL è la base per leggere i file di un repository GitHub (la si cambia nei test).
var NfRawURL = "https://raw.githubusercontent.com"

// NfCatalogMaxAge: dopo quanto si rilegge il catalogo salvato.
var NfCatalogMaxAge = 24 * time.Hour

// NfCoreHome è la cartella delle copie offline, degli schemi e del catalogo
// (PNS_NFCORE_HOME o <cache dell'utente>/pipenode/nf-core).
func NfCoreHome() string {
	if d := os.Getenv("PNS_NFCORE_HOME"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "pipenode", "nf-core")
	}
	return filepath.Join(os.TempDir(), "pipenode-nf-core")
}

// NfRef descrive la pipeline di un nodo nf-core.
type NfRef struct {
	Run   string // argomento di nextflow run (nome, URL o cartella)
	Repo  string // owner/repo su GitHub ("" se non è GitHub)
	URL   string // URL del repository (anche non GitHub)
	Local string // cartella locale della pipeline
}

var nfRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// ParseNfRef interpreta il campo nf_pipeline: nf-core/<nome>, <nome> (nf-core
// sottinteso), owner/repo, URL di un repository o cartella locale (relativa
// alla cartella della pipeline).
func ParseNfRef(s, baseDir string) (NfRef, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return NfRef{}, errors.New(i18n.T("eng.nfcore.no_pipeline"))
	}
	local := s
	if strings.HasPrefix(local, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			local = filepath.Join(home, local[2:])
		}
	} else if !filepath.IsAbs(local) && baseDir != "" {
		local = filepath.Join(baseDir, local)
	}
	explicitPath := filepath.IsAbs(s) || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "~/")
	if st, err := os.Stat(local); err == nil && st.IsDir() {
		return NfRef{Run: local, Local: local}, nil
	} else if explicitPath {
		return NfRef{}, fmt.Errorf(i18n.T("eng.nfcore.no_dir"), s)
	}
	if strings.Contains(s, "://") || strings.HasPrefix(s, "git@") {
		u := strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
		ref := NfRef{Run: s, URL: u}
		if pu, err := url.Parse(u); err == nil && pu.Host == "github.com" {
			if repo := strings.Trim(pu.Path, "/"); nfRepoRe.MatchString(repo) {
				ref.Repo = repo
			}
		}
		return ref, nil
	}
	if !strings.Contains(s, "/") {
		s = "nf-core/" + s
	}
	if !nfRepoRe.MatchString(s) {
		return NfRef{}, fmt.Errorf(i18n.T("eng.nfcore.bad_ref"), s)
	}
	return NfRef{Run: s, Repo: s, URL: "https://github.com/" + s}, nil
}

// IsNfCore: la pipeline fa parte di nf-core.
func (r NfRef) IsNfCore() bool { return strings.HasPrefix(r.Repo, "nf-core/") }

// Name è il nome breve della pipeline (per messaggi e cartelle).
func (r NfRef) Name() string {
	switch {
	case r.Repo != "":
		return r.Repo
	case r.Local != "":
		return filepath.Base(r.Local)
	}
	return r.URL
}

func nfSafe(s string) string {
	s = strings.NewReplacer("/", "_", ":", "_", "\\", "_", "@", "_").Replace(s)
	return nonIdentDot.ReplaceAllString(s, "_")
}

var nonIdentDot = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// OfflineDir è la cartella della copia offline di una pipeline a una revisione.
func (r NfRef) OfflineDir(rev string) string {
	if rev == "" {
		rev = "default"
	}
	return filepath.Join(NfCoreHome(), "offline", nfSafe(r.Name()), nfSafe(rev))
}

// OfflineMain trova main.nf nella copia offline (direttamente nella cartella
// o in una sua sottocartella, come la scrive nf-core pipelines download) e
// l'eventuale cartella delle configurazioni istituzionali.
func (r NfRef) OfflineMain(rev string) (main, configs string, err error) {
	dir := r.OfflineDir(rev)
	if _, err := os.Stat(filepath.Join(dir, "main.nf")); err == nil {
		main = filepath.Join(dir, "main.nf")
	} else {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if e.IsDir() && e.Name() != "configs" {
				if _, err := os.Stat(filepath.Join(dir, e.Name(), "main.nf")); err == nil {
					main = filepath.Join(dir, e.Name(), "main.nf")
					break
				}
			}
		}
	}
	if main == "" {
		return "", "", fmt.Errorf(i18n.T("eng.nfcore.not_downloaded"), r.Name(), rev)
	}
	if st, err := os.Stat(filepath.Join(dir, "configs")); err == nil && st.IsDir() {
		configs = filepath.Join(dir, "configs")
	}
	return main, configs, nil
}

// ---------------------------------------------------------------- catalogo

// NfCatalogEntry è una pipeline del catalogo di nf-co.re.
type NfCatalogEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Topics      []string `json:"topics,omitempty"`
	Releases    []string `json:"releases,omitempty"` // dalla più recente; "dev" escluso
	Archived    bool     `json:"archived,omitempty"`
	Stars       int      `json:"stars,omitempty"`
}

// Latest è l'ultima release (vuota se la pipeline non ne ha).
func (e NfCatalogEntry) Latest() string {
	if len(e.Releases) > 0 {
		return e.Releases[0]
	}
	return ""
}

// NfCatalog legge il catalogo di nf-co.re, salvato in NfCoreHome per
// NfCatalogMaxAge; senza rete usa la copia salvata, anche vecchia.
func NfCatalog(ctx context.Context, refresh bool) ([]NfCatalogEntry, error) {
	cache := filepath.Join(NfCoreHome(), "catalog.json")
	readCache := func() ([]NfCatalogEntry, error) {
		b, err := os.ReadFile(cache)
		if err != nil {
			return nil, err
		}
		var c []NfCatalogEntry
		return c, json.Unmarshal(b, &c)
	}
	if st, err := os.Stat(cache); err == nil && !refresh && time.Since(st.ModTime()) < NfCatalogMaxAge {
		if c, err := readCache(); err == nil {
			return c, nil
		}
	}
	c, err := fetchNfCatalog(ctx)
	if err != nil {
		if old, err2 := readCache(); err2 == nil {
			return old, nil
		}
		return nil, fmt.Errorf(i18n.T("eng.nfcore.catalog"), err)
	}
	if b, err := json.Marshal(c); err == nil {
		os.MkdirAll(filepath.Dir(cache), 0o755)
		writeFileAtomic(cache, b)
	}
	return c, nil
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func httpGet(ctx context.Context, u string, max int64) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pipenode-studio/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

func fetchNfCatalog(ctx context.Context) ([]NfCatalogEntry, error) {
	b, err := httpGet(ctx, NfCoreCatalogURL, 64<<20)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Workflows []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Topics      []string `json:"topics"`
			Archived    bool     `json:"archived"`
			Stars       int      `json:"stargazers_count"`
			Releases    []struct {
				Tag       string `json:"tag_name"`
				Published string `json:"published_at"`
			} `json:"releases"`
		} `json:"remote_workflows"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	out := make([]NfCatalogEntry, 0, len(doc.Workflows))
	for _, w := range doc.Workflows {
		rels := w.Releases
		sort.SliceStable(rels, func(i, j int) bool { return rels[i].Published > rels[j].Published })
		e := NfCatalogEntry{Name: w.Name, Description: strings.TrimSpace(w.Description), Topics: w.Topics,
			Archived: w.Archived, Stars: w.Stars}
		for _, r := range rels {
			if r.Tag != "" && r.Tag != "dev" {
				e.Releases = append(e.Releases, r.Tag)
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SearchNfCatalog filtra il catalogo per nome, descrizione o argomenti
// (tutte le parole della ricerca, senza distinzione di maiuscole).
func SearchNfCatalog(c []NfCatalogEntry, q string, archived bool) []NfCatalogEntry {
	words := strings.Fields(strings.ToLower(q))
	var out []NfCatalogEntry
	for _, e := range c {
		if e.Archived && !archived {
			continue
		}
		hay := strings.ToLower(e.Name + " " + e.Description + " " + strings.Join(e.Topics, " "))
		okAll := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				okAll = false
				break
			}
		}
		if okAll {
			out = append(out, e)
		}
	}
	return out
}

// ---------------------------------------------------------------- schema

// NfParam è un parametro di nextflow_schema.json.
type NfParam struct {
	Name        string   `json:"name"`
	Group       string   `json:"group,omitempty"`
	Type        string   `json:"type,omitempty"`   // string | integer | number | boolean
	Format      string   `json:"format,omitempty"` // file-path, directory-path, path…
	Description string   `json:"description,omitempty"`
	Help        string   `json:"help,omitempty"`
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Pattern     string   `json:"pattern,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Hidden      bool     `json:"hidden,omitempty"`
}

// NfSchema sono i parametri di una pipeline, nell'ordine dello schema.
type NfSchema struct {
	Title  string    `json:"title,omitempty"`
	Params []NfParam `json:"params"`
}

// Param cerca un parametro per nome.
func (s *NfSchema) Param(name string) *NfParam {
	if s == nil {
		return nil
	}
	for i := range s.Params {
		if s.Params[i].Name == name {
			return &s.Params[i]
		}
	}
	return nil
}

// ParseNfSchema legge nextflow_schema.json (draft-07 con "definitions" o
// 2020-12 con "$defs"; gruppi nell'ordine di allOf).
func ParseNfSchema(b []byte) (*NfSchema, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf(i18n.T("eng.nfcore.bad_schema"), err)
	}
	s := &NfSchema{}
	if t, ok := raw["title"]; ok {
		json.Unmarshal(t, &s.Title)
	}
	type group struct {
		Title      string                     `json:"title"`
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	defs := map[string]group{}
	for _, k := range []string{"$defs", "definitions"} {
		if d, ok := raw[k]; ok {
			json.Unmarshal(d, &defs)
		}
	}
	// ordine dei gruppi da allOf, poi gli altri; dentro un gruppo, l'ordine del file
	var order []string
	if a, ok := raw["allOf"]; ok {
		var all []struct {
			Ref string `json:"$ref"`
		}
		json.Unmarshal(a, &all)
		for _, x := range all {
			k := x.Ref[strings.LastIndex(x.Ref, "/")+1:]
			if _, ok := defs[k]; ok && !contains(order, k) {
				order = append(order, k)
			}
		}
	}
	var rest []string
	for k := range defs {
		if !contains(order, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	order = append(order, rest...)
	add := func(gname string, gb []byte, required []string) {
		var wrap struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		json.Unmarshal(gb, &wrap)
		for _, name := range jsonKeyOrder(gb, "properties") {
			var pr struct {
				Type        interface{}   `json:"type"`
				Format      string        `json:"format"`
				Description string        `json:"description"`
				Help        string        `json:"help_text"`
				Default     interface{}   `json:"default"`
				Enum        []interface{} `json:"enum"`
				Pattern     string        `json:"pattern"`
				Hidden      bool          `json:"hidden"`
			}
			json.Unmarshal(wrap.Properties[name], &pr)
			p := NfParam{Name: name, Group: gname, Format: pr.Format, Description: pr.Description,
				Help: pr.Help, Pattern: pr.Pattern, Hidden: pr.Hidden, Required: contains(required, name)}
			switch t := pr.Type.(type) {
			case string:
				p.Type = t
			case []interface{}:
				for _, x := range t {
					if xs, ok := x.(string); ok && xs != "null" {
						p.Type = xs
						break
					}
				}
			}
			if pr.Default != nil {
				p.Default = nfValueString(pr.Default)
			}
			for _, e := range pr.Enum {
				p.Enum = append(p.Enum, nfValueString(e))
			}
			s.Params = append(s.Params, p)
		}
	}
	var rawDefs map[string]json.RawMessage
	for _, k := range []string{"$defs", "definitions"} {
		if d, ok := raw[k]; ok {
			json.Unmarshal(d, &rawDefs)
			if len(rawDefs) > 0 {
				break
			}
		}
	}
	for _, k := range order {
		g := defs[k]
		title := g.Title
		if title == "" {
			title = k
		}
		add(title, rawDefs[k], g.Required)
	}
	if _, ok := raw["properties"]; ok {
		var top struct {
			Required []string `json:"required"`
		}
		json.Unmarshal(b, &top)
		add("", b, top.Required)
	}
	return s, nil
}

func nfValueString(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// jsonKeyOrder restituisce le chiavi dell'oggetto field di b nell'ordine del file.
func jsonKeyOrder(b []byte, field string) []string {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	// entra nell'oggetto principale e cerca field al primo livello
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil
		}
		k, _ := t.(string)
		if k != field {
			var skip json.RawMessage
			if dec.Decode(&skip) != nil {
				return nil
			}
			continue
		}
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return nil
		}
		var keys []string
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return keys
			}
			keys = append(keys, t.(string))
			var skip json.RawMessage
			if dec.Decode(&skip) != nil {
				return keys
			}
		}
		return keys
	}
	return nil
}

// NfSchemaFor legge i parametri della pipeline di un nodo: dalla cartella
// locale, dalla copia offline, dalla copia salvata o dal repository (GitHub o
// GitLab). fetch = false: niente rete (al momento del run).
func NfSchemaFor(ctx context.Context, ref NfRef, rev string, fetch bool) (*NfSchema, error) {
	if ref.Local != "" {
		b, err := os.ReadFile(filepath.Join(ref.Local, "nextflow_schema.json"))
		if err != nil {
			return nil, err
		}
		return ParseNfSchema(b)
	}
	if main, _, err := ref.OfflineMain(rev); err == nil {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(main), "nextflow_schema.json")); err == nil {
			return ParseNfSchema(b)
		}
	}
	cache := filepath.Join(NfCoreHome(), "schemas", nfSafe(ref.Name())+"@"+nfSafe(orDefault(rev, "HEAD"))+".json")
	if b, err := os.ReadFile(cache); err == nil && (rev != "" || !fetch) {
		return ParseNfSchema(b)
	}
	if !fetch {
		return nil, os.ErrNotExist
	}
	var u string
	branch := orDefault(rev, "HEAD")
	switch {
	case ref.Repo != "":
		u = fmt.Sprintf("%s/%s/%s/nextflow_schema.json", NfRawURL, ref.Repo, url.PathEscape(branch))
	case strings.HasPrefix(ref.URL, "https://"):
		u = fmt.Sprintf("%s/-/raw/%s/nextflow_schema.json", ref.URL, url.PathEscape(branch)) // GitLab
	default:
		return nil, fmt.Errorf(i18n.T("eng.nfcore.no_schema"), ref.Name())
	}
	b, err := httpGet(ctx, u, 8<<20)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("eng.nfcore.schema_fetch"), ref.Name(), err)
	}
	s, err := ParseNfSchema(b)
	if err != nil {
		return nil, err
	}
	os.MkdirAll(filepath.Dir(cache), 0o755)
	writeFileAtomic(cache, b)
	return s, nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// NfParamsJSON converte i parametri del nodo (testi) nei tipi dello schema:
// numeri, booleani e stringhe; senza schema, "true"/"false" diventano
// booleani e il resto resta testo.
func NfParamsJSON(params map[string]string, s *NfSchema) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	for k, v := range params {
		typ := ""
		if p := s.Param(k); p != nil {
			typ = p.Type
		}
		switch typ {
		case "integer":
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return nil, fmt.Errorf(i18n.T("eng.nfcore.bad_param"), k, v, typ)
			}
			out[k] = n
		case "number":
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return nil, fmt.Errorf(i18n.T("eng.nfcore.bad_param"), k, v, typ)
			}
			out[k] = f
		case "boolean":
			b, err := strconv.ParseBool(strings.TrimSpace(v))
			if err != nil {
				return nil, fmt.Errorf(i18n.T("eng.nfcore.bad_param"), k, v, typ)
			}
			out[k] = b
		case "":
			switch strings.TrimSpace(v) {
			case "true":
				out[k] = true
			case "false":
				out[k] = false
			default:
				out[k] = v
			}
		default:
			out[k] = v
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- download

// DownloadNfPipeline scarica la pipeline per l'esecuzione offline: con
// nf-core pipelines download (pipeline nf-core, con le configurazioni e, se
// richiesto, le immagini dei container) o con git clone per gli altri
// repository. containers: "" o "none", "singularity", "docker".
func DownloadNfPipeline(ctx context.Context, ref NfRef, rev, containers string, log io.Writer) (string, error) {
	if ref.Local != "" {
		return ref.Local, nil // già sul disco
	}
	if rev == "" {
		return "", errors.New(i18n.T("eng.nfcore.need_rev"))
	}
	dir := ref.OfflineDir(rev)
	tmp := dir + ".part"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	if containers == "" {
		containers = "none"
	}
	var cmd *exec.Cmd
	if _, err := exec.LookPath("nf-core"); err == nil && ref.IsNfCore() {
		cmd = exec.CommandContext(ctx, "nf-core", "pipelines", "download", ref.Repo, "--revision", rev,
			"--outdir", tmp, "--compress", "none", "--container-system", containers,
			"--download-configuration", "yes", "--force")
		if containers == "singularity" {
			cmd.Env = append(os.Environ(), "NXF_SINGULARITY_CACHEDIR="+filepath.Join(NfCoreHome(), "singularity"))
		}
	} else {
		if ref.URL == "" {
			return "", fmt.Errorf(i18n.T("eng.nfcore.no_url"), ref.Name())
		}
		if _, err := exec.LookPath("git"); err != nil {
			return "", errors.New(i18n.T("eng.nfcore.no_git"))
		}
		u := ref.URL
		if !strings.HasPrefix(u, "git@") && !strings.HasSuffix(u, ".git") {
			u += ".git"
		}
		cmd = exec.CommandContext(ctx, "git", "-c", "advice.detachedHead=false", "clone", "--quiet", "--depth", "1", "--branch", rev, u, filepath.Join(tmp, nfSafe(rev)))
	}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Stdin = nil
	if log == nil {
		log = io.Discard
	}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf(i18n.T("eng.nfcore.download_failed"), ref.Name(), rev, err)
	}
	os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	main, _, err := ref.OfflineMain(rev)
	if err != nil {
		return "", err
	}
	return filepath.Dir(main), nil
}

// NfNodeID propone l'id di un nodo per la pipeline (nf_<nome>).
func NfNodeID(ref NfRef) string {
	name := ref.Name()
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	id := strings.Trim(nonIdent.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if id == "" {
		id = "pipeline"
	}
	return "nf_" + id
}
