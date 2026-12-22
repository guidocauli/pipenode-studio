//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Menu contestuale del canvas (clic destro): su un nodo Taglia, Copia,
// Incolla, Incolla sovrascrivendo (stesso tipo, con conferma), Duplica,
// Elimina, intestazione della tabella ed esportazione del risultato (TXT,
// CSV, TSV, ODS, XLSX); sullo sfondo Incolla nel punto e Seleziona tutto.
package gui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// TappedSecondary apre il menu contestuale del nodo o del canvas.
func (g *GraphView) TappedSecondary(ev *fyne.PointEvent) {
	a := g.a
	h := g.hitTest(ev.Position)
	var items []*fyne.MenuItem
	switch h.kind {
	case hitHead, hitBody:
		if !a.inSelection(h.node) {
			a.selectNode(h.node)
		}
		items = a.nodeMenuItems(h.node)
	case hitGroup, hitGroupToggle:
		gr := a.p.GroupByID(h.group)
		if gr == nil {
			return
		}
		if !a.groupSelected(gr) {
			a.selectGroup(gr.ID)
		}
		tog := "gui.group.collapse"
		if gr.Collapsed {
			tog = "gui.group.expand"
		}
		items = []*fyne.MenuItem{
			menuItem(tog, nil, nil, func() { a.toggleGroup(gr.ID) }),
			menuItem("gui.menu.ungroup", iconUngroup, ctrlShiftKey(fyne.KeyG), a.ungroupSelection),
			fyne.NewMenuItemSeparator(),
			menuItem("gui.menu.cut", theme.ContentCutIcon(), ctrlKey(fyne.KeyX), a.cutSelection),
			menuItem("gui.menu.copy", theme.ContentCopyIcon(), ctrlKey(fyne.KeyC), a.copySelection),
			menuItem("gui.menu.duplicate", iconDuplicate, ctrlKey(fyne.KeyD), a.duplicateSelection),
			menuItem("gui.menu.delete", theme.DeleteIcon(), &desktop.CustomShortcut{KeyName: fyne.KeyDelete}, a.deleteSelection),
		}
	case hitEdge:
		a.selectEdge(h.edge)
		items = []*fyne.MenuItem{menuItem("gui.menu.delete", theme.DeleteIcon(), &desktop.CustomShortcut{KeyName: fyne.KeyDelete}, a.deleteSelection)}
	default:
		wx, wy := g.toWorld(ev.Position)
		items = []*fyne.MenuItem{
			menuItem("gui.menu.paste", theme.ContentPasteIcon(), ctrlKey(fyne.KeyV), func() { a.pasteAt(float64(wx), float64(wy)) }),
			menuItem("gui.menu.select_all", iconSelectAll, ctrlKey(fyne.KeyA), a.selectAll),
		}
		items[0].Disabled = a.clipboardFragment() == nil
	}
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), a.win.Canvas(), ev.AbsolutePosition)
}

// menuItem è una voce del menu contestuale con icona e scorciatoia indicata.
func menuItem(key string, icon fyne.Resource, sc fyne.Shortcut, f func()) *fyne.MenuItem {
	it := fyne.NewMenuItem(i18n.T(key), f)
	it.Icon = icon
	it.Shortcut = sc
	return it
}

func ctrlShiftKey(k fyne.KeyName) fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift}
}

func ctrlKey(k fyne.KeyName) fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierShortcutDefault}
}

func (a *App) nodeMenuItems(id string) []*fyne.MenuItem {
	n := a.p.NodeByID(id)
	if n == nil {
		return nil
	}
	frag := a.clipboardFragment()
	paste := menuItem("gui.menu.paste", theme.ContentPasteIcon(), ctrlKey(fyne.KeyV), a.pasteNodes)
	paste.Disabled = frag == nil
	over := menuItem("gui.ctx.paste_over", theme.ContentPasteIcon(), nil, func() { a.pasteOver(id) })
	over.Disabled = frag == nil || len(frag.Nodes) != 1 || frag.Nodes[0].Type != n.Type
	items := []*fyne.MenuItem{
		menuItem("gui.menu.cut", theme.ContentCutIcon(), ctrlKey(fyne.KeyX), a.cutSelection),
		menuItem("gui.menu.copy", theme.ContentCopyIcon(), ctrlKey(fyne.KeyC), a.copySelection),
		paste, over,
		menuItem("gui.menu.duplicate", iconDuplicate, ctrlKey(fyne.KeyD), a.duplicateSelection),
		menuItem("gui.menu.delete", theme.DeleteIcon(), &desktop.CustomShortcut{KeyName: fyne.KeyDelete}, a.deleteSelection),
		fyne.NewMenuItemSeparator(),
	}
	grp := menuItem("gui.menu.group", iconGroup, ctrlKey(fyne.KeyG), a.groupSelection)
	grp.Disabled = len(a.selectedIDs()) < 2
	ungrp := menuItem("gui.menu.ungroup", iconUngroup, ctrlShiftKey(fyne.KeyG), a.ungroupSelection)
	ungrp.Disabled = a.p.GroupOf(id) == nil
	items = append(items, grp, ungrp, fyne.NewMenuItemSeparator())
	head := fyne.NewMenuItem(i18n.T("gui.ctx.header"), func() {
		n.NoHeader = !n.NoHeader
		a.markDirty()
		a.pv.update()
	})
	head.Checked = !n.NoHeader
	items = append(items, head)
	exp := fyne.NewMenuItem(i18n.T("gui.ctx.export"), nil)
	exp.Icon = iconExport
	var sub []*fyne.MenuItem
	for _, f := range engine.TableFormats {
		f := f
		sub = append(sub, fyne.NewMenuItem(exportLabel(f), func() { a.exportResult(id, f) }))
	}
	exp.ChildMenu = fyne.NewMenu("", sub...)
	exp.Disabled = a.resultPacket(n) == nil
	return append(items, exp)
}

// clipboardFragment sono i nodi copiati negli appunti (nil se non ce ne sono).
func (a *App) clipboardFragment() *engine.Pipeline {
	text := a.app.Clipboard().Content()
	if !strings.HasPrefix(text, clipHeader) {
		return nil
	}
	frag, err := engine.Parse([]byte(strings.TrimPrefix(text, clipHeader)))
	if err != nil || len(frag.Nodes) == 0 {
		return nil
	}
	return frag
}

// cutSelection copia i nodi selezionati negli appunti e li elimina.
func (a *App) cutSelection() {
	ids := a.selectedIDs()
	if len(ids) == 0 {
		return
	}
	a.copySelection()
	a.deleteNodes(ids)
	a.setStatus(fmt.Sprintf(i18n.T("gui.status.cut"), len(ids)))
}

// pasteAt incolla i nodi degli appunti con l'angolo in alto a sinistra in (x, y).
func (a *App) pasteAt(x, y float64) {
	frag := a.clipboardFragment()
	if frag == nil {
		return
	}
	minX, minY := frag.Nodes[0].Pos[0], frag.Nodes[0].Pos[1]
	for _, n := range frag.Nodes {
		minX, minY = min(minX, n.Pos[0]), min(minY, n.Pos[1])
	}
	for _, n := range frag.Nodes {
		n.Pos[0] += x - minX
		n.Pos[1] += y - minY
	}
	a.insertFragment(frag, 0)
}

// pasteOver sostituisce le impostazioni del nodo id con quelle del nodo
// negli appunti (stesso tipo), dopo una conferma.
func (a *App) pasteOver(id string) {
	t := a.p.NodeByID(id)
	frag := a.clipboardFragment()
	if t == nil || frag == nil || len(frag.Nodes) != 1 || frag.Nodes[0].Type != t.Type {
		a.setStatus(i18n.T("gui.ctx.paste_over_none"))
		return
	}
	src := frag.Nodes[0]
	dialog.ShowConfirm(i18n.T("gui.ctx.paste_over_title"),
		fmt.Sprintf(i18n.T("gui.ctx.paste_over_text"), t.Name(), src.Name()), func(ok bool) {
			if ok {
				a.overwriteNode(id, src)
			}
		}, a.win)
}

// overwriteNode copia in id le impostazioni di src: restano identificativo,
// posizione e collegamenti (quelli verso porte che non esistono più cadono).
func (a *App) overwriteNode(id string, src *engine.Node) {
	for i, n := range a.p.Nodes {
		if n.ID != id {
			continue
		}
		c := clone(src)
		c.ID, c.Pos = n.ID, n.Pos
		c.Frozen, c.FrozenFile = false, ""
		a.p.Nodes[i] = c
		delete(a.results, id)
		a.pruneEdges()
		a.selectNode(id)
		a.renderInspector()
		a.afterGraphChange()
		a.setStatus(fmt.Sprintf(i18n.T("gui.ctx.overwritten"), c.Name()))
		return
	}
}

// resultPacket è l'uscita principale del nodo nell'ultimo run (nil se assente).
func (a *App) resultPacket(n *engine.Node) *engine.Packet {
	oc := a.outcomes[n.ID]
	if oc == nil {
		return nil
	}
	for _, port := range n.OutPorts() {
		if pk := oc.Outputs[port]; pk != nil {
			return pk
		}
	}
	return nil
}

// exportResult salva l'uscita del nodo nel formato f.
func (a *App) exportResult(id, f string) {
	n := a.p.NodeByID(id)
	if n == nil {
		return
	}
	pk := a.resultPacket(n)
	if pk == nil {
		a.setStatus(i18n.T("gui.ctx.no_result"))
		return
	}
	rc, err := pk.Open()
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	raw, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	var buf bytes.Buffer
	if err := engine.WriteTable(&buf, f, engine.TableRows(string(raw)), !n.NoHeader, n.Name(), string(raw)); err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	a.pickFile(pickOpts{Title: i18n.T("common.save"), Mode: pickSave, Name: slug(n.Name()) + "." + f, Dir: a.dialogDir(), OnPick: func(paths []string) {
		path := paths[0]
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.setStatus(fmt.Sprintf(i18n.T("gui.ctx.exported"), path))
	}})
}

// exportLabel è la voce di menu del formato f.
func exportLabel(f string) string {
	return map[string]string{
		"txt": i18n.T("gui.ctx.export_txt"), "csv": i18n.T("gui.ctx.export_csv"), "tsv": i18n.T("gui.ctx.export_tsv"),
		"ods": i18n.T("gui.ctx.export_ods"), "xlsx": i18n.T("gui.ctx.export_xlsx"),
	}[f]
}
