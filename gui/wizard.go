//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Wizard (facoltativo) per l'aggiunta dei nodi: pochi passi guidati con
// le scelte principali di ogni tipo; il nodo si può poi rifinire
// nell'ispettore. Si disattiva dalla finestra stessa o nelle impostazioni
// della pipeline.
package gui

import (
	"context"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const prefWizard = "wizard.nodes"

// wizStep è un passo: build ricostruisce il contenuto (rebuild lo ridisegna).
type wizStep struct {
	title string
	build func(rebuild func()) []fyne.CanvasObject
	check func() string // "" = si può proseguire
}

func (a *App) wizardsEnabled() bool { return a.app.Preferences().BoolWithFallback(prefWizard, true) }

// paletteAdd aggiunge un nodo dalla palette, con il wizard se attivo.
func (a *App) paletteAdd(typ string) {
	if a.wizardsEnabled() || a.tutorialActive() {
		a.nodeWizard(typ)
		return
	}
	a.addNode(typ)
}

// radioChoice è una scelta con la descrizione dell'opzione selezionata.
func radioChoice(opts []opt, descs map[string]string, cur string, onChange func(string)) fyne.CanvasObject {
	labels := make([]string, len(opts))
	sel := ""
	for i, o := range opts {
		labels[i] = o.label
		if o.val == cur {
			sel = o.label
		}
	}
	desc := widget.NewLabel("")
	desc.Wrapping = fyne.TextWrapWord
	desc.Importance = widget.LowImportance
	r := widget.NewRadioGroup(labels, nil)
	r.Required = true
	r.OnChanged = func(l string) {
		for _, o := range opts {
			if o.label == l {
				desc.SetText(descs[o.val])
				onChange(o.val)
			}
		}
	}
	r.SetSelected(sel)
	return container.NewVBox(r, desc)
}

func noop() {}

// wizardCtl permette ai test di guidare il wizard.
type wizardCtl struct {
	next, back func()
	step       func() int
	node       *engine.Node
	warn       *widget.Label
	rebuild    func() // ricostruisce la pagina dopo una modifica del nodo
}

// nodeWizard apre il wizard del tipo di nodo.
func (a *App) nodeWizard(typ string) *wizardCtl {
	n := defaultNode(typ)
	var steps []wizStep
	switch typ {
	case engine.TypeInput:
		steps = a.wizInput(n)
	case engine.TypeCommand:
		steps = a.wizCommand(n)
	case engine.TypeScript:
		steps = a.wizScript(n)
	case engine.TypeCondition:
		steps = a.wizCondition(n)
	case engine.TypeMerge:
		steps = a.wizMerge(n)
	case engine.TypeLogic:
		steps = a.wizLogic(n)
	case engine.TypeOutput:
		steps = a.wizOutput(n)
	case engine.TypeForEach:
		steps = a.wizForEach(n)
	case engine.TypeRepeat:
		steps = a.wizRepeat(n)
	case engine.TypeSub:
		steps = a.wizSub(n)
	case engine.TypeNfCore:
		steps = a.wizNfCore(n)
	case engine.TypeGalaxy:
		steps = a.wizGalaxy(n)
	default:
		a.addNode(typ)
		return nil
	}
	steps = append(steps, a.wizName(n))
	return a.runWizard(n, steps)
}

func (a *App) runWizard(n *engine.Node, steps []wizStep) *wizardCtl {
	cur := 0
	header := widget.NewLabel("")
	header.TextStyle = fyne.TextStyle{Bold: true}
	header.Truncation = fyne.TextTruncateEllipsis
	body := container.NewVBox()
	warn := widget.NewLabel("")
	warn.Importance = widget.DangerImportance
	warn.Wrapping = fyne.TextWrapWord
	var back, next *widget.Button
	var d *dialog.CustomDialog
	var show func()
	rebuild := func() { show() }
	show = func() {
		st := steps[cur]
		header.SetText(i18n.T("gui.wizard.step", cur+1, len(steps), st.title))
		defer a.tutorialCheck() // il tutorial segue le pagine del wizard
		body.RemoveAll()
		for _, o := range st.build(rebuild) {
			body.Add(o)
		}
		body.Refresh()
		warn.SetText("")
		if cur == 0 {
			back.Disable()
		} else {
			back.Enable()
		}
		if cur == len(steps)-1 {
			next.SetText(i18n.T("gui.wizard.create"))
			next.Importance = widget.HighImportance
		} else {
			next.SetText(i18n.T("gui.wizard.next"))
			next.Importance = widget.MediumImportance
		}
		next.Refresh()
	}
	back = widget.NewButton(i18n.T("gui.wizard.back"), func() {
		if cur > 0 {
			cur--
			show()
		}
	})
	next = widget.NewButton(i18n.T("gui.wizard.next"), func() {
		if c := steps[cur].check; c != nil {
			if msg := c(); msg != "" {
				warn.SetText(msg)
				return
			}
		}
		if cur < len(steps)-1 {
			cur++
			show()
			return
		}
		d.Hide()
		a.placeNode(n)
	})
	cancel := widget.NewButton(i18n.T("common.cancel"), func() { d.Hide() })
	again := tipCheck(i18n.T("gui.wizard.always"), i18n.T("gui.wizard.always_tip"), nil)
	again.SetChecked(true)
	again.OnChanged = func(on bool) { a.app.Preferences().SetBool(prefWizard, on) }
	skip := widget.NewButton(i18n.T("gui.wizard.skip"), func() {
		d.Hide()
		a.addNode(n.Type)
	})
	skip.Importance = widget.LowImportance
	buttons := container.NewBorder(nil, nil, container.NewHBox(again, skip), container.NewHBox(cancel, back, next))
	content := container.NewBorder(container.NewVBox(header, widget.NewSeparator()), container.NewVBox(warn, widget.NewSeparator(), buttons), nil, nil,
		container.NewVScroll(body))
	d = dialog.NewCustomWithoutButtons(i18n.T("gui.wizard.title", typeName(n.Type)), content, a.win)
	ctl := &wizardCtl{next: next.OnTapped, back: back.OnTapped, step: func() int { return cur }, node: n, warn: warn, rebuild: rebuild}
	d.SetOnClosed(func() {
		if a.wiz == ctl {
			a.wiz = nil
		}
		a.tutorialCheck()
	})
	show()
	d.Resize(fyne.NewSize(720, 560))
	d.Show()
	a.wiz = ctl
	a.tutorialCheck()
	return ctl
}

// ------------------------------------------------------------------ passi

func (a *App) wizName(n *engine.Node) wizStep {
	return wizStep{title: i18n.T("gui.wizard.name_step"), build: func(func()) []fyne.CanvasObject {
		sum := widget.NewLabel(summary(n))
		sum.Wrapping = fyne.TextWrapWord
		sum.TextStyle = fyne.TextStyle{Monospace: true}
		out := []fyne.CanvasObject{
			field(i18n.T("common.name"), entry(n.Label, typeName(n.Type), false, func(s string) { n.Label = s }), ""),
			field(i18n.T("gui.wizard.summary"), sum, ""),
		}
		if prev := a.selectedNode(); prev != nil && len(prev.OutPorts()) > 0 && len(n.InPorts()) > 0 {
			out = append(out, help(i18n.T("gui.wizard.link", nodeTitle(prev))))
		}
		return out
	}}
}

func (a *App) wizInput(n *engine.Node) []wizStep {
	descs := map[string]string{
		engine.SourceFile:    i18n.T("gui.wizard.src_file"),
		engine.SourceText:    i18n.T("gui.wizard.src_text"),
		engine.SourceCommand: i18n.T("gui.wizard.src_command"),
		engine.SourceStream:  i18n.T("gui.wizard.src_stream"),
	}
	n.Source = engine.SourceFile
	n.Text = ""
	return []wizStep{
		{title: i18n.T("gui.input.source"), build: func(func()) []fyne.CanvasObject {
			return []fyne.CanvasObject{radioChoice(sourceOpts(), descs, sourceOf(n), func(v string) {
				n.Source = v
				if v == engine.SourceText && n.Text == "" {
					n.Text = i18n.T("gui.sample.text")
				}
			})}
		}},
		{title: i18n.T("gui.wizard.details"), build: func(func()) []fyne.CanvasObject {
			out := a.inputSourceFields(n, noop, a.programEntry(n, "journalctl"))
			if n.Source == engine.SourceCommand || n.Source == engine.SourceStream {
				out = append(out, a.tryButton(n))
			}
			return out
		}, check: func() string {
			switch n.Source {
			case engine.SourceCommand:
				if strings.TrimSpace(n.Program) == "" {
					return i18n.T("gui.wizard.need_program")
				}
			case engine.SourceFile, engine.SourceStream:
				if strings.TrimSpace(n.Path) == "" {
					return i18n.T("gui.wizard.need_path")
				}
			}
			return ""
		}},
	}
}

// tryButton prova il nodo da solo (anteprima con i limiti del campione).
func (a *App) tryButton(n *engine.Node) fyne.CanvasObject {
	out := widget.NewLabel("")
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapBreak
	btn := tipButton(i18n.T("gui.wizard.try"), i18n.T("gui.wizard.try_tip"), nil)
	btn.OnTapped = func() {
		out.SetText(i18n.T("gui.wizard.trying"))
		c := clone(n)
		c.ID = "try"
		p := &engine.Pipeline{Version: 1, Dir: a.p.Dir, Vars: a.p.Vars, Settings: &engine.Settings{SampleLines: 20, SampleKB: 8, Timeout: 3}, Nodes: []*engine.Node{c}}
		a.bg.Add(1)
		go func() {
			defer a.bg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			outs, err := engine.Run(ctx, p, engine.Options{Mode: engine.ModeSample}, nil)
			text := ""
			switch {
			case err != nil:
				text = err.Error()
			case outs["try"] == nil:
				text = "?"
			default:
				r := outs["try"].Result
				text = r.Message
				if r.Out != nil && r.Out.Text != "" {
					text += "\n" + r.Out.Text
				}
				if r.Status == engine.StError && r.Err != nil && r.Err.Text != "" {
					text += "\n" + r.Err.Text
				}
			}
			if len(text) > 2000 {
				text = text[:2000] + "…"
			}
			fyne.Do(func() { out.SetText(text) })
		}()
	}
	return container.NewVBox(container.NewHBox(btn), out)
}

func (a *App) wizCommand(n *engine.Node) []wizStep {
	n.Program = ""
	return []wizStep{
		{title: i18n.T("gui.wizard.program"), build: func(func()) []fyne.CanvasObject {
			args := a.argsEntry(n)
			test := tipButton(i18n.T("gui.regex.test"), i18n.T("gui.regex.test_cmd_tip"), func() { a.commandRegexTester(n, args) })
			return []fyne.CanvasObject{
				field(i18n.T("gui.field.program"), a.programEntry(n, i18n.T("gui.cmd.program_ph")), i18n.T("gui.cmd.program_help")),
				field(i18n.T("gui.field.args"), container.NewBorder(nil, nil, nil, test, args), i18n.T("gui.cmd.args_help")),
				help(i18n.T("gui.wizard.command_hint")),
			}
		}, check: func() string {
			if strings.TrimSpace(n.Program) == "" {
				return i18n.T("gui.wizard.need_program")
			}
			return ""
		}},
		{title: i18n.T("gui.wizard.io"), build: func(func()) []fyne.CanvasObject {
			return []fyne.CanvasObject{
				field(i18n.T("gui.field.input"), radioChoice([]opt{{"stdin", "stdin"}, {"file", i18n.T("gui.io.file_in")}, {"none", i18n.T("common.none")}},
					map[string]string{"stdin": i18n.T("gui.wizard.in_stdin"), "file": i18n.T("gui.wizard.in_file"), "none": i18n.T("gui.wizard.in_none")}, n.Input,
					func(v string) { n.Input = v }), ""),
				field(i18n.T("gui.field.output"), choice([]opt{{"stdout", "stdout"}, {"file", i18n.T("gui.io.file_out")}}, n.Output, func(v string) { n.Output = v }), i18n.T("gui.wizard.out_help")),
				field(i18n.T("gui.field.ok_codes"), okCodesEntry(n, noop), i18n.T("gui.wizard.ok_help")),
			}
		}},
	}
}

// commandRegexTester prova l'espressione di grep/egrep/sed del nodo Comando.
func (a *App) commandRegexTester(n *engine.Node, args *widget.Entry) {
	flavor, idx := flavorGrepG, -1
	ic := false
	skip := false
	for i, s := range n.Args {
		if skip { // valore di un'opzione (-A 2, -m 5, -e espressione…)
			skip = false
			if n.Args[i-1] == "-e" || n.Args[i-1] == "--regexp" {
				idx = i
			}
			continue
		}
		switch s {
		case "-A", "-B", "-C", "-m", "-e", "-f", "--regexp", "--file", "--max-count":
			skip = true
			continue
		}
		switch {
		case s == "-E" || s == "--extended-regexp" || strings.HasPrefix(s, "-") && !strings.HasPrefix(s, "--") && strings.Contains(s, "E"):
			flavor = flavorGrepE
		case s == "-P" || s == "--perl-regexp":
			flavor = flavorGrepP
		case s == "-i" || s == "--ignore-case":
			ic = true
		case !strings.HasPrefix(s, "-") && idx < 0:
			idx = i
		}
	}
	base := n.Program[strings.LastIndexAny(n.Program, `/\`)+1:]
	if base == "egrep" {
		flavor = flavorGrepE
	}
	pat := ""
	if idx >= 0 {
		pat = n.Args[idx]
	}
	if base == "sed" {
		// s/espressione/…/: si prova la parte cercata
		flavor = flavorGrepG
		if strings.HasPrefix(pat, "s") && len(pat) > 2 {
			sep := pat[1:2]
			if parts := strings.Split(pat[2:], sep); len(parts) > 1 {
				pat = parts[0]
			}
		}
		for _, s := range n.Args {
			if s == "-E" || s == "-r" {
				flavor = flavorGrepE
			}
		}
	}
	a.regexTester(regexTest{pattern: pat, flavor: flavor, ignoreCase: ic, sample: a.inputSample(a.selectedNode()),
		apply: func(p string, _ bool) {
			if base == "sed" || idx < 0 {
				return // per sed l'espressione si copia a mano nel comando s///
			}
			n.Args[idx] = p
			args.SetText(engine.JoinArgs(n.Args))
		}})
}

func (a *App) wizScript(n *engine.Node) []wizStep {
	return []wizStep{
		{title: i18n.T("gui.field.language"), build: func(func()) []fyne.CanvasObject {
			return []fyne.CanvasObject{choice(langOpts(), n.Lang, func(v string) {
				n.Lang = v
				n.Code = scriptTemplate(v)
			}), help(i18n.T("gui.wizard.script_hint"))}
		}},
		{title: i18n.T("gui.field.code"), build: func(func()) []fyne.CanvasObject {
			out := []fyne.CanvasObject{}
			if n.Lang == "custom" {
				out = append(out, field(i18n.T("gui.field.interpreter"), entry(n.Interpreter, i18n.T("gui.field.interpreter_ph"), true, func(s string) { n.Interpreter = s }), ""))
			}
			return append(out,
				field(i18n.T("gui.field.code"), codeEntry(n.Code, 12, func(s string) { n.Code = s }), i18n.T("gui.script.code_help")),
				field(i18n.T("gui.field.args"), a.argsEntry(n), ""))
		}},
	}
}

func scriptTemplate(lang string) string {
	if s := i18n.T("gui.wizard.tpl." + lang); !strings.HasPrefix(s, "gui.wizard.tpl.") {
		return s
	}
	return i18n.T("gui.script.default_code")
}

func (a *App) wizCondition(n *engine.Node) []wizStep {
	descs := map[string]string{
		"regex": i18n.T("gui.wizard.cond_regex"), "exitcode": i18n.T("gui.wizard.cond_exitcode"),
		"lines": i18n.T("gui.wizard.cond_lines"), "empty": i18n.T("gui.wizard.cond_empty"), "command": i18n.T("gui.wizard.cond_command"),
	}
	opts := []opt{{"regex", i18n.T("gui.cond.regex")}, {"exitcode", i18n.T("gui.cond.exitcode")}, {"lines", i18n.T("gui.cond.lines")},
		{"empty", i18n.T("gui.cond.empty")}, {"command", i18n.T("gui.cond.command")}}
	return []wizStep{
		{title: i18n.T("gui.cond.test"), build: func(func()) []fyne.CanvasObject {
			return []fyne.CanvasObject{radioChoice(opts, descs, testOf(n), func(v string) { n.Test = v })}
		}},
		{title: i18n.T("gui.wizard.details"), build: func(func()) []fyne.CanvasObject {
			switch testOf(n) {
			case "regex":
				re := entry(n.Pattern, "ERROR|FATAL", true, func(s string) { n.Pattern = s })
				test := tipButton(i18n.T("gui.regex.test"), i18n.T("gui.regex.test_tip"), func() {
					a.regexTester(regexTest{pattern: n.Pattern, flavor: flavorRE2, sample: a.inputSample(a.selectedNode()),
						apply: func(p string, ic bool) {
							if ic && !strings.HasPrefix(p, "(?i)") {
								p = "(?i)" + p
							}
							n.Pattern = p
							re.SetText(p)
						}})
				})
				return []fyne.CanvasObject{field(i18n.T("gui.cond.expression"), container.NewBorder(nil, nil, nil, test, re), i18n.T("gui.cond.regex_help"))}
			case "exitcode", "lines":
				return []fyne.CanvasObject{row(
					field(i18n.T("gui.cond.operator"), choice([]opt{{"=", "="}, {"!=", "≠"}, {"<", "<"}, {"<=", "≤"}, {">", ">"}, {">=", "≥"}}, n.Op, func(v string) { n.Op = v }), ""),
					field(i18n.T("gui.cond.value"), entry(n.Value, i18n.T("gui.cond.value_ph"), true, func(s string) { n.Value = s }), ""))}
			case "command":
				return []fyne.CanvasObject{
					field(i18n.T("gui.field.program"), a.programEntry(n, "jq"), ""),
					field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.cond.command_help"))}
			}
			return []fyne.CanvasObject{help(i18n.T("gui.wizard.cond_empty"))}
		}, check: func() string {
			if testOf(n) == "regex" && n.Pattern == "" {
				return i18n.T("gui.wizard.need_regex")
			}
			return ""
		}},
	}
}

func (a *App) wizMerge(n *engine.Node) []wizStep {
	return []wizStep{{title: i18n.T("gui.merge.mode"), build: func(func()) []fyne.CanvasObject {
		return []fyne.CanvasObject{
			radioChoice(mergeModes(),
				map[string]string{"first": i18n.T("gui.wizard.merge_first"), "concat": i18n.T("gui.wizard.merge_concat"), engine.MergeLines: i18n.T("gui.wizard.merge_lines")},
				n.Mode, func(v string) { n.Mode = v }),
			field(i18n.T("gui.merge.sep"), entry(n.JoinSep, `\t`, true, func(s string) { n.JoinSep = s }), i18n.T("gui.merge.sep_help")),
			field(i18n.T("gui.field.inputs"), numEntry(float64(n.Inputs), "2", func(v float64, _ bool) { n.Inputs = clampInt(int(v), 2, 8) }), ""),
			help(i18n.T("gui.wizard.merge_logic_hint")),
		}
	}}}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) wizLogic(n *engine.Node) []wizStep {
	descs := map[string]string{
		engine.LogicUnion: i18n.T("gui.logic.union_desc"), engine.LogicIntersect: i18n.T("gui.logic.intersect_desc"),
		engine.LogicDiff: i18n.T("gui.logic.diff_desc"), engine.LogicXor: i18n.T("gui.logic.xor_desc"), engine.LogicAtLeast: i18n.T("gui.logic.atleast_desc"),
	}
	return []wizStep{
		{title: i18n.T("gui.logic.op"), build: func(func()) []fyne.CanvasObject {
			return []fyne.CanvasObject{radioChoice(logicOpOpts(), descs, logicOpOf(n), func(v string) { n.LogicOp = v })}
		}},
		{title: i18n.T("gui.logic.key"), build: func(rebuild func()) []fyne.CanvasObject {
			fields := a.logicFields(n, noop, rebuild)
			return append(fields[2:], help(i18n.T("gui.logic.example")))
		}, check: func() string {
			c := clone(n)
			c.ID, c.Type = "check", engine.TypeLogic
			if _, err := (&engine.Pipeline{Nodes: []*engine.Node{c}}).Validate(); err != nil {
				return err.Error()
			}
			return ""
		}},
		{title: i18n.T("gui.wizard.inputs"), build: func(rebuild func()) []fyne.CanvasObject {
			return a.logicFields(n, noop, rebuild)[1:2]
		}},
	}
}

func (a *App) wizOutput(n *engine.Node) []wizStep {
	return []wizStep{{title: i18n.T("gui.output.dest"), build: func(func()) []fyne.CanvasObject {
		return []fyne.CanvasObject{
			field(i18n.T("gui.output.dest"), entry(n.Path, "{dir}/risultato.txt", true, func(s string) { n.Path = s }), i18n.T("gui.output.dest_help")),
			help(i18n.T("gui.wizard.output_hint")),
		}
	}, check: func() string {
		if strings.TrimSpace(n.Path) == "" {
			return i18n.T("gui.wizard.need_path")
		}
		return ""
	}}}
}

func (a *App) wizForEach(n *engine.Node) []wizStep {
	return []wizStep{
		{title: i18n.T("gui.foreach.items"), build: func(rebuild func()) []fyne.CanvasObject {
			out := []fyne.CanvasObject{radioChoice([]opt{{"lines", i18n.T("gui.foreach.lines")}, {"blocks", i18n.T("gui.foreach.blocks")}, {"files", i18n.T("gui.foreach.files")},
				{engine.SplitSamplesheet, i18n.T("gui.foreach.samplesheet")}, {engine.SplitGroups, i18n.T("gui.foreach.groups")}},
				map[string]string{"lines": i18n.T("gui.wizard.each_lines"), "blocks": i18n.T("gui.wizard.each_blocks"), "files": i18n.T("gui.wizard.each_files"),
					engine.SplitSamplesheet: i18n.T("gui.wizard.each_sample"), engine.SplitGroups: i18n.T("gui.wizard.each_group")},
				splitOf(n), func(v string) {
					if v != n.Split {
						n.Split = v
						rebuild()
					}
				})}
			switch n.Split {
			case "files":
				out = append(out, field(i18n.T("gui.foreach.glob"), entry(n.Glob, "{dir}/*.log", true, func(s string) { n.Glob = s }), i18n.T("gui.foreach.glob_help")))
			case engine.SplitGroups:
				out = append(out, a.keyFields(n, func() {}, rebuild, false)...)
			}
			return out
		}},
		{title: i18n.T("gui.foreach.body"), build: func(rebuild func()) []fyne.CanvasObject {
			out := []fyne.CanvasObject{choice([]opt{{"command", i18n.T("gui.foreach.body_command")}, {"script", "script"}, {"pipeline", i18n.T("gui.foreach.body_sub")}}, bodyOf(n),
				func(v string) { n.Body = v; rebuild() })}
			switch bodyOf(n) {
			case "script":
				out = append(out, choice(langOpts(), n.Lang, func(v string) { n.Lang = v }),
					field(i18n.T("gui.field.code"), codeEntry(n.Code, 8, func(s string) { n.Code = s }), i18n.T("gui.foreach.code_help")))
			case "pipeline":
				out = append(out, a.pipelineField(n))
			default:
				out = append(out, field(i18n.T("gui.field.program"), a.programEntry(n, i18n.T("gui.foreach.program_ph")), ""),
					field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.foreach.args_help")))
			}
			out = append(out, field(i18n.T("gui.field.parallel"), numEntry(float64(n.Workers), "1", func(v float64, _ bool) { n.Workers = clampInt(int(v), 1, 32) }), ""))
			return out
		}},
	}
}

func (a *App) wizSub(n *engine.Node) []wizStep {
	return []wizStep{{title: i18n.T("gui.sub.pipeline"), build: func(func()) []fyne.CanvasObject {
		return []fyne.CanvasObject{
			a.pipelineField(n),
			field(i18n.T("gui.sub.output_node"), entry(n.OutputNode, i18n.T("gui.sub.output_node_ph"), true, func(s string) { n.OutputNode = s }), ""),
		}
	}, check: func() string {
		if strings.TrimSpace(n.Pipeline) == "" {
			return i18n.T("gui.wizard.need_pipeline")
		}
		return ""
	}}}
}

// wizardSetting: attiva o disattiva i wizard dei nodi (impostazione dell'utente).
func (a *App) wizardSetting(box *fyne.Container) {
	c := tipCheck(i18n.T("gui.wizard.setting"), i18n.T("gui.wizard.setting_tip"), nil)
	c.SetChecked(a.wizardsEnabled())
	c.OnChanged = func(on bool) { a.app.Preferences().SetBool(prefWizard, on) }
	box.Add(c)
}
