// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export della pipeline come script Python 3 autonomo: la descrizione della
// pipeline (PIPELINE, un letterale Python) e il motore che la esegue come il
// run completo di PipeNode Studio (pyexport_runtime.py), solo con la libreria
// standard. A differenza dello script bash non richiede awk, sed o coreutils
// e funziona anche su Windows.
package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// FormatPython è il formato dell'export Python.
const FormatPython = "python"

//go:embed pyexport_runtime.py
var pyRuntime string

// pyMessages sono i testi dello script, nella lingua dell'export.
var pyMessages = []string{"secret", "no_conda", "no_file", "conda_create", "conda_failed", "unknown_lang", "no_interp",
	"no_program", "not_found", "no_runtime", "ssh_tar", "no_out", "timeout", "mem_limit", "exit_code", "failed", "attempts",
	"retry", "not_number", "bad_regex", "no_out_path", "written", "no_pipenode", "iter_failed", "limit_error", "limit",
	"runas_method", "runas_no_user",
	"help_set", "help_dir", "help_jobs", "no_column", "no_header"}

// ExportPython genera lo script Python equivalente alla pipeline (run completo).
func ExportPython(p *Pipeline, version string) (string, error) {
	p = LowerExternal(p)
	order, err := p.Validate()
	if err != nil {
		return "", err
	}
	var ids []interface{}
	var nodes []interface{}
	for _, n := range order {
		ids = append(ids, n.ID)
		ras := p.EffectiveRunAs(n)
		if ras != nil && (n.Host != "" || n.Container != "") {
			return "", fmt.Errorf("%s: %s", n.Name(), i18n.T("eng.runas.remote"))
		}
		m, err := pyNode(p, n)
		if err != nil {
			return "", fmt.Errorf("%s: %w", n.Name(), err)
		}
		// Esegui come effettivo (nodo, progetto, metodi predefiniti)
		delete(m, "run_as")
		if ras != nil {
			b, _ := json.Marshal(ras)
			var v map[string]interface{}
			json.Unmarshal(b, &v)
			m["run_as"] = v
		}
		nodes = append(nodes, m)
	}
	edges := map[string]interface{}{}
	for _, e := range p.Edges {
		edges[e.To] = e.From
	}
	var vars []interface{}
	for _, v := range p.Vars {
		m := map[string]interface{}{"name": v.Name}
		if v.Secret {
			m["secret"] = true
		} else {
			m["value"] = v.Value
		}
		vars = append(vars, m)
	}
	interp := map[string]interface{}{}
	for k, v := range interpreters {
		var l []interface{}
		for _, x := range v {
			l = append(l, x)
		}
		interp[k] = l
	}
	ext := map[string]interface{}{}
	for k, v := range scriptExt {
		ext[k] = v
	}
	name := p.Name
	if name == "" {
		name = "pipeline"
	}
	spec := map[string]interface{}{
		"name": name, "description": i18n.T("exp.py.description", name), "dir": p.Dir,
		"vars": vars, "nodes": nodes, "edges": edges, "order": ids,
		"interpreters": interp, "script_ext": ext, "default_max_iter": DefaultMaxIter,
	}
	msgs := map[string]interface{}{}
	for _, k := range pyMessages {
		msgs[k] = i18n.T("exp.py." + k)
	}
	var b strings.Builder
	b.WriteString("#!/usr/bin/env python3\n")
	fmt.Fprintf(&b, "# -*- coding: utf-8 -*-\n# PipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>\n", version)
	fmt.Fprintf(&b, "# Pipeline: %s\n#\n", strings.ReplaceAll(name, "\n", " "))
	for _, l := range strings.Split(strings.TrimRight(i18n.T("exp.py.header"), "\n"), "\n") {
		b.WriteString(strings.TrimRight("# "+l, " ") + "\n")
	}
	b.WriteString("\nPIPELINE = ")
	pyLiteral(&b, spec, 0)
	b.WriteString("\n\nMSG = ")
	pyLiteral(&b, msgs, 0)
	b.WriteString("\n\n")
	b.WriteString(pyRuntime)
	return b.String(), nil
}

// pyNode è la descrizione di un nodo per lo script: i campi del file, più
// quello che lo script non può ricavare da sé (porte, comando ssh, versione
// scelta di un modulo, chiave delle porte logiche, file congelati).
func pyNode(p *Pipeline, n *Node) (map[string]interface{}, error) {
	b, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	delete(m, "pos")
	delete(m, "label")
	m["name"] = n.Name()
	var ports []interface{}
	for _, port := range n.InPorts() {
		ports = append(ports, port)
	}
	m["in_ports"] = ports
	if n.Host != "" {
		var ssh []interface{}
		for _, a := range SSHArgs(n) {
			ssh = append(ssh, a)
		}
		m["ssh"] = ssh
	}
	if n.Pipeline != "" {
		m["pipeline"] = exportSubRef(n.Pipeline, p.Dir)
	}
	if n.Type == TypeForEach && n.Split == SplitSamplesheet {
		m["sheet_cols"] = n.sheetColumns()
	}
	if n.Type == TypeLogic || n.Type == TypeForEach && n.Split == SplitGroups {
		key, err := newGroupKey(n, func(s string) string { return varValue(p, s) })
		if err != nil {
			return nil, err
		}
		var fields []interface{}
		for _, f := range key.fields {
			fields = append(fields, []interface{}{f.A, f.B})
		}
		m["logic"] = map[string]interface{}{"op": n.logicOp(), "mode": key.mode, "sep": key.sep, "fields": fields,
			"regex": varValue(p, n.KeyRegex), "ic": key.ic, "trim": key.trim, "keep": n.KeepDups, "k": n.minCount()}
	}
	if n.Frozen {
		rel := n.FrozenFile
		if rel == "" {
			rel = filepath.ToSlash(FrozenPath(n.ID))
		}
		stem := strings.TrimSuffix(rel, filepath.Ext(rel))
		var meta FrozenMeta
		if b, err := os.ReadFile(filepath.Join(p.Dir, filepath.FromSlash(stem)+".json")); err == nil {
			json.Unmarshal(b, &meta)
		}
		if len(meta.Ports) == 0 {
			meta.Ports = []string{"out"}
		}
		ports := map[string]interface{}{}
		for _, port := range meta.Ports {
			if port == "out" {
				ports[port] = rel
			} else {
				ports[port] = stem + "." + port
			}
		}
		m["frozen_ports"] = ports
		m["frozen_code"] = meta.Code
	}
	return m, nil
}

// varValue sostituisce le variabili con il valore attuale.
func varValue(p *Pipeline, s string) string {
	return varRe.ReplaceAllStringFunc(s, func(x string) string {
		name := varRe.FindStringSubmatch(x)[1]
		for _, v := range p.Vars {
			if v.Name == name && !v.Secret {
				return v.Value
			}
		}
		return ""
	})
}

// pyLiteral scrive v come letterale Python leggibile (dizionari con le
// chiavi in ordine, una per riga).
func pyLiteral(b *strings.Builder, v interface{}, indent int) {
	pad := strings.Repeat("    ", indent+1)
	switch x := v.(type) {
	case nil:
		b.WriteString("None")
	case bool:
		if x {
			b.WriteString("True")
		} else {
			b.WriteString("False")
		}
	case string:
		pyString(b, x)
	case int:
		b.WriteString(strconv.Itoa(x))
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			b.WriteString(strconv.FormatInt(int64(x), 10))
		} else {
			b.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
		}
	case []interface{}:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		simple := true
		for _, e := range x {
			switch e.(type) {
			case map[string]interface{}, []interface{}:
				simple = false
			}
		}
		if simple {
			b.WriteString("[")
			for i, e := range x {
				if i > 0 {
					b.WriteString(", ")
				}
				pyLiteral(b, e, indent)
			}
			b.WriteString("]")
			return
		}
		b.WriteString("[\n")
		for _, e := range x {
			b.WriteString(pad)
			pyLiteral(b, e, indent+1)
			b.WriteString(",\n")
		}
		b.WriteString(strings.Repeat("    ", indent) + "]")
	case map[string]interface{}:
		if len(x) == 0 {
			b.WriteString("{}")
			return
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("{\n")
		for _, k := range keys {
			b.WriteString(pad)
			pyString(b, k)
			b.WriteString(": ")
			pyLiteral(b, x[k], indent+1)
			b.WriteString(",\n")
		}
		b.WriteString(strings.Repeat("    ", indent) + "}")
	default:
		j, _ := json.Marshal(x)
		var back interface{}
		json.Unmarshal(j, &back)
		pyLiteral(b, back, indent)
	}
}

// pyString scrive una stringa Python: le stringhe su più righe (codice degli
// script, testi) come stringhe tra virgolette triple, le altre come in JSON
// (che per le stringhe è anche sintassi Python valida).
func pyString(b *strings.Builder, s string) {
	if strings.Contains(s, "\n") && !strings.Contains(s, `"""`) && !strings.Contains(s, "\r") && !strings.HasSuffix(s, `"`) && !strings.HasSuffix(s, `\`) {
		safe := true
		for _, r := range s {
			if r < 0x20 && r != '\n' && r != '\t' {
				safe = false
				break
			}
		}
		if safe {
			b.WriteString(`"""`)
			b.WriteString(strings.ReplaceAll(s, `\`, `\\`))
			b.WriteString(`"""`)
			return
		}
	}
	j, _ := json.Marshal(s)
	// json.Marshal protegge <, > e & con \u00XX: validi anche in Python
	b.Write(j)
}
