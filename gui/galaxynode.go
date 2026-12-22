// PipeNode Studio — Guido Cauli
//
// Nodo Galaxy nell'interfaccia: importazione di un workflow (.ga o
// gxformat2, da file o da URL), ispettore con server o Planemo, parametri del
// workflow, verifica sul server, report e cronologia dei run.

package gui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// gxRel scrive il percorso del workflow relativo alla cartella della
// pipeline, quando vi è contenuto.
func (a *App) gxRel(path string) string {
	if a.p.Dir != "" {
		if rel, err := filepath.Rel(a.p.Dir, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// gxSetWorkflow collega il workflow al nodo e aggiorna porte ed etichetta.
func (a *App) gxSetWorkflow(n *engine.Node, path string) error {
	w, err := engine.LoadGalaxyWorkflow(path, a.p.Dir)
	if err != nil {
		return err
	}
	n.GxWorkflow = a.gxRel(path)
	if n.Label == "" || n.Label == engine.TypeGalaxy || n.Label == "Galaxy" {
		n.Label = w.Name
	}
	if engine.SyncGalaxyNode(n, w) {
		a.pruneEdges()
	}
	return nil
}

// gxOpenDialog sceglie un workflow da file o da URL; pick riceve il percorso.
func (a *App) gxOpenDialog(pick func(path string)) {
	u := entry("", i18n.T("gui.gx.url_ph"), true, nil)
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	var d dialog.Dialog
	file := widget.NewButton(i18n.T("gui.gx.from_file"), func() {
		a.pickFile(pickOpts{Title: i18n.T("gui.gx.open_title"), Mode: pickOpen, Dir: a.p.Dir,
			Filters: []pickFilter{{Label: i18n.T("gui.pick.f_galaxy"), Exts: []string{".ga", ".gxwf.yml", ".gxwf.yaml"}}, allFiles()}, OnPick: func(paths []string) {
				p := paths[0]
				d.Hide()
				pick(p)
			}})
	})
	fetch := widget.NewButton(i18n.T("gui.gx.download"), func() {
		if strings.TrimSpace(u.Text) == "" {
			return
		}
		dir := a.p.Dir
		if dir == "" {
			dir = "."
		}
		status.SetText(i18n.T("gui.gx.downloading"))
		var path string
		var err error
		addr := u.Text
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			path, _, err = engine.FetchGalaxyWorkflow(ctx, addr, dir)
		}, func() {
			if err != nil {
				status.SetText(err.Error())
				return
			}
			d.Hide()
			pick(path)
		})
	})
	help := widget.NewLabel(i18n.T("gui.gx.open_help"))
	help.Wrapping = fyne.TextWrapWord
	body := container.NewVBox(help, file, widget.NewSeparator(),
		field(i18n.T("gui.gx.url"), container.NewBorder(nil, nil, nil, fetch, u), i18n.T("gui.gx.url_help")), status)
	d = dialog.NewCustom(i18n.T("gui.gx.open_title"), i18n.T("common.cancel"), body, a.win)
	d.Resize(fyne.NewSize(680, 320))
	d.Show()
}

// wizGalaxy: scelta del workflow e del server.
func (a *App) wizGalaxy(n *engine.Node) []wizStep {
	return []wizStep{{title: i18n.T("gui.gx.workflow"), build: func(rebuild func()) []fyne.CanvasObject {
		info := widget.NewLabel(a.gxInfo(n))
		info.Wrapping = fyne.TextWrapWord
		open := widget.NewButton(i18n.T("gui.gx.open"), func() {
			a.gxOpenDialog(func(path string) {
				if err := a.gxSetWorkflow(n, path); err != nil {
					dialog.ShowError(err, a.win)
					return
				}
				rebuild()
			})
		})
		return []fyne.CanvasObject{open, info, field(i18n.T("gui.gx.engine"), a.gxEngineSelect(n, nil), i18n.T("gui.gx.engine_help"))}
	}, check: func() string {
		if n.GxWorkflow == "" {
			return i18n.T("eng.gx.no_workflow")
		}
		return ""
	}}}
}

func (a *App) gxInfo(n *engine.Node) string {
	if n.GxWorkflow == "" {
		return i18n.T("eng.gx.no_workflow")
	}
	w, err := engine.LoadGalaxyWorkflow(n.GxWorkflow, a.p.Dir)
	if err != nil {
		return err.Error()
	}
	var ins []string
	for i, l := range n.GxInputs {
		port := "in"
		if i > 0 {
			port = fmt.Sprintf("in%d", i+1)
		}
		desc := l
		if x := w.Input(l); x != nil {
			switch {
			case x.Kind == engine.GxInCollection:
				desc += " (" + x.CollectionType + ")"
			case len(x.Formats) > 0:
				desc += " (" + strings.Join(x.Formats, ", ") + ")"
			}
			if x.Optional {
				desc += " " + i18n.T("gui.gx.optional")
			}
		}
		ins = append(ins, port+" → "+desc)
	}
	s := fmt.Sprintf(i18n.T("gui.gx.info"), w.Name, len(w.Steps), len(w.Outputs))
	if len(ins) > 0 {
		s += "\n" + strings.Join(ins, "\n")
	}
	return s
}

// gxEngineSelect: server configurati o Planemo in locale.
func (a *App) gxEngineSelect(n *engine.Node, changed func()) *widget.Select {
	servers := engine.GalaxyServers()
	var opts []string
	byName := map[string]string{}
	for _, s := range servers {
		name := s.Name
		if name == "" {
			name = s.URL
		}
		opts = append(opts, name)
		byName[name] = s.URL
	}
	planemo := i18n.T("gui.gx.planemo")
	opts = append(opts, planemo)
	sel := widget.NewSelect(opts, nil)
	cur := ""
	switch {
	case n.GxEngine == "planemo":
		cur = planemo
	default:
		want := n.GxServer
		if want == "" {
			want = engine.DefaultGalaxyURL
		}
		for name, u := range byName {
			if u == want {
				cur = name
			}
		}
		if cur == "" {
			opts = append([]string{want}, opts...)
			sel.Options = opts
			byName[want] = want
			cur = want
		}
	}
	sel.SetSelected(cur)
	sel.OnChanged = func(s string) {
		if s == planemo {
			n.GxEngine, n.GxServer = "planemo", ""
		} else {
			n.GxEngine = ""
			n.GxServer = byName[s]
			if n.GxServer == engine.DefaultGalaxyURL {
				n.GxServer = ""
			}
		}
		if changed != nil {
			changed()
		}
	}
	return sel
}

func (a *App) galaxyInspector(box *fyne.Container, n *engine.Node) {
	wfEntry := entry(n.GxWorkflow, "workflow.ga", true, nil)
	wfEntry.OnSubmitted = func(s string) {
		if err := a.gxSetWorkflow(n, s); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.renderInspector()
		a.onEdit(false)
	}
	open := tipButton(i18n.T("gui.gx.open"), i18n.T("gui.gx.open_tip"), func() {
		a.gxOpenDialog(func(path string) {
			if err := a.gxSetWorkflow(n, path); err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			a.renderInspector()
			a.onEdit(false)
		})
	})
	box.Add(field(i18n.T("gui.gx.workflow"), container.NewBorder(nil, nil, nil, open, wfEntry), i18n.T("gui.gx.workflow_help")))
	info := widget.NewLabel(a.gxInfo(n))
	info.Wrapping = fyne.TextWrapWord
	box.Add(info)
	w, werr := engine.LoadGalaxyWorkflow(n.GxWorkflow, a.p.Dir)
	if werr == nil {
		probe := &engine.Node{GxInputs: append([]string(nil), n.GxInputs...)}
		if engine.SyncGalaxyNode(probe, w) {
			upd := widget.NewButton(i18n.T("gui.gx.sync"), func() {
				engine.SyncGalaxyNode(n, w)
				a.pruneEdges()
				a.renderInspector()
				a.onEdit(false)
			})
			box.Add(field(i18n.T("eng.gx.inputs_changed"), upd, ""))
		}
	}

	if werr == nil {
		a.gxDataSection(box, n, w)
	}

	box.Add(sectionLabel(i18n.T("gui.gx.sec_run")))
	box.Add(field(i18n.T("gui.gx.engine"), a.gxEngineSelect(n, func() { a.renderInspector(); a.onEdit(false) }), i18n.T("gui.gx.engine_help")))
	if n.GxEngine != "planemo" {
		u, _ := engine.NormalizeGalaxyURL(n.GxServer)
		state := i18n.T("gui.gx.key_missing")
		if engine.GalaxyKey(u) != "" {
			state = i18n.T("gui.gx.key_ok")
		}
		keyBtn := tipButton(i18n.T("gui.gx.key"), i18n.T("gui.gx.key_tip"), func() {
			a.newGalaxyPanel(func() {}).keyDialog(u, func() { a.renderInspector() })
		})
		box.Add(field(state, keyBtn, ""))
		box.Add(field(i18n.T("gui.gx.history"), entry(n.GxHistory, i18n.T("gui.gx.history_ph"), true,
			func(s string) { n.GxHistory = s; a.onEdit(false) }), i18n.T("gui.gx.history_help")))
	}
	check := tipButton(i18n.T("gui.gx.check"), i18n.T("gui.gx.check_tip"), func() { a.gxCheck(n) })
	box.Add(check)

	if werr == nil {
		var params []engine.GxInput
		for _, in := range w.Inputs {
			if in.Kind == engine.GxInParameter {
				params = append(params, in)
			}
		}
		if len(params) > 0 {
			box.Add(sectionLabel(i18n.T("gui.gx.sec_params")))
			for _, in := range params {
				in := in
				set := func(v string) {
					v = strings.TrimSpace(v)
					if n.GxParams == nil {
						n.GxParams = map[string]string{}
					}
					if v == "" {
						delete(n.GxParams, in.Label)
					} else {
						n.GxParams[in.Label] = v
					}
					if len(n.GxParams) == 0 {
						n.GxParams = nil
					}
					a.onEdit(false)
				}
				label := in.Label
				help := in.Annotation
				if r := []rune(label); len(r) > 34 {
					// etichette lunghe (frasi intere nei workflow IWC): per intero nell'aiuto
					label = string(r[:33]) + "…"
					help = strings.TrimSpace(in.Label + "\n" + help)
				}
				if !in.Optional && in.Default == "" {
					label += " *"
				}
				if in.Default != "" {
					help = strings.TrimSpace(help + "\n" + fmt.Sprintf(i18n.T("gui.nf.default"), in.Default))
				}
				if r := engine.GxRange(in); r != "" {
					help = strings.TrimSpace(help + "\n" + i18n.T("gui.gxd.range", r))
				}
				var obj fyne.CanvasObject
				if len(in.Options) > 0 {
					s := widget.NewSelect(append([]string{""}, in.Options...), set)
					s.PlaceHolder = in.Default
					if s.PlaceHolder == "" {
						s.PlaceHolder = "—"
					}
					s.Selected = n.GxParams[in.Label]
					obj = s
				} else if in.ParamType == "boolean" {
					s := widget.NewSelect([]string{"", "true", "false"}, set)
					s.PlaceHolder = in.Default
					if s.PlaceHolder == "" {
						s.PlaceHolder = "—"
					}
					s.Selected = n.GxParams[in.Label]
					obj = s
				} else {
					e := entry(n.GxParams[in.Label], in.Default, true, set)
					e.Validator = func(v string) error {
						if v = strings.TrimSpace(v); v == "" {
							return nil
						}
						if msg := engine.GxParamProblem(in, v); msg != "" {
							return errors.New(msg)
						}
						return nil
					}
					obj = e
				}
				box.Add(field(label+"  ("+in.ParamType+")", obj, help))
			}
		}
	}

	if res, ok := a.results[n.ID]; ok && len(res.Reports) > 0 {
		box.Add(sectionLabel(i18n.T("gui.nf.sec_reports")))
		var btns []fyne.CanvasObject
		for _, k := range []struct{ key, label string }{
			{engine.ReportGxInvocation, i18n.T("gui.gx.rep_invocation")}, {engine.ReportGxHistory, i18n.T("gui.gx.rep_history")},
			{engine.ReportGxReport, i18n.T("gui.gx.rep_report")}, {engine.ReportGxJobs, i18n.T("gui.gx.rep_jobs")},
			{engine.ReportGxCrate, i18n.T("gui.gx.rep_crate")}, {engine.ReportOutdir, i18n.T("gui.nf.rep_outdir")}} {
			v := res.Reports[k.key]
			if v == "" {
				continue
			}
			target := v
			if !strings.Contains(v, "://") {
				target = (&url.URL{Scheme: "file", Path: filepath.ToSlash(v)}).String()
			}
			btns = append(btns, tipButton(k.label, v, func() { a.openURL(target) }))
		}
		box.Add(container.NewVBox(btns...))
		if p := res.Reports[engine.ReportGxJobs]; p != "" {
			if s, err := engine.GxJobsSummaryFile(p); err == nil && s.Total.Jobs > 0 {
				box.Add(sectionLabel(i18n.T("gui.gx.sec_jobs")))
				line := widget.NewLabel(s.Line() + "\n" + i18n.T("gui.gx.jobs_legend"))
				line.Wrapping = fyne.TextWrapWord
				tbl := widget.NewLabel(s.Compact())
				tbl.Wrapping = fyne.TextWrapWord
				box.Add(line)
				box.Add(tbl)
			}
		}
	}
	if h := engine.GxHistory(a.p, n.ID); len(h) > 0 {
		box.Add(sectionLabel(i18n.T("gui.nf.sec_history")))
		var lines []string
		for i, e := range h {
			if i == 8 {
				break
			}
			st := "✓"
			if !e.OK {
				st = "✗"
			}
			eng := e.Revision
			if eng == "" {
				eng = "server"
			}
			lines = append(lines, fmt.Sprintf("%s %s · %s · %s", st, e.Start.Format("2006-01-02 15:04"), eng, e.End.Sub(e.Start).Round(time.Second)))
		}
		l := widget.NewLabel(strings.Join(lines, "\n"))
		l.Truncation = fyne.TextTruncateEllipsis
		box.Add(l)
	}
}

// gxCheck verifica il workflow sul server (o per Planemo) e mostra l'esito.
func (a *App) gxCheck(n *engine.Node) {
	w, err := engine.LoadGalaxyWorkflow(n.GxWorkflow, a.p.Dir)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	connected := map[string]bool{}
	for i, l := range n.GxInputs {
		port := "in"
		if i > 0 {
			port = fmt.Sprintf("in%d", i+1)
		}
		for _, e := range a.p.Edges {
			if e.To == n.ID+"."+port {
				connected[l] = true
			}
		}
	}
	wait := dialog.NewCustomWithoutButtons(i18n.T("gui.gx.checking"), widget.NewProgressBarInfinite(), a.win)
	wait.Show()
	var c *engine.GxCheck
	node := *n
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		c = engine.CheckGalaxyWorkflow(ctx, w, &node, node.GxServer, connected)
	}, func() {
		wait.Hide()
		txt := widget.NewLabel(c.Text())
		txt.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustom(i18n.T("gui.gx.check_title"), i18n.T("common.close"), container.NewVScroll(txt), a.win)
		d.Resize(fyne.NewSize(760, 520))
		d.Show()
	})
}

// importGalaxyWorkflow aggiunge un nodo Galaxy da un workflow (file o URL).
func (a *App) importGalaxyWorkflow() {
	a.gxOpenDialog(func(path string) {
		w, err := engine.LoadGalaxyWorkflow(path, a.p.Dir)
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		n := engine.NewGalaxyNode(a.gxRel(path), w, "")
		n.ID = a.newID(engine.TypeGalaxy)
		a.placeNode(n)
	})
}
