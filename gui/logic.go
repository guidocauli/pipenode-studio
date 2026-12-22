//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ispettore delle porte logiche e delle sorgenti di input (file, testo,
// comando, stream).
package gui

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func logicOpOpts() []opt {
	return []opt{
		{engine.LogicUnion, i18n.T("gui.logic.union")},
		{engine.LogicIntersect, i18n.T("gui.logic.intersect")},
		{engine.LogicDiff, i18n.T("gui.logic.diff")},
		{engine.LogicXor, i18n.T("gui.logic.xor")},
		{engine.LogicAtLeast, i18n.T("gui.logic.atleast")},
	}
}

func keyOpts() []opt {
	return []opt{{"line", i18n.T("gui.logic.key_line")}, {"fields", i18n.T("gui.logic.key_fields")}, {"regex", i18n.T("gui.logic.key_regex")}}
}

func logicOpOf(n *engine.Node) string {
	if n.LogicOp == "" {
		return engine.LogicUnion
	}
	return n.LogicOp
}

func keyOf(n *engine.Node) string {
	if n.Key == "" {
		return "line"
	}
	return n.Key
}

// logicFields costruisce i campi di una porta logica; changed è chiamata a
// ogni modifica, rebuild quando cambiano i campi da mostrare.
func (a *App) logicFields(n *engine.Node, changed, rebuild func()) []fyne.CanvasObject {
	var out []fyne.CanvasObject
	out = append(out, field(i18n.T("gui.logic.op"), choice(logicOpOpts(), logicOpOf(n), func(v string) { n.LogicOp = v; changed(); rebuild() }),
		i18n.T("gui.logic.op_help")))
	counts := []fyne.CanvasObject{field(i18n.T("gui.field.inputs"), numEntry(float64(maxInt(n.Inputs, 2)), "2", func(v float64, _ bool) {
		k := int(v)
		if k < 2 {
			k = 2
		}
		if k > 8 {
			k = 8
		}
		n.Inputs = k
		changed()
	}), "")}
	if logicOpOf(n) == engine.LogicAtLeast {
		counts = append(counts, field(i18n.T("gui.logic.min_count"), numEntry(float64(maxInt(n.MinCount, 2)), "2", func(v float64, _ bool) {
			n.MinCount = int(v)
			changed()
		}), i18n.T("gui.logic.min_count_help")))
	}
	out = append(out, row(counts...))
	return append(out, a.keyFields(n, changed, rebuild, true)...)
}

// keyFields: chiave dei record (porte logiche, gruppi del Per ogni).
func (a *App) keyFields(n *engine.Node, changed, rebuild func(), dupsBox bool) []fyne.CanvasObject {
	var out []fyne.CanvasObject
	out = append(out, field(i18n.T("gui.logic.key"), choice(keyOpts(), keyOf(n), func(v string) { n.Key = v; changed(); rebuild() }),
		i18n.T("gui.logic.key_help")))
	switch keyOf(n) {
	case "fields":
		out = append(out, row(
			field(i18n.T("gui.logic.fields"), entry(n.KeyFields, "1,3", true, func(s string) { n.KeyFields = s; changed() }), i18n.T("gui.logic.fields_help")),
			field(i18n.T("gui.logic.sep"), entry(engine.SepToText(n.KeySep), i18n.T("gui.logic.sep_ph"), true, func(s string) { n.KeySep = s; changed() }), i18n.T("gui.logic.sep_help"))))
	case "regex":
		re := entry(n.KeyRegex, "[0-9]+(\\.[0-9]+){3}", true, func(s string) { n.KeyRegex = s; changed() })
		test := tipButton(i18n.T("gui.regex.test"), i18n.T("gui.regex.test_tip"), func() {
			a.regexTester(regexTest{pattern: n.KeyRegex, flavor: flavorPOSIX, ignoreCase: n.IgnoreCase, sample: a.inputSample(n),
				apply: func(p string, ic bool) { re.SetText(p); n.KeyRegex = p; n.IgnoreCase = ic; changed(); rebuild() }})
		})
		out = append(out, field(i18n.T("gui.logic.regex"), container.NewBorder(nil, nil, nil, test, re), i18n.T("gui.logic.regex_help")))
	}
	ic := tipCheck(i18n.T("gui.logic.ignore_case"), i18n.T("gui.logic.ignore_case_help"), nil)
	ic.SetChecked(n.IgnoreCase)
	ic.OnChanged = func(on bool) { n.IgnoreCase = on; changed() }
	trim := tipCheck(i18n.T("gui.logic.trim"), i18n.T("gui.logic.trim_help"), nil)
	trim.SetChecked(n.TrimSpace)
	trim.OnChanged = func(on bool) { n.TrimSpace = on; changed() }
	out = append(out, ic, trim)
	if dupsBox {
		dups := tipCheck(i18n.T("gui.logic.keep_dups"), i18n.T("gui.logic.keep_dups_help"), nil)
		dups.SetChecked(n.KeepDups)
		dups.OnChanged = func(on bool) { n.KeepDups = on; changed() }
		out = append(out, dups)
	}
	return out
}

func (a *App) logicInspector(box *fyne.Container, n *engine.Node) {
	for _, o := range a.logicFields(n, func() { a.pruneEdges(); a.onEdit(true) }, a.renderInspector) {
		box.Add(o)
	}
}

func sourceOpts() []opt {
	return []opt{{engine.SourceFile, i18n.T("gui.input.src_file")}, {engine.SourceText, i18n.T("gui.input.pasted")},
		{engine.SourceCommand, i18n.T("gui.input.src_command")}, {engine.SourceStream, i18n.T("gui.input.src_stream")}}
}

// limitFields: righe, byte e secondi per i comandi e gli stream.
func limitFields(n *engine.Node, changed func()) fyne.CanvasObject {
	return row(
		field(i18n.T("gui.input.limit_lines"), numEntry(float64(n.LimitLines), "∞", func(v float64, _ bool) { n.LimitLines = int(v); changed() }), i18n.T("gui.input.limit_lines_help")),
		field(i18n.T("gui.input.limit_bytes"), numEntry(float64(n.LimitBytes), "∞", func(v float64, _ bool) { n.LimitBytes = int64(v); changed() }), i18n.T("gui.input.limit_bytes_help")),
		field(i18n.T("gui.input.limit_seconds"), numEntry(n.LimitSeconds, "∞", func(v float64, _ bool) { n.LimitSeconds = v; changed() }), i18n.T("gui.input.limit_seconds_help")))
}

// pathField è un percorso con il pulsante Sfoglia.
func (a *App) pathField(val, placeholder string, onChange func(string)) fyne.CanvasObject {
	pathE := entry(val, placeholder, true, onChange)
	browse := tipButton(i18n.T("common.browse"), i18n.T("gui.tip.browse"), func() {
		a.pickFile(pickOpts{Title: i18n.T("common.open"), Mode: pickOpen, Dir: a.p.Dir, OnPick: func(paths []string) {
			pathE.SetText(paths[0])
		}})
	})
	return container.NewBorder(nil, nil, nil, browse, pathE)
}

func okCodesEntry(n *engine.Node, changed func()) *widget.Entry {
	codes := make([]string, len(n.OkCodes))
	for i, c := range n.OkCodes {
		codes[i] = strconv.Itoa(c)
	}
	return entry(strings.Join(codes, ", "), "0", false, func(s string) {
		var cs []int
		for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
			if v, err := strconv.Atoi(f); err == nil {
				cs = append(cs, v)
			}
		}
		n.OkCodes = cs
		changed()
	})
}

func flagBox(n *engine.Node, flag, title, helpText string, changed func()) fyne.CanvasObject {
	c := tipCheck(title, helpText, nil)
	c.SetChecked(n.HasFlag(flag))
	c.OnChanged = func(on bool) { setFlag(n, flag, on); changed() }
	return c
}

// inputSourceFields: i campi della sorgente scelta.
func (a *App) inputSourceFields(n *engine.Node, changed func(), programField fyne.CanvasObject) []fyne.CanvasObject {
	switch sourceOf(n) {
	case engine.SourceText:
		return []fyne.CanvasObject{field(i18n.T("gui.sample.label"), codeEntry(n.Text, 12, func(s string) { n.Text = s; changed() }), "")}
	case engine.SourceCommand:
		args := entry(engine.JoinArgs(n.Args), i18n.T("gui.input.args_ph"), true, func(s string) { n.Args = engine.SplitArgs(s); changed() })
		return []fyne.CanvasObject{
			field(i18n.T("gui.field.program"), programField, i18n.T("gui.input.command_help")),
			field(i18n.T("gui.field.args"), args, i18n.T("gui.cmd.args_help")),
			field(i18n.T("gui.field.ok_codes"), okCodesEntry(n, changed), ""),
			limitFields(n, changed),
			flagBox(n, engine.FlagNondeterministic, i18n.T("gui.flag.nondet"), i18n.T("gui.flag.nondet_help"), changed),
			flagBox(n, engine.FlagEffects, i18n.T("gui.flag.effects"), i18n.T("gui.flag.effects_help"), changed),
		}
	case engine.SourceStream:
		return []fyne.CanvasObject{
			field(i18n.T("gui.input.device"), a.pathField(n.Path, "/dev/ttyUSB0", func(s string) { n.Path = s; changed() }), i18n.T("gui.input.device_help")),
			limitFields(n, changed),
		}
	}
	return []fyne.CanvasObject{field(i18n.T("gui.input.path"), a.pathField(n.Path, "/var/log/syslog", func(s string) { n.Path = s; changed() }),
		i18n.T("gui.input.path_help"))}
}

func (a *App) inputInspector(box *fyne.Container, n *engine.Node) {
	box.Add(field(i18n.T("gui.input.source"), choice(sourceOpts(), sourceOf(n), func(v string) {
		n.Source = v
		a.renderInspector()
		a.onEdit(true)
	}), i18n.T("gui.input.source_help")))
	for _, o := range a.inputSourceFields(n, func() { a.onEdit(true) }, a.programEntry(n, "journalctl")) {
		box.Add(o)
	}
}

// inputSample restituisce il campione dei dati che arrivano al nodo (per il
// tester delle espressioni regolari).
func (a *App) inputSample(n *engine.Node) string {
	if n == nil {
		return ""
	}
	for _, e := range a.p.Edges {
		tn, _ := splitRef(e.To)
		if tn != n.ID {
			continue
		}
		fn, _ := splitRef(e.From)
		if r, ok := a.results[fn]; ok && r.Out != nil && r.Out.Text != "" {
			return r.Out.Text
		}
	}
	if r, ok := a.results[n.ID]; ok && r.Out != nil {
		return r.Out.Text
	}
	return ""
}
