//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Versioni: confronto visivo con un'altra versione della pipeline (file
// salvato, revisione git, altro file) e storia git del file con commit.
package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// showDiff mostra il confronto tra old (prima) e la pipeline attuale, con il
// pulsante che evidenzia i nodi nel canvas.
func (a *App) showDiff(old *engine.Pipeline, label string) {
	d := engine.DiffPipelines(old, a.p)
	cur := i18n.T("gui.diff.current")
	txt := engine.FormatPipelineDiff(d, label, cur, true)
	out := widget.NewLabel(txt)
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapOff
	summary := widget.NewLabel(diffSummary(d))
	summary.Wrapping = fyne.TextWrapWord
	var dlg dialog.Dialog
	mark := tipButton(i18n.T("gui.diff.highlight"), i18n.T("gui.diff.highlight_tip"), func() {
		a.diffMarks = d.NodeKinds()
		a.graph.Refresh()
		a.setStatus(diffSummary(d) + " · " + i18n.T("gui.diff.esc"))
		dlg.Hide()
	})
	mark.Importance = widget.HighImportance
	if len(d.Nodes) == 0 {
		mark.Disable()
	}
	body := container.NewBorder(summary, container.NewHBox(mark), nil, nil, container.NewScroll(out))
	dlg = dialog.NewCustom(i18n.T("gui.diff.title"), i18n.T("common.close"), body, a.win)
	dlg.Resize(fyne.NewSize(860, 560))
	dlg.Show()
}

// diffSummary conta i cambiamenti per tipo in una riga.
func diffSummary(d *engine.PipelineDiff) string {
	if d.Count() == 0 {
		if d.Empty() {
			return i18n.T("eng.diff.same")
		}
		return i18n.T("gui.diff.only_moved")
	}
	cnt := map[string]int{}
	for _, c := range d.Nodes {
		cnt[c.Kind]++
	}
	return fmt.Sprintf(i18n.T("gui.diff.summary"), cnt[engine.DiffAdded], cnt[engine.DiffRemoved], cnt[engine.DiffChanged],
		len(d.Edges), len(d.Vars), len(d.Settings)+len(d.Meta))
}

// compareDialog sceglie con che cosa confrontare la pipeline attuale.
func (a *App) compareDialog() {
	type source struct {
		label string
		run   func()
	}
	var srcs []source
	if a.path != "" {
		srcs = append(srcs, source{i18n.T("gui.diff.saved"), func() {
			old, err := engine.Load(a.path)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			a.showDiff(old, filepath.Base(a.path)+" ("+i18n.T("gui.diff.on_disk")+")")
		}})
		if engine.GitInRepo(a.path) {
			srcs = append(srcs, source{i18n.T("gui.diff.git_head"), func() { a.diffRev("HEAD") }})
			srcs = append(srcs, source{i18n.T("gui.diff.git_other"), a.gitDialog})
		}
	}
	srcs = append(srcs, source{i18n.T("gui.diff.other_file"), func() {
		a.pickFile(pickOpts{Title: i18n.T("common.open"), Mode: pickOpen, Filters: yamlFilters(), Dir: a.dialogDir(), OnPick: func(paths []string) {
			path := paths[0]
			old, err := engine.Load(path)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			a.showDiff(old, filepath.Base(path))
		}})
	}})
	var dlg dialog.Dialog
	box := container.NewVBox(help(i18n.T("gui.diff.intro")))
	for _, s := range srcs {
		s := s
		box.Add(widget.NewButton(s.label, func() { dlg.Hide(); s.run() }))
	}
	dlg = dialog.NewCustom(i18n.T("gui.diff.title"), i18n.T("common.cancel"), box, a.win)
	dlg.Resize(fyne.NewSize(480, 0))
	dlg.Show()
}

// diffRev confronta con una revisione git del file.
func (a *App) diffRev(rev string) {
	old, err := engine.GitLoad(a.path, rev)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	a.showDiff(old, filepath.Base(a.path)+"@"+rev)
}

// gitDialog: commit che hanno toccato il file, confronto e ripristino di una
// revisione, commit della versione salvata.
func (a *App) gitDialog() {
	if a.path == "" {
		dialog.ShowInformation(i18n.T("gui.git.history"), i18n.T("gui.module.save_first"), a.win)
		return
	}
	path := a.path
	var commits []engine.GitCommit
	var status, branch string
	var gerr error
	state := widget.NewLabel(i18n.T("gui.git.loading"))
	state.Wrapping = fyne.TextWrapWord
	sel := -1
	list := widget.NewList(func() int { return len(commits) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("0000000  2006-01-02 15:04  author  subject")
			l.TextStyle = fyne.TextStyle{Monospace: true}
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			c := commits[i]
			o.(*widget.Label).SetText(fmt.Sprintf("%s  %s  %s — %s", c.Short, c.Date.Local().Format("2006-01-02 15:04"), c.Author, c.Subject))
		})
	var dlg dialog.Dialog
	cmp := tipButton(i18n.T("gui.git.compare"), i18n.T("gui.git.compare_tip"), func() {
		if sel >= 0 {
			dlg.Hide()
			a.diffRev(commits[sel].Hash)
		}
	})
	restore := tipButton(i18n.T("gui.git.restore"), i18n.T("gui.git.restore_tip"), func() {
		if sel < 0 {
			return
		}
		c := commits[sel]
		doIt := func() {
			p, err := engine.GitLoad(path, c.Hash)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			dlg.Hide()
			a.load(p, path)
			// la versione ripristinata non è ancora salvata e va riautorizzata
			a.dirty = true
			a.trusted = false
			a.live.SetChecked(false)
			a.updateTitle()
			a.setStatus(fmt.Sprintf(i18n.T("gui.git.restored"), c.Short))
		}
		if a.dirty {
			dialog.ShowConfirm(i18n.T("gui.git.restore"), i18n.T("gui.unsaved.lost"), func(ok bool) {
				if ok {
					doIt()
				}
			}, a.win)
			return
		}
		doIt()
	})
	cmp.Disable()
	restore.Disable()
	list.OnSelected = func(i widget.ListItemID) {
		sel = i
		cmp.Enable()
		restore.Enable()
	}
	msg := widget.NewEntry()
	msg.SetPlaceHolder(i18n.T("gui.git.message_ph"))
	var load func()
	commit := tipButton(i18n.T("gui.git.commit"), i18n.T("gui.git.commit_tip"), func() {
		do := func() {
			h, err := engine.GitCommitFile(path, msg.Text, engine.GitCompanions(path)...)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			msg.SetText("")
			a.setStatus(i18n.T("cli.git.committed") + " " + h)
			load()
			a.renderInspector()
		}
		if strings.TrimSpace(msg.Text) == "" {
			dialog.ShowInformation(i18n.T("gui.git.commit"), i18n.T("eng.git.no_message"), a.win)
			return
		}
		if a.dirty {
			// prima si salva: il commit registra il file su disco
			a.saveTo(path)
			if a.dirty {
				return
			}
		}
		do()
	})
	commit.Importance = widget.HighImportance
	load = func() {
		a.background(func() {
			status, branch, gerr = engine.GitStatus(path)
			if gerr == nil {
				commits, gerr = engine.GitLog(path, 200)
			}
		}, func() {
			if gerr != nil {
				state.SetText(gerr.Error())
				commit.Disable()
				return
			}
			txt := fmt.Sprintf(i18n.T("gui.git.state"), branch)
			if status != "" {
				txt += " · " + i18n.T("eng.git.status."+status)
			}
			if a.dirty {
				txt += " · " + i18n.T("gui.git.unsaved")
			}
			if len(commits) == 0 {
				txt += "\n" + i18n.T("gui.git.no_commits")
			}
			state.SetText(txt)
			sel = -1
			list.UnselectAll()
			cmp.Disable()
			restore.Disable()
			list.Refresh()
		})
	}
	bottom := container.NewVBox(container.NewHBox(cmp, restore), widget.NewSeparator(),
		container.NewBorder(nil, nil, nil, commit, msg), help(i18n.T("gui.git.commit_help")))
	body := container.NewBorder(state, bottom, nil, nil, list)
	dlg = dialog.NewCustom(i18n.T("gui.git.history")+" · "+filepath.Base(path), i18n.T("common.close"), body, a.win)
	dlg.Resize(fyne.NewSize(860, 560))
	dlg.Show()
	load()
}
