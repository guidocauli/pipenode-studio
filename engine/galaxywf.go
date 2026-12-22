// PipeNode Studio — Guido Cauli
//
// Workflow Galaxy importati (.ga nativi o gxformat2): lettura di ingressi,
// passi e uscite, verifica sul server scelto (tool presenti, versioni,
// chiave API) e download da un URL. L'esecuzione è in galaxynode.go.

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Tipi di ingresso di un workflow Galaxy.
const (
	GxInData       = "data"
	GxInCollection = "collection"
	GxInParameter  = "parameter"
)

// GxInput è un ingresso del workflow.
type GxInput struct {
	Index          int      `json:"index"`
	Label          string   `json:"label"`
	Kind           string   `json:"kind"`
	CollectionType string   `json:"collection_type,omitempty"`
	Formats        []string `json:"formats,omitempty"`
	ParamType      string   `json:"param_type,omitempty"`
	Default        string   `json:"default,omitempty"`
	Optional       bool     `json:"optional,omitempty"`
	Annotation     string   `json:"annotation,omitempty"`
	// Inferred: tipi dedotti dai passi che usano l'ingresso (__input_ext),
	// quando il workflow non li dichiara.
	Inferred []string `json:"inferred,omitempty"`
	// Described: tipi citati nella descrizione dell'ingresso ("reads in
	// fastqsanger or fastqsanger.gz format"), quando non sono dichiarati.
	Described []string `json:"described,omitempty"`
	// Min, Max: limiti di un parametro numerico (validatore in_range).
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// Options: valori ammessi di un parametro di testo (restrizioni).
	Options []string `json:"options,omitempty"`
}

// Expected: i tipi attesi per un ingresso dati: dichiarati, altrimenti
// citati nella descrizione, altrimenti dedotti dai tool.
func (in *GxInput) Expected() []string {
	if len(in.Formats) > 0 {
		return in.Formats
	}
	if len(in.Described) > 0 {
		return in.Described
	}
	return in.Inferred
}

// ExpectedFrom: da dove vengono i tipi attesi (declared, described,
// inferred; "" se nessuno).
func (in *GxInput) ExpectedFrom() string {
	switch {
	case len(in.Formats) > 0:
		return "declared"
	case len(in.Described) > 0:
		return "described"
	case len(in.Inferred) > 0:
		return "inferred"
	}
	return ""
}

// gxProseTypes: tipi di dato riconosciuti nel testo libero; i nomi più lunghi
// prima, così fastqsanger.gz non diventa fastqsanger.
var gxProseTypes = func() []string {
	skip := map[string]bool{"txt": true, "zip": true, "tar": true, "html": true, "png": true, "pdf": true, "h5": true, "json": true, "yaml": true}
	var out []string
	for _, d := range GxDatatypes {
		if !skip[d.Name] {
			out = append(out, d.Name)
		}
	}
	out = append(out, "fastq", "fastq.gz", "fastqillumina", "fastqsolexa", "fastqcssanger", "qname_sorted.bam", "unsorted.bam", "gff", "interval", "maf", "wig", "biom1", "mzxml", "fasta.bz2")
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}()

// gxTypesInText trova i tipi di dato citati in una descrizione: nomi interi
// (non parti di parole o di percorsi) e la forma "fastqsanger(.gz)".
func gxTypesInText(text string) []string {
	low := strings.ToLower(text)
	var found []string
	taken := make([]bool, len(low))
	isWord := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
	}
	for _, name := range gxProseTypes {
		for off := 0; ; {
			i := strings.Index(low[off:], name)
			if i < 0 {
				break
			}
			i += off
			j := i + len(name)
			off = j
			if i > 0 && (isWord(low[i-1]) || low[i-1] == '.' || low[i-1] == '/') || taken[i] {
				continue
			}
			if j < len(low) && (isWord(low[j]) || low[j] == '.' && j+1 < len(low) && isWord(low[j+1])) {
				if !strings.HasPrefix(low[j:], "(.gz)") {
					continue
				}
			}
			for k := i; k < j; k++ {
				taken[k] = true
			}
			if !contains(found, name) {
				found = append(found, name)
			}
			if strings.HasPrefix(low[j:], "(.gz)") && !contains(found, name+".gz") {
				found = append(found, name+".gz")
			}
		}
	}
	// nell'ordine in cui compaiono nel testo
	sort.SliceStable(found, func(a, b int) bool {
		return strings.Index(low, strings.TrimSuffix(found[a], ".gz")) < strings.Index(low, strings.TrimSuffix(found[b], ".gz")) ||
			strings.Index(low, strings.TrimSuffix(found[a], ".gz")) == strings.Index(low, strings.TrimSuffix(found[b], ".gz")) && len(found[a]) < len(found[b])
	})
	return found
}

// GxStep è un passo con un tool (anche dentro un sottoworkflow).
type GxStep struct {
	Index       int    `json:"index"`
	Label       string `json:"label,omitempty"`
	ToolID      string `json:"tool_id"`
	ToolVersion string `json:"tool_version,omitempty"`
	Sub         string `json:"sub,omitempty"` // sottoworkflow che lo contiene
}

// GxWorkflow è un workflow Galaxy letto da file.
type GxWorkflow struct {
	Name       string    `json:"name"`
	Annotation string    `json:"annotation,omitempty"`
	Format2    bool      `json:"format2,omitempty"`
	Inputs     []GxInput `json:"inputs"`
	Steps      []GxStep  `json:"steps"`
	Outputs    []string  `json:"outputs,omitempty"` // etichette delle uscite del workflow
	Pauses     int       `json:"pauses,omitempty"`  // passi di pausa (richiedono un intervento)
	Raw        []byte    `json:"-"`
	uses       []gxUse
}

// gxUse: un passo legge l'uscita del passo Step come tipo Ext.
type gxUse struct {
	Step int
	Ext  string
}

// DataInputs: etichette degli ingressi dati e collezioni, in ordine.
func (w *GxWorkflow) DataInputs() []string {
	var out []string
	for _, in := range w.Inputs {
		if in.Kind != GxInParameter {
			out = append(out, in.Label)
		}
	}
	return out
}

// Input cerca un ingresso per etichetta.
func (w *GxWorkflow) Input(label string) *GxInput {
	for i := range w.Inputs {
		if w.Inputs[i].Label == label {
			return &w.Inputs[i]
		}
	}
	return nil
}

// LoadGalaxyWorkflow legge un workflow da file (relativo a baseDir).
func LoadGalaxyWorkflow(path, baseDir string) (*GxWorkflow, error) {
	if path == "" {
		return nil, errors.New(i18n.T("eng.gx.no_workflow"))
	}
	if !filepath.IsAbs(path) && baseDir != "" {
		path = filepath.Join(baseDir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseGalaxyWorkflow(b)
}

// ParseGalaxyWorkflow riconosce il formato nativo (JSON, a_galaxy_workflow)
// e gxformat2 (YAML, class: GalaxyWorkflow).
func ParseGalaxyWorkflow(b []byte) (*GxWorkflow, error) {
	var native map[string]any
	if json.Unmarshal(b, &native) == nil {
		if native["a_galaxy_workflow"] != nil || native["steps"] != nil {
			w := &GxWorkflow{Raw: b}
			parseNativeGx(w, native, "")
			sort.SliceStable(w.Inputs, func(i, j int) bool { return w.Inputs[i].Index < w.Inputs[j].Index })
			return w, w.finish()
		}
	}
	var f2 map[string]any
	if err := yaml.Unmarshal(b, &f2); err != nil || f2 == nil {
		return nil, errors.New(i18n.T("eng.gx.bad_workflow"))
	}
	if c, _ := f2["class"].(string); c != "GalaxyWorkflow" {
		return nil, errors.New(i18n.T("eng.gx.bad_workflow"))
	}
	w := &GxWorkflow{Raw: b, Format2: true}
	parseFormat2Gx(w, f2, "")
	return w, w.finish()
}

func (w *GxWorkflow) finish() error {
	for i := range w.Inputs {
		in := &w.Inputs[i]
		in.Annotation = html.UnescapeString(in.Annotation)
		if in.Kind == GxInParameter || len(in.Formats) > 0 {
			continue
		}
		in.Described = gxTypesInText(in.Annotation)
		for _, u := range w.uses {
			if u.Step == in.Index && !contains(in.Inferred, u.Ext) {
				in.Inferred = append(in.Inferred, u.Ext)
			}
		}
	}
	seen := map[string]bool{}
	for i := range w.Inputs {
		in := &w.Inputs[i]
		if in.Label == "" {
			in.Label = fmt.Sprintf("input_%d", in.Index)
		}
		if seen[in.Label] {
			return fmt.Errorf(i18n.T("eng.gx.dup_input"), in.Label)
		}
		seen[in.Label] = true
	}
	if w.Name == "" {
		w.Name = "workflow"
	}
	return nil
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func strList(v any) []string {
	switch x := v.(type) {
	case []any:
		var out []string
		for _, e := range x {
			if s := str(e); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x != "" {
			return []string{x}
		}
	}
	return nil
}

func parseNativeGx(w *GxWorkflow, d map[string]any, sub string) {
	if sub == "" {
		w.Name, w.Annotation = str(d["name"]), str(d["annotation"])
	}
	steps, _ := d["steps"].(map[string]any)
	keys := make([]int, 0, len(steps))
	for k := range steps {
		if i, err := strconv.Atoi(k); err == nil {
			keys = append(keys, i)
		}
	}
	sort.Ints(keys)
	for _, k := range keys {
		st, _ := steps[strconv.Itoa(k)].(map[string]any)
		if st == nil {
			continue
		}
		typ, label := str(st["type"]), str(st["label"])
		var state map[string]any
		switch ts := st["tool_state"].(type) {
		case string:
			json.Unmarshal([]byte(ts), &state)
		case map[string]any:
			state = ts
		}
		if label == "" {
			// .ga meno recenti: nome dell'ingresso in inputs[0].name
			if ins, _ := st["inputs"].([]any); len(ins) > 0 {
				if m, _ := ins[0].(map[string]any); m != nil {
					label = str(m["name"])
				}
			}
		}
		switch typ {
		case "data_input", "data_collection_input", "parameter_input":
			if sub != "" {
				continue // ingressi di un sottoworkflow: collegati dal workflow esterno
			}
			in := GxInput{Index: k, Label: label, Annotation: str(st["annotation"])}
			if state != nil {
				in.Optional, _ = state["optional"].(bool)
				in.Formats = strList(state["format"])
				in.CollectionType = str(state["collection_type"])
				in.ParamType = str(state["parameter_type"])
				in.Default = str(state["default"])
				for _, v := range anyList(state["validators"]) {
					if vm, _ := v.(map[string]any); vm != nil && str(vm["type"]) == "in_range" && vm["negate"] != true {
						if f, ok := vm["min"].(float64); ok {
							in.Min = &f
						}
						if f, ok := vm["max"].(float64); ok {
							in.Max = &f
						}
					}
				}
				for _, r := range anyList(state["restrictions"]) {
					if s := str(r); s != "" {
						in.Options = append(in.Options, s)
					}
				}
			}
			switch typ {
			case "data_input":
				in.Kind = GxInData
			case "data_collection_input":
				in.Kind = GxInCollection
				if in.CollectionType == "" {
					in.CollectionType = "list"
				}
			default:
				in.Kind = GxInParameter
				if in.ParamType == "" {
					in.ParamType = "text"
				}
			}
			w.Inputs = append(w.Inputs, in)
		case "tool":
			w.Steps = append(w.Steps, GxStep{Index: k, Label: label, ToolID: str(st["tool_id"]), ToolVersion: str(st["tool_version"]), Sub: sub})
			if sub == "" && state != nil {
				ext := str(state["__input_ext"])
				if ext != "" && ext != "input" && ext != "data" && ext != "auto" {
					conns, _ := st["input_connections"].(map[string]any)
					for _, c := range conns {
						for _, cv := range append(anyList(c), c) {
							if cm, _ := cv.(map[string]any); cm != nil {
								if id, ok := cm["id"].(float64); ok {
									w.uses = append(w.uses, gxUse{int(id), ext})
								}
							}
						}
					}
				}
			}
		case "subworkflow":
			if sw, _ := st["subworkflow"].(map[string]any); sw != nil {
				name := str(sw["name"])
				if name == "" {
					name = label
				}
				parseNativeGx(w, sw, name)
			}
		case "pause":
			w.Pauses++
		}
		if sub == "" {
			for _, o := range anyList(st["workflow_outputs"]) {
				if m, _ := o.(map[string]any); m != nil && str(m["label"]) != "" {
					w.Outputs = append(w.Outputs, str(m["label"]))
				}
			}
		}
	}
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// voci di gxformat2: mappa (nome -> definizione) o lista con id/label
func f2Entries(v any) []map[string]any {
	var out []map[string]any
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		// l'ordine di una mappa YAML non si conserva: ordine alfabetico,
		// stabile tra un caricamento e l'altro
		sort.Strings(keys)
		for _, k := range keys {
			m, _ := x[k].(map[string]any)
			if m == nil {
				m = map[string]any{"type": x[k]}
			}
			c := map[string]any{"id": k}
			for kk, vv := range m {
				c[kk] = vv
			}
			out = append(out, c)
		}
	case []any:
		for _, e := range x {
			if m, _ := e.(map[string]any); m != nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func parseFormat2Gx(w *GxWorkflow, d map[string]any, sub string) {
	if sub == "" {
		w.Name, w.Annotation = str(d["label"]), str(d["doc"])
		if w.Name == "" {
			w.Name = str(d["name"])
		}
		for i, in := range f2Entries(d["inputs"]) {
			label := str(in["id"])
			if label == "" {
				label = str(in["label"])
			}
			typ := str(in["type"])
			x := GxInput{Index: i, Label: label, Default: str(in["default"]), Annotation: str(in["doc"]),
				Formats: strList(in["format"]), CollectionType: str(in["collection_type"])}
			x.Optional, _ = in["optional"].(bool)
			switch typ {
			case "", "data", "File", "data_input":
				x.Kind = GxInData
			case "collection", "data_collection", "data_collection_input":
				x.Kind = GxInCollection
				if x.CollectionType == "" {
					x.CollectionType = "list"
				}
			default:
				x.Kind, x.ParamType = GxInParameter, typ
			}
			w.Inputs = append(w.Inputs, x)
		}
		for _, o := range f2Entries(d["outputs"]) {
			if l := str(o["id"]); l != "" {
				w.Outputs = append(w.Outputs, l)
			} else if l := str(o["label"]); l != "" {
				w.Outputs = append(w.Outputs, l)
			}
		}
	}
	for i, st := range f2Entries(d["steps"]) {
		label := str(st["label"])
		if label == "" {
			label = str(st["id"])
		}
		if run, _ := st["run"].(map[string]any); run != nil {
			name := str(run["label"])
			if name == "" {
				name = label
			}
			parseFormat2Gx(w, run, name)
			continue
		}
		if str(st["type"]) == "pause" {
			w.Pauses++
			continue
		}
		if id := str(st["tool_id"]); id != "" {
			w.Steps = append(w.Steps, GxStep{Index: i, Label: label, ToolID: id, ToolVersion: str(st["tool_version"]), Sub: sub})
		}
	}
}

// ---------------------------------------------------------------- download da URL

var gxWorkflowPageRe = regexp.MustCompile(`/(?:published/workflow|workflows/run|workflow/display_by_id|u/[^/]+/w/[^/?]+)\?id=([0-9a-f]+)`)

// GalaxyWorkflowURL converte l'indirizzo di una pagina di workflow di un
// server Galaxy nell'URL di download del .ga; gli altri URL (GitHub raw,
// file .ga, .gxwf.yml) restano invariati.
func GalaxyWorkflowURL(u string) string {
	pu, err := url.Parse(strings.TrimSpace(u))
	if err != nil || pu.Host == "" {
		return u
	}
	if id := pu.Query().Get("id"); id != "" && gxWorkflowPageRe.MatchString(pu.Path+"?id="+id) {
		return pu.Scheme + "://" + pu.Host + "/api/workflows/" + id + "/download?format=json-download"
	}
	if strings.HasPrefix(pu.Path, "/api/workflows/") && !strings.Contains(pu.Path, "/download") {
		id := strings.Trim(strings.TrimPrefix(pu.Path, "/api/workflows/"), "/")
		return pu.Scheme + "://" + pu.Host + "/api/workflows/" + id + "/download?format=json-download"
	}
	if pu.Host == "github.com" && strings.Contains(pu.Path, "/blob/") {
		return "https://raw.githubusercontent.com" + strings.Replace(pu.Path, "/blob/", "/", 1)
	}
	return u
}

// FetchGalaxyWorkflow scarica un workflow da un URL e lo salva nella cartella
// dir con il nome del workflow; restituisce il percorso del file.
func FetchGalaxyWorkflow(ctx context.Context, u, dir string) (string, *GxWorkflow, error) {
	b, err := httpGet(ctx, GalaxyWorkflowURL(u), 32<<20)
	if err != nil {
		return "", nil, err
	}
	w, err := ParseGalaxyWorkflow(b)
	if err != nil {
		return "", nil, err
	}
	ext := ".ga"
	if w.Format2 {
		ext = ".gxwf.yml"
	}
	name := strings.Trim(nonIdent.ReplaceAllString(strings.ToLower(w.Name), "-"), "-")
	if name == "" {
		name = "workflow"
	}
	path := filepath.Join(dir, name+ext)
	for i := 2; ; i++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		if old, err := os.ReadFile(path); err == nil && string(old) == string(b) {
			return path, w, nil // stesso workflow già scaricato
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d%s", name, i, ext))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", nil, err
	}
	fetchGxTests(ctx, GalaxyWorkflowURL(u), path)
	return path, w, nil
}

// fetchGxTests scarica, se c'è, il file dei test accanto al workflow remoto
// (<nome>-tests.yml, come nei repository IWC); i file indicati con path
// diventano location assolute, perché non sono stati scaricati.
func fetchGxTests(ctx context.Context, wfURL, wfPath string) {
	pu, err := url.Parse(wfURL)
	if err != nil || pu.RawQuery != "" {
		return
	}
	base := strings.TrimSuffix(strings.TrimSuffix(wfURL, ".ga"), ".gxwf.yml")
	if base == wfURL {
		return
	}
	dirURL := wfURL[:strings.LastIndex(wfURL, "/")+1]
	for _, suf := range []string{"-tests.yml", "-test.yml"} {
		b, err := httpGet(ctx, base+suf, 8<<20)
		if err != nil {
			continue
		}
		var tests []any
		if yaml.Unmarshal(b, &tests) != nil || len(tests) == 0 {
			continue
		}
		var fix func(v any)
		fix = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				if p := str(x["path"]); p != "" && x["location"] == nil && !filepath.IsAbs(p) {
					x["location"] = dirURL + strings.TrimPrefix(filepath.ToSlash(p), "./")
					delete(x, "path")
				}
				for _, e := range x {
					fix(e)
				}
			case []any:
				for _, e := range x {
					fix(e)
				}
			}
		}
		fix(tests)
		out, err := yaml.Marshal(tests)
		if err != nil {
			return
		}
		dest := strings.TrimSuffix(strings.TrimSuffix(wfPath, ".ga"), ".gxwf.yml") + "-tests.yml"
		os.WriteFile(dest, out, 0o644)
		return
	}
}

// ---------------------------------------------------------------- verifica

// Esiti della verifica.
const (
	GxRunnable  = "ok"   // eseguibile
	GxDiffers   = "diff" // eseguibile con differenze (versioni dei tool)
	GxBlocked   = "fail" // non eseguibile
	GxIssueErr  = "error"
	GxIssueWarn = "warning"
	GxIssueInfo = "info"
)

// GxIssue è un punto della verifica.
type GxIssue struct {
	Level string `json:"level"`
	Step  string `json:"step,omitempty"`
	Msg   string `json:"msg"`
}

// GxCheck è l'esito della verifica di un workflow.
type GxCheck struct {
	Verdict string    `json:"verdict"`
	Server  string    `json:"server,omitempty"`
	Tools   int       `json:"tools"`
	Missing int       `json:"missing"`
	Other   int       `json:"other_version"`
	Issues  []GxIssue `json:"issues"`
}

func (c *GxCheck) add(level, step, msg string) {
	c.Issues = append(c.Issues, GxIssue{Level: level, Step: step, Msg: msg})
}

// Summary è la frase riassuntiva dell'esito.
func (c *GxCheck) Summary() string {
	switch c.Verdict {
	case GxRunnable:
		return i18n.T("eng.gx.verdict_ok")
	case GxDiffers:
		return i18n.T("eng.gx.verdict_diff")
	}
	return i18n.T("eng.gx.verdict_fail")
}

// Text è la verifica come testo (una riga per punto).
func (c *GxCheck) Text() string {
	var b strings.Builder
	b.WriteString(c.Summary() + "\n")
	for _, is := range c.Issues {
		mark := map[string]string{GxIssueErr: "✗", GxIssueWarn: "!", GxIssueInfo: "·"}[is.Level]
		if is.Step != "" {
			fmt.Fprintf(&b, "%s %s: %s\n", mark, is.Step, is.Msg)
		} else {
			fmt.Fprintf(&b, "%s %s\n", mark, is.Msg)
		}
	}
	return b.String()
}

func gxStepName(s GxStep) string {
	name := s.Label
	if name == "" {
		name = shortToolID(s.ToolID)
	}
	name = fmt.Sprintf("#%d %s", s.Index, name)
	if s.Sub != "" {
		name = s.Sub + " › " + name
	}
	return name
}

// toolBase: id del tool senza la versione (repository del ToolShed).
func toolBase(id string) string {
	if strings.Contains(id, "/repos/") {
		if i := strings.LastIndex(id, "/"); i > 0 {
			return id[:i]
		}
	}
	return id
}

// CheckGalaxyWorkflow verifica un workflow: struttura, ingressi collegati e,
// con un server, tool installati, versioni e chiave API; con engine
// "planemo", la presenza di Planemo.
func CheckGalaxyWorkflow(ctx context.Context, w *GxWorkflow, n *Node, server string, connected map[string]bool) *GxCheck {
	c := &GxCheck{Tools: len(w.Steps)}
	if w.Pauses > 0 {
		c.add(GxIssueErr, "", i18n.T("eng.gx.pause", w.Pauses))
	}
	for _, in := range w.Inputs {
		switch {
		case in.Kind == GxInParameter:
			if n != nil && n.GxParams[in.Label] != "" {
				if msg := GxParamProblem(in, n.GxParams[in.Label]); msg != "" {
					c.add(GxIssueErr, in.Label, msg)
				}
			}
			if n != nil && n.GxParams[in.Label] == "" && in.Default == "" && !in.Optional {
				// senza il contesto di un nodo (verifica del solo file) è un avviso
				level := GxIssueWarn
				if connected != nil {
					level = GxIssueErr
				}
				c.add(level, in.Label, i18n.T("eng.gx.param_missing"))
			}
		case connected != nil && !connected[in.Label] && !in.Optional:
			c.add(GxIssueErr, in.Label, i18n.T("eng.gx.input_missing"))
		}
	}
	if len(w.Outputs) == 0 {
		c.add(GxIssueWarn, "", i18n.T("eng.gx.no_outputs"))
	}
	if n != nil && n.GxEngine == "planemo" {
		if _, err := exec.LookPath("planemo"); err != nil {
			c.add(GxIssueErr, "", i18n.T("eng.gx.no_planemo"))
		}
		c.add(GxIssueInfo, "", i18n.T("eng.gx.planemo_info"))
		return c.verdict()
	}
	u, err := NormalizeGalaxyURL(orDefault(server, DefaultGalaxyURL))
	if err != nil {
		c.add(GxIssueErr, "", err.Error())
		return c.verdict()
	}
	c.Server = u
	if GalaxyKey(u) == "" {
		c.add(GxIssueErr, "", i18n.T("galaxy.err.no_key", galaxyHost(u)))
	}
	tools, ver, err := galaxyToolList(ctx, u, false)
	if err != nil {
		c.add(GxIssueErr, "", i18n.T("eng.gx.no_tool_list", err))
		return c.verdict()
	}
	if ver != "" {
		c.add(GxIssueInfo, "", i18n.T("eng.gx.server_version", galaxyHost(u), ver))
	}
	exact := map[string]bool{}
	byBase := map[string][]string{}
	for _, t := range tools {
		exact[t.ID] = true
		exact[toolBase(t.ID)+"@"+t.Version] = true
		byBase[toolBase(t.ID)] = append(byBase[toolBase(t.ID)], t.Version)
	}
	for _, s := range w.Steps {
		base := toolBase(s.ToolID)
		switch {
		case exact[s.ToolID] && (s.ToolVersion == "" || !strings.Contains(s.ToolID, "/repos/") || exact[base+"@"+s.ToolVersion]):
		case exact[base+"@"+s.ToolVersion]:
		case len(byBase[base]) > 0:
			c.Other++
			c.add(GxIssueWarn, gxStepName(s), i18n.T("eng.gx.other_version", s.ToolVersion, strings.Join(latestVersions(byBase[base], 3), ", ")))
		default:
			// tool nascosti (convertitori, tool interni) non sono nell'elenco:
			// si chiedono uno per uno
			var one struct {
				Version  string   `json:"version"`
				Versions []string `json:"versions"`
			}
			if galaxyRequest(ctx, "GET", u+"/api/tools/"+url.PathEscape(s.ToolID), "", nil, &one) == nil {
				if s.ToolVersion == "" || one.Version == s.ToolVersion || contains(one.Versions, s.ToolVersion) {
					continue
				}
				c.Other++
				c.add(GxIssueWarn, gxStepName(s), i18n.T("eng.gx.other_version", s.ToolVersion, strings.Join(latestVersions(one.Versions, 3), ", ")))
				continue
			}
			c.Missing++
			c.add(GxIssueErr, gxStepName(s), i18n.T("eng.gx.tool_missing", s.ToolID))
		}
	}
	return c.verdict()
}

// latestVersions: le k versioni più recenti, dalla più recente.
func latestVersions(vs []string, k int) []string {
	l := append([]string(nil), vs...)
	sort.Slice(l, func(i, j int) bool { return versionLess(l[j], l[i]) })
	l = uniq(l)
	if len(l) > k {
		l = l[:k]
	}
	return l
}

func uniq(l []string) []string {
	var out []string
	for i, s := range l {
		if i == 0 || s != l[i-1] {
			out = append(out, s)
		}
	}
	return out
}

func (c *GxCheck) verdict() *GxCheck {
	c.Verdict = GxRunnable
	for _, is := range c.Issues {
		switch is.Level {
		case GxIssueErr:
			c.Verdict = GxBlocked
			return c
		case GxIssueWarn:
			c.Verdict = GxDiffers
		}
	}
	return c
}

// galaxyToolList: tutti i tool del server (id e versione), dalla cache di
// FetchGalaxyTools o dal server.
func galaxyToolList(ctx context.Context, u string, refresh bool) ([]GalaxyTool, string, error) {
	if _, err := FetchGalaxyTools(ctx, u, refresh); err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(galaxyCachePath(u))
	if err != nil {
		return nil, "", err
	}
	var c galaxyCache
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, "", err
	}
	return c.Tools, c.Version, nil
}

// NewGalaxyNode crea il nodo per un workflow (percorso come va scritto nella
// pipeline), con un ingresso per dato o collezione del workflow.
func NewGalaxyNode(path string, w *GxWorkflow, server string) *Node {
	id := strings.Trim(nonIdent.ReplaceAllString(strings.ToLower(w.Name), "_"), "_")
	if len(id) > 24 {
		id = strings.Trim(id[:24], "_")
	}
	if id == "" {
		id = "workflow"
	}
	n := &Node{ID: "gx_" + id, Type: TypeGalaxy, Label: w.Name, GxWorkflow: path, GxInputs: w.DataInputs()}
	if server != "" && server != DefaultGalaxyURL {
		n.GxServer = server
	}
	return n
}

// SyncGalaxyNode aggiorna gli ingressi del nodo dopo una modifica del
// workflow: restituisce true se le porte sono cambiate.
func SyncGalaxyNode(n *Node, w *GxWorkflow) bool {
	in := w.DataInputs()
	same := len(in) == len(n.GxInputs)
	for i := 0; same && i < len(in); i++ {
		same = in[i] == n.GxInputs[i]
	}
	n.GxInputs = in
	for k := range n.GxParams {
		if x := w.Input(k); x == nil || x.Kind != GxInParameter {
			delete(n.GxParams, k)
		}
	}
	return !same
}

// GxParamProblem controlla il valore di un parametro: tipo, limiti e valori
// ammessi ("" se va bene). I segnaposto ({var:x}) non si controllano.
func GxParamProblem(in GxInput, v string) string {
	if placeholderRe.MatchString(v) {
		return ""
	}
	switch in.ParamType {
	case "integer", "int", "float":
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || (in.ParamType != "float" && f != float64(int64(f))) {
			return i18n.T("eng.gx.param_type", v, in.ParamType)
		}
		if in.Min != nil && f < *in.Min || in.Max != nil && f > *in.Max {
			return i18n.T("eng.gx.param_range", v, GxRange(in))
		}
	case "boolean":
		if _, err := strconv.ParseBool(v); err != nil {
			return i18n.T("eng.gx.param_type", v, in.ParamType)
		}
	}
	if len(in.Options) > 0 && !contains(in.Options, v) {
		return i18n.T("eng.gx.param_options", v, strings.Join(in.Options, ", "))
	}
	return ""
}

// GxRange descrive i limiti di un parametro ("≥ 1", "1–10").
func GxRange(in GxInput) string {
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
	switch {
	case in.Min != nil && in.Max != nil:
		return f(*in.Min) + "–" + f(*in.Max)
	case in.Min != nil:
		return "≥ " + f(*in.Min)
	case in.Max != nil:
		return "≤ " + f(*in.Max)
	}
	return ""
}

// GxInputProblems confronta le sorgenti note degli ingressi (file o URL;
// per le collezioni gli elementi) con i tipi attesi.
func GxInputProblems(w *GxWorkflow, n *Node, sources map[string][]string) []GxIssue {
	var out []GxIssue
	for _, in := range w.Inputs {
		if in.Kind == GxInParameter {
			continue
		}
		override := ""
		if n != nil {
			override = n.GxFormats[in.Label]
		}
		bad, conv := "", false
		for _, src := range sources[in.Label] {
			c := CheckGalaxyFormat(src, in.Expected(), override)
			if !c.OK && bad == "" {
				bad = c.Detected
			}
			conv = conv || c.Convert != GxConvNone
		}
		switch {
		case bad != "":
			// avviso, non errore: il tipo atteso può essere dedotto, e
			// l'utente può caricare un file di qualsiasi tipo
			out = append(out, GxIssue{Level: GxIssueWarn, Step: in.Label, Msg: i18n.T("eng.gx.format_bad", bad, strings.Join(in.Expected(), ", ")) + " " + i18n.T("eng.gx.format_hint", bad)})
		case conv:
			out = append(out, GxIssue{Level: GxIssueInfo, Step: in.Label, Msg: i18n.T("eng.gx.format_conv")})
		}
	}
	return out
}
