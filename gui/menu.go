//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Barra dei menu: tutte le funzioni del programma, raggruppate e con icone
// e scorciatoie. Le voci si abilitano e disabilitano con lo stato (annulla,
// run in corso, selezione); il menu si ricostruisce solo quando lo stato
// cambia davvero.
package gui

import (
	"fmt"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	siteURL   = "https://guidocauli.github.io/pipenode-studio/"
	sourceURL = "https://github.com/guidocauli/pipenode-studio"
)

// icone dei menu (Material Icons, Apache 2.0)
var (
	iconExamples  = svgIcon("science", "M19.8 18.4L14 10.67V6.5l1.35-1.69c.26-.33.03-.81-.39-.81H9.04c-.42 0-.65.48-.39.81L10 6.5v4.17L4.2 18.4c-.49.66-.02 1.6.8 1.6h14c.82 0 1.29-.94.8-1.6z")
	iconDuplicate = svgIcon("control_point_duplicate", "M16 8h-2v3h-3v2h3v3h2v-3h3v-2h-3zM2 12c0-2.79 1.64-5.2 4.01-6.32V3.52C2.52 4.76 0 8.09 0 12s2.52 7.24 6.01 8.48v-2.16C3.64 17.2 2 14.79 2 12zm13-9c-4.96 0-9 4.04-9 9s4.04 9 9 9 9-4.04 9-9-4.04-9-9-9zm0 16c-3.86 0-7-3.14-7-7s3.14-7 7-7 7 3.14 7 7-3.14 7-7 7z")
	iconGroup     = svgIcon("group_work", "M3 3h8v2H5v6H3V3zm18 0v8h-2V5h-6V3h8zM3 21v-8h2v6h6v2H3zm18 0h-8v-2h6v-6h2v8zM8 8h8v8H8z")
	iconUngroup   = svgIcon("ungroup", "M3 3h6v2H5v4H3V3zm18 0v6h-2V5h-4V3h6zM3 21v-6h2v4h4v2H3zm18 0h-6v-2h4v-4h2v6zM8 8h3v3H8zm5 5h3v3h-3z")
	iconSelectAll = svgIcon("select_all", "M3 5h2V3c-1.1 0-2 .9-2 2zm0 8h2v-2H3v2zm4 8h2v-2H7v2zM3 9h2V7H3v2zm10-6h-2v2h2V3zm6 0v2h2c0-1.1-.9-2-2-2zM5 21v-2H3c0 1.1.9 2 2 2zm-2-4h2v-2H3v2zM9 3H7v2h2V3zm2 18h2v-2h-2v2zm8-8h2v-2h-2v2zm0 8c1.1 0 2-.9 2-2h-2v2zm0-12h2V7h-2v2zm0 8h2v-2h-2v2zm-4 4h2v-2h-2v2zm0-16h2V3h-2v2zM7 17h10V7H7v10zm2-8h6v6H9V9z")
	iconCompare   = svgIcon("compare_arrows", "M9.01 14H2v2h7.01v3L13 15l-3.99-4v3zm5.98-1v-3H22V8h-7.01V5L11 9l3.99 4z")
	iconGit       = svgIcon("commit", "M16.9 11a5 5 0 0 0-9.8 0H2v2h5.1a5 5 0 0 0 9.8 0H22v-2h-5.1zM12 15c-1.66 0-3-1.34-3-3s1.34-3 3-3 3 1.34 3 3-1.34 3-3 3z")
	iconTutorial  = svgIcon("school", "M5 13.18v4L12 21l7-3.82v-4L12 17l-7-3.82zM12 3L1 9l11 6 9-4.91V17h2V9L12 3z")
	iconWeb       = svgIcon("public", "M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z")
	iconCode      = svgIcon("code", "M9.4 16.6L4.8 12l4.6-4.6L8 6l-6 6 6 6 1.4-1.4zm5.2 0l4.6-4.6-4.6-4.6L16 6l6 6-6 6-1.4-1.4z")
)

func key(k fyne.KeyName, mod fyne.KeyModifier) fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: k, Modifier: mod}
}

// menuState raccoglie le voci che cambiano con lo stato dell'editor.
type menuState struct {
	main                          *fyne.MainMenu
	undo, redo                    *fyne.MenuItem
	copy, dup, del                *fyne.MenuItem
	live, run, resume, stop, errI *fyne.MenuItem
	insp, inspDetach              *fyne.MenuItem
	sig                           string
}

// item crea una voce con etichetta, icona e (facoltativa) scorciatoia.
func item(labelKey string, icon fyne.Resource, sc fyne.Shortcut, f func()) *fyne.MenuItem {
	it := fyne.NewMenuItemWithIcon(i18n.T(labelKey), icon, f)
	it.Shortcut = sc
	return it
}

// textAware: se il fuoco è in un campo di testo, la scorciatoia standard
// (copia, incolla, annulla…) va al campo e non ai nodi. Serve per i menu
// nativi di macOS, che intercettano Cmd+C prima della finestra.
func (a *App) textAware(std fyne.Shortcut, f func()) func() {
	return func() {
		if foc := a.win.Canvas().Focused(); foc != nil {
			if _, isGraph := foc.(*GraphView); !isGraph {
				if s, ok := foc.(fyne.Shortcutable); ok {
					s.TypedShortcut(std)
					return
				}
			}
		}
		f()
	}
}

func (a *App) buildMenu() {
	ctrl := fyne.KeyModifierShortcutDefault
	m := &menuState{}
	a.menu = m

	quit := item("gui.menu.quit", theme.LogoutIcon(), key(fyne.KeyQ, ctrl), a.requestClose)
	quit.IsQuit = true
	file := fyne.NewMenu(i18n.T("gui.menu.file"),
		item("gui.menu.new", theme.DocumentCreateIcon(), key(fyne.KeyN, ctrl), a.newPipeline),
		item("gui.menu.open", theme.FolderOpenIcon(), key(fyne.KeyO, ctrl), a.openDialog),
		item("gui.menu.open_example", iconExamples, key(fyne.KeyE, ctrl|fyne.KeyModifierShift), a.examplesDialog),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.save", theme.DocumentSaveIcon(), key(fyne.KeyS, ctrl), func() { a.save(false) }),
		item("gui.menu.save_as", iconSaveAs, key(fyne.KeyS, ctrl|fyne.KeyModifierShift), func() { a.save(true) }),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.import", theme.FileTextIcon(), nil, a.importDialog),
		item("gui.menu.import_galaxy", theme.DownloadIcon(), nil, a.importGalaxyWorkflow),
		item("gui.menu.export", iconExport, key(fyne.KeyE, ctrl), a.exportDialog),
		fyne.NewMenuItemSeparator(),
		quit,
	)

	m.undo = item("gui.menu.undo", theme.ContentUndoIcon(), key(fyne.KeyZ, ctrl), a.textAware(&fyne.ShortcutUndo{}, a.doUndo))
	m.redo = item("gui.menu.redo", theme.ContentRedoIcon(), key(fyne.KeyY, ctrl), a.textAware(&fyne.ShortcutRedo{}, a.doRedo))
	cut := item("gui.menu.cut", theme.ContentCutIcon(), key(fyne.KeyX, ctrl),
		a.textAware(&fyne.ShortcutCut{Clipboard: a.app.Clipboard()}, a.cutSelection))
	m.copy = item("gui.menu.copy", theme.ContentCopyIcon(), key(fyne.KeyC, ctrl),
		a.textAware(&fyne.ShortcutCopy{Clipboard: a.app.Clipboard()}, a.copySelection))
	paste := item("gui.menu.paste", theme.ContentPasteIcon(), key(fyne.KeyV, ctrl),
		a.textAware(&fyne.ShortcutPaste{Clipboard: a.app.Clipboard()}, a.pasteNodes))
	m.dup = item("gui.menu.duplicate", iconDuplicate, key(fyne.KeyD, ctrl), a.duplicateSelection)
	m.del = item("gui.menu.delete", theme.DeleteIcon(), nil, a.deleteSelection)
	edit := fyne.NewMenu(i18n.T("gui.menu.edit"),
		m.undo, m.redo,
		fyne.NewMenuItemSeparator(),
		cut, m.copy, paste,
		item("gui.ctx.paste_over", theme.ContentPasteIcon(), nil, func() {
			if n := a.selectedNode(); n != nil {
				a.pasteOver(n.ID)
			}
		}),
		m.dup, m.del,
		fyne.NewMenuItemSeparator(),
		item("gui.menu.group", iconGroup, key(fyne.KeyG, ctrl), a.groupSelection),
		item("gui.menu.ungroup", iconUngroup, key(fyne.KeyG, ctrl|fyne.KeyModifierShift), a.ungroupSelection),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.select_all", iconSelectAll, key(fyne.KeyA, ctrl), a.textAware(&fyne.ShortcutSelectAll{}, a.selectAll)),
		item("gui.menu.find", theme.SearchIcon(), key(fyne.KeyF, ctrl), a.findNodeDialog),
	)

	m.insp = item("gui.menu.inspector", iconInspector, key(fyne.KeyF4, 0), a.toggleInspector)
	m.inspDetach = item("gui.menu.inspector_detach", theme.ViewFullScreenIcon(), nil, a.toggleDetachInspector)
	view := fyne.NewMenu(i18n.T("gui.menu.view"),
		m.insp, m.inspDetach,
		fyne.NewMenuItemSeparator(),
		item("gui.menu.zoom_in", theme.ZoomInIcon(), nil, func() { a.graph.zoomCenter(1.2) }),
		item("gui.menu.zoom_out", theme.ZoomOutIcon(), nil, func() { a.graph.zoomCenter(1 / 1.2) }),
		item("gui.menu.fit", theme.ZoomFitIcon(), nil, func() { a.graph.fit() }),
	)

	var adds []*fyne.MenuItem
	for _, t := range paletteTypes() {
		t := t
		adds = append(adds, fyne.NewMenuItemWithIcon(t.name, typeIconRes(t.typ), func() { a.paletteAdd(t.typ) }))
	}
	addNode := fyne.NewMenuItemWithIcon(i18n.T("gui.menu.add_node"), theme.ContentAddIcon(), nil)
	addNode.ChildMenu = fyne.NewMenu("", adds...)
	m.errI = item("gui.menu.goto_error", theme.ErrorIcon(), nil, a.goToError)
	pipe := fyne.NewMenu(i18n.T("gui.menu.pipeline"),
		addNode,
		item("gui.menu.add_var", theme.ListIcon(), nil, a.addVar),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.check", iconCheck, nil, a.check),
		m.errI,
		fyne.NewMenuItemSeparator(),
		item("gui.menu.settings", theme.SettingsIcon(), nil, a.showSettings),
	)

	m.live = item("gui.menu.live", theme.VisibilityIcon(), nil, func() { a.live.SetChecked(!a.live.Checked) })
	m.run = item("gui.menu.run", theme.MediaPlayIcon(), key(fyne.KeyR, ctrl), a.fullRun)
	m.resume = item("gui.menu.resume", iconResume, nil, a.resumeRun)
	m.stop = item("gui.menu.stop", theme.MediaStopIcon(), key(fyne.KeyPeriod, ctrl), a.stopRun)
	run := fyne.NewMenu(i18n.T("gui.menu.run_menu"),
		m.live,
		fyne.NewMenuItemSeparator(),
		m.run, m.resume, m.stop,
		fyne.NewMenuItemSeparator(),
		item("gui.menu.profile", iconProfile, nil, a.profileDialog),
		item("gui.menu.history", theme.HistoryIcon(), nil, a.historyDialog),
		item("gui.menu.schedule", iconSchedule, nil, a.scheduleDialog),
	)

	versions := fyne.NewMenu(i18n.T("gui.menu.versions"),
		item("gui.menu.compare", iconCompare, nil, a.compareDialog),
		item("gui.menu.git", iconGit, nil, a.gitDialog),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.publish", theme.UploadIcon(), nil, a.publishDialog),
		item("gui.menu.galaxy", theme.ComputerIcon(), nil, a.galaxyServersDialog),
	)

	help := fyne.NewMenu(i18n.T("gui.menu.help"),
		item("gui.menu.manual", theme.HelpIcon(), key(fyne.KeyF1, 0), a.showManual),
		item("gui.menu.tutorial", iconTutorial, key(fyne.KeyF1, fyne.KeyModifierShift), a.startTutorial),
		item("gui.menu.examples", iconExamples, nil, a.examplesDialog),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.website", iconWeb, nil, func() { a.openURL(siteURL) }),
		item("gui.menu.source", iconCode, nil, func() { a.openURL(sourceURL) }),
		fyne.NewMenuItemSeparator(),
		item("gui.menu.about", theme.InfoIcon(), nil, a.aboutDialog),
	)

	m.main = fyne.NewMainMenu(file, edit, view, pipe, run, versions, help)
	a.syncMenu()
	a.win.SetMainMenu(m.main)
}

// syncMenu allinea le voci allo stato; ridisegna il menu solo se è cambiato.
func (a *App) syncMenu() {
	m := a.menu
	if m == nil || a.live == nil {
		return
	}
	sel := len(a.selectedIDs()) > 0
	running := a.cancel != nil
	set := func(it *fyne.MenuItem, on bool) { it.Disabled = !on }
	set(m.undo, len(a.undo) > 1 || a.undoTimer != nil)
	set(m.redo, len(a.redo) > 0)
	set(m.copy, sel)
	set(m.dup, sel)
	set(m.del, sel)
	set(m.run, !running)
	set(m.stop, running)
	set(m.resume, a.resumeBtn != nil && a.resumeBtn.Visible() && !running)
	set(m.errI, a.errBtn != nil && a.errBtn.Visible())
	m.live.Checked = a.live.Checked
	m.insp.Checked = !a.insp.hidden
	m.inspDetach.Checked = a.insp.detached
	sig := fmt.Sprint(m.undo.Disabled, m.redo.Disabled, sel, running, m.resume.Disabled, m.errI.Disabled, m.live.Checked,
		m.insp.Checked, m.inspDetach.Checked)
	if sig == m.sig {
		return
	}
	m.sig = sig
	m.main.Refresh()
}

// showSettings mostra le impostazioni della pipeline nell'ispettore.
func (a *App) showSettings() {
	a.multi = nil
	a.sel = selection{}
	a.afterSelect()
	a.inspector.ScrollToTop()
}

func (a *App) openURL(s string) {
	if u, err := url.Parse(s); err == nil {
		_ = a.app.OpenURL(u)
	}
}

// aboutDialog: versione, autore, licenza e collegamenti.
func (a *App) aboutDialog() {
	logo := widget.NewIcon(AppIcon)
	name := widget.NewLabelWithStyle("PipeNode Studio "+a.Version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	text := widget.NewLabel(strings.Join([]string{
		i18n.T("gui.about.tagline"),
		"Guido Cauli <guido.cauli@gmail.com>",
		i18n.T("gui.about.license"),
	}, "\n"))
	site, _ := url.Parse(siteURL)
	src, _ := url.Parse(sourceURL)
	disclaimer := widget.NewLabel(i18n.T("gui.about.disclaimer"))
	disclaimer.Wrapping = fyne.TextWrapWord
	disclaimer.Importance = widget.LowImportance
	info := container.NewVBox(name, text,
		container.NewHBox(widget.NewHyperlink(i18n.T("gui.menu.website"), site), widget.NewHyperlink(i18n.T("gui.menu.source"), src)))
	body := container.NewVBox(
		container.NewBorder(nil, nil, container.NewGridWrap(fyne.NewSize(64, 64), logo), nil, info),
		disclaimer)
	dialog.ShowCustom(i18n.T("gui.menu.about"), i18n.T("common.close"), body, a.win)
}

// updateInspectorMenu allinea le voci dell'ispettore nel menu Visualizza.
func (a *App) updateInspectorMenu() { a.syncMenu() }
