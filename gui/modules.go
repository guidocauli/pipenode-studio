//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Moduli: scelta di un modulo della libreria per un nodo Sotto-pipeline,
// parametri tipizzati della sotto-pipeline, pubblicazione come modulo.
package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// subTarget risolve la sotto-pipeline del nodo: file, pipeline caricata e
// descrizione (o errore) da mostrare sotto il campo.
func (a *App) subTarget(n *engine.Node) (string, *engine.Pipeline, string, error) {
	if strings.TrimSpace(n.Pipeline) == "" || strings.Contains(n.Pipeline, "{var:") {
		return "", nil, "", nil
	}
	path, err := engine.ResolveSub(strings.ReplaceAll(n.Pipeline, "{dir}", a.p.Dir), a.p.Dir)
	if err != nil {
		return "", nil, "", err
	}
	sub, err := engine.Load(path)
	if err != nil {
		return "", nil, "", err
	}
	desc := ""
	if engine.IsModuleRef(n.Pipeline) {
		desc = fmt.Sprintf(i18n.T("gui.module.resolved"), engine.ParseSubRef(n.Pipeline).Target, sub.ModVersion)
	} else if sub.ModVersion != "" {
		desc = fmt.Sprintf(i18n.T("gui.module.file_version"), sub.ModVersion)
	}
	if sub.Description != "" {
		desc += " — " + sub.Description
	}
	return path, sub, desc, nil
}

// subFields: riferimento alla sotto-pipeline (file o modulo) e parametri.
func (a *App) subFields(box *fyne.Container, n *engine.Node) {
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	params := container.NewVBox()
	refresh := func() {
		_, sub, desc, err := a.subTarget(n)
		switch {
		case err != nil:
			status.Importance = widget.DangerImportance
			status.SetText(err.Error())
			status.Show()
		case desc != "":
			status.Importance = widget.LowImportance
			status.SetText(desc)
			status.Show()
		default:
			status.Hide()
		}
		params.RemoveAll()
		a.subParams(params, n, sub)
		params.Refresh()
	}
	pathE := entry(n.Pipeline, "altra.pipe.yaml  ·  module:nome@^1.0", true, nil)
	pathE.OnChanged = func(s string) {
		n.Pipeline = s
		a.onEdit(true)
		refresh()
	}
	browse := tipButton(i18n.T("common.browse"), i18n.T("gui.tip.browse"), func() {
		a.pickFile(pickOpts{Title: i18n.T("common.open"), Mode: pickOpen, Filters: yamlFilters(), Dir: a.p.Dir, OnPick: func(paths []string) {
			path := paths[0]
			if rel, err := filepath.Rel(a.p.Dir, path); err == nil && !strings.HasPrefix(rel, "..") {
				path = rel
			}
			pathE.SetText(path)
		}})
	})
	mods := tipButton(i18n.T("gui.module.pick"), i18n.T("gui.module.pick_tip"), func() {
		a.moduleDialog(func(ref string) { pathE.SetText(ref) })
	})
	box.Add(field(i18n.T("gui.sub.pipeline"), container.NewVBox(pathE, container.NewGridWithColumns(2, mods, browse)),
		i18n.T("gui.sub.pipeline_help")))
	box.Add(status)
	box.Add(params)
	refresh()
}

// pipelineField: riferimento e parametri della sotto-pipeline in un blocco
// (per le procedure guidate).
func (a *App) pipelineField(n *engine.Node) fyne.CanvasObject {
	box := container.NewVBox()
	a.subFields(box, n)
	return box
}

// subParams mostra i parametri della sotto-pipeline con un controllo per
// tipo; un valore vuoto lascia il default. Senza parametri dichiarati resta
// il campo nome=valore.
func (a *App) subParams(box *fyne.Container, n *engine.Node, sub *engine.Pipeline) {
	if sub == nil || len(sub.Vars) == 0 {
		box.Add(a.setVarsField(n))
		return
	}
	box.Add(fieldLabel(i18n.T("gui.module.params")))
	set := func(name, val string) {
		if val == "" {
			delete(n.SetVars, name)
			if len(n.SetVars) == 0 {
				n.SetVars = nil
			}
		} else {
			if n.SetVars == nil {
				n.SetVars = map[string]string{}
			}
			n.SetVars[name] = val
		}
		a.onEdit(true)
	}
	for i := range sub.Vars {
		v := sub.Vars[i]
		if v.Secret {
			continue
		}
		cur := n.SetVars[v.Name]
		bad := widget.NewLabel("")
		bad.Importance = widget.DangerImportance
		bad.Wrapping = fyne.TextWrapWord
		bad.Hide()
		check := func(val string) {
			x := v
			if val == "" {
				val = x.Value
			}
			if strings.Contains(val, "{") { // contiene segnaposto: si controlla al run
				bad.Hide()
				return
			}
			if err := x.CheckValue(val); err != nil {
				bad.SetText(err.Error())
				bad.Show()
			} else {
				bad.Hide()
			}
		}
		var ctl fyne.CanvasObject
		def := v.Value
		switch v.Kind() {
		case engine.VarBool:
			opts := []string{i18n.T("gui.module.default") + " (" + def + ")", "true", "false"}
			s := widget.NewSelect(opts, nil)
			s.SetSelectedIndex(max(indexOf(opts, cur), 0))
			s.OnChanged = func(o string) {
				if s.SelectedIndex() == 0 {
					o = ""
				}
				set(v.Name, o)
				check(o)
			}
			ctl = s
		case engine.VarChoice:
			opts := append([]string{i18n.T("gui.module.default") + " (" + def + ")"}, v.Choices...)
			s := widget.NewSelect(opts, nil)
			s.SetSelectedIndex(max(indexOf(opts, cur), 0))
			s.OnChanged = func(o string) {
				if s.SelectedIndex() == 0 {
					o = ""
				}
				set(v.Name, o)
				check(o)
			}
			ctl = s
		default:
			e := entry(cur, def, true, nil)
			e.OnChanged = func(t string) { set(v.Name, t); check(t) }
			ctl = e
		}
		label := v.Name
		if v.Required {
			label += " *"
		}
		info := i18n.T("gui.vars.type." + v.Kind())
		if v.Desc != "" {
			info += " — " + v.Desc
		}
		box.Add(field(label, ctl, info))
		box.Add(bad)
		check(cur)
	}
	// valori passati a nomi che la sotto-pipeline non dichiara
	var extra []string
	for k := range n.SetVars {
		if sub.VarByName(k) == nil {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		l := widget.NewLabel(fmt.Sprintf(i18n.T("gui.module.extra"), strings.Join(extra, ", ")))
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.WarningImportance
		box.Add(l)
		box.Add(tipButton(i18n.T("gui.module.extra_remove"), i18n.T("gui.module.extra_remove"), func() {
			for _, k := range extra {
				delete(n.SetVars, k)
			}
			a.onEdit(true)
			a.renderInspector()
		}))
	}
}

// moduleDialog elenca i moduli della libreria: scelta della versione e del
// vincolo (questa versione, compatibili, sempre l'ultima).
func (a *App) moduleDialog(onPick func(ref string)) {
	mods := engine.ListModules(a.p.Dir)
	if len(mods) == 0 {
		msg := i18n.T("gui.module.none") + "\n\n" + strings.Join(engine.ModuleDirs(a.p.Dir), "\n")
		dialog.ShowInformation(i18n.T("gui.module.title"), msg, a.win)
		return
	}
	var names []string
	byName := map[string][]engine.Module{}
	for _, m := range mods {
		if len(byName[m.Name]) == 0 {
			names = append(names, m.Name)
		}
		byName[m.Name] = append(byName[m.Name], m)
	}
	detail := widget.NewLabel("")
	detail.Wrapping = fyne.TextWrapWord
	verSel := widget.NewSelect(nil, nil)
	modeOpts := []string{i18n.T("gui.module.mode_compatible"), i18n.T("gui.module.mode_exact"), i18n.T("gui.module.mode_latest")}
	mode := widget.NewSelect(modeOpts, nil)
	mode.SetSelectedIndex(0)
	cur := ""
	show := func() {
		ms := byName[cur]
		if len(ms) == 0 {
			return
		}
		m := ms[max(verSel.SelectedIndex(), 0)]
		var b strings.Builder
		fmt.Fprintf(&b, "%s %s — %s\n%s\n", m.Name, m.Version, m.Title, m.Path)
		if m.Description != "" {
			b.WriteString("\n" + m.Description + "\n")
		}
		if len(m.Params) > 0 {
			b.WriteString("\n" + i18n.T("cli.module.params") + "\n")
			for _, v := range m.Params {
				b.WriteString("  " + paramLine(v) + "\n")
			}
		}
		detail.SetText(b.String())
	}
	list := widget.NewList(func() int { return len(names) },
		func() fyne.CanvasObject { return widget.NewLabel("module-name") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			ms := byName[names[i]]
			o.(*widget.Label).SetText(fmt.Sprintf("%s  %s", names[i], ms[0].Version))
		})
	list.OnSelected = func(i widget.ListItemID) {
		cur = names[i]
		var vs []string
		for _, m := range byName[cur] {
			vs = append(vs, m.Version)
		}
		verSel.Options = vs
		verSel.SetSelectedIndex(0)
		show()
	}
	verSel.OnChanged = func(string) { show() }
	right := container.NewBorder(container.NewVBox(
		field(i18n.T("gui.module.version"), verSel, ""),
		field(i18n.T("gui.module.mode"), mode, i18n.T("gui.module.mode_help"))), nil, nil, nil,
		container.NewVScroll(detail))
	split := container.NewHSplit(list, right)
	split.Offset = 0.35
	var d dialog.Dialog
	d = dialog.NewCustomConfirm(i18n.T("gui.module.title"), i18n.T("gui.module.use"), i18n.T("common.cancel"), split, func(ok bool) {
		if !ok || cur == "" {
			return
		}
		m := byName[cur][max(verSel.SelectedIndex(), 0)]
		ref := engine.ModulePrefix + m.Name
		switch mode.SelectedIndex() {
		case 0:
			ref += "@^" + m.Version
		case 1:
			ref += "@" + m.Version
		}
		onPick(ref)
	}, a.win)
	d.Resize(fyne.NewSize(860, 520))
	d.Show()
	list.Select(0)
}

func paramLine(v engine.Var) string {
	s := v.Name + " (" + i18n.T("gui.vars.type."+v.Kind())
	if v.Kind() == engine.VarChoice {
		s += ": " + strings.Join(v.Choices, " | ")
	}
	s += ")"
	if v.Required {
		s += " *"
	}
	if v.Value != "" {
		s += " = " + v.Value
	}
	if v.Desc != "" {
		s += " — " + v.Desc
	}
	return s
}

// moduleSection: versione e descrizione della pipeline, pubblicazione come
// modulo, storia git e confronto (ispettore della pipeline).
func (a *App) moduleSection(box *fyne.Container) {
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.module.section")))
	box.Add(row(
		field(i18n.T("gui.module.version"), entry(a.p.ModVersion, "1.0.0", true, func(s string) { a.p.ModVersion = strings.TrimSpace(s); a.markDirty() }),
			i18n.T("gui.module.version_help")),
		widget.NewLabel("")))
	box.Add(field(i18n.T("gui.vars.desc"), entry(a.p.Description, i18n.T("gui.module.desc_ph"), false, func(s string) { a.p.Description = s; a.markDirty() }), ""))
	pub := tipButton(i18n.T("gui.module.publish"), i18n.T("gui.module.publish_tip"), a.publishDialog)
	cmp := tipButton(i18n.T("gui.diff.compare"), i18n.T("gui.diff.compare_tip"), a.compareDialog)
	gitB := tipButton(i18n.T("gui.git.history"), i18n.T("gui.git.history_tip"), a.gitDialog)
	box.Add(container.NewVBox(pub, container.NewGridWithColumns(2, cmp, gitB)))
	if a.path != "" {
		state := widget.NewLabel("")
		state.Importance = widget.LowImportance
		state.Wrapping = fyne.TextWrapWord
		box.Add(state)
		path := a.path
		var txt string
		a.background(func() {
			st, branch, err := engine.GitStatus(path)
			if err != nil {
				txt = i18n.T("gui.git.not_repo")
				return
			}
			txt = fmt.Sprintf(i18n.T("gui.git.state"), branch)
			if st != "" {
				txt += " · " + i18n.T("eng.git.status."+st)
			}
		}, func() { state.SetText(txt) })
	}
}

// publishDialog pubblica la pipeline salvata come versione di un modulo.
func (a *App) publishDialog() {
	if a.path == "" || a.dirty {
		dialog.ShowInformation(i18n.T("gui.module.publish"), i18n.T("gui.module.save_first"), a.win)
		return
	}
	libs := engine.ModuleDirs(a.p.Dir)
	user := engine.UserModulesDir()
	// prima la libreria personale, poi le altre esistenti
	opts := []string{user}
	for _, l := range libs {
		if l != user {
			if _, err := os.Stat(l); err == nil {
				opts = append(opts, l)
			}
		}
	}
	lib := widget.NewSelect(opts, nil)
	lib.SetSelectedIndex(0)
	name := widget.NewEntry()
	name.SetText(engine.ModuleName(a.p, a.path))
	ver := widget.NewEntry()
	suggest := func() {
		last := engine.LatestModuleVersion(lib.Selected, name.Text)
		switch {
		case last != "":
			ver.SetText(engine.BumpVersion(last, "patch"))
		case a.p.ModVersion != "":
			ver.SetText(a.p.ModVersion)
		default:
			ver.SetText("1.0.0")
		}
	}
	lib.OnChanged = func(string) { suggest() }
	name.OnChanged = func(string) { suggest() }
	suggest()
	help := widget.NewLabel(i18n.T("gui.module.publish_help"))
	help.Wrapping = fyne.TextWrapWord
	help.Importance = widget.LowImportance
	d := dialog.NewForm(i18n.T("gui.module.publish"), i18n.T("gui.module.publish_ok"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("gui.module.lib"), lib),
		widget.NewFormItem(i18n.T("common.name"), name),
		widget.NewFormItem(i18n.T("gui.module.version"), ver),
		widget.NewFormItem("", help),
	}, func(ok bool) {
		if !ok {
			return
		}
		dest, copied, err := engine.PublishModule(a.path, lib.Selected, strings.TrimSpace(name.Text), strings.TrimSpace(ver.Text))
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		msg := fmt.Sprintf(i18n.T("cli.module.published"), name.Text, ver.Text, dest)
		if len(copied) > 0 {
			msg += "\n\n" + i18n.T("gui.module.copied") + "\n  " + strings.Join(copied, "\n  ")
		}
		msg += "\n\n" + fmt.Sprintf(i18n.T("cli.module.use"), engine.ModulePrefix+name.Text+"@"+ver.Text, engine.ModulePrefix+name.Text+"@^"+ver.Text)
		dialog.ShowInformation(i18n.T("gui.module.publish"), msg, a.win)
		a.setStatus(fmt.Sprintf(i18n.T("cli.module.published"), name.Text, ver.Text, dest))
	}, a.win)
	d.Resize(fyne.NewSize(640, 0))
	d.Show()
}
