//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Finestra di export (bash e altri formati).
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

type exportFormat struct {
	key, label, ext string
	dir             bool // export in una cartella (un file per nodo)
	gen             func(p *engine.Pipeline, version string) (string, error)
}

func exportFormats() []exportFormat {
	return []exportFormat{
		{key: "bash", label: i18n.T("gui.export.bash"), ext: ".sh", gen: engine.ExportBash},
		{key: engine.FormatPython, label: i18n.T("gui.export.python"), ext: ".py", gen: engine.ExportPython},
		stepsFormat(engine.FormatMake, "Makefile (make -j)"),
		stepsFormat(engine.FormatSnakemake, "Snakemake"),
		stepsFormat(engine.FormatDAGMan, "HTCondor DAGMan"),
		stepsFormat(engine.FormatNextflow, "Nextflow (DSL2)"),
		stepsFormat(engine.FormatCWL, "CWL v1.2 (cwltool, Toil…)"),
		{key: "galaxy", label: i18n.T("gui.export.galaxy"), dir: true, gen: galaxyDefaultPreview},
	}
}

func (a *App) exportDialog() { a.exportDialogFormat("") }

// exportDialogFormat apre la finestra di export con un formato scelto.
func (a *App) exportDialogFormat(key string) {
	formats := exportFormats()
	text := widget.NewMultiLineEntry()
	text.TextStyle = fyne.TextStyle{Monospace: true}
	text.Wrapping = fyne.TextWrapOff
	cur := formats[0]
	var gx *galaxyPanel
	gen := func() {
		if cur.key == "galaxy" {
			gx.box.Show()
			text.SetText(gx.preview())
			return
		}
		gx.box.Hide()
		s, err := cur.gen(clone(a.p), a.Version)
		if err != nil {
			s = i18n.T("gui.export.error_prefix") + err.Error()
		}
		text.SetText(s)
	}
	gx = a.newGalaxyPanel(func() {
		if cur.key == "galaxy" {
			gen()
		}
	})
	gx.box.Hide()
	var labels []string
	for _, f := range formats {
		labels = append(labels, f.label)
	}
	sel := widget.NewSelect(labels, func(l string) {
		for _, f := range formats {
			if f.label == l {
				cur = f
			}
		}
		gen()
	})
	for _, f := range formats {
		if f.key == key {
			cur = f
		}
	}
	sel.SetSelected(cur.label)
	copyBtn := tipButton(i18n.T("common.copy"), i18n.T("gui.tip.copy_clip"), func() {
		if cur.key == "galaxy" && gx.last != nil {
			a.app.Clipboard().SetContent(string(gx.last.Workflow))
		} else {
			a.app.Clipboard().SetContent(text.Text)
		}
		a.setStatus(i18n.T("gui.status.export_copied"))
	})
	saveBtn := tipButton(i18n.T("common.save_dots"), i18n.T("gui.tip.save_file"), func() {
		if cur.key == "galaxy" {
			gx.save()
			return
		}
		if cur.dir {
			a.saveStepsTo(cur)
			return
		}
		name := "pipeline"
		if a.p.Name != "" {
			name = slug(a.p.Name)
		}
		a.pickFile(pickOpts{Title: i18n.T("common.save"), Mode: pickSave, Name: name + cur.ext, Dir: a.dialogDir(), OnPick: func(paths []string) {
			path := paths[0]
			if err := os.WriteFile(path, []byte(text.Text), 0o644); err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			if cur.ext == ".sh" || cur.ext == ".py" {
				os.Chmod(path, 0o755)
			}
			a.setStatus(i18n.T("gui.status.export_saved") + path)
		}})
	})
	saveBtn.Importance = widget.HighImportance
	top := container.NewVBox(container.NewBorder(nil, nil, widget.NewLabel(i18n.T("gui.export.format")), container.NewHBox(copyBtn, saveBtn), sel), gx.box)
	content := container.NewBorder(top, nil, nil, nil, text)
	d := dialog.NewCustom(i18n.T("gui.toolbar.export"), i18n.T("common.close"), content, a.win)
	d.Resize(fyne.NewSize(900, 620))
	d.Show()
}
