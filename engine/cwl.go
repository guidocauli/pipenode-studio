// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export verso CWL v1.2 (Common Workflow Language): un workflow impacchettato
// ($graph) con un CommandLineTool per nodo e i dati che passano come File tra
// i passi, più il file dei parametri (inputs.yml). Le Condizioni diventano
// passi con "when", le Unioni usano pickValue, i "Per ogni" su righe, blocchi
// o file diventano scatter. Si esegue con qualsiasi motore CWL:
//
//	cwltool workflow.cwl inputs.yml
//	toil-cwl-runner --batchSystem slurm workflow.cwl inputs.yml
package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// CWLExport è il risultato dell'export: file e note sui nodi non tradotti.
type CWLExport struct {
	Files map[string]string
	Notes []string
}

type cwlSrc struct {
	src      string // sorgente CWL (input del workflow o passo/porta)
	maybeNil bool   // può essere null (ramo non attivo a monte)
}

type cwlGen struct {
	p       *Pipeline
	header  string
	graph   []map[string]interface{}
	steps   []map[string]interface{}
	inputs  map[string]interface{}
	outputs map[string]interface{}
	job     map[string]interface{}
	notes   []string
	srcs    map[string]cwlSrc // "nodo.porta" -> sorgente
	edgeTo  map[string]string // "nodo.porta" di ingresso -> "nodo.porta" di uscita
	used    map[string]bool   // id dei tool già nel $graph
	fail    bool

	root   *cwlGen // workflow principale: $graph, tool e note condivisi
	prefix string  // prefisso degli id dei tool di una sotto-pipeline
	feed   bool    // sotto-pipeline: il primo Input riceve il dato del padre
	fed    bool
	sub    bool

	inRepeat bool // traduzione del corpo di un nodo Ripeti ({iter} ammesso)
}

// ExportCWL traduce la pipeline in CWL v1.2.
func ExportCWL(p *Pipeline, version string) (*CWLExport, error) {
	p = LowerExternal(p)
	order, err := p.Validate()
	if err != nil {
		return nil, err
	}
	if err := noRunAs(p); err != nil {
		return nil, err
	}
	g := &cwlGen{p: p, header: fmt.Sprintf("PipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>", version),
		inputs: map[string]interface{}{}, outputs: map[string]interface{}{}, job: map[string]interface{}{},
		srcs: map[string]cwlSrc{}, edgeTo: map[string]string{}, used: map[string]bool{}}
	g.root = g
	for _, e := range p.Edges {
		g.edgeTo[e.To] = e.From
	}
	for _, v := range p.Vars {
		if v.Secret {
			g.note(nil, i18n.T("cwl.note.secret", v.Name))
			g.inputs[cwlVar(v.Name)] = map[string]interface{}{"type": "string"}
			continue
		}
		g.inputs[cwlVar(v.Name)] = map[string]interface{}{"type": "string", "default": v.Value}
		g.job[cwlVar(v.Name)] = v.Value
	}
	for _, n := range order {
		if err := g.node(n); err != nil {
			g.note(n, err.Error())
			g.fail = true
		} else if n.Retries > 0 && n.Type != TypeRepeat {
			g.note(n, i18n.T("cwl.note.retries"))
		}
	}
	// uscite: i nodi Output e, se mancano, i nodi finali
	hasOut := false
	for _, n := range order {
		if n.Type == TypeOutput {
			hasOut = true
		}
	}
	if !hasOut {
		for _, id := range Sinks(p) {
			if s, ok := g.srcs[id+".out"]; ok {
				g.outputs[cwlID(id)] = map[string]interface{}{"type": "File?", "outputSource": s.src}
			}
		}
	}
	if len(g.outputs) == 0 {
		g.note(nil, i18n.T("cwl.note.no_outputs"))
	}
	name := p.Name
	if name == "" {
		name = "pipeline"
	}
	wf := map[string]interface{}{
		"class": "Workflow", "id": "main", "label": name, "doc": i18n.T("cwl.doc", g.header),
		"requirements": []interface{}{
			map[string]interface{}{"class": "InlineJavascriptRequirement"},
			map[string]interface{}{"class": "StepInputExpressionRequirement"},
			map[string]interface{}{"class": "MultipleInputFeatureRequirement"},
			map[string]interface{}{"class": "ScatterFeatureRequirement"},
			map[string]interface{}{"class": "SubworkflowFeatureRequirement"},
		},
		"inputs": g.inputs, "outputs": g.outputs, "steps": g.stepsMap(),
	}
	graph := append([]map[string]interface{}{wf}, g.graph...)
	doc := map[string]interface{}{"cwlVersion": "v1.2", "$graph": graph}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	jb, err := yaml.Marshal(g.job)
	if err != nil {
		return nil, err
	}
	head := "#!/usr/bin/env cwl-runner\n# " + g.header + "\n# Pipeline: " + strings.ReplaceAll(name, "\n", " ") + "\n"
	files := map[string]string{
		"workflow.cwl": head + string(b),
		"inputs.yml":   "# " + g.header + "\n" + i18n.T("cwl.job_note") + string(jb),
		"README.txt":   fmt.Sprintf(i18n.T("cwl.readme"), g.header, name, strings.Join(g.notesOrNone(), "\n")),
	}
	return &CWLExport{Files: files, Notes: g.notes}, nil
}

func (g *cwlGen) notesOrNone() []string {
	if len(g.notes) == 0 {
		return []string{i18n.T("cwl.note.none")}
	}
	var out []string
	for _, n := range g.notes {
		out = append(out, "- "+n)
	}
	return out
}

func (g *cwlGen) note(n *Node, msg string) {
	if n != nil {
		msg = n.Name() + ": " + msg
	}
	if g.sub {
		msg = g.p.Name + " › " + msg
	}
	g.root.notes = append(g.root.notes, msg)
}

func (g *cwlGen) stepsMap() map[string]interface{} {
	m := map[string]interface{}{}
	for _, s := range g.steps {
		id := s["__id"].(string)
		delete(s, "__id")
		m[id] = s
	}
	return m
}

var cwlIdent = regexp.MustCompile(`[^A-Za-z0-9_]`)

func cwlID(id string) string {
	s := cwlIdent.ReplaceAllString(id, "_")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = "n_" + s
	}
	return s
}

func cwlVar(name string) string { return "v_" + cwlIdent.ReplaceAllString(name, "_") }

// cwlEscape protegge $( e ${ dal motore CWL. Un testo senza riferimenti non
// viene interpretato (le barre restano come sono); con un riferimento il
// motore interpreta anche le barre, che vanno quindi raddoppiate.
func cwlEscape(s string) string {
	if !strings.Contains(s, "$(") && !strings.Contains(s, "${") {
		return s
	}
	return cwlEscapeAll(s)
}

func cwlEscapeAll(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "$(", `\$(`)
	return strings.ReplaceAll(s, "${", `\${`)
}

var cwlPlaceholder = regexp.MustCompile(`\{(var:[A-Za-z_][A-Za-z0-9_]*|in[0-9]*|out|tmp|dir|cpus|file|iter)\}`)

// cwlArg traduce un argomento con i segnaposto di PipeNode Studio; vars raccoglie le
// variabili usate (diventano ingressi del tool).
func (g *cwlGen) cwlArg(s string, vars map[string]bool) string {
	ms := cwlPlaceholder.FindAllStringSubmatchIndex(s, -1)
	if len(ms) == 0 {
		return cwlEscape(s)
	}
	var b strings.Builder
	last := 0
	for _, m := range ms {
		b.WriteString(cwlEscapeAll(s[last:m[0]]))
		ph := s[m[2]:m[3]]
		switch {
		case strings.HasPrefix(ph, "var:"):
			v := cwlVar(ph[4:])
			vars[v] = true
			b.WriteString("$(inputs." + v + ")")
		case strings.HasPrefix(ph, "in"):
			b.WriteString("$(inputs." + ph + ".path)")
		case ph == "out":
			b.WriteString("out.dat")
		case ph == "tmp":
			b.WriteString("$(runtime.tmpdir)")
		case ph == "dir":
			b.WriteString(cwlEscapeAll(g.p.Dir))
		case ph == "cpus":
			b.WriteString("$(runtime.cores)")
		case ph == "file":
			b.WriteString("$(inputs.item.path)")
		case ph == "iter":
			if g.root.inRepeat {
				vars["iter"] = true
				b.WriteString("$(inputs.iter)")
			} else {
				b.WriteString(cwlEscapeAll(s[m[0]:m[1]]))
			}
		}
		last = m[1]
	}
	b.WriteString(cwlEscapeAll(s[last:]))
	return b.String()
}

// varValue sostituisce le variabili con il valore attuale (condizioni).
func (g *cwlGen) varValue(s string) string {
	return varRe.ReplaceAllStringFunc(s, func(m string) string {
		name := varRe.FindStringSubmatch(m)[1]
		for _, v := range g.p.Vars {
			if v.Name == name {
				return v.Value
			}
		}
		return ""
	})
}

func (g *cwlGen) addTool(id string, tool map[string]interface{}) string {
	r := g.root
	if !r.used[id] {
		tool["id"] = id
		r.graph = append(r.graph, tool)
		r.used[id] = true
	}
	return "#" + id
}

// tid è l'id del tool di un nodo (con il prefisso della sotto-pipeline).
func (g *cwlGen) tid(kind, id string) string { return g.prefix + kind + "_" + id }

// input restituisce la sorgente collegata a una porta d'ingresso del nodo.
func (g *cwlGen) input(n *Node, port string) (cwlSrc, bool) {
	from, ok := g.edgeTo[n.ID+"."+port]
	if !ok {
		return cwlSrc{}, false
	}
	s, ok := g.srcs[from]
	return s, ok
}

// when: il passo gira solo se gli ingressi necessari ci sono (rami non attivi).
func whenAll(names []string) string {
	var c []string
	for _, n := range names {
		c = append(c, "inputs."+n+" !== null")
	}
	return "$(" + strings.Join(c, " && ") + ")"
}

func whenAny(names []string) string {
	var c []string
	for _, n := range names {
		c = append(c, "inputs."+n+" !== null")
	}
	return "$(" + strings.Join(c, " || ") + ")"
}

func (g *cwlGen) node(n *Node) error {
	id := cwlID(n.ID)
	if n.Frozen {
		return fmt.Errorf("%s", i18n.T("cwl.note.frozen"))
	}
	switch n.Type {
	case TypeInput:
		return g.inputNode(n, id)
	case TypeCommand, TypeScript:
		return g.processNode(n, id)
	case TypeCondition:
		return g.conditionNode(n, id)
	case TypeMerge:
		return g.mergeNode(n, id)
	case TypeLogic:
		return g.logicNode(n, id)
	case TypeForEach:
		return g.forEachNode(n, id)
	case TypeRepeat:
		return g.repeatNode(n, id)
	case TypeOutput:
		s, ok := g.input(n, "in")
		if !ok || g.sub {
			return nil // in una sotto-pipeline il risultato passa al padre
		}
		// il file d'uscita prende il nome del nodo Output (risultato.tsv…)
		name := filepath.Base(strings.ReplaceAll(g.varValue(n.Path), "{dir}", ""))
		if name == "" || name == "." || name == "/" {
			name = id + ".txt"
		}
		save := g.addTool("save_as", map[string]interface{}{"class": "CommandLineTool", "label": "save as",
			"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{"in": "File", "name": "string"},
			"stdin": "$(inputs.in.path)", "stdout": "$(inputs.name)", "outputs": map[string]interface{}{"out": "stdout"}})
		step := map[string]interface{}{"__id": id, "run": save, "in": map[string]interface{}{"in": s.src, "name": map[string]interface{}{"default": name}},
			"out": []interface{}{"out"}}
		if s.maybeNil {
			step["when"] = whenAll([]string{"in"})
		}
		g.steps = append(g.steps, step)
		g.outputs[id] = map[string]interface{}{"type": "File?", "outputSource": id + "/out",
			"doc": i18n.T("cwl.doc.output", n.Path)}
		return nil
	case TypeSub:
		return g.subNode(n, id)
	}
	return fmt.Errorf("%s", n.Type)
}

func (g *cwlGen) inputNode(n *Node, id string) error {
	switch n.Source {
	case SourceStream:
		return fmt.Errorf("%s", i18n.T("cwl.note.stream"))
	}
	if g.feed && !g.fed {
		// sotto-pipeline: il primo Input riceve il dato del nodo padre
		g.fed = true
		g.inputs["in"] = map[string]interface{}{"type": "File", "label": n.Name()}
		g.srcs[n.ID+".out"] = cwlSrc{src: "in"}
		return nil
	}
	switch n.Source {
	case "", SourceFile:
		path := g.varValue(n.Path)
		path = strings.ReplaceAll(path, "{dir}", g.p.Dir)
		if !filepath.IsAbs(path) {
			path = filepath.Join(g.p.Dir, path)
		}
		g.inputs[id] = map[string]interface{}{"type": "File", "label": n.Name()}
		if g.sub {
			g.inputs[id].(map[string]interface{})["default"] = map[string]interface{}{"class": "File", "path": path}
		} else {
			g.job[id] = map[string]interface{}{"class": "File", "path": path}
		}
		g.srcs[n.ID+".out"] = cwlSrc{src: id}
		return nil
	case SourceText:
		tool := map[string]interface{}{"class": "CommandLineTool", "label": n.Name(),
			"requirements": []interface{}{map[string]interface{}{"class": "InitialWorkDirRequirement",
				"listing": []interface{}{map[string]interface{}{"entryname": "text.txt", "entry": cwlEscape(n.Text)}}}},
			"baseCommand": []interface{}{"cat", "text.txt"}, "inputs": map[string]interface{}{},
			"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}}
		ref := g.addTool(g.tid("tool", id), tool)
		g.steps = append(g.steps, map[string]interface{}{"__id": id, "run": ref, "in": map[string]interface{}{}, "out": []interface{}{"out"}})
		g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out"}
		return nil
	case SourceCommand:
		vars := map[string]bool{}
		base := []interface{}{g.varValue(n.Program)}
		var args []interface{}
		for _, a := range n.Args {
			args = append(args, g.cwlArg(a, vars))
		}
		tool := map[string]interface{}{"class": "CommandLineTool", "label": n.Name(), "baseCommand": base,
			"arguments": args, "stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}}
		in := map[string]interface{}{}
		stepIn := map[string]interface{}{}
		for v := range vars {
			in[v] = "string"
			stepIn[v] = v
		}
		tool["inputs"] = in
		if len(n.OkCodes) > 0 {
			tool["successCodes"] = n.OkCodes
		}
		ref := g.addTool(g.tid("tool", id), tool)
		g.steps = append(g.steps, map[string]interface{}{"__id": id, "run": ref, "in": stepIn, "out": []interface{}{"out"}})
		g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out"}
		if n.LimitLines > 0 || n.LimitBytes > 0 || n.LimitSeconds > 0 {
			g.note(n, i18n.T("cwl.note.limits"))
		}
		return nil
	}
	return fmt.Errorf("%s", i18n.T("cwl.note.stream"))
}

// processTool costruisce il CommandLineTool di un nodo Comando o Script (o del
// corpo di un Per ogni, con item al posto di in).
func (g *cwlGen) processTool(n *Node, label string, ports []string, item bool) (map[string]interface{}, []string) {
	vars := map[string]bool{}
	in := map[string]interface{}{}
	var reqs, hints []interface{}
	var base []interface{}
	var args []interface{}
	if n.BodyIsScript() {
		name := "script" + scriptExt[n.Lang]
		reqs = append(reqs, map[string]interface{}{"class": "InitialWorkDirRequirement",
			"listing": []interface{}{map[string]interface{}{"entryname": name, "entry": cwlEscape(n.Code)}}})
		interp := n.Interpreter
		if interp == "" {
			if c, ok := interpreters[n.Lang]; ok {
				interp = c[0]
			}
		}
		base = []interface{}{interp}
		if n.Lang == "pwsh" {
			base = append(base, "-NoProfile", "-File")
		}
		args = append(args, name)
	} else {
		base = []interface{}{g.varValue(n.Program)}
	}
	for _, a := range n.Args {
		args = append(args, g.cwlArg(a, vars))
	}
	for _, p := range ports {
		in[p] = "File?"
	}
	if item {
		in["item"] = "File"
	}
	tool := map[string]interface{}{"class": "CommandLineTool", "label": label, "baseCommand": base}
	if len(args) > 0 {
		tool["arguments"] = args
	}
	stdinPort := "in"
	if item {
		stdinPort = "item"
	}
	if n.Input != "none" && n.Input != "file" && (item || contains(ports, "in")) {
		tool["stdin"] = "$(inputs." + stdinPort + ".path)"
	}
	outputs := map[string]interface{}{"err": "stderr",
		"rc": map[string]interface{}{"type": "int", "outputBinding": map[string]interface{}{"outputEval": "$(runtime.exitCode)"}}}
	tool["stderr"] = "err.txt"
	if n.Output == "file" {
		outputs["out"] = map[string]interface{}{"type": "File", "outputBinding": map[string]interface{}{"glob": "out.dat"}}
	} else {
		tool["stdout"] = "out.txt"
		outputs["out"] = "stdout"
	}
	tool["outputs"] = outputs
	if len(n.OkCodes) > 0 {
		tool["successCodes"] = n.OkCodes
	}
	if len(n.Env) > 0 {
		var defs []interface{}
		keys := make([]string, 0, len(n.Env))
		for k := range n.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			defs = append(defs, map[string]interface{}{"envName": k, "envValue": g.cwlArg(n.Env[k], vars)})
		}
		reqs = append(reqs, map[string]interface{}{"class": "EnvVarRequirement", "envDef": defs})
	}
	if n.CPUs > 1 || n.MemLimit > 0 {
		r := map[string]interface{}{"class": "ResourceRequirement"}
		if n.CPUs > 1 {
			r["coresMin"] = n.CPUs
		}
		if n.MemLimit > 0 {
			r["ramMin"] = n.MemLimit
		}
		reqs = append(reqs, r)
	}
	if n.Container != "" {
		reqs = append(reqs, map[string]interface{}{"class": "DockerRequirement", "dockerPull": n.Container})
	}
	if n.Conda != "" {
		if pk := g.condaPackages(n); len(pk) > 0 {
			hints = append(hints, map[string]interface{}{"class": "SoftwareRequirement", "packages": pk})
		}
	}
	if len(reqs) > 0 {
		tool["requirements"] = reqs
	}
	if len(hints) > 0 {
		tool["hints"] = hints
	}
	var vs []string
	for v := range vars {
		in[v] = "string"
		vs = append(vs, v)
	}
	sort.Strings(vs)
	tool["inputs"] = in
	return tool, vs
}

var condaDep = regexp.MustCompile(`^\s*-\s*([A-Za-z0-9_.\-]+)(?:\s*[=<>!]+\s*([0-9A-Za-z_.*]+))?`)

// condaPackages legge le dipendenze del file .yml del nodo (SoftwareRequirement:
// cwltool --beta-conda-dependencies le installa).
func (g *cwlGen) condaPackages(n *Node) []interface{} {
	path := strings.ReplaceAll(g.varValue(n.Conda), "{dir}", g.p.Dir)
	if !filepath.IsAbs(path) {
		path = filepath.Join(g.p.Dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []interface{}
	inDeps := false
	for _, l := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "dependencies:") {
			inDeps = true
			continue
		}
		if inDeps && t != "" && !strings.HasPrefix(l, " ") && !strings.HasPrefix(t, "-") {
			inDeps = false
		}
		if !inDeps {
			continue
		}
		m := condaDep.FindStringSubmatch(l)
		if m == nil || m[1] == "pip" {
			continue
		}
		pk := map[string]interface{}{"package": m[1]}
		if m[2] != "" {
			pk["version"] = []interface{}{strings.TrimSuffix(m[2], ".*")}
		}
		out = append(out, pk)
	}
	return out
}

func (g *cwlGen) processNode(n *Node, id string) error {
	if n.Host != "" {
		return fmt.Errorf("%s", i18n.T("cwl.note.ssh"))
	}
	if n.Parallel != 0 && n.Parallel != 1 {
		g.note(n, i18n.T("cwl.note.parallel"))
	}
	var ports []string
	stepIn := map[string]interface{}{}
	var maybe []string
	for _, port := range n.InPorts() {
		s, ok := g.input(n, port)
		if !ok {
			continue
		}
		ports = append(ports, port)
		stepIn[port] = s.src
		if s.maybeNil {
			maybe = append(maybe, port)
		}
	}
	tool, vars := g.processTool(n, n.Name(), ports, false)
	for _, v := range vars {
		stepIn[v] = v
	}
	ref := g.addTool(g.tid("tool", id), tool)
	step := map[string]interface{}{"__id": id, "run": ref, "in": stepIn, "out": []interface{}{"out", "err", "rc"}}
	if len(maybe) > 0 {
		step["when"] = whenAll(maybe)
	}
	g.steps = append(g.steps, step)
	nilOut := len(maybe) > 0
	g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: nilOut}
	g.srcs[n.ID+".err"] = cwlSrc{src: id + "/err", maybeNil: nilOut}
	g.srcs[n.ID+".rc"] = cwlSrc{src: id + "/rc", maybeNil: nilOut}
	return nil
}

// passthrough è il tool che copia un file: usato per i rami delle Condizioni.
func (g *cwlGen) passthrough() string {
	return g.addTool("passthrough", map[string]interface{}{"class": "CommandLineTool", "label": "pass-through",
		"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{"in": "File", "branch": "boolean?"},
		"stdin": "$(inputs.in.path)", "stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
}

func (g *cwlGen) conditionNode(n *Node, id string) error {
	s, ok := g.input(n, "in")
	if !ok {
		return nil
	}
	op := map[string]string{"=": "==", "==": "==", "!=": "!=", "<": "<", "<=": "<=", ">": ">", ">=": ">=", "": "=="}[n.Op]
	if n.Test == "exitcode" {
		return g.exitCondition(n, id, s, op)
	}
	tool, err := g.testTool(n)
	if err != nil {
		return err
	}
	ref := g.addTool(g.tid("tool", id), tool)
	test := map[string]interface{}{"__id": id, "run": ref, "in": map[string]interface{}{"in": s.src}, "out": []interface{}{"branch"}}
	if s.maybeNil {
		test["when"] = whenAll([]string{"in"})
	}
	g.steps = append(g.steps, test)
	g.branches(n, id, s)
	return nil
}

// testTool è il CommandLineTool che valuta la condizione di un nodo (regex,
// righe, vuoto, comando) sul file "in" e restituisce il booleano "branch".
func (g *cwlGen) testTool(n *Node) (map[string]interface{}, error) {
	op := map[string]string{"=": "==", "==": "==", "!=": "!=", "<": "<", "<=": "<=", ">": ">", ">=": ">=", "": "=="}[n.Op]
	var script string
	tool := map[string]interface{}{"class": "CommandLineTool", "label": n.Name()}
	switch n.Test {
	case "regex", "":
		pat := g.varValue(n.Pattern)
		script = "BEGIN { RS = \"^$\"; P = " + awkString(pat) + " }\n{ r = ($0 ~ P) }\nEND { if (NR == 0) r = (\"\" ~ P); print (r ? \"true\" : \"false\") }"
	case "lines", "empty":
		if n.Test == "empty" {
			script = "END { print (NR == 0 ? \"true\" : \"false\") }"
		} else {
			v := strings.TrimSpace(g.varValue(n.Value))
			if _, err := strconv.ParseFloat(v, 64); err != nil || op == "" {
				return nil, fmt.Errorf("%s", i18n.T("cwl.note.condition"))
			}
			script = fmt.Sprintf("END { print ((NR %s %s) ? \"true\" : \"false\") }", op, v)
		}
	case "command":
		// il comando decide con il suo codice di uscita
		// le variabili entrano con il valore attuale, come nelle altre condizioni
		q := []string{shq(g.varValue(n.Program))}
		for _, a := range n.Args {
			q = append(q, shq(cwlEscape(g.varValue(a))))
		}
		tool["baseCommand"] = []interface{}{"sh", "-c", "if " + strings.Join(q, " ") + " < \"$0\" >/dev/null 2>&1; then echo true; else echo false; fi", "$(inputs.in.path)"}
	default:
		return nil, fmt.Errorf("%s", i18n.T("cwl.note.condition"))
	}
	if script != "" {
		tool["requirements"] = []interface{}{map[string]interface{}{"class": "InitialWorkDirRequirement",
			"listing": []interface{}{map[string]interface{}{"entryname": "test.awk", "entry": cwlEscape(script)}}}}
		tool["baseCommand"] = []interface{}{"awk", "-f", "test.awk"}
		tool["stdin"] = "$(inputs.in.path)"
	}
	tool["inputs"] = map[string]interface{}{"in": "File"}
	tool["stdout"] = "branch.txt"
	tool["outputs"] = map[string]interface{}{"branch": map[string]interface{}{"type": "boolean",
		"outputBinding": map[string]interface{}{"glob": "branch.txt", "loadContents": true,
			"outputEval": "$(self[0].contents.trim() == 'true')"}}}
	return tool, nil
}

// branches: un passo per ramo che copia i dati solo se il ramo è quello scelto.
func (g *cwlGen) branches(n *Node, id string, s cwlSrc) {
	pt := g.passthrough()
	for _, br := range []string{"true", "false"} {
		want := "true"
		if br == "false" {
			want = "false"
		}
		sid := id + "_" + br
		g.steps = append(g.steps, map[string]interface{}{"__id": sid, "run": pt,
			"in":   map[string]interface{}{"in": s.src, "branch": id + "/branch"},
			"when": "$(inputs.branch === " + want + ")", "out": []interface{}{"out"}})
		g.srcs[n.ID+"."+br] = cwlSrc{src: sid + "/out", maybeNil: true}
	}
}

// exitCondition: condizione sul codice di uscita del nodo a monte (ExpressionTool).
func (g *cwlGen) exitCondition(n *Node, id string, s cwlSrc, op string) error {
	from := g.edgeTo[n.ID+".in"]
	up, _ := splitRef(from)
	rc, ok := g.srcs[up+".rc"]
	v := strings.TrimSpace(g.varValue(n.Value))
	if _, err := strconv.Atoi(v); !ok || err != nil || op == "" {
		return fmt.Errorf("%s", i18n.T("cwl.note.condition_exit"))
	}
	et := g.addTool(g.tid("tool", id), map[string]interface{}{"class": "ExpressionTool", "label": n.Name(),
		"requirements": []interface{}{map[string]interface{}{"class": "InlineJavascriptRequirement"}},
		"inputs":       map[string]interface{}{"rc": "int"},
		"outputs":      map[string]interface{}{"branch": "boolean"},
		"expression":   fmt.Sprintf("${ return {branch: (inputs.rc %s %s)}; }", op, v)})
	step := map[string]interface{}{"__id": id, "run": et, "in": map[string]interface{}{"rc": rc.src}, "out": []interface{}{"branch"}}
	if rc.maybeNil {
		step["when"] = whenAll([]string{"rc"})
	}
	g.steps = append(g.steps, step)
	g.branches(n, id, s)
	return nil
}

func (g *cwlGen) mergeNode(n *Node, id string) error {
	var srcs []interface{}
	allNil := true
	for _, port := range n.InPorts() {
		if s, ok := g.input(n, port); ok {
			srcs = append(srcs, s.src)
			allNil = allNil && s.maybeNil
		}
	}
	if len(srcs) == 0 {
		return nil
	}
	if n.Mode == MergeLines {
		// riga per riga: awk sui rami attivi, nell'ordine delle porte
		zip := g.addTool("zip_lines", map[string]interface{}{"class": "CommandLineTool", "label": "merge line by line",
			"baseCommand": []interface{}{"awk", zipAwk},
			"requirements": map[string]interface{}{"EnvVarRequirement": map[string]interface{}{
				"envDef": map[string]interface{}{"PNS_SEP": "$(inputs.sep)"}}},
			"inputs": map[string]interface{}{
				"sep":   "string",
				"parts": map[string]interface{}{"type": "File[]", "inputBinding": map[string]interface{}{"position": 1}}},
			"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
		in := map[string]interface{}{"source": srcs, "linkMerge": "merge_flattened", "pickValue": "all_non_null"}
		step := map[string]interface{}{"__id": id, "run": zip, "out": []interface{}{"out"},
			"in": map[string]interface{}{"parts": in, "sep": map[string]interface{}{"default": MergeSep(n.JoinSep)}}}
		if allNil {
			step["when"] = "$(inputs.parts.length > 0)"
		}
		g.steps = append(g.steps, step)
		g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: allNil}
		return nil
	}
	pick := "all_non_null"
	if n.Mode != "concat" {
		pick = "first_non_null"
	}
	cat := g.addTool("concat", map[string]interface{}{"class": "CommandLineTool", "label": "concatenate",
		"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{
			"parts": map[string]interface{}{"type": "File[]", "inputBinding": map[string]interface{}{"position": 1}}},
		"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
	// i rami non attivi sono null: si tengono quelli attivi (tutti, o il primo)
	in := map[string]interface{}{"source": srcs, "linkMerge": "merge_flattened", "pickValue": "all_non_null"}
	if pick == "first_non_null" {
		in["valueFrom"] = "$(self.slice(0, 1))"
	}
	step := map[string]interface{}{"__id": id, "run": cat, "in": map[string]interface{}{"parts": in}, "out": []interface{}{"out"}}
	if allNil {
		// nessun ramo garantito: il passo gira solo se almeno uno è attivo
		step["when"] = "$(inputs.parts.length > 0)"
	}
	g.steps = append(g.steps, step)
	g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: allNil}
	return nil
}

func (g *cwlGen) logicNode(n *Node, id string) error {
	prog, err := LogicAwk(n, g.varValue)
	if err != nil {
		return err
	}
	in := map[string]interface{}{}
	stepIn := map[string]interface{}{}
	var expr []string
	var names []string
	k := 0
	allNil := true
	for _, port := range n.InPorts() {
		s, ok := g.input(n, port)
		if !ok {
			continue
		}
		k++
		in[port] = "File?"
		stepIn[port] = s.src
		names = append(names, port)
		allNil = allNil && s.maybeNil
		// un ramo non attivo vale come ingresso vuoto, come nel run di PipeNode Studio
		expr = append(expr, fmt.Sprintf("\"fi=%d\"", k), fmt.Sprintf("(inputs.%s ? inputs.%s.path : \"/dev/null\")", port, port))
	}
	tool := map[string]interface{}{"class": "CommandLineTool", "label": n.Name(),
		"requirements": []interface{}{
			map[string]interface{}{"class": "InlineJavascriptRequirement"},
			map[string]interface{}{"class": "InitialWorkDirRequirement",
				"listing": []interface{}{map[string]interface{}{"entryname": "logic.awk", "entry": cwlEscape(prog)}}},
			map[string]interface{}{"class": "EnvVarRequirement", "envDef": []interface{}{map[string]interface{}{"envName": "LC_ALL", "envValue": "C"}}},
		},
		"baseCommand": []interface{}{"awk", "-v", fmt.Sprintf("N=%d", k), "-f", "logic.awk"},
		"arguments":   []interface{}{map[string]interface{}{"valueFrom": "${ return [" + strings.Join(expr, ", ") + "]; }"}},
		"inputs":      in, "stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}}
	ref := g.addTool(g.tid("tool", id), tool)
	step := map[string]interface{}{"__id": id, "run": ref, "in": stepIn, "out": []interface{}{"out"}}
	if allNil && len(names) > 0 {
		step["when"] = whenAny(names)
	}
	g.steps = append(g.steps, step)
	g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: allNil}
	return nil
}

func (g *cwlGen) forEachNode(n *Node, id string) error {
	var itemsSrc string
	var maybe bool
	switch n.Split {
	case SplitSamplesheet, SplitGroups:
		// {item} e {col:…} richiederebbero di leggere i dati nel workflow
		return fmt.Errorf("%s", i18n.T("cwl.note.foreach_split"))
	case "files":
		pat := strings.ReplaceAll(g.varValue(n.Glob), "{dir}", g.p.Dir)
		if !filepath.IsAbs(pat) {
			pat = filepath.Join(g.p.Dir, pat)
		}
		files, _ := filepath.Glob(pat)
		sort.Strings(files)
		var list []interface{}
		for _, f := range files {
			list = append(list, map[string]interface{}{"class": "File", "path": f})
		}
		in := "files_" + id
		g.inputs[in] = map[string]interface{}{"type": "File[]", "doc": i18n.T("cwl.doc.files", n.Glob)}
		g.job[in] = list
		itemsSrc = in
		g.note(n, i18n.T("cwl.note.files", n.Glob, len(files)))
	default:
		s, ok := g.input(n, "in")
		if !ok {
			return nil
		}
		maybe = s.maybeNil
		rs := `""`
		if n.Split != "blocks" {
			rs = `"\n"`
		}
		script := "BEGIN { RS = " + rs + " }\n{ f = sprintf(\"item_%06d\", NR); print > f; close(f) }"
		split := g.addTool(g.tid("split", id), map[string]interface{}{"class": "CommandLineTool", "label": n.Name() + " (split)",
			"requirements": []interface{}{map[string]interface{}{"class": "InitialWorkDirRequirement",
				"listing": []interface{}{map[string]interface{}{"entryname": "split.awk", "entry": cwlEscape(script)}}}},
			"baseCommand": []interface{}{"awk", "-f", "split.awk"}, "stdin": "$(inputs.in.path)",
			"inputs": map[string]interface{}{"in": "File"},
			"outputs": map[string]interface{}{"items": map[string]interface{}{"type": "File[]",
				"outputBinding": map[string]interface{}{"glob": "item_*"}}}})
		st := map[string]interface{}{"__id": id + "_split", "run": split, "in": map[string]interface{}{"in": s.src}, "out": []interface{}{"items"}}
		if maybe {
			st["when"] = whenAll([]string{"in"})
		}
		g.steps = append(g.steps, st)
		itemsSrc = id + "_split/items"
	}
	var each map[string]interface{}
	if n.Body == "pipeline" {
		// corpo sotto-pipeline: scatter sul workflow annidato
		ref, err := g.subWorkflow(n, id)
		if err != nil {
			return err
		}
		each = map[string]interface{}{"__id": id + "_each", "run": ref, "in": map[string]interface{}{"in": itemsSrc},
			"scatter": "in", "out": []interface{}{"out"}}
	} else {
		body := *n
		tool, vars := g.processTool(&body, n.Name()+" (item)", nil, true)
		ref := g.addTool(g.tid("tool", id), tool)
		stepIn := map[string]interface{}{"item": itemsSrc}
		for _, v := range vars {
			stepIn[v] = v
		}
		each = map[string]interface{}{"__id": id + "_each", "run": ref, "in": stepIn, "scatter": "item", "out": []interface{}{"out", "err", "rc"}}
	}
	if maybe {
		each["when"] = "$(inputs.item !== null)"
	}
	g.steps = append(g.steps, each)
	cat := g.addTool("concat", map[string]interface{}{"class": "CommandLineTool", "label": "concatenate",
		"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{
			"parts": map[string]interface{}{"type": "File[]", "inputBinding": map[string]interface{}{"position": 1}}},
		"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
	ports := []string{"out", "err"}
	if n.Body == "pipeline" {
		ports = []string{"out"}
	}
	for _, port := range ports {
		sid := id
		if port == "err" {
			sid = id + "_err"
		}
		g.steps = append(g.steps, map[string]interface{}{"__id": sid, "run": cat,
			"in":  map[string]interface{}{"parts": map[string]interface{}{"source": id + "_each/" + port, "pickValue": "all_non_null"}},
			"out": []interface{}{"out"}})
		g.srcs[n.ID+"."+port] = cwlSrc{src: sid + "/out", maybeNil: maybe}
	}
	return nil
}

// subNode: nodo Sotto-pipeline come workflow annidato.
func (g *cwlGen) subNode(n *Node, id string) error {
	ref, err := g.subWorkflow(n, id)
	if err != nil {
		return err
	}
	stepIn := map[string]interface{}{}
	step := map[string]interface{}{"__id": id, "run": ref, "in": stepIn, "out": []interface{}{"out"}}
	maybe := false
	if s, ok := g.input(n, "in"); ok {
		stepIn["in"] = s.src
		if s.maybeNil {
			step["when"] = whenAll([]string{"in"})
			maybe = true
		}
	}
	g.steps = append(g.steps, step)
	g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: maybe}
	return nil
}

// subWorkflow traduce la pipeline di un nodo Sotto-pipeline (o del corpo di un
// Per ogni) in un Workflow del $graph, con ingresso "in" e uscita "out".
func (g *cwlGen) subWorkflow(n *Node, id string) (string, error) {
	path, err := ResolveSub(strings.ReplaceAll(g.varValue(n.Pipeline), "{dir}", g.p.Dir), g.p.Dir)
	if err != nil {
		return "", err
	}
	if strings.Count(g.prefix, "_s_") >= maxDepth {
		return "", fmt.Errorf(i18n.T("eng.err.too_deep"), maxDepth)
	}
	sub, err := Load(path)
	if err != nil {
		return "", err
	}
	set := map[string]string{}
	for k, v := range n.SetVars {
		set[k] = g.varValue(v)
	}
	if err := sub.ApplySetVars(set, g.p.Dir); err != nil {
		return "", err
	}
	order, err := sub.Validate()
	if err != nil {
		return "", err
	}
	c := &cwlGen{p: sub, header: g.header, inputs: map[string]interface{}{}, outputs: map[string]interface{}{},
		job: map[string]interface{}{}, srcs: map[string]cwlSrc{}, edgeTo: map[string]string{},
		root: g.root, prefix: g.prefix + id + "_s_", feed: true, sub: true}
	if c.p.Name == "" {
		c.p.Name = filepath.Base(path)
	}
	for _, e := range sub.Edges {
		c.edgeTo[e.To] = e.From
	}
	for _, v := range sub.Vars {
		c.inputs[cwlVar(v.Name)] = map[string]interface{}{"type": "string", "default": v.Value}
	}
	for _, sn := range order {
		if err := c.node(sn); err != nil {
			c.note(sn, err.Error())
			g.root.fail = true
		}
	}
	if !c.fed {
		// nessun Input: il dato del padre non serve, ma l'ingresso resta
		c.inputs["in"] = map[string]interface{}{"type": "File?"}
	}
	// risultato: il nodo indicato, i nodi Output o quelli finali
	ids := ResultNodes(sub)
	if n.OutputNode != "" {
		ids = []string{n.OutputNode}
	}
	var srcs []interface{}
	for _, rid := range ids {
		rn := sub.NodeByID(rid)
		if rn == nil {
			return "", fmt.Errorf("%s%s%s", i18n.T("eng.sub.out_node"), rid, i18n.T("eng.sub.out_node_missing"))
		}
		var s cwlSrc
		var ok bool
		if rn.Type == TypeOutput {
			s, ok = c.input(rn, "in")
		} else {
			s, ok = c.srcs[rid+".out"]
		}
		if ok {
			srcs = append(srcs, s.src)
		}
	}
	if len(srcs) == 0 {
		return "", fmt.Errorf("%s", i18n.T("cwl.note.no_outputs"))
	}
	cat := c.addTool("concat", map[string]interface{}{"class": "CommandLineTool", "label": "concatenate",
		"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{
			"parts": map[string]interface{}{"type": "File[]", "inputBinding": map[string]interface{}{"position": 1}}},
		"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
	c.steps = append(c.steps, map[string]interface{}{"__id": "result", "run": cat,
		"in":  map[string]interface{}{"parts": map[string]interface{}{"source": srcs, "linkMerge": "merge_flattened", "pickValue": "all_non_null"}},
		"out": []interface{}{"out"}})
	c.outputs["out"] = map[string]interface{}{"type": "File", "outputSource": "result/out"}
	wid := g.prefix + "wf_" + id
	wf := map[string]interface{}{"class": "Workflow", "label": c.p.Name,
		"requirements": []interface{}{
			map[string]interface{}{"class": "InlineJavascriptRequirement"},
			map[string]interface{}{"class": "StepInputExpressionRequirement"},
			map[string]interface{}{"class": "MultipleInputFeatureRequirement"},
			map[string]interface{}{"class": "ScatterFeatureRequirement"},
			map[string]interface{}{"class": "SubworkflowFeatureRequirement"},
		},
		"inputs": c.inputs, "outputs": c.outputs, "steps": c.stepsMap()}
	return g.addTool(wid, wf), nil
}

// FormatCWL è l'export CWL v1.2.
const FormatCWL = "cwl"

// ExportFiles genera i file di un export in cartella (passi o CWL).
func ExportFiles(p *Pipeline, version, format string) (map[string]string, error) {
	if format == FormatCWL {
		res, err := ExportCWL(p, version)
		if err != nil {
			return nil, err
		}
		return res.Files, nil
	}
	return ExportSteps(p, version, format)
}
