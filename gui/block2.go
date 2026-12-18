//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Blocco 2: Per ogni, Sotto-pipeline, import di one-liner, modelli di nodo.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// ------------------------------------------------------------------ ispettori

func setVarsText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var lines []string
	for _, k := range keys {
		lines = append(lines, k+"="+m[k])
	}
	return strings.Join(lines, "\n")
}

func (a *App) setVarsField(n *engine.Node) fyne.CanvasObject {
	e := codeEntry(setVarsText(n.SetVars), 3, func(s string) {
		m := map[string]string{}
		for _, l := range strings.Split(s, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok && varName.MatchString(strings.TrimSpace(k)) {
				m[strings.TrimSpace(k)] = v
			}
		}
		if len(m) == 0 {
			m = nil
		}
		n.SetVars = m
		a.onEdit(true)
	})
	return field(i18n.T("gui.sub.setvars"), e, i18n.T("gui.sub.setvars_help"))
}

func (a *App) forEachInspector(box *fyne.Container, n *engine.Node) {
	box.Add(field(i18n.T("gui.foreach.items"), choice([]opt{{"lines", i18n.T("gui.foreach.lines")}, {"blocks", i18n.T("gui.foreach.blocks")},
		{"files", i18n.T("gui.foreach.files")}, {engine.SplitSamplesheet, i18n.T("gui.foreach.samplesheet")}, {engine.SplitGroups, i18n.T("gui.foreach.groups")}},
		splitOf(n), func(v string) { n.Split = v; a.renderInspector(); a.onEdit(true) }), i18n.T("gui.foreach.items_help")))
	switch n.Split {
	case "files":
		box.Add(field(i18n.T("gui.foreach.glob"), entry(n.Glob, "{dir}/*.log", true, func(s string) { n.Glob = s; a.onEdit(true) }),
			i18n.T("gui.foreach.glob_help")))
	case engine.SplitGroups:
		for _, o := range a.keyFields(n, func() { a.onEdit(true) }, a.renderInspector, false) {
			box.Add(o)
		}
	}
	box.Add(field(i18n.T("gui.foreach.body"), choice([]opt{{"command", i18n.T("gui.foreach.body_command")}, {"script", "script"}, {"pipeline", i18n.T("gui.foreach.body_sub")}}, bodyOf(n),
		func(v string) { n.Body = v; a.renderInspector(); a.onEdit(true) }), ""))
	switch bodyOf(n) {
	case "script":
		box.Add(field(i18n.T("gui.field.language"), choice(langOpts(), n.Lang, func(v string) { n.Lang = v; a.renderInspector(); a.onEdit(true) }), ""))
		if n.Lang == "custom" || n.Interpreter != "" {
			box.Add(field(i18n.T("gui.field.interpreter"), entry(n.Interpreter, i18n.T("gui.field.interpreter_ph"), true, func(s string) { n.Interpreter = s; a.onEdit(true) }), ""))
		}
		box.Add(field(i18n.T("gui.field.code"), codeEntry(n.Code, 10, func(s string) { n.Code = s; a.onEdit(true) }),
			i18n.T("gui.foreach.code_help")))
		box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.foreach.script_args_help")))
	case "pipeline":
		a.subFields(box, n)
	default:
		box.Add(field(i18n.T("gui.field.program"), a.programEntry(n, i18n.T("gui.foreach.program_ph")), ""))
		box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.foreach.args_help")))
	}
	if bodyOf(n) != "pipeline" {
		a.condaFields(box, n)
		a.coreFields(box, n, false)
		for _, o := range a.ioFieldsOpt(n, false) {
			box.Add(o)
		}
		if a.p.Settings != nil && a.p.Settings.Cluster != "" && !n.Local {
			box.Add(field(i18n.T("gui.foreach.batch"), numEntry(float64(n.Batch), "1", func(v float64, _ bool) {
				n.Batch = clampInt(int(v), 0, engine.MaxBatch)
				a.onEdit(true)
			}), i18n.T("gui.foreach.batch_help")))
			arr := tipCheck(i18n.T("gui.foreach.array"), i18n.T("gui.foreach.array_help"), nil)
			arr.SetChecked(n.Array)
			arr.OnChanged = func(b bool) { n.Array = b; a.onEdit(true) }
			box.Add(arr)
		}
	} else {
		box.Add(row(field(i18n.T("gui.field.parallel"), numEntry(float64(n.Workers), "1", func(v float64, _ bool) { n.Workers = int(v); a.onEdit(true) }), i18n.T("gui.foreach.concat_help")), widget.NewLabel("")))
	}
}

func splitOf(n *engine.Node) string {
	if n.Split == "" {
		return "lines"
	}
	return n.Split
}

func bodyOf(n *engine.Node) string {
	if n.Body == "" {
		return "command"
	}
	return n.Body
}

func (a *App) subInspector(box *fyne.Container, n *engine.Node) {
	a.subFields(box, n)
	box.Add(field(i18n.T("gui.sub.output_node"), entry(n.OutputNode, i18n.T("gui.sub.output_node_ph"), true, func(s string) { n.OutputNode = s; a.onEdit(true) }), ""))
	if n.Pipeline != "" {
		box.Add(tipButton(i18n.T("common.open"), i18n.T("gui.sub.open"), func() {
			path, _, _, err := a.subTarget(n)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			if path == "" {
				path = n.Pipeline
				if !filepath.IsAbs(path) {
					path = filepath.Join(a.p.Dir, path)
				}
			}
			a.openGuarded(path)
		}))
	}
}

// openGuarded apre un file chiedendo conferma se ci sono modifiche non salvate.
func (a *App) openGuarded(path string) {
	if !a.dirty {
		a.openPath(path)
		return
	}
	dialog.ShowConfirm(i18n.T("common.open"), i18n.T("gui.unsaved.lost"), func(ok bool) {
		if ok {
			a.openPath(path)
		}
	}, a.win)
}

// ------------------------------------------------------------------ import

func (a *App) importDialog() {
	e := widget.NewMultiLineEntry()
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.SetPlaceHolder(i18n.T("gui.import.placeholder"))
	e.SetMinRowsVisible(4)
	prev := a.selectedNode()
	link := widget.NewCheck(i18n.T("gui.import.link_selected"), nil)
	if prev != nil && len(prev.OutPorts()) > 0 {
		link.SetText(i18n.T("gui.import.link_to") + nodeTitle(prev) + "»")
		link.SetChecked(true)
	} else {
		link.Disable()
	}
	info := help(i18n.T("gui.import.help1") +
		i18n.T("gui.import.help2"))
	d := dialog.NewCustomConfirm(i18n.T("gui.import.title"), i18n.T("gui.toolbar.import"), i18n.T("common.cancel"),
		container.NewVBox(e, link, info), func(ok bool) {
			defer a.dlgClosed("import")
			if ok {
				a.importLine(e.Text, link.Checked && prev != nil, prev)
			}
		}, a.win)
	a.tutEntry("import.line", e)
	d.Resize(fyne.NewSize(760, 320))
	d.Show()
	a.win.Canvas().Focus(e)
	a.dlgOpened("import")
}

func (a *App) importLine(line string, linkPrev bool, prev *engine.Node) {
	x, y := 40.0, 60.0
	if linkPrev && prev != nil {
		x, y = prev.Pos[0]+nodeW+70, prev.Pos[1]
	} else {
		s := a.graph.Size()
		cx, cy := a.graph.toWorld(fyne.NewPos(s.Width/4, s.Height/2))
		x, y = float64(cx), float64(cy)
	}
	frag, err := engine.ImportShell(line, "imp", x, y, linkPrev)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	ren := a.p.Merge(frag)
	if linkPrev && prev != nil && len(frag.Nodes) > 0 {
		first := a.p.NodeByID(ren[frag.Nodes[0].ID])
		if len(first.InPorts()) > 0 {
			a.p.Edges = append(a.p.Edges, engine.Edge{From: prev.ID + "." + prev.OutPorts()[0], To: first.ID + "." + first.InPorts()[0]})
		}
	}
	last := ren[frag.Nodes[len(frag.Nodes)-1].ID]
	a.setStatus(fmt.Sprintf(i18n.T("gui.status.imported"), len(frag.Nodes)))
	a.selectNode(last)
	a.afterGraphChange()
}

// ------------------------------------------------------------------ modelli

func (a *App) renderTemplates(q string) {
	a.tplBox.RemoveAll()
	q = strings.ToLower(strings.TrimSpace(q))
	cat := ""
	shown := 0
	for _, t := range engine.LoadTemplates() {
		t := t
		hay := strings.ToLower(t.Name + " " + t.Desc + " " + t.Category + " " + t.Node.Program)
		if q != "" && !strings.Contains(hay, q) {
			continue
		}
		if q == "" && shown >= 12 && !t.User {
			continue
		}
		if t.Category != cat {
			cat = t.Category
			a.tplBox.Add(styledText(strings.ToUpper(cat), 10, colFaint, fyne.TextStyle{Bold: true}))
		}
		b := tipButton(t.Name, t.Desc, func() {
			n := t.Node
			c := clone(&n)
			if c.Label == "" {
				c.Label = t.Name
			}
			a.placeNode(c)
		})
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		a.tplBox.Add(b)
		shown++
	}
	// moduli della libreria: l'ultima versione di ciascuno, con vincolo ^
	seenMod := map[string]bool{}
	headed := false
	modDir := ""
	if a.p != nil {
		modDir = a.p.Dir
	}
	for _, m := range engine.ListModules(modDir) {
		m := m
		if seenMod[m.Name] {
			continue
		}
		seenMod[m.Name] = true
		hay := strings.ToLower(m.Name + " " + m.Title + " " + m.Description)
		if q != "" && !strings.Contains(hay, q) {
			continue
		}
		if !headed {
			a.tplBox.Add(styledText(strings.ToUpper(i18n.T("gui.module.category")), 10, colFaint, fyne.TextStyle{Bold: true}))
			headed = true
		}
		tip := m.Name + " " + m.Version
		if m.Description != "" {
			tip += " — " + m.Description
		}
		b := tipButton("▣ "+m.Name+" "+m.Version, tip, func() {
			label := m.Title
			if label == "" {
				label = m.Name
			}
			a.placeNode(&engine.Node{Type: engine.TypeSub, Label: label, Pipeline: engine.ModulePrefix + m.Name + "@^" + m.Version})
		})
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		a.tplBox.Add(b)
		shown++
	}
	if shown == 0 {
		a.tplBox.Add(help(i18n.T("gui.templates.none")))
	} else if q == "" {
		a.tplBox.Add(help(i18n.T("gui.templates.hint")))
	}
	a.refreshLeft()
}

func (a *App) saveTemplate(n *engine.Node) {
	name := widget.NewEntry()
	name.SetText(nodeTitle(n))
	desc := widget.NewEntry()
	desc.SetText(summary(n))
	dialog.ShowForm(i18n.T("gui.templates.save_title"), i18n.T("common.save"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("common.name"), name), widget.NewFormItem(i18n.T("common.description"), desc),
	}, func(ok bool) {
		if !ok || strings.TrimSpace(name.Text) == "" {
			return
		}
		path, err := engine.SaveTemplate(strings.TrimSpace(name.Text), desc.Text, n)
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.setStatus(i18n.T("gui.status.template_saved") + path)
		a.renderTemplates("")
	}, a.win)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
