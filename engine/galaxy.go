// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export verso Galaxy: la pipeline diventa un workflow in formato gxformat2
// (.gxwf.yml) che usa i tool installati sul server. I comandi di testo comuni
// si traducono nei tool "text processing"; per i nodi senza un tool
// equivalente, su un server personalizzato, si generano i wrapper XML.
//
// Corrispondenze:
//
//	Input                → input del workflow (dataset)
//	Comando, Script      → uno o più passi con tool del server, o un wrapper
//	Condizione           → booleano calcolato dai dati (awk + param_value_from_file)
//	                       che abilita i passi del ramo (when)
//	Unione "primo ramo"  → pick_value; "concatena" → tp_cat
//	Per ogni file        → collection in ingresso, passi mappati, tp_cat
//	Sotto-pipeline       → sottoworkflow
//	Output               → output del workflow
package engine

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// DefaultGalaxyURL è il server predefinito.
const DefaultGalaxyURL = "https://usegalaxy.it"

// GalaxyTool è un tool installato: id completo e versione.
type GalaxyTool struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// GalaxyToolIndex risolve gli id brevi (tp_grep_tool) negli id del server.
type GalaxyToolIndex struct {
	URL     string
	Version string                // versione del server (es. "26.1"); vuota = sconosciuta
	Tools   map[string]GalaxyTool // id breve -> versione più recente
}

// Tool usati dall'export, con gli id di usegalaxy.it (dicembre 2026); un
// elenco letto dal server li sostituisce.
var defaultGalaxyTools = map[string]GalaxyTool{
	"tp_grep_tool":          {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_grep_tool/9.11+galaxy0", "9.11+galaxy0"},
	"tp_sed_tool":           {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_sed_tool/9.11+galaxy0", "9.11+galaxy0"},
	"tp_awk_tool":           {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_awk_tool/9.11+galaxy0", "9.11+galaxy0"},
	"tp_head_tool":          {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_head_tool/9.11+galaxy0", "9.11+galaxy0"},
	"tp_tail_tool":          {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_tail_tool/9.11+galaxy0", "9.11+galaxy0"},
	"tp_tac":                {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_tac/9.11+galaxy0", "9.11+galaxy0"},
	"tp_cat":                {"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_cat/9.11+galaxy0", "9.11+galaxy0"},
	"param_value_from_file": {"param_value_from_file", "0.1.0"},
	"pick_value":            {"pick_value", "0.1.0"},
}

// Repository della Tool Shed da cui l'export accetta i tool (oltre ai tool di base).
var galaxyToolRepos = map[string]string{
	"tp_grep_tool": "bgruening/text_processing", "tp_sed_tool": "bgruening/text_processing",
	"tp_awk_tool": "bgruening/text_processing", "tp_head_tool": "bgruening/text_processing",
	"tp_tail_tool": "bgruening/text_processing", "tp_tac": "bgruening/text_processing",
	"tp_cat": "bgruening/text_processing", "pick_value": "iuc/pick_value",
	"param_value_from_file": "iuc/param_value_from_file",
}

// DefaultGalaxyTools restituisce l'indice predefinito (usegalaxy.it).
func DefaultGalaxyTools() *GalaxyToolIndex {
	t := map[string]GalaxyTool{}
	for k, v := range defaultGalaxyTools {
		t[k] = v
	}
	return &GalaxyToolIndex{URL: DefaultGalaxyURL, Tools: t}
}

// shortToolID estrae l'id breve da un id della Tool Shed.
func shortToolID(id string) string {
	parts := strings.Split(id, "/")
	if len(parts) >= 6 && parts[1] == "repos" {
		return parts[4]
	}
	return id
}

var verPart = regexp.MustCompile(`\d+|[^\d.+]+`)

// versionLess confronta due versioni di tool (9.10+galaxy0 < 9.11+galaxy0).
func versionLess(a, b string) bool {
	pa, pb := verPart.FindAllString(a, -1), verPart.FindAllString(b, -1)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, ex := strconv.Atoi(pa[i])
		y, ey := strconv.Atoi(pb[i])
		switch {
		case ex == nil && ey == nil && x != y:
			return x < y
		case (ex != nil || ey != nil) && pa[i] != pb[i]:
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

// IndexGalaxyTools costruisce l'indice da un elenco di tool (/api/tools?in_panel=false).
func IndexGalaxyTools(url string, list []GalaxyTool) *GalaxyToolIndex {
	idx := &GalaxyToolIndex{URL: url, Tools: map[string]GalaxyTool{}}
	for _, t := range list {
		s := shortToolID(t.ID)
		if repo, ok := galaxyToolRepos[s]; ok && t.ID != s && !strings.Contains(t.ID, "/repos/"+repo+"/") {
			continue // stesso nome, altro repository: parametri diversi
		}
		if cur, ok := idx.Tools[s]; !ok || versionLess(cur.Version, t.Version) {
			idx.Tools[s] = t
		}
	}
	return idx
}

func (x *GalaxyToolIndex) has(short string) bool {
	_, ok := x.Tools[short]
	return ok
}

// ------------------------------------------------------------------ modello

// GalaxyOptions configura l'export.
type GalaxyOptions struct {
	Tools    *GalaxyToolIndex // tool del server (nil = usegalaxy.it)
	Wrappers bool             // server personalizzato: wrapper per i nodi senza tool
	Prefix   string           // prefisso degli id dei wrapper (default "pipenode_")
}

// GalaxyNote descrive come è stato tradotto un nodo.
type GalaxyNote struct {
	Node   string `json:"node"`
	Status string `json:"status"` // tool, wrapper, input, output, info, unsupported
	Text   string `json:"text"`
}

// GalaxyExport è il risultato: workflow, wrapper e rapporto.
type GalaxyExport struct {
	Name     string
	Workflow []byte            // gxformat2 (YAML)
	Wrappers map[string][]byte // nome file -> XML del tool
	Data     map[string][]byte // testi dei nodi Input da caricare (nome file -> contenuto)
	ToolConf []byte            // sezione per tool_conf.xml (se ci sono wrapper)
	Notes    []GalaxyNote
	OK       bool // tutti i nodi tradotti
	ToolIDs  []string
}

type gxInput struct {
	label, typ, doc string
}

type gxOutput struct{ label, source string }

type gxIn struct{ key, source string }

type gxStep struct {
	label   string
	tool    string // id breve (o id del wrapper)
	wrapper bool
	state   map[string]any
	in      []gxIn
	when    string // sorgente del booleano che abilita il passo
	run     *gxWorkflow
	doc     string
}

type gxWorkflow struct {
	label, doc string
	inputs     []gxInput
	steps      []*gxStep
	outputs    []gxOutput
	labels     map[string]bool
	refs       map[string]*gxRef // "nodo.porta" -> dato
	outNode    map[string]string // nodo PipeNode Studio -> output del workflow
}

// gxRef è un dato prodotto: sorgente gxformat2, booleano che lo abilita,
// se è una collection.
type gxRef struct {
	src  string
	gate string
	coll bool
	rc   string // codice di uscita (solo dai wrapper)
}

type gxConv struct {
	p        *Pipeline
	opt      GalaxyOptions
	exp      *GalaxyExport
	vars     map[string]string
	secrets  map[string]bool
	depth    int
	prefix   string // nome della pipeline per gli id dei wrapper
	usesWhen bool
	parent   *gxConv
}

func (w *gxWorkflow) unique(s string) string {
	if w.labels == nil {
		w.labels = map[string]bool{}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		s = "step"
	}
	s = strings.NewReplacer("/", "-", "|", "-", "\n", " ").Replace(s)
	out := s
	for i := 2; w.labels[out]; i++ {
		out = fmt.Sprintf("%s (%d)", s, i)
	}
	w.labels[out] = true
	return out
}

// ExportGalaxy traduce la pipeline in un workflow Galaxy.
func ExportGalaxy(p *Pipeline, opt GalaxyOptions) (*GalaxyExport, error) {
	p = LowerExternal(p)
	if _, err := p.Validate(); err != nil {
		return nil, err
	}
	if err := noRunAs(p); err != nil {
		return nil, err
	}
	if opt.Tools == nil {
		opt.Tools = DefaultGalaxyTools()
	}
	if opt.Prefix == "" {
		opt.Prefix = "pipenode_"
	}
	name := p.Name
	if name == "" {
		name = "PipeNode Studio"
	}
	c := &gxConv{p: p, opt: opt, exp: &GalaxyExport{Name: name, Wrappers: map[string][]byte{}, Data: map[string][]byte{}, OK: true},
		vars: map[string]string{}, secrets: map[string]bool{}, prefix: sanitizeToolID(name)}
	for _, v := range p.Vars {
		c.vars[v.Name] = v.Value
		if v.Secret {
			c.secrets[v.Name] = true
		}
	}
	wf, err := c.workflow(p, name)
	if err != nil {
		return nil, err
	}
	doc := fmt.Sprintf("Generated by PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> from %q.", name)
	wf.doc = doc
	b, err := c.marshalWorkflow(wf)
	if err != nil {
		return nil, err
	}
	c.exp.Workflow = b
	if c.usesWhen && !galaxyVersionAtLeast(opt.Tools.Version, 23, 0) {
		c.note(nil, "unsupported", i18n.T("galaxy.note.old_server", opt.Tools.Version))
	}
	if len(c.exp.Wrappers) > 0 {
		c.exp.ToolConf = toolConf(c.exp.Wrappers)
	}
	sort.Strings(c.exp.ToolIDs)
	return c.exp, nil
}

func (c *gxConv) note(n *Node, status, text string) {
	name := ""
	if n != nil {
		name = n.Name()
	}
	if status == "unsupported" {
		c.exp.OK = false
	}
	if c.depth > 0 && n != nil {
		name = "… " + name
	}
	c.exp.Notes = append(c.exp.Notes, GalaxyNote{Node: name, Status: status, Text: text})
}

// subst sostituisce le variabili con il loro valore attuale; le variabili
// segrete non vanno mai in un workflow.
func (c *gxConv) subst(s string) (string, error) {
	var err error
	s = varRe.ReplaceAllStringFunc(s, func(m string) string {
		name := varRe.FindStringSubmatch(m)[1]
		if c.secrets[name] {
			err = errors.New(i18n.T("galaxy.note.secret", name))
		}
		return c.vars[name]
	})
	return s, err
}

// workflow traduce una pipeline (anche una sotto-pipeline).
func (c *gxConv) workflow(p *Pipeline, label string) (*gxWorkflow, error) {
	order, err := p.Validate()
	if err != nil {
		return nil, err
	}
	refs := map[string]*gxRef{} // "nodo.porta" -> dato
	wf := &gxWorkflow{label: label, refs: refs, outNode: map[string]string{}}
	edgeTo := map[string]string{}
	used := map[string]bool{}
	for _, e := range p.Edges {
		edgeTo[e.To] = e.From
		used[e.From] = true
		fn, _ := splitRef(e.From)
		used[fn] = true
	}
	input := func(n *Node, port string) (*gxRef, bool) {
		src, ok := edgeTo[n.ID+"."+port]
		if !ok {
			return nil, false
		}
		r := refs[src]
		return r, r != nil
	}
	hasOutputNodes := false
	for _, n := range order {
		if n.Retries > 0 && n.Type != TypeRepeat {
			c.note(n, "info", i18n.T("galaxy.note.retries"))
		}
		switch n.Type {
		case TypeInput:
			lbl := wf.unique(n.Name())
			doc := i18n.T("galaxy.doc.input")
			if c.depth > 0 && len(wf.inputs) == 0 {
				// primo input di una sotto-pipeline: riceve i dati del nodo padre
				c.note(n, "input", i18n.T("galaxy.note.sub_input"))
			} else if n.Source == SourceCommand || n.Source == SourceStream {
				c.note(n, "input", i18n.T("galaxy.note.generated_input"))
				doc = i18n.T("galaxy.doc.generated_input")
			} else if n.Source == "text" {
				fn := sanitizeToolID(lbl) + ".txt"
				for i := 2; c.exp.Data[fn] != nil; i++ {
					fn = fmt.Sprintf("%s_%d.txt", sanitizeToolID(lbl), i)
				}
				c.exp.Data[fn] = []byte(n.Text)
				c.note(n, "input", i18n.T("galaxy.note.text_input", "data/"+fn))
				doc = i18n.T("galaxy.doc.text_input")
			} else {
				c.note(n, "input", i18n.T("galaxy.note.input", filepath.Base(n.Path)))
			}
			wf.inputs = append(wf.inputs, gxInput{label: lbl, typ: "data", doc: doc})
			refs[n.ID+".out"] = &gxRef{src: lbl}

		case TypeCommand, TypeScript:
			in, connected := input(n, "in")
			if !connected && edgeTo[n.ID+".in"] != "" {
				c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
				continue
			}
			r := c.processNode(wf, n, in, input)
			if r != nil {
				refs[n.ID+".out"] = r
			}

		case TypeCondition:
			in, ok := input(n, "in")
			if !ok {
				c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
				continue
			}
			if in.gate != "" || in.coll {
				c.note(n, "unsupported", i18n.T("galaxy.note.nested_condition"))
				continue
			}
			for _, branch := range []string{"true", "false"} {
				if !used[n.ID+"."+branch] {
					continue
				}
				gate, err := c.condition(wf, n, in, branch == "true")
				if err != nil {
					c.note(n, "unsupported", err.Error())
					break
				}
				refs[n.ID+"."+branch] = &gxRef{src: in.src, gate: gate}
			}
			if refs[n.ID+".true"] != nil || refs[n.ID+".false"] != nil {
				c.note(n, "tool", i18n.T("galaxy.note.condition"))
				if n.Test == "regex" || n.Test == "" {
					c.note(n, "info", i18n.T("galaxy.approx.regex"))
				}
			}

		case TypeMerge:
			var ins []*gxRef
			missing := false
			for _, port := range n.InPorts() {
				if _, conn := edgeTo[n.ID+"."+port]; !conn {
					continue
				}
				r, ok := input(n, port)
				if !ok {
					missing = true
					continue
				}
				ins = append(ins, r)
			}
			if missing || len(ins) == 0 {
				c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
				continue
			}
			if n.Mode == MergeLines {
				c.note(n, "unsupported", i18n.T("galaxy.note.zip"))
				continue
			}
			lbl := wf.unique(n.Name())
			if n.Mode == "concat" {
				for _, r := range ins {
					if r.gate != "" {
						c.note(n, "unsupported", i18n.T("galaxy.note.concat_gated"))
						lbl = ""
						break
					}
				}
				if lbl == "" {
					continue
				}
				if !c.opt.Tools.has("tp_cat") {
					c.note(n, "unsupported", i18n.T("galaxy.note.missing_tool", "tp_cat"))
					continue
				}
				st := &gxStep{label: lbl, tool: "tp_cat", state: map[string]any{"queries": []any{}}}
				st.in = append(st.in, gxIn{"inputs", ins[0].src})
				q := []any{}
				for i, r := range ins[1:] {
					st.in = append(st.in, gxIn{fmt.Sprintf("queries_%d|inputs2", i), r.src})
					q = append(q, map[string]any{})
				}
				st.state["queries"] = q
				c.addTool(wf, st)
				refs[n.ID+".out"] = &gxRef{src: lbl + "/out_file1"}
				c.note(n, "tool", i18n.T("galaxy.note.cat"))
				continue
			}
			// primo ramo attivo
			if !c.opt.Tools.has("pick_value") {
				c.note(n, "unsupported", i18n.T("galaxy.note.missing_tool", "pick_value"))
				continue
			}
			pick := []any{}
			st := &gxStep{label: lbl, tool: "pick_value"}
			for i, r := range ins {
				pick = append(pick, map[string]any{})
				st.in = append(st.in, gxIn{fmt.Sprintf("style_cond|type_cond|pick_from_%d|value", i), r.src})
			}
			st.state = map[string]any{"style_cond": map[string]any{"pick_style": "first",
				"type_cond": map[string]any{"param_type": "data", "pick_from": pick}}}
			c.addTool(wf, st)
			refs[n.ID+".out"] = &gxRef{src: lbl + "/data_param"}
			c.note(n, "tool", i18n.T("galaxy.note.pick"))

		case TypeLogic:
			if r := c.logicNode(wf, n, input); r != nil {
				refs[n.ID+".out"] = r
			}

		case TypeOutput:
			hasOutputNodes = true
			r, ok := input(n, "in")
			if !ok {
				c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
				continue
			}
			lbl := wf.unique("out: " + n.Name())
			wf.outputs = append(wf.outputs, gxOutput{label: lbl, source: r.src})
			wf.outNode[n.ID] = lbl
			c.note(n, "output", i18n.T("galaxy.note.output", n.Path))

		case TypeForEach:
			r := c.forEach(wf, n)
			if r != nil {
				refs[n.ID+".out"] = r
			}

		case TypeRepeat:
			in, _ := input(n, "in")
			if r := c.repeat(wf, n, in, input); r != nil {
				refs[n.ID+".out"] = r
			}

		case TypeSub:
			in, ok := input(n, "in")
			if !ok && edgeTo[n.ID+".in"] != "" {
				c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
				continue
			}
			r := c.subPipeline(wf, n, in)
			if r != nil {
				refs[n.ID+".out"] = r
			}
		}
	}
	// Senza nodi Output, i nodi finali diventano gli output del workflow.
	if !hasOutputNodes {
		for _, n := range order {
			if used[n.ID] || n.Type == TypeInput {
				continue
			}
			if r := firstRef(refs, n.ID); r != nil {
				lbl := wf.unique("out: " + n.Name())
				wf.outputs = append(wf.outputs, gxOutput{label: lbl, source: r.src})
				wf.outNode[n.ID] = lbl
			}
		}
	}
	return wf, nil
}

func (c *gxConv) root() *gxConv {
	if c.parent != nil {
		return c.parent.root()
	}
	return c
}

// firstRef è il dato di un nodo: out, o il ramo attivo di una condizione.
func firstRef(refs map[string]*gxRef, id string) *gxRef {
	for _, port := range []string{"out", "true", "false"} {
		if r := refs[id+"."+port]; r != nil {
			return r
		}
	}
	return nil
}

// addTool aggiunge un passo e registra l'id del tool usato.
func (c *gxConv) addTool(wf *gxWorkflow, st *gxStep) {
	wf.steps = append(wf.steps, st)
	if st.when != "" {
		c.root().usesWhen = true
	}
	if st.tool != "" {
		id := st.tool
		if t, ok := c.opt.Tools.Tools[st.tool]; ok && !st.wrapper {
			id = t.ID
		}
		for _, x := range c.exp.ToolIDs {
			if x == id {
				return
			}
		}
		c.exp.ToolIDs = append(c.exp.ToolIDs, id)
	}
}

// missingTools restituisce i tool richiesti che il server non ha.
func (c *gxConv) missingTools(calls []gxCall) []string {
	var out []string
	for _, k := range calls {
		if !c.opt.Tools.has(k.tool) {
			out = append(out, k.tool)
		}
	}
	return out
}

// processNode traduce un nodo Comando o Script nei passi Galaxy.
func (c *gxConv) processNode(wf *gxWorkflow, n *Node, in *gxRef, input func(*Node, string) (*gxRef, bool)) *gxRef {
	calls, why := c.translate(n)
	if why == nil && in == nil && len(calls) > 0 {
		why = errors.New(i18n.T("galaxy.note.no_stdin"))
	}
	if why == nil {
		if miss := c.missingTools(calls); len(miss) > 0 {
			why = errors.New(i18n.T("galaxy.note.missing_tool", strings.Join(miss, ", ")))
		}
	}
	if why == nil {
		if len(calls) == 0 { // cat senza argomenti: i dati passano invariati
			c.note(n, "info", i18n.T("galaxy.note.passthrough"))
			return in
		}
		cur := in
		var approx []string
		for i, k := range calls {
			lbl := n.Name()
			if len(calls) > 1 {
				lbl = fmt.Sprintf("%s (%d/%d)", n.Name(), i+1, len(calls))
			}
			st := &gxStep{label: wf.unique(lbl), tool: k.tool, state: k.state, doc: nodeDoc(n)}
			st.in = append(st.in, gxIn{k.in, cur.src})
			if cur.gate != "" {
				st.when = cur.gate
			}
			c.addTool(wf, st)
			cur = &gxRef{src: st.label + "/" + k.out, gate: cur.gate, coll: cur.coll}
			if k.approx != "" && !slices.Contains(approx, k.approx) {
				approx = append(approx, k.approx)
			}
		}
		tools := make([]string, len(calls))
		for i, k := range calls {
			tools[i] = k.tool
		}
		c.note(n, "tool", strings.Join(tools, " → "))
		for _, a := range approx {
			c.note(n, "info", i18n.T(a))
		}
		if n.HasEffects() {
			c.note(n, "info", i18n.T("galaxy.note.effects"))
		}
		return cur
	}
	if !c.opt.Wrappers {
		c.note(n, "unsupported", whyText(why))
		return nil
	}
	// Server personalizzato: un tool scritto apposta per il nodo.
	tool, xml, err := c.wrapper(n)
	if err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	if old, dup := c.exp.Wrappers[tool+".xml"]; dup && !bytes.Equal(old, xml) {
		c.note(n, "unsupported", i18n.T("galaxy.note.wrapper_dup", tool))
		return nil
	}
	c.exp.Wrappers[tool+".xml"] = xml
	st := &gxStep{label: wf.unique(n.Name()), tool: tool, wrapper: true, doc: nodeDoc(n)}
	var gate string
	coll := false
	for i := 1; i <= maxInt(n.NumInputs(), 1); i++ {
		port := "in"
		if i > 1 {
			port = fmt.Sprintf("in%d", i)
		}
		r, ok := input(n, port)
		if !ok {
			continue
		}
		if n.Input != "none" {
			st.in = append(st.in, gxIn{port, r.src})
		}
		if r.gate != "" {
			if gate != "" && gate != r.gate {
				c.note(n, "unsupported", i18n.T("galaxy.note.nested_condition"))
				return nil
			}
			gate = r.gate
		}
		coll = coll || r.coll
	}
	st.when = gate
	c.addTool(wf, st)
	c.note(n, "wrapper", i18n.T("galaxy.note.wrapper", tool))
	return &gxRef{src: st.label + "/out", gate: gate, coll: coll, rc: st.label + "/exit_code"}
}

func whyText(err error) string {
	switch {
	case errors.Is(err, errGalaxyQuote):
		return i18n.T("galaxy.note.quote")
	case errors.Is(err, errNoGalaxyTool):
		return i18n.T("galaxy.note.no_tool")
	case errors.Is(err, errGalaxyOption):
		return i18n.T("galaxy.note.option", strings.TrimPrefix(err.Error(), errGalaxyOption.Error()+": "))
	}
	return err.Error()
}

func nodeDoc(n *Node) string {
	switch n.Type {
	case TypeCommand:
		return "PipeNode Studio: " + n.Program + " " + JoinArgs(n.Args)
	case TypeScript:
		return "PipeNode Studio: " + n.Lang + " script"
	}
	return "PipeNode Studio"
}

// translate prova a esprimere il nodo con i tool del server.
func (c *gxConv) translate(n *Node) ([]gxCall, error) {
	if n.Host != "" || n.Container != "" {
		return nil, errors.New(i18n.T("galaxy.note.remote"))
	}
	if n.Output == "file" || n.Input == "file" && !trailingIn(n.Args) {
		return nil, errNoGalaxyTool
	}
	for _, port := range n.InPorts() {
		if port != "in" {
			return nil, errNoGalaxyTool
		}
	}
	args := make([]string, 0, len(n.Args))
	for _, a := range n.Args {
		s, err := c.subst(a)
		if err != nil {
			return nil, err
		}
		args = append(args, s)
	}
	if n.Input == "file" {
		args = args[:len(args)-1] // {in} finale = stesso effetto dello stdin
	}
	for _, a := range args {
		if strings.Contains(a, "{") && placeholderRe.MatchString(a) {
			return nil, errors.New(i18n.T("galaxy.note.placeholder"))
		}
	}
	if n.Type == TypeCommand {
		prog, err := c.subst(n.Program)
		if err != nil {
			return nil, err
		}
		return translateCommand(prog, args)
	}
	// Script bash/sh di una riga: si scompone nei comandi della pipe.
	if n.Lang != "bash" && n.Lang != "sh" {
		return nil, errNoGalaxyTool
	}
	code, err := c.subst(strings.TrimSpace(n.Code))
	if err != nil {
		return nil, err
	}
	if strings.Contains(code, "\n") {
		return nil, errNoGalaxyTool
	}
	code, ok := expandPositional(code, args)
	if !ok {
		return nil, errNoGalaxyTool
	}
	segs, ok := splitPipe(code)
	if !ok {
		return nil, errNoGalaxyTool
	}
	var calls []gxCall
	for _, seg := range segs {
		if needsShell(seg) {
			return nil, errNoGalaxyTool
		}
		words := SplitArgs(seg)
		if len(words) == 0 {
			return nil, errNoGalaxyTool
		}
		for _, w := range words {
			if strings.ContainsAny(w, "<>") && (strings.HasPrefix(w, "<") || strings.HasPrefix(w, ">")) {
				return nil, errNoGalaxyTool
			}
		}
		k, err := translateCommand(words[0], words[1:])
		if err != nil {
			return nil, err
		}
		calls = append(calls, k...)
	}
	return calls, nil
}

func trailingIn(args []string) bool {
	return len(args) > 0 && args[len(args)-1] == "{in}"
}

// expandPositional sostituisce $1…$9 e ${1}…${9} con gli argomenti dello
// script, fuori dagli apici singoli; restituisce false se compaiono altre
// espansioni ($@, $#, $10…).
func expandPositional(code string, args []string) (string, bool) {
	rs, _, single := scanQuotes(code)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c != '$' || single[i] {
			b.WriteRune(c)
			continue
		}
		if i+1 >= len(rs) {
			return "", false
		}
		n, adv := -1, 0
		if rs[i+1] >= '1' && rs[i+1] <= '9' {
			n, adv = int(rs[i+1]-'0'), 1
			if i+2 < len(rs) && rs[i+2] >= '0' && rs[i+2] <= '9' {
				return "", false
			}
		} else if rs[i+1] == '{' && i+3 < len(rs) && rs[i+2] >= '1' && rs[i+2] <= '9' && rs[i+3] == '}' {
			n, adv = int(rs[i+2]-'0'), 3
		}
		if n < 0 {
			return "", false
		}
		val := ""
		if n <= len(args) {
			val = args[n-1]
		}
		// tra apici doppi il valore resta com'è; fuori va quotato
		inDouble := false
		q := 0
		for j := 0; j < i; j++ {
			if rs[j] == '"' && !single[j] && (j == 0 || rs[j-1] != '\\') {
				q ^= 1
			}
		}
		inDouble = q == 1
		if inDouble {
			if strings.ContainsAny(val, "\"$`\\") {
				return "", false
			}
			b.WriteString(val)
		} else {
			b.WriteString(shq(val))
		}
		i += adv
	}
	return b.String(), true
}

// condition crea i passi che calcolano il booleano di un ramo.
func (c *gxConv) condition(wf *gxWorkflow, n *Node, in *gxRef, branch bool) (string, error) {
	var expr string
	data := in.src
	switch n.Test {
	case "exitcode":
		if in.rc == "" {
			return "", errors.New(i18n.T("galaxy.note.exitcode"))
		}
		v, err := c.subst(n.Value)
		if err != nil {
			return "", err
		}
		if _, err := strconv.Atoi(strings.TrimSpace(v)); err != nil {
			return "", errors.New(i18n.T("galaxy.note.condition_value"))
		}
		op := map[string]string{"=": "==", "==": "==", "!=": "!=", "<": "<", "<=": "<=", ">": ">", ">=": ">=", "": "=="}[n.Op]
		if op == "" {
			return "", errors.New(i18n.T("galaxy.note.condition_value"))
		}
		data = in.rc
		expr = fmt.Sprintf("NR == 1 { r = ($1 + 0 %s %s) }", op, strings.TrimSpace(v))
	case "empty":
		expr = "END { r = (NR == 0) }"
	case "lines":
		v, err := c.subst(n.Value)
		if err != nil {
			return "", err
		}
		if _, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err != nil {
			return "", errors.New(i18n.T("galaxy.note.condition_value"))
		}
		op := map[string]string{"=": "==", "==": "==", "!=": "!=", "<": "<", "<=": "<=", ">": ">", ">=": ">=", "": "=="}[n.Op]
		if op == "" {
			return "", errors.New(i18n.T("galaxy.note.condition_value"))
		}
		expr = fmt.Sprintf("END { r = (NR %s %s) }", op, strings.TrimSpace(v))
	case "regex", "":
		pat, err := c.subst(n.Pattern)
		if err != nil {
			return "", err
		}
		// come PipeNode Studio: l'espressione si applica a tutto il testo
		expr = fmt.Sprintf("BEGIN { RS = \"^$\"; P = %s }\n{ r = ($0 ~ P) }\nEND { if (NR == 0) r = (\"\" ~ P) }", awkString(pat))
	default:
		return "", errors.New(i18n.T("galaxy.note.condition_test"))
	}
	val := `r ? "true" : "false"`
	name := "true"
	if !branch {
		val = `r ? "false" : "true"`
		name = "false"
	}
	prog := "BEGIN { r = 0 }\n" + expr + "\nEND { print " + val + " }"
	if err := galaxySafeText(prog); err != nil {
		return "", err
	}
	if miss := c.missingTools([]gxCall{{tool: "tp_awk_tool"}, {tool: "param_value_from_file"}}); len(miss) > 0 {
		return "", errors.New(i18n.T("galaxy.note.missing_tool", strings.Join(miss, ", ")))
	}
	test := awkCall(prog)
	a := &gxStep{label: wf.unique(n.Name() + " → " + name), tool: "tp_awk_tool", state: test.state, doc: "PipeNode Studio: condition"}
	a.in = append(a.in, gxIn{"infile", data})
	c.addTool(wf, a)
	b := &gxStep{label: wf.unique(n.Name() + " → " + name + " (bool)"), tool: "param_value_from_file",
		state: map[string]any{"param_type": "boolean", "remove_newlines": true}}
	b.in = append(b.in, gxIn{"input1", a.label + "/outfile"})
	c.addTool(wf, b)
	return b.label + "/boolean_param", nil
}

// forEach traduce "Per ogni file" in una collection in ingresso.
func (c *gxConv) forEach(wf *gxWorkflow, n *Node) *gxRef {
	if n.Split != "files" {
		c.note(n, "unsupported", i18n.T("galaxy.note.foreach_split"))
		return nil
	}
	lbl := wf.unique(n.Name() + " (files)")
	wf.inputs = append(wf.inputs, gxInput{label: lbl, typ: "collection", doc: i18n.T("galaxy.doc.collection", n.Glob)})
	c.note(n, "input", i18n.T("galaxy.note.collection", n.Glob))
	coll := &gxRef{src: lbl, coll: true}
	var body *gxRef
	switch n.Body {
	case "pipeline":
		body = c.subPipeline(wf, n, coll)
	case "script":
		fake := &Node{ID: n.ID, Label: n.Label, Type: TypeScript, Lang: n.Lang, Code: n.Code, Args: n.Args, Input: "stdin", Output: "stdout"}
		body = c.forEachBody(wf, n, fake, coll)
	default:
		fake := &Node{ID: n.ID, Label: n.Label, Type: TypeCommand, Program: n.Program, Args: n.Args, Input: "stdin", Output: "stdout", OkCodes: n.OkCodes}
		body = c.forEachBody(wf, n, fake, coll)
	}
	if body == nil {
		return nil
	}
	if !c.opt.Tools.has("tp_cat") {
		c.note(n, "unsupported", i18n.T("galaxy.note.missing_tool", "tp_cat"))
		return nil
	}
	cat := &gxStep{label: wf.unique(n.Name() + " (concat)"), tool: "tp_cat", state: map[string]any{"queries": []any{}}}
	cat.in = append(cat.in, gxIn{"inputs", body.src})
	c.addTool(wf, cat)
	return &gxRef{src: cat.label + "/out_file1"}
}

var forEachPH = regexp.MustCompile(`\{(item|index|file)\}`)

func (c *gxConv) forEachBody(wf *gxWorkflow, n, body *Node, coll *gxRef) *gxRef {
	for _, a := range append([]string{body.Code}, body.Args...) {
		if forEachPH.MatchString(a) {
			c.note(n, "unsupported", i18n.T("galaxy.note.foreach_placeholder"))
			return nil
		}
	}
	return c.processNode(wf, body, coll, func(*Node, string) (*gxRef, bool) { return coll, true })
}

// subPipeline traduce una sotto-pipeline (o il corpo di un Per ogni) in un
// sottoworkflow; in è il dato da collegare al suo primo nodo Input.
func (c *gxConv) subPipeline(wf *gxWorkflow, n *Node, in *gxRef) *gxRef {
	if c.depth >= maxDepth {
		c.note(n, "unsupported", i18n.T("eng.err.too_deep", maxDepth))
		return nil
	}
	path, err := ResolveSub(n.Pipeline, c.p.Dir)
	if err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	sub, err := Load(path)
	if err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	set := map[string]string{}
	for k, v := range n.SetVars {
		val, err := c.subst(v)
		if err != nil {
			c.note(n, "unsupported", err.Error())
			return nil
		}
		set[k] = val
	}
	if err := sub.ApplySetVars(set, c.p.Dir); err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	sc := &gxConv{p: sub, opt: c.opt, exp: c.exp, vars: map[string]string{}, secrets: map[string]bool{}, depth: c.depth + 1, prefix: c.prefix + "_" + sanitizeToolID(n.ID), parent: c}
	for _, v := range sub.Vars {
		sc.vars[v.Name] = v.Value
		if v.Secret {
			sc.secrets[v.Name] = true
		}
	}
	subName := sub.Name
	if subName == "" {
		subName = filepath.Base(n.Pipeline)
	}
	swf, err := sc.workflow(sub, subName)
	if err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	// Il primo input del sottoworkflow riceve i dati del nodo.
	st := &gxStep{label: wf.unique(n.Name()), run: swf, doc: "PipeNode Studio: sub-pipeline " + n.Pipeline}
	if in != nil && len(swf.inputs) > 0 {
		st.in = append(st.in, gxIn{swf.inputs[0].label, in.src})
	}
	if len(swf.inputs) > 1 {
		c.note(n, "info", i18n.T("galaxy.note.sub_inputs"))
	}
	// Il risultato, come in PipeNode Studio: il nodo indicato, altrimenti i nodi
	// Output o, se mancano, i nodi finali (concatenati).
	var outs []string
	expose := func(id string) bool {
		if lbl, ok := swf.outNode[id]; ok {
			outs = append(outs, lbl)
			return true
		}
		sn := sub.NodeByID(id)
		r := firstRef(swf.refs, id)
		if sn == nil || r == nil {
			return false
		}
		lbl := swf.unique("out: " + sn.Name())
		swf.outputs = append(swf.outputs, gxOutput{label: lbl, source: r.src})
		swf.outNode[id] = lbl
		outs = append(outs, lbl)
		return true
	}
	ids := ResultNodes(sub)
	if n.OutputNode != "" {
		ids = []string{n.OutputNode}
	}
	for _, id := range ids {
		if !expose(id) {
			c.note(n, "unsupported", i18n.T("galaxy.note.sub_no_output"))
			return nil
		}
	}
	if len(outs) == 0 {
		c.note(n, "unsupported", i18n.T("galaxy.note.sub_no_output"))
		return nil
	}
	if in != nil && in.gate != "" {
		st.when = in.gate
	}
	c.addTool(wf, st)
	c.note(n, "tool", i18n.T("galaxy.note.subworkflow"))
	gate, coll := "", false
	if in != nil {
		gate, coll = in.gate, in.coll
	}
	if len(outs) == 1 {
		return &gxRef{src: st.label + "/" + outs[0], gate: gate, coll: coll}
	}
	// più risultati: concatenati (un ramo non attivo non è ammesso)
	for _, o := range swf.outputs {
		for _, x := range outs {
			if o.label == x && swf.gateOf(o.source) != "" {
				c.note(n, "unsupported", i18n.T("galaxy.note.concat_gated"))
				return nil
			}
		}
	}
	cat := &gxStep{label: wf.unique(n.Name() + " (concat)"), tool: "tp_cat", state: map[string]any{}, when: gate}
	cat.in = append(cat.in, gxIn{"inputs", st.label + "/" + outs[0]})
	q := []any{}
	for i, o := range outs[1:] {
		cat.in = append(cat.in, gxIn{fmt.Sprintf("queries_%d|inputs2", i), st.label + "/" + o})
		q = append(q, map[string]any{})
	}
	cat.state["queries"] = q
	if coll {
		c.note(n, "unsupported", i18n.T("galaxy.note.sub_outputs_coll"))
		return nil
	}
	c.addTool(wf, cat)
	return &gxRef{src: cat.label + "/out_file1", gate: gate}
}

// gateOf restituisce il booleano che abilita una sorgente del workflow ("" se sempre attiva).
func (w *gxWorkflow) gateOf(src string) string {
	for _, r := range w.refs {
		if r.src == src {
			return r.gate
		}
	}
	return ""
}

// ------------------------------------------------------------------ YAML

type kv struct {
	k string
	v any
}

// omap è una mappa con le chiavi nell'ordine di inserimento.
type omap []kv

func (m omap) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, e := range m {
		var vn yaml.Node
		if err := vn.Encode(e.v); err != nil {
			return nil, err
		}
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: e.k}, &vn)
	}
	return n, nil
}

// sortedMap converte una mappa in omap ordinata (anche annidata).
func sortedMap(m map[string]any) omap {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out omap
	for _, k := range keys {
		out = append(out, kv{k, deepOrder(m[k])})
	}
	return out
}

func deepOrder(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return sortedMap(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = deepOrder(e)
		}
		return out
	}
	return v
}

func (c *gxConv) toolRef(st *gxStep) (string, string) {
	if st.wrapper {
		return st.tool, "1.0.0"
	}
	if t, ok := c.opt.Tools.Tools[st.tool]; ok {
		return t.ID, t.Version
	}
	return st.tool, ""
}

func (w *gxWorkflow) toOmap(c *gxConv, top bool) omap {
	m := omap{{"class", "GalaxyWorkflow"}, {"label", w.label}}
	if w.doc != "" {
		m = append(m, kv{"doc", w.doc})
	}
	var ins omap
	for _, i := range w.inputs {
		e := omap{{"type", i.typ}}
		if i.typ == "collection" {
			e = append(e, kv{"collection_type", "list"})
		}
		if i.doc != "" {
			e = append(e, kv{"doc", i.doc})
		}
		ins = append(ins, kv{i.label, e})
	}
	if ins == nil {
		ins = omap{}
	}
	m = append(m, kv{"inputs", ins})
	var outs omap
	for _, o := range w.outputs {
		outs = append(outs, kv{o.label, omap{{"outputSource", o.source}}})
	}
	if outs == nil {
		outs = omap{}
	}
	m = append(m, kv{"outputs", outs})
	var steps omap
	for _, st := range w.steps {
		e := omap{}
		if st.run != nil {
			e = append(e, kv{"run", st.run.toOmap(c, false)})
		} else {
			id, ver := c.toolRef(st)
			e = append(e, kv{"tool_id", id})
			if ver != "" {
				e = append(e, kv{"tool_version", ver})
			}
		}
		if st.doc != "" {
			e = append(e, kv{"doc", st.doc})
		}
		in := omap{}
		for _, i := range st.in {
			in = append(in, kv{i.key, i.source})
		}
		if st.when != "" {
			in = append(in, kv{"when", st.when})
		}
		if len(in) > 0 {
			e = append(e, kv{"in", in})
		}
		if st.state != nil {
			e = append(e, kv{"state", sortedMap(st.state)})
		}
		if st.when != "" {
			e = append(e, kv{"when", "$(inputs.when)"})
		}
		steps = append(steps, kv{st.label, e})
	}
	if steps == nil {
		steps = omap{}
	}
	m = append(m, kv{"steps", steps})
	return m
}

func (c *gxConv) marshalWorkflow(wf *gxWorkflow) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(wf.toOmap(c, true)); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ------------------------------------------------------------------ wrapper

var toolIDRe = regexp.MustCompile(`[^a-z0-9_]+`)

func sanitizeToolID(s string) string {
	s = toolIDRe.ReplaceAllString(strings.ToLower(s), "_")
	s = strings.Trim(s, "_")
	if s == "" {
		s = "pipeline"
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

// cheetah protegge un testo dal motore di template dei tool Galaxy.
func cheetah(s string) string {
	return strings.NewReplacer(`\`, `\\`, "$", `\$`, "#", `\#`).Replace(s)
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xmlEscapeTo(&b, s)
	return b.String()
}

func xmlEscapeTo(b *bytes.Buffer, s string) error {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	_, err := b.WriteString(r.Replace(s))
	return err
}

// Pacchetti conda per gli interpreti e i programmi più comuni.
var condaPackages = map[string]string{
	"python": "python", "python3": "python", "perl": "perl", "ruby": "ruby", "node": "nodejs", "Rscript": "r-base",
	"jq": "jq", "samtools": "samtools", "bcftools": "bcftools", "seqkit": "seqkit", "mlr": "miller",
	"csvcut": "csvkit", "csvlook": "csvkit", "pandoc": "pandoc", "xmllint": "libxml2", "yq": "yq", "datamash": "datamash",
	"bedtools": "bedtools", "bwa": "bwa", "minimap2": "minimap2", "fastp": "fastp",
}

// wrapper scrive il tool XML che esegue il nodo così com'è.
func (c *gxConv) wrapper(n *Node) (string, []byte, error) {
	if n.Host != "" || n.Container != "" {
		return "", nil, errors.New(i18n.T("galaxy.note.remote"))
	}
	id := c.opt.Prefix + c.prefix + "_" + sanitizeToolID(n.ID)
	var cmd strings.Builder
	var configfile string
	var reqs []string
	word := func(a string) (string, error) {
		a, err := c.subst(a)
		if err != nil {
			return "", err
		}
		// segnaposto di PipeNode Studio -> variabili del tool
		var out strings.Builder
		last := 0
		for _, m := range placeholderRe.FindAllStringSubmatchIndex(a, -1) {
			if m[0] > last {
				out.WriteString(cheetah(shq(a[last:m[0]])))
			}
			name := a[m[2]:m[3]]
			switch {
			case name == "in" || regexp.MustCompile(`^in[0-9]$`).MatchString(name):
				out.WriteString("'$" + name + "'")
			case name == "out":
				out.WriteString("'$out'")
			case name == "tmp":
				out.WriteString(`"\$PWD/dp_tmp"`)
			case name == "cpus":
				out.WriteString(`"\${GALAXY_SLOTS:-1}"`)
			default:
				return "", errors.New(i18n.T("galaxy.note.placeholder"))
			}
			last = m[1]
		}
		if last < len(a) {
			out.WriteString(cheetah(shq(a[last:])))
		}
		if out.Len() == 0 {
			return "''", nil
		}
		return out.String(), nil
	}
	cmd.WriteString("mkdir -p dp_tmp &&\nexport PNS_CPUS=\"\\${GALAXY_SLOTS:-1}\" DATAPIPE_CPUS=\"\\${GALAXY_SLOTS:-1}\" &&\n")
	if n.Type == TypeScript {
		interp := remoteInterpName(n)
		if p, ok := condaPackages[filepath.Base(interp)]; ok {
			reqs = append(reqs, p)
		}
		if n.Lang == "python" {
			reqs = []string{"python"}
		}
		configfile = n.Code
		cmd.WriteString(cheetah(shq(interp)) + " '$script'")
	} else {
		prog, err := c.subst(n.Program)
		if err != nil {
			return "", nil, err
		}
		if p, ok := condaPackages[filepath.Base(prog)]; ok {
			reqs = append(reqs, p)
		}
		cmd.WriteString(cheetah(shq(prog)))
	}
	for _, a := range n.Args {
		w, err := word(a)
		if err != nil {
			return "", nil, err
		}
		cmd.WriteString(" " + w)
	}
	if n.Input != "none" && n.Input != "file" {
		cmd.WriteString(" < '$in'")
	} else if n.Input == "none" {
		cmd.WriteString(" < /dev/null")
	}
	if n.Output != "file" {
		cmd.WriteString(" > '$out'")
	}
	codes := n.OkCodes
	if len(codes) == 0 {
		codes = []int{0}
	}
	cs := make([]string, len(codes))
	for i, k := range codes {
		cs[i] = strconv.Itoa(k)
	}
	fmt.Fprintf(&cmd, ";\nrc=\\$?; echo \\$rc > '$exit_code';\ncase \\$rc in %s) exit 0 ;; *) exit \\$rc ;; esac", strings.Join(cs, "|"))

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString("<!-- Generated by PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> -->\n")
	fmt.Fprintf(&b, "<tool id=\"%s\" name=\"%s\" version=\"1.0.0\" profile=\"22.05\">\n", id, xmlEscape(n.Name()))
	fmt.Fprintf(&b, "    <description>%s</description>\n", xmlEscape(i18n.In(i18n.English, "galaxy.wrapper.description", c.p.Name)))
	if len(reqs) > 0 {
		b.WriteString("    <requirements>\n")
		for _, r := range reqs {
			fmt.Fprintf(&b, "        <requirement type=\"package\">%s</requirement>\n", r)
		}
		b.WriteString("    </requirements>\n")
	}
	b.WriteString("    <command detect_errors=\"exit_code\"><![CDATA[\n" + cmd.String() + "\n    ]]></command>\n")
	if configfile != "" {
		b.WriteString("    <configfiles>\n        <configfile name=\"script\"><![CDATA[#raw\n")
		b.WriteString(strings.ReplaceAll(configfile, "]]>", "]]]]><![CDATA[>"))
		if !strings.HasSuffix(configfile, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("#end raw]]></configfile>\n    </configfiles>\n")
	}
	b.WriteString("    <inputs>\n")
	if n.Input != "none" {
		for i := 1; i <= maxInt(n.NumInputs(), 1); i++ {
			name := "in"
			if i > 1 {
				name = fmt.Sprintf("in%d", i)
			}
			fmt.Fprintf(&b, "        <param name=\"%s\" type=\"data\" format=\"txt\" label=\"%s\"/>\n", name, name)
		}
	}
	b.WriteString("    </inputs>\n    <outputs>\n        <data name=\"out\" format=\"txt\" label=\"${tool.name} on ${on_string}\"/>\n        <data name=\"exit_code\" format=\"txt\" label=\"${tool.name} on ${on_string}: exit code\"/>\n    </outputs>\n")
	fmt.Fprintf(&b, "    <help><![CDATA[\n%s\n\n%s\n    ]]></help>\n", i18n.In(i18n.English, "galaxy.wrapper.help", c.p.Name, n.Name()), strings.ReplaceAll(nodeDoc(n), "]]>", "] ]>"))
	b.WriteString("</tool>\n")
	return id, b.Bytes(), nil
}

func toolConf(wrappers map[string][]byte) []byte {
	names := make([]string, 0, len(wrappers))
	for k := range wrappers {
		names = append(names, k)
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\"?>\n<!-- PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>\n")
	b.WriteString("     Add this file to tool_config_file in galaxy.yml (or copy the <section> into your tool_conf.xml),\n")
	b.WriteString("     with the XML files in <tool_path>/pipenode/. -->\n")
	b.WriteString("<toolbox tool_path=\"tools\">\n    <section id=\"pipenode\" name=\"PipeNode Studio\">\n")
	for _, n := range names {
		fmt.Fprintf(&b, "        <tool file=\"pipenode/%s\"/>\n", n)
	}
	b.WriteString("    </section>\n</toolbox>\n")
	return b.Bytes()
}

// Files restituisce i file dell'export: workflow, wrapper, dati, rapporto.
func (e *GalaxyExport) Files() map[string][]byte {
	files := map[string][]byte{sanitizeToolID(e.Name) + ".gxwf.yml": e.Workflow, "REPORT.txt": []byte(e.Report())}
	for name, b := range e.Wrappers {
		files["tools/"+name] = b
	}
	if len(e.Wrappers) > 0 {
		files["tools/pipenode_tool_conf.xml"] = e.ToolConf
	}
	for name, b := range e.Data {
		files["data/"+name] = b
	}
	return files
}

// WriteGalaxy scrive l'export in una cartella; restituisce i file scritti.
func WriteGalaxy(e *GalaxyExport, dir string) ([]string, error) {
	var names []string
	for name, b := range e.Files() {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// ZipGalaxy restituisce l'export come archivio zip (cartella base dentro).
func ZipGalaxy(e *GalaxyExport, base string) ([]byte, error) {
	files := e.Files()
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: base + "/" + name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Report restituisce il rapporto dell'export come testo.
func (e *GalaxyExport) Report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n\n", i18n.T("galaxy.report.title", e.Name), strings.Repeat("=", 60))
	if e.OK {
		b.WriteString(i18n.T("galaxy.report.ok") + "\n\n")
	} else {
		b.WriteString(i18n.T("galaxy.report.ko") + "\n\n")
	}
	for _, n := range e.Notes {
		fmt.Fprintf(&b, "%-12s %-28s %s\n", "["+i18n.T("galaxy.status."+n.Status)+"]", n.Node, n.Text)
	}
	if len(e.ToolIDs) > 0 {
		b.WriteString("\n" + i18n.T("galaxy.report.tools") + "\n")
		for _, t := range e.ToolIDs {
			b.WriteString("  " + t + "\n")
		}
	}
	if len(e.Wrappers) > 0 {
		b.WriteString("\n" + i18n.T("galaxy.report.wrappers") + "\n")
	}
	return b.String()
}

// GalaxyExportTools elenca i tool del server usati dall'export.
func GalaxyExportTools() []string {
	out := make([]string, 0, len(defaultGalaxyTools))
	for k := range defaultGalaxyTools {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// logicNode traduce una porta logica: su un server personalizzato un tool
// wrapper con lo stesso programma awk dell'export bash.
func (c *gxConv) logicNode(wf *gxWorkflow, n *Node, input func(*Node, string) (*gxRef, bool)) *gxRef {
	if !c.opt.Wrappers {
		c.note(n, "unsupported", i18n.T("galaxy.note.logic"))
		return nil
	}
	var ins []gxIn
	for _, port := range n.InPorts() {
		r, ok := input(n, port)
		if !ok {
			continue
		}
		if r.gate != "" || r.coll {
			c.note(n, "unsupported", i18n.T("galaxy.note.logic_gated"))
			return nil
		}
		ins = append(ins, gxIn{fmt.Sprintf("in%d", len(ins)+1), r.src})
	}
	if len(ins) == 0 {
		c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
		return nil
	}
	var serr error
	prog, err := LogicAwk(n, func(s string) string {
		v, e := c.subst(s)
		if e != nil {
			serr = e
		}
		return v
	})
	if err == nil {
		err = serr
	}
	if err != nil {
		c.note(n, "unsupported", err.Error())
		return nil
	}
	id := c.opt.Prefix + c.prefix + "_" + sanitizeToolID(n.ID)
	var cmd strings.Builder
	fmt.Fprintf(&cmd, "LC_ALL=C awk -v N=%d -f '$script'", len(ins))
	for i := range ins {
		fmt.Fprintf(&cmd, " fi=%d '$in%d'", i+1, i+1)
	}
	cmd.WriteString(" > '$out'")
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString("<!-- Generated by PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> -->\n")
	fmt.Fprintf(&b, "<tool id=\"%s\" name=\"%s\" version=\"1.0.0\" profile=\"22.05\">\n", id, xmlEscape(n.Name()))
	fmt.Fprintf(&b, "    <description>%s</description>\n", xmlEscape(i18n.In(i18n.English, "galaxy.wrapper.description", c.p.Name)))
	b.WriteString("    <requirements>\n        <requirement type=\"package\">gawk</requirement>\n    </requirements>\n")
	b.WriteString("    <command detect_errors=\"exit_code\"><![CDATA[\n" + cmd.String() + "\n    ]]></command>\n")
	b.WriteString("    <configfiles>\n        <configfile name=\"script\"><![CDATA[#raw\n")
	b.WriteString(strings.ReplaceAll(prog, "]]>", "]]]]><![CDATA[>"))
	b.WriteString("#end raw]]></configfile>\n    </configfiles>\n    <inputs>\n")
	for i := range ins {
		fmt.Fprintf(&b, "        <param name=\"in%d\" type=\"data\" format=\"txt\" label=\"in%d\"/>\n", i+1, i+1)
	}
	b.WriteString("    </inputs>\n    <outputs>\n        <data name=\"out\" format=\"txt\" label=\"${tool.name} on ${on_string}\"/>\n    </outputs>\n")
	fmt.Fprintf(&b, "    <help><![CDATA[\n%s\n\n%s\n    ]]></help>\n</tool>\n",
		i18n.In(i18n.English, "galaxy.wrapper.help", c.p.Name, n.Name()), strings.ReplaceAll(LogicSummary(n), "]]>", "] ]>"))
	if old, dup := c.exp.Wrappers[id+".xml"]; dup && !bytes.Equal(old, b.Bytes()) {
		c.note(n, "unsupported", i18n.T("galaxy.note.wrapper_dup", id))
		return nil
	}
	c.exp.Wrappers[id+".xml"] = b.Bytes()
	st := &gxStep{label: wf.unique(n.Name()), tool: id, wrapper: true, in: ins, doc: "PipeNode Studio: " + LogicSummary(n)}
	c.addTool(wf, st)
	c.note(n, "wrapper", i18n.T("galaxy.note.wrapper", id))
	return &gxRef{src: st.label + "/out"}
}
