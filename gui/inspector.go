//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ispettore: configurazione del nodo selezionato o della pipeline.
package gui

import (
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"github.com/guidocauli/pipenode-studio/i18n"

	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

func fieldLabel(s string) fyne.CanvasObject {
	return styledText(s, 11, colMuted, fyne.TextStyle{})
}

func help(s string) fyne.CanvasObject {
	l := widget.NewLabel(s)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	l.SizeName = theme.SizeNameCaptionText
	return l
}

// field è un campo con etichetta; la spiegazione, se c'è, sta nel tooltip
// dell'icona accanto all'etichetta.
func field(label string, ctl fyne.CanvasObject, helpText string) fyne.CanvasObject {
	head := fieldLabel(label)
	if helpText != "" {
		head = container.NewHBox(head, infoIcon(helpText))
	}
	return container.NewVBox(head, ctl)
}

func entry(val, placeholder string, mono bool, onChange func(string)) *widget.Entry {
	e := widget.NewEntry()
	e.SetText(val)
	e.SetPlaceHolder(placeholder)
	if mono {
		e.TextStyle = fyne.TextStyle{Monospace: true}
	}
	e.OnChanged = onChange
	return e
}

func codeEntry(val string, rows int, onChange func(string)) *widget.Entry {
	e := widget.NewMultiLineEntry()
	e.SetText(val)
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.Wrapping = fyne.TextWrapOff
	e.SetMinRowsVisible(rows)
	e.OnChanged = onChange
	return e
}

type opt struct{ val, label string }

func choice(opts []opt, cur string, onChange func(string)) *widget.Select {
	labels := make([]string, len(opts))
	sel := opts[0].label
	for i, o := range opts {
		labels[i] = o.label
		if o.val == cur {
			sel = o.label
		}
	}
	s := widget.NewSelect(labels, nil)
	s.SetSelected(sel)
	s.OnChanged = func(l string) {
		for _, o := range opts {
			if o.label == l {
				onChange(o.val)
			}
		}
	}
	return s
}

func numEntry(val float64, placeholder string, onChange func(float64, bool)) *widget.Entry {
	txt := ""
	if val != 0 {
		txt = strconv.FormatFloat(val, 'f', -1, 64)
	}
	return entry(txt, placeholder, false, func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			onChange(0, true)
			return
		}
		if v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64); err == nil {
			onChange(v, true)
		}
	})
}

func row(objs ...fyne.CanvasObject) fyne.CanvasObject {
	return container.NewGridWithColumns(len(objs), objs...)
}

func (a *App) argsEntry(n *engine.Node) *widget.Entry {
	return entry(engine.JoinArgs(n.Args), i18n.T("gui.cmd.args_ph"), true, func(s string) {
		n.Args = engine.SplitArgs(s)
		a.onEdit(true)
	})
}

func setFlag(n *engine.Node, flag string, on bool) {
	var out []string
	for _, f := range n.Flags {
		if f != flag {
			out = append(out, f)
		}
	}
	if on {
		out = append(out, flag)
	}
	n.Flags = out
}

func (a *App) flagCheck(n *engine.Node, flag, title, helpText string) fyne.CanvasObject {
	c := tipCheck(title, helpText, nil)
	c.SetChecked(n.HasFlag(flag))
	c.OnChanged = func(on bool) { setFlag(n, flag, on); a.onEdit(true) }
	return c
}

func (a *App) ioFields(n *engine.Node) []fyne.CanvasObject { return a.ioFieldsOpt(n, true) }

func (a *App) ioFieldsOpt(n *engine.Node, inputsCount bool) []fyne.CanvasObject {
	codes := make([]string, len(n.OkCodes))
	for i, c := range n.OkCodes {
		codes[i] = strconv.Itoa(c)
	}
	crlf := tipCheck("CRLF → LF", i18n.T("gui.tip.crlf"), nil)
	crlf.SetChecked(n.CRLFToLF)
	crlf.OnChanged = func(on bool) { n.CRLFToLF = on; a.onEdit(true) }
	inputs := field(i18n.T("gui.field.inputs"), numEntry(float64(n.Inputs), "1", func(v float64, _ bool) {
		k := int(v)
		if k > 6 {
			k = 6
		}
		n.Inputs = k
		a.pruneEdges()
		a.onEdit(true)
	}), "")
	if !inputsCount {
		inputs = field(i18n.T("gui.field.parallel"), numEntry(float64(n.Workers), "1", func(v float64, _ bool) {
			k := int(v)
			if k > 32 {
				k = 32
			}
			n.Workers = k
			a.onEdit(true)
		}), "")
	}
	return []fyne.CanvasObject{
		sectionLabel(i18n.T("gui.sec.io")),
		row(
			field(i18n.T("gui.field.input"), choice([]opt{{"stdin", "stdin"}, {"file", i18n.T("gui.io.file_in")}, {"none", i18n.T("common.none")}}, n.Input, func(v string) { n.Input = v; a.onEdit(true) }), ""),
			field(i18n.T("gui.field.output"), choice([]opt{{"stdout", "stdout"}, {"file", i18n.T("gui.io.file_out")}}, n.Output, func(v string) { n.Output = v; a.onEdit(true) }), "")),
		row(
			field(i18n.T("gui.field.ok_codes"), entry(strings.Join(codes, ", "), "0", false, func(s string) {
				var cs []int
				for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
					if v, err := strconv.Atoi(f); err == nil {
						cs = append(cs, v)
					}
				}
				n.OkCodes = cs
				a.onEdit(true)
			}), ""),
			inputs,
			field(i18n.T("gui.field.timeout"), numEntry(n.Timeout, "auto", func(v float64, _ bool) { n.Timeout = v; a.onEdit(true) }), "")),
		a.flagCheck(n, engine.FlagEffects, i18n.T("gui.flag.effects"), i18n.T("gui.flag.effects_help")),
		a.flagCheck(n, engine.FlagNondeterministic, i18n.T("gui.flag.nondet"), i18n.T("gui.flag.nondet_help")),
		a.flagCheck(n, engine.FlagFullInput, i18n.T("gui.flag.full_input"), i18n.T("gui.flag.full_input_help")),
		crlf,
	}
}

func langOpts() []opt {
	return []opt{{"bash", "bash"}, {"sh", "sh (POSIX)"}, {"python", "python"}, {"pwsh", "PowerShell"},
		{"node", "node"}, {"perl", "perl"}, {"ruby", "ruby"}, {"custom", i18n.T("gui.lang.other")}}
}

func (a *App) renderInspector() {
	box := container.NewVBox()
	n := a.selectedNode()
	if gr := a.selectedGroup(); gr != nil {
		a.groupInspector(box, gr)
	} else if ids := a.selectedIDs(); len(ids) > 1 {
		a.multiInspector(box, ids)
	} else if n == nil {
		a.mproxy = nil
		a.pipelineInspector(box)
	} else {
		a.mproxy = nil
		a.nodeInspector(box, n)
	}
	a.inspector.Content = container.NewPadded(a.sectionize(box))
	a.inspector.Refresh()
	a.inspector.ScrollToTop()
}

func (a *App) pipelineInspector(box *fyne.Container) {
	path := a.path
	if path == "" {
		path = i18n.T("gui.pipeline.not_saved")
	}
	set := a.p.Settings
	box.Add(styledText(i18n.T("gui.sub.pipeline"), 15, colText, fyne.TextStyle{Bold: true}))
	pl := ttwidget.NewLabel(path)
	pl.Truncation = fyne.TextTruncateEllipsis // un percorso lungo non allarga l'ispettore
	pl.Importance = widget.LowImportance
	pl.SizeName = theme.SizeNameCaptionText
	pl.SetToolTip(path)
	box.Add(pl)
	box.Add(sectionLabel(i18n.T("gui.sec.general")))
	box.Add(field(i18n.T("common.name"), entry(a.p.Name, i18n.T("gui.untitled"), false, func(s string) { a.p.Name = s; a.markDirty(); a.updateTitle() }), ""))
	dir := widget.NewEntry()
	dir.SetText(a.p.Dir)
	dir.Disable()
	box.Add(field(i18n.T("gui.pipeline.workdir"), dir, i18n.T("gui.pipeline.workdir_help")))
	a.moduleSection(box)
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.pipeline.preview_section")))
	box.Add(row(
		field(i18n.T("gui.pipeline.sample_lines"), numEntry(float64(set.SampleLines), "1000", func(v float64, _ bool) { set.SampleLines = int(v); a.onEdit(true) }), ""),
		field(i18n.T("gui.pipeline.sample_kb"), numEntry(float64(set.SampleKB), "1024", func(v float64, _ bool) { set.SampleKB = int(v); a.onEdit(true) }), ""),
		field(i18n.T("gui.field.timeout"), numEntry(set.Timeout, "10", func(v float64, _ bool) { set.Timeout = v; a.onEdit(true) }), "")))
	a.securityInspector(box)
	box.Add(endSections())
	box.Add(withInfo(help(i18n.T("gui.inspector.hint_short")), i18n.T("gui.inspector.hint")))
}

func (a *App) nodeInspector(box *fyne.Container, n *engine.Node) {
	ic := canvas.NewImageFromResource(typeIconRes(n.Type))
	ic.FillMode = canvas.ImageFillContain
	ic.SetMinSize(fyne.NewSize(20, 20))
	head := container.NewHBox(ic,
		styledText(typeName(n.Type), 15, colText, fyne.TextStyle{Bold: true}))
	box.Add(head)
	box.Add(styledText(i18n.T("gui.inspector.id")+n.ID, 11, colMuted, fyne.TextStyle{}))
	box.Add(sectionLabel(i18n.T("gui.sec.general")))
	box.Add(field(i18n.T("common.name"), entry(n.Label, typeName(n.Type), false, func(s string) { n.Label = s; a.onEdit(false) }), ""))

	a.typeFields(box, n)
	if c := a.connectField(n); c != nil {
		box.Add(sectionLabel(i18n.T("gui.sec.links")))
		box.Add(c)
	}
	a.retryFields(box, n)
	a.nodeRunAs(box, n)
	box.Add(endSections())
	if n.Type != engine.TypeOutput {
		until := tipButton(i18n.T("gui.run.until_button"), i18n.T("gui.run.until_tip"), func() { a.runUntilNode(n.ID) })
		until.SetIcon(theme.MediaPlayIcon())
		box.Add(until)
	}
	a.extraInspector(box, n)
	del := tipButton(i18n.T("common.delete"), i18n.T("gui.tip.delete_node"), func() { a.deleteNode(n.ID) })
	del.Importance = widget.DangerImportance
	box.Add(widget.NewSeparator())
	box.Add(container.NewGridWithColumns(2, tipButton(i18n.T("common.duplicate"), i18n.T("gui.tip.duplicate"), func() { a.duplicateNode(n) }), del))
	if n.Type == engine.TypeCommand || n.Type == engine.TypeScript || n.HasBody() || n.Type == engine.TypeSub {
		box.Add(tipButton(i18n.T("gui.templates.save_short"), i18n.T("gui.templates.save_title"), func() { a.saveTemplate(n) }))
	}
}

func sourceOf(n *engine.Node) string {
	switch n.Source {
	case engine.SourceText, engine.SourceCommand, engine.SourceStream:
		return n.Source
	}
	return engine.SourceFile
}

func testOf(n *engine.Node) string {
	if n.Test == "" {
		return "regex"
	}
	return n.Test
}

// typeFields: le opzioni proprie del tipo di nodo (usate anche dalla modifica multipla).
func (a *App) typeFields(box *fyne.Container, n *engine.Node) {
	switch n.Type {
	case engine.TypeInput:
		a.inputInspector(box, n)
	case engine.TypeLogic:
		a.logicInspector(box, n)
	case engine.TypeCommand:
		box.Add(field(i18n.T("gui.field.program"), a.programEntry(n, i18n.T("gui.cmd.program_ph")),
			i18n.T("gui.cmd.program_help")))
		args := a.argsEntry(n)
		test := tipButton(i18n.T("gui.regex.test"), i18n.T("gui.regex.test_cmd_tip"), func() { a.commandRegexTester(n, args) })
		box.Add(field(i18n.T("gui.field.args"), container.NewBorder(nil, nil, nil, test, args), i18n.T("gui.cmd.args_help")))
		box.Add(sectionLabel(i18n.T("gui.sec.exec")))
		a.execFields(box, n)
		a.coreFields(box, n, true)
		for _, o := range a.ioFields(n) {
			box.Add(o)
		}
	case engine.TypeScript:
		box.Add(field(i18n.T("gui.field.language"), choice(langOpts(), n.Lang, func(v string) { n.Lang = v; a.renderInspector(); a.onEdit(true) }), ""))
		if n.Lang == "custom" || n.Interpreter != "" {
			box.Add(field(i18n.T("gui.field.interpreter"), entry(n.Interpreter, i18n.T("gui.field.interpreter_ph"), true, func(s string) { n.Interpreter = s; a.onEdit(true) }), ""))
		}
		box.Add(field(i18n.T("gui.field.code"), codeEntry(n.Code, 14, func(s string) { n.Code = s; a.onEdit(true) }),
			i18n.T("gui.script.code_help")))
		box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), ""))
		box.Add(sectionLabel(i18n.T("gui.sec.exec")))
		a.execFields(box, n)
		a.coreFields(box, n, true)
		for _, o := range a.ioFields(n) {
			box.Add(o)
		}
	case engine.TypeCondition:
		box.Add(field(i18n.T("gui.cond.test"), choice([]opt{{"regex", i18n.T("gui.cond.regex")}, {"exitcode", i18n.T("gui.cond.exitcode")},
			{"lines", i18n.T("gui.cond.lines")}, {"empty", i18n.T("gui.cond.empty")}, {"command", i18n.T("gui.cond.command")}}, testOf(n), func(v string) {
			n.Test = v
			a.renderInspector()
			a.onEdit(true)
		}), i18n.T("gui.cond.help")))
		switch testOf(n) {
		case "regex":
			re := entry(n.Pattern, "ERROR|FATAL", true, func(s string) { n.Pattern = s; a.onEdit(true) })
			test := tipButton(i18n.T("gui.regex.test"), i18n.T("gui.regex.test_tip"), func() {
				a.regexTester(regexTest{pattern: n.Pattern, flavor: flavorRE2, sample: a.inputSample(n),
					apply: func(p string, ic bool) {
						if ic && !strings.HasPrefix(p, "(?i)") {
							p = "(?i)" + p
						}
						re.SetText(p)
					}})
			})
			box.Add(field(i18n.T("gui.cond.expression"), container.NewBorder(nil, nil, nil, test, re), i18n.T("gui.cond.regex_help")))
		case "exitcode", "lines":
			box.Add(row(
				field(i18n.T("gui.cond.operator"), choice([]opt{{"=", "="}, {"!=", "≠"}, {"<", "<"}, {"<=", "≤"}, {">", ">"}, {">=", "≥"}}, n.Op, func(v string) { n.Op = v; a.onEdit(true) }), ""),
				field(i18n.T("gui.cond.value"), entry(n.Value, i18n.T("gui.cond.value_ph"), true, func(s string) { n.Value = s; a.onEdit(true) }), "")))
		case "command":
			box.Add(field(i18n.T("gui.field.program"), a.programEntry(n, "jq"), ""))
			box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.cond.command_help")))
		}
	case engine.TypeMerge:
		box.Add(field(i18n.T("gui.merge.mode"), choice(mergeModes(), n.Mode,
			func(v string) { n.Mode = v; a.renderInspector(); a.onEdit(true) }), i18n.T("gui.merge.mode_help")))
		if n.Mode == engine.MergeLines {
			box.Add(field(i18n.T("gui.merge.sep"), entry(n.JoinSep, `\t`, true, func(s string) { n.JoinSep = s; a.onEdit(true) }),
				i18n.T("gui.merge.sep_help")))
		}
		box.Add(field(i18n.T("gui.field.inputs"), numEntry(float64(n.Inputs), "2", func(v float64, _ bool) {
			k := int(v)
			if k > 8 {
				k = 8
			}
			n.Inputs = k
			a.pruneEdges()
			a.onEdit(true)
		}), ""))
	case engine.TypeForEach:
		a.forEachInspector(box, n)
	case engine.TypeRepeat:
		a.repeatInspector(box, n)
	case engine.TypeSub:
		a.subInspector(box, n)
	case engine.TypeNfCore:
		a.nfcoreInspector(box, n)
	case engine.TypeGalaxy:
		a.galaxyInspector(box, n)
	case engine.TypeOutput:
		box.Add(field(i18n.T("gui.output.dest"), entry(n.Path, "{dir}/risultato.txt", true, func(s string) { n.Path = s; a.onEdit(true) }),
			i18n.T("gui.output.dest_help")))
	}
}
