//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Blocco 5: storico e provenance, sandbox dell'anteprima, variabili segrete.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// ------------------------------------------------------------------ impostazioni della pipeline

func (a *App) securityInspector(box *fyne.Container) {
	set := a.p.Settings
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.security.section")))
	note := i18n.T("gui.security.sandbox_note")
	if err := engine.SandboxAvailable(); err != nil {
		note = i18n.T("gui.security.unavailable") + err.Error() + "."
	}
	box.Add(field(i18n.T("gui.security.sandbox"), choice([]opt{{"", i18n.T("gui.security.none")}, {"preview", i18n.T("gui.security.preview_only")}, {"always", i18n.T("gui.security.always")}}, set.Sandbox,
		func(v string) { set.Sandbox = v; a.onEdit(true) }), note))
	a.maxCPUSetting(box)
	a.streamSetting(box)
	hist := tipCheck(i18n.T("gui.security.history_short"), i18n.T("gui.security.history_help"), nil)
	hist.SetChecked(!set.NoHistory)
	hist.OnChanged = func(on bool) { set.NoHistory = !on; a.markDirty() }
	box.Add(hist)
	ckpt := tipCheck(i18n.T("gui.resume.setting"), i18n.T("gui.resume.setting_help"), nil)
	ckpt.SetChecked(!set.NoCheckpoint)
	ckpt.OnChanged = func(on bool) { set.NoCheckpoint = !on; a.markDirty() }
	box.Add(ckpt)
	a.wizardSetting(box)
	a.clusterSetting(box)
	a.executorSetting(box)
	a.projectRunAs(box)
	a.reproSetting(box)
	defer a.accessibilitySetting(box)
	defer a.languageSetting(box)
	defer a.cacheSetting(box)
}

// recordRun registra un run completo nello storico (in background).
func (a *App) recordRun(p *engine.Pipeline, start time.Time, outs map[string]*engine.Outcome, err error) {
	path := a.path
	var rec *engine.RunRecord
	var rerr error
	// nei test (syncUI) gira subito: lo storico è scritto prima della fine del run
	a.background(func() {
		rec, rerr = engine.Record(p, path, engine.ModeFull, a.Version, start, outs, err)
	}, func() {
		switch {
		case rerr != nil:
			a.appendStatus(i18n.T("gui.status.history_failed") + rerr.Error())
		case rec != nil:
			a.appendStatus(i18n.T("gui.status.history_id") + rec.ID)
		}
	})
}

// ------------------------------------------------------------------ storico

func (a *App) historyDialog() {
	runs, err := engine.ListRuns(a.p.Dir)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	if len(runs) == 0 {
		dialog.ShowInformation(i18n.T("gui.toolbar.history"), i18n.T("gui.history.empty")+filepath.Join(engine.StateDir(a.p.Dir), "runs")+".", a.win)
		return
	}
	var cur *engine.RunRecord
	var curNode string
	header := widget.NewLabel("")
	header.Truncation = fyne.TextTruncateEllipsis
	header2 := widget.NewLabel("")
	header2.Truncation = fyne.TextTruncateEllipsis
	header3 := widget.NewLabel("")
	header3.Truncation = fyne.TextTruncateEllipsis
	outText := widget.NewTextGrid()
	outText.Scroll = fyne.ScrollBoth
	nodes := widget.NewTable(
		func() (int, int) {
			if cur == nil {
				return 0, 0
			}
			return len(cur.Nodes) + 1, 4
		},
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			if id.Row == 0 {
				l.TextStyle = fyne.TextStyle{Bold: true}
				l.SetText([]string{i18n.T("gui.col.node"), i18n.T("gui.col.status"), i18n.T("gui.history.sha_col"), i18n.T("gui.col.program")}[id.Col])
				return
			}
			n := cur.Nodes[id.Row-1]
			l.TextStyle = fyne.TextStyle{Monospace: id.Col == 2}
			l.Importance = widget.MediumImportance
			var v string
			switch id.Col {
			case 0:
				v = n.Name
			case 1:
				v = engine.StatusText(n.Status)
				if n.Status == engine.StError || n.Status == engine.StBlocked {
					l.Importance = widget.DangerImportance
				}
			case 2:
				if d, ok := n.Outputs["out"]; ok {
					v = d.SHA256[:16] + "…  " + fmtSize(d.Size)
				}
			case 3:
				v = n.Version
				if n.Where != "" {
					v = n.Where
				}
			}
			l.SetText(v)
		})
	nodes.SetColumnWidth(0, 170)
	nodes.SetColumnWidth(1, 80)
	nodes.SetColumnWidth(2, 260)
	nodes.SetColumnWidth(3, 300)
	nodes.OnSelected = func(id widget.TableCellID) {
		if cur == nil || id.Row < 1 || id.Row > len(cur.Nodes) {
			return
		}
		curNode = cur.Nodes[id.Row-1].ID
		b, err := cur.SavedOutput(curNode, "out")
		if err != nil {
			outText.SetText(err.Error())
			return
		}
		t := string(b)
		if len(t) > 64*1024 {
			t = t[:64*1024] + "\n…"
		}
		outText.SetText(t)
	}
	showRun := func(r *engine.RunRecord) {
		cur = r
		st := i18n.T("gui.history.succeeded")
		if !r.OK {
			st = i18n.T("gui.history.with_errors")
		}
		var vars []string
		for k, v := range r.Vars {
			vars = append(vars, k+"="+v)
		}
		sort.Strings(vars)
		header.SetText(fmt.Sprintf(i18n.T("gui.history.header1"), r.ID, st, r.User, r.Host, r.OS, r.PipeNode))
		header2.SetText(fmt.Sprintf(i18n.T("gui.history.header2"), r.Start.Format("02/01/2006 15:04:05"),
			r.End.Sub(r.Start).Round(time.Millisecond), r.FileSHA256[:16]))
		if len(vars) > 0 {
			header3.SetText(i18n.T("gui.history.vars") + strings.Join(vars, ", "))
		} else {
			header3.SetText(i18n.T("gui.history.no_vars"))
		}
		nodes.Refresh()
		nodes.UnselectAll()
		outText.SetText(i18n.T("gui.history.pick_node"))
	}
	list := widget.NewList(func() int { return len(runs) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			r := runs[i]
			mark := "✓"
			if !r.OK {
				mark = "✗"
			}
			o.(*widget.Label).SetText(mark + " " + r.Start.Format("02/01 15:04:05"))
		})
	list.OnSelected = func(i widget.ListItemID) { showRun(runs[i]) }
	verify := tipButton(i18n.T("gui.history.verify_short"), i18n.T("gui.history.verify"), func() {
		if cur == nil {
			return
		}
		if bad := cur.Verify(); len(bad) > 0 {
			dialog.ShowInformation(i18n.T("gui.history.integrity"), i18n.T("gui.history.mismatch")+strings.Join(bad, "\n"), a.win)
		} else {
			dialog.ShowInformation(i18n.T("gui.history.integrity"), i18n.T("gui.history.integrity_ok"), a.win)
		}
	})
	compare := tipButton(i18n.T("gui.history.compare_short"), i18n.T("gui.history.compare"), func() {
		if cur == nil || curNode == "" {
			return
		}
		b, err := cur.SavedOutput(curNode, "out")
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.refs[curNode] = string(b)
		a.selectNode(curNode)
		a.pv.tab = "diff"
		a.pv.update()
		a.setStatus(i18n.T("gui.history.ref_prefix") + cur.ID)
	})
	restore := tipButton(i18n.T("gui.history.restore_short"), i18n.T("gui.history.open_pipeline"), func() {
		if cur == nil {
			return
		}
		p, err := engine.Load(filepath.Join(cur.Dir, "pipeline.pipe.yaml"))
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		dir := a.p.Dir
		do := func() {
			p.Dir = dir
			a.load(p, "")
			a.markDirty()
			a.scheduleRun(0)
			a.setStatus(i18n.T("gui.history.pipeline_of") + cur.ID + i18n.T("gui.history.unsaved"))
		}
		if a.dirty {
			dialog.ShowConfirm(i18n.T("common.open"), i18n.T("gui.unsaved.lost"), func(ok bool) {
				if ok {
					do()
				}
			}, a.win)
			return
		}
		do()
	})
	profile := tipButton(i18n.T("gui.toolbar.profile"), i18n.T("gui.tip.profile_run"), func() {
		if cur == nil {
			return
		}
		a.showProfile(i18n.T("gui.profile.title")+" — "+cur.ID, cur.Profile(), false)
	})
	saveRun := func(name string, write func(path string) error) {
		a.pickFile(pickOpts{Title: i18n.T("common.save"), Mode: pickSave, Name: name, Dir: a.dialogDir(), OnPick: func(paths []string) {
			path := paths[0]
			if err := write(path); err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			a.setStatus(i18n.T("gui.status.export_saved") + path)
		}})
	}
	crate := tipButton("RO-Crate", i18n.T("gui.tip.crate"), func() {
		if cur == nil {
			return
		}
		r := cur
		saveRun("run-"+r.ID+"-crate.zip", func(path string) error { return engine.ExportCrate(r, path) })
	})
	prov := tipButton("PROV", i18n.T("gui.tip.prov"), func() {
		if cur == nil {
			return
		}
		r := cur
		saveRun("run-"+r.ID+"-prov.json", func(path string) error {
			b, err := engine.ExportPROV(r)
			if err != nil {
				return err
			}
			return os.WriteFile(path, append(b, '\n'), 0o644)
		})
	})
	report := tipButton(i18n.T("gui.history.report"), i18n.T("gui.tip.report"), func() {
		if cur == nil {
			return
		}
		r := cur
		saveRun("run-"+r.ID+"-report.html", func(path string) error { return engine.WriteRunReport(r, path) })
	})
	right := container.NewBorder(container.NewVBox(header, header2, header3, container.NewHBox(verify, compare, restore, profile, report, crate, prov)), nil, nil, nil,
		func() fyne.CanvasObject {
			s := container.NewVSplit(nodes, outText)
			s.Offset = 0.5
			return s
		}())
	split := container.NewHSplit(list, right)
	split.Offset = 0.22
	d := dialog.NewCustom(i18n.T("gui.history.title_prefix")+nodeTitlePipelineOr(a), i18n.T("common.close"), split, a.win)
	d.Resize(fyne.NewSize(1100, 680))
	d.Show()
	list.Select(0)
}

func nodeTitlePipelineOr(a *App) string {
	if a.p.Name != "" {
		return a.p.Name
	}
	if a.path != "" {
		return filepath.Base(a.path)
	}
	return "pipeline"
}

// ------------------------------------------------------------------ variabili segrete

func (a *App) secretControls(v *engine.Var, val *widget.Entry) fyne.CanvasObject {
	sec := tipCheck(i18n.T("gui.vars.secret"), i18n.T("gui.tip.secret"), nil)
	sec.SetChecked(v.Secret)
	state := widget.NewLabel("")
	state.Importance = widget.LowImportance
	refresh := func() {
		if !v.Secret {
			state.SetText("")
			return
		}
		if engine.HasSecret(v.Name) {
			state.SetText(i18n.T("gui.secret.in_keyring"))
		} else {
			state.SetText(i18n.T("gui.secret.not_set"))
		}
	}
	save := tipButton(i18n.T("common.save"), i18n.T("gui.tip.secret_save"), func() {
		if err := engine.SetSecret(v.Name, val.Text); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		v.Value = ""
		val.SetText("")
		refresh()
		a.setStatus(i18n.T("gui.status.secret_prefix") + v.Name + i18n.T("gui.status.secret_saved"))
		a.scheduleRun(0)
	})
	if !v.Secret {
		save.Hide()
	}
	sec.OnChanged = func(on bool) {
		v.Secret = on
		a.markDirty()
		a.renderVars()
	}
	refresh()
	return container.NewHBox(sec, save, state)
}
