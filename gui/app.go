//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Interfaccia grafica nativa (Fyne): finestra, stato, esecuzione live.
package gui

import (
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"github.com/guidocauli/pipenode-studio/i18n"
	"sync"
	"testing"

	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

type selKind int

const (
	selNone selKind = iota
	selNode
	selEdge
)

type selection struct {
	kind selKind
	id   string
	edge int
}

type App struct {
	statusMu sync.Mutex
	bg       sync.WaitGroup // lavori in background (storico): i test li aspettano
	runs     sync.WaitGroup // run in corso e loro aggiornamenti ritardati
	Version  string

	app fyne.App
	win fyne.Window

	p      *engine.Pipeline
	path   string
	resume bool // il prossimo run completo riprende quello interrotto
	// diffMarks: nodi evidenziati dal confronto con un'altra versione
	// (id -> added/changed/moved); si tolgono alla prima modifica.
	diffMarks map[string]string
	dirty     bool
	trusted   bool
	cwd       string

	results  map[string]engine.Result
	outcomes map[string]*engine.Outcome
	refs     map[string]string
	prevOut  map[string]string
	curOut   map[string]string
	stale    map[string]bool
	sel      selection
	cache    *engine.Cache
	pool     *engine.CPUPool // core condivisi da anteprima, run completo e sweep

	cancel     context.CancelFunc
	runGen     int
	debounce   *time.Timer
	runPending bool

	multi         map[string]bool // selezione multipla (oltre a sel)
	mproxy        *multiProxy     // delegato della modifica multipla
	applyingMulti bool
	selGroup      string // gruppo selezionato come tale
	undo          []string
	redo          []string
	undoTimer     *time.Timer
	restoring     bool
	session       int64
	runStart      time.Time
	runWhat       string
	nodeStart     map[string]time.Time

	undoBtn, redoBtn, stopBtn, errBtn, resumeBtn *ttwidget.Button
	manualWin                                    fyne.Window
	toolbar, toolRight                           *fyne.Container

	graph     *GraphView
	inspector *container.Scroll
	varsBox   *fyne.Container
	leftBox   *fyne.Container
	tplBox    *fyne.Container
	tplQuery  string // ricerca attuale tra modelli e moduli
	status    *widget.Label
	live      *ttwidget.Check
	zoomLbl   *widget.Label
	pv        *preview
	tut       *tutorial                    // tutorial interattivo
	graphArea *fyne.Container              // canvas con il pannello del tutorial
	frames    map[string]*canvas.Rectangle // cornici del tutorial
	menu      *menuState                   // barra dei menu

	modals  map[*widget.PopUp]*modalState // finestre modali aperte (trascinamento, tutorial)
	openDlg map[string]bool               // finestre seguite dal tutorial (wizard, variabile, import, salva)
	wiz     *wizardCtl                    // wizard del nodo aperto

	leftScroll *container.Scroll // palette, modelli e variabili
	secOpen    map[string]bool   // sezioni dell'ispettore aperte (per titolo)
	insp       inspectorPane     // posizione dell'ispettore (agganciato, nascosto, finestra)
}

// Run avvia l'interfaccia nativa; initial è un file .pipe.yaml opzionale.
func Run(version, initial string) error {
	setupDesktop()                       // Linux: voce del menu e icone, prima di aprire la finestra
	migrateLegacyPrefs(fyneConfigRoot()) // preferenze di DataPipe, il nome precedente
	a := newApp(app.NewWithID(appID), version)
	a.win.SetCloseIntercept(a.requestClose)
	a.startAutosave()
	a.startProgress()
	a.watchModals()
	if a.offerRecovery() {
		// la scelta dell'utente decide cosa aprire
	} else if initial != "" {
		go func() {
			time.Sleep(150 * time.Millisecond)
			fyne.Do(func() { a.openPath(initial) })
		}()
	} else {
		a.scheduleRun(100 * time.Millisecond)
		a.offerTutorial() // al primo avvio
	}
	// Su X11 la classe della finestra (WM_CLASS) è il titolo al momento della
	// creazione: con "PipeNode Studio" il menu delle applicazioni riconosce la finestra
	// (StartupWMClass nel file .desktop). Il titolo vero arriva subito dopo.
	a.win.SetTitle("PipeNode Studio")
	go func() {
		time.Sleep(300 * time.Millisecond)
		fyne.Do(a.updateTitle)
	}()
	a.win.ShowAndRun()
	return nil
}

func newApp(fa fyne.App, version string) *App {
	a := &App{Version: version, results: map[string]engine.Result{}, stale: map[string]bool{},
		cache: engine.NewCache(256 << 20), pool: engine.NewCPUPool(0), trusted: true,
		session: time.Now().UnixNano(), nodeStart: map[string]time.Time{}}
	a.cwd, _ = os.Getwd()
	a.app = fa
	fa.SetIcon(AppIcon)
	applyLangPref(fa)
	syncFyneLang()         // Sì/No, Apri/Salva… di Fyne nella lingua dell'interfaccia
	a.applyAccessibility() // dimensione e contrasto, prima di costruire l'interfaccia
	a.openDiskCache()
	a.win = a.app.NewWindow("PipeNode Studio")
	windowClassHints()             // Linux/X11: classe della finestra fissa per tutte le finestre
	setDockIcon(AppIcon.Content()) // macOS: icona nel Dock anche senza app bundle
	a.win.Resize(fyne.NewSize(1480, 900))
	a.build()
	a.load(newPipeline(a.cwd), "")
	return a
}

// requestClose chiude la finestra (e il programma), chiedendo conferma se ci
// sono modifiche non salvate: chiusura della finestra e menu File → Esci.
func (a *App) requestClose() {
	if !a.dirty {
		a.clearRecovery()
		a.win.Close()
		return
	}
	dialog.ShowConfirm(i18n.T("gui.unsaved.title"), i18n.T("gui.unsaved.quit"), func(ok bool) {
		if ok {
			a.clearRecovery()
			a.win.Close()
		}
	}, a.win)
}

func newPipeline(dir string) *engine.Pipeline {
	return &engine.Pipeline{Version: 1, Dir: dir, Settings: &engine.Settings{},
		Nodes: []*engine.Node{
			{ID: "in1", Type: engine.TypeInput, Label: i18n.T("gui.sample.label"), Pos: [2]float64{40, 60}, Source: "text", Text: i18n.T("gui.sample.text")},
			{ID: "cmd1", Type: engine.TypeCommand, Label: i18n.T("gui.sample.sort"), Pos: [2]float64{340, 60}, Program: "sort", Input: "stdin", Output: "stdout"},
		},
		Edges: []engine.Edge{{From: "in1.out", To: "cmd1.in"}},
	}
}

// ------------------------------------------------------------------ layout

func (a *App) build() {
	a.graph = newGraph(a)
	a.status = widget.NewLabel(i18n.T("gui.status.ready"))
	a.status.Truncation = fyne.TextTruncateEllipsis
	a.live = tipCheck(i18n.T("gui.toolbar.live"), i18n.T("gui.tip.live"), nil)
	a.live.SetChecked(true)
	a.live.OnChanged = func(on bool) {
		if on {
			a.trusted = true
			a.scheduleRun(0)
		} else if a.cancel != nil {
			a.cancel()
		}
		a.syncMenu()
	}
	a.zoomLbl = widget.NewLabel("100%")
	coreLbl := widget.NewLabel("")
	coreLbl.Importance = widget.LowImportance
	a.startCoreMeter(coreLbl)

	runBtn := iconButton(theme.MediaPlayIcon(), "gui.toolbar.run_full", "gui.tip.run_full", a.fullRun)
	runBtn.Importance = widget.HighImportance
	a.stopBtn = iconButton(theme.MediaStopIcon(), "gui.toolbar.stop", "gui.tip.stop", a.stopRun)
	a.stopBtn.Disable()
	a.resumeBtn = iconButton(iconResume, "gui.toolbar.resume", "gui.tip.resume", a.resumeRun)
	a.resumeBtn.Hide()
	profBtn := iconButton(iconProfile, "gui.toolbar.profile", "gui.tip.profile", a.profileDialog)
	a.undoBtn = iconButton(theme.ContentUndoIcon(), "", "gui.tip.undo", a.doUndo)
	a.redoBtn = iconButton(theme.ContentRedoIcon(), "", "gui.tip.redo", a.doRedo)
	a.undoBtn.Disable()
	a.redoBtn.Disable()
	a.errBtn = iconButton(theme.ErrorIcon(), "gui.toolbar.goto_error", "gui.tip.goto_error", a.goToError)
	a.errBtn.Importance = widget.DangerImportance
	a.errBtn.Hide()
	a.toolRight = container.NewHBox(a.errBtn, coreLbl)
	toolbar := container.NewBorder(nil, nil,
		container.NewHBox(
			title("PipeNode Studio"),
			iconButton(theme.DocumentCreateIcon(), "gui.toolbar.new", "gui.tip.new", a.newPipeline),
			iconButton(theme.FolderOpenIcon(), "gui.toolbar.open", "gui.tip.open", a.openDialog),
			iconButton(iconExamples, "gui.menu.open_example", "gui.tip.open_example", a.examplesDialog),
			a.frame(zSave, iconButton(theme.DocumentSaveIcon(), "gui.toolbar.save", "gui.tip.save", func() { a.save(false) })),
			iconButton(iconSaveAs, "gui.toolbar.save_as", "gui.tip.save_as", func() { a.save(true) }),
			a.undoBtn, a.redoBtn,
			widget.NewSeparator(),
			a.live, a.frame(zRun, runBtn), a.resumeBtn, a.stopBtn, profBtn,
			widget.NewSeparator(),
			a.frame(zImport, iconButton(iconTerminal, "gui.toolbar.import", "gui.tip.import", a.importDialog)),
			iconButton(iconCheck, "gui.toolbar.check", "gui.tip.check", a.check),
			iconButton(iconExport, "gui.toolbar.export", "gui.tip.export", a.exportDialog),
			iconButton(iconSchedule, "gui.toolbar.schedule", "gui.tip.schedule", a.scheduleDialog),
			iconButton(theme.HistoryIcon(), "gui.toolbar.history", "gui.tip.history", a.historyDialog),
			widget.NewSeparator(),
			iconButton(iconInspector, "gui.toolbar.inspector", "gui.tip.inspector", a.toggleInspector),
			iconButton(theme.HelpIcon(), "gui.toolbar.manual_name", "gui.tip.manual", a.showManual),
		), a.toolRight, a.status)

	a.toolbar = toolbar
	// Palette e variabili.
	palette := container.NewVBox(sectionTitle(i18n.T("gui.section.nodes")))
	for _, t := range paletteTypes() {
		t := t
		b := tipButton(t.name, t.desc+" — "+i18n.T("gui.tip.palette"), func() { a.paletteAdd(t.typ) })
		b.SetIcon(typeIconRes(t.typ))
		b.Alignment = widget.ButtonAlignLeading
		palette.Add(b)
	}
	a.varsBox = container.NewVBox()
	a.tplBox = container.NewVBox()
	tplSearch := widget.NewEntry()
	tplSearch.SetPlaceHolder(i18n.T("gui.templates.search"))
	tplSearch.OnChanged = func(q string) { a.tplQuery = q; a.renderTemplates(q) }
	a.leftBox = container.NewVBox(
		a.frame(zPalette, palette),
		widget.NewSeparator(),
		sectionTitle(i18n.T("gui.section.templates")),
		tplSearch,
		a.tplBox,
		widget.NewSeparator(),
		a.frame(zVars, container.NewVBox(
			container.NewBorder(nil, nil, sectionTitle(i18n.T("gui.section.vars")), iconButton(theme.ContentAddIcon(), "", "gui.tip.add_var", a.addVar)),
			a.varsBox)),
		widget.NewSeparator(),
		credits(a.Version),
	)
	left := container.NewVScroll(a.leftBox)
	a.leftScroll = left
	a.renderTemplates("")

	// Canvas con zoom.
	zoom := container.NewHBox(
		iconButton(theme.ZoomOutIcon(), "", "gui.tip.zoom_out", func() { a.graph.zoomCenter(1 / 1.2) }),
		a.zoomLbl,
		iconButton(theme.ZoomInIcon(), "", "gui.tip.zoom_in", func() { a.graph.zoomCenter(1.2) }),
		iconButton(theme.ZoomFitIcon(), "", "gui.tip.fit", func() { a.graph.fit() }),
	)
	graphArea := container.NewBorder(a.tutorialPanel(), container.NewBorder(nil, nil, nil, zoom), nil, nil, a.frame(zCanvas, clipped(a.graph)))
	a.graphArea = graphArea

	a.pv = newPreview(a)
	a.inspector = container.NewVScroll(container.NewVBox())

	center := container.NewVSplit(graphArea, a.frame(zPreview, a.pv.obj))
	center.Offset = 0.66
	right := a.buildInspectorPane(center)
	main := container.NewHSplit(left, right)
	main.Offset = 0.16 * float64(uiScale)
	a.win.SetContent(withToolTips(container.NewBorder(container.NewVBox(toolbar, widget.NewSeparator()), nil, nil, nil, main), a.win.Canvas()))

	ctrlS := &desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: fyne.KeyModifierShortcutDefault}
	a.win.Canvas().AddShortcut(ctrlS, func(fyne.Shortcut) { a.save(false) })
	shiftF1 := &desktop.CustomShortcut{KeyName: fyne.KeyF1, Modifier: fyne.KeyModifierShift}
	a.win.Canvas().AddShortcut(shiftF1, func(fyne.Shortcut) { a.startTutorial() })
	ctrlO := &desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: fyne.KeyModifierShortcutDefault}
	a.win.Canvas().AddShortcut(ctrlO, func(fyne.Shortcut) { a.openDialog() })
	a.win.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyF1 {
			a.showManual()
			return
		}
		if ev.Name == fyne.KeyF4 {
			a.toggleInspector()
			return
		}
		a.graph.TypedKey(ev)
	})
	a.win.Canvas().SetOnTypedRune(a.graph.TypedRune) // + - 0: zoom
	a.editorShortcuts()
	a.buildMenu()
}

// clipped mette il canvas in uno scroll senza barre, che ne ritaglia il contenuto.
func clipped(o fyne.CanvasObject) fyne.CanvasObject {
	s := container.NewScroll(o)
	s.Direction = container.ScrollNone
	return s
}

func (a *App) updateZoomLabel() {
	a.zoomLbl.SetText(fmt.Sprintf("%d%%", int(a.graph.k*100+0.5)))
}

// ------------------------------------------------------------------ stato

func (a *App) load(p *engine.Pipeline, path string) {
	if a.p != nil {
		// Le modifiche della pipeline precedente sono state scartate (o salvate).
		a.clearRecovery()
	}
	if p.Settings == nil {
		p.Settings = &engine.Settings{}
	}
	if p.Dir == "" {
		p.Dir = a.cwd
	}
	a.p = p
	a.path = path
	defer a.updateResumeButton()
	a.dirty = false
	a.results = map[string]engine.Result{}
	a.outcomes = map[string]*engine.Outcome{}
	a.refs, a.prevOut, a.curOut = map[string]string{}, map[string]string{}, map[string]string{}
	a.stale = map[string]bool{}
	a.sel = selection{}
	a.multi = nil
	a.diffMarks = nil
	if a.tplBox != nil && a.p != nil {
		defer a.renderTemplates(a.tplQuery) // i moduli dipendono dalla cartella della pipeline
	}
	a.resetUndo()
	a.updateTitle()
	a.renderVars()
	a.renderInspector()
	a.pv.update()
	a.graph.Refresh()
	if syncUI || testing.Testing() {
		a.graph.fit() // nei test subito: un aggiornamento ritardato correrebbe in parallelo al test
		return
	}
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		time.Sleep(60 * time.Millisecond)
		fyne.Do(a.graph.fit)
	}()
}

func (a *App) markDirty() {
	a.applyMulti()
	if !a.dirty {
		a.dirty = true
		a.updateTitle()
	}
	a.scheduleUndo()
	a.updateUndoButtons()
}

func (a *App) updateTitle() {
	name := a.p.Name
	if name == "" && a.path != "" {
		name = filepath.Base(a.path)
	}
	if name == "" {
		name = i18n.T("gui.untitled")
	}
	if a.dirty {
		name = "● " + name
	}
	a.win.SetTitle(name + " — PipeNode Studio")
}

func (a *App) setStatus(s string) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	a.status.SetText(s)
}

// appendStatus aggiunge testo alla barra di stato (in modo atomico: nei test
// fyne.Do esegue subito, anche da goroutine diverse).
func (a *App) appendStatus(s string) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	a.status.SetText(a.status.Text + s)
}

// shutdown ferma il run in corso e aspetta i lavori in background (test, chiusura).
func (a *App) shutdown() {
	if a.cancel != nil {
		a.cancel()
	}
	a.runs.Wait()
	a.bg.Wait()
}

func (a *App) isSelected(id string) bool { return a.sel.kind == selNode && a.sel.id == id }

func (a *App) selectNode(id string) {
	a.selGroup = ""
	a.multi = nil
	a.sel = selection{kind: selNode, id: id}
	a.afterSelect()
}

func (a *App) selectEdge(i int) {
	a.selGroup = ""
	a.multi = nil
	a.sel = selection{kind: selEdge, edge: i}
	a.afterSelect()
}

func (a *App) selectNone() {
	if a.sel.kind == selNone && len(a.multi) == 0 {
		return
	}
	a.selGroup = ""
	a.multi = nil
	a.sel = selection{}
	a.afterSelect()
}

func (a *App) afterSelect() {
	a.graph.Refresh()
	a.renderInspector()
	a.pv.update()
	a.syncMenu()
}

func (a *App) selectedNode() *engine.Node {
	if a.sel.kind != selNode {
		return nil
	}
	return a.p.NodeByID(a.sel.id)
}

// onEdit: un campo del nodo è cambiato.
func (a *App) onEdit(rerun bool) {
	a.diffMarks = nil
	a.markDirty()
	a.graph.Refresh()
	if rerun {
		a.scheduleRun(400 * time.Millisecond)
	}
}

func (a *App) afterGraphChange() {
	a.p.CleanGroups()
	a.diffMarks = nil
	a.markDirty()
	a.graph.Refresh()
	a.scheduleRun(150 * time.Millisecond)
}

func (a *App) newID(typ string) string {
	pre := map[string]string{"input": "in", "command": "cmd", "script": "scr", "condition": "cond",
		"merge": "merge", "logic": "gate", "output": "out", "foreach": "each", "subpipeline": "sub", "repeat": "rep", "nfcore": "nf", "galaxy": "gx"}[typ]
	for i := 1; ; i++ {
		id := fmt.Sprintf("%s%d", pre, i)
		if a.p.NodeByID(id) == nil {
			return id
		}
	}
}

func (a *App) addNode(typ string) { a.placeNode(defaultNode(typ)) }

// placeNode inserisce n al centro della vista, collegandolo al nodo selezionato.
func (a *App) placeNode(n *engine.Node) {
	typ := n.Type
	n.ID = a.newID(typ)
	s := a.graph.Size()
	cx, cy := a.graph.toWorld(fyne.NewPos(s.Width/2, s.Height/2))
	off := float64(len(a.p.Nodes)%5) * 24
	n.Pos = [2]float64{float64(cx) - nodeW/2 + off, float64(cy) - 60 + off}
	prev := a.selectedNode()
	a.p.Nodes = append(a.p.Nodes, n)
	if prev != nil && len(prev.OutPorts()) > 0 && len(n.InPorts()) > 0 {
		n.Pos = [2]float64{prev.Pos[0] + nodeW + 70, prev.Pos[1]}
		a.p.Edges = append(a.p.Edges, engine.Edge{From: prev.ID + "." + prev.OutPorts()[0], To: n.ID + "." + n.InPorts()[0]})
	}
	a.selectNode(n.ID)
	a.afterGraphChange()
}

func (a *App) duplicateNode(n *engine.Node) {
	c := clone(n)
	c.ID = a.newID(n.Type)
	c.Pos = [2]float64{n.Pos[0] + 30, n.Pos[1] + 30}
	a.p.Nodes = append(a.p.Nodes, c)
	a.selectNode(c.ID)
	a.afterGraphChange()
}

func (a *App) deleteNode(id string) {
	var nodes []*engine.Node
	for _, n := range a.p.Nodes {
		if n.ID != id {
			nodes = append(nodes, n)
		}
	}
	a.p.Nodes = nodes
	var edges []engine.Edge
	for _, e := range a.p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if fn != id && tn != id {
			edges = append(edges, e)
		}
	}
	a.p.Edges = edges
	delete(a.results, id)
	a.sel = selection{}
	a.afterSelect()
	a.afterGraphChange()
}

func (a *App) deleteSelection() {
	if ids := a.selectedIDs(); len(ids) > 1 {
		a.deleteNodes(ids)
		return
	}
	switch a.sel.kind {
	case selNode:
		a.deleteNode(a.sel.id)
	case selEdge:
		if a.sel.edge >= 0 && a.sel.edge < len(a.p.Edges) {
			a.p.Edges = append(a.p.Edges[:a.sel.edge], a.p.Edges[a.sel.edge+1:]...)
		}
		a.sel = selection{}
		a.afterSelect()
		a.afterGraphChange()
	}
}

// pruneEdges rimuove gli archi verso porte non più esistenti.
func (a *App) pruneEdges() {
	var keep []engine.Edge
	for _, e := range a.p.Edges {
		fn, fp := splitRef(e.From)
		tn, tp := splitRef(e.To)
		src, dst := a.p.NodeByID(fn), a.p.NodeByID(tn)
		if src != nil && dst != nil && contains(src.OutPorts(), fp) && contains(dst.InPorts(), tp) {
			keep = append(keep, e)
		}
	}
	a.p.Edges = keep
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (a *App) createsCycle(from, to string) bool {
	seen := map[string]bool{}
	stack := []string{to}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if id == from {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, e := range a.p.Edges {
			if fn, _ := splitRef(e.From); fn == id {
				tn, _ := splitRef(e.To)
				stack = append(stack, tn)
			}
		}
	}
	return false
}

func (a *App) connect(from, to string) {
	fn, _ := splitRef(from)
	tn, _ := splitRef(to)
	if fn == tn {
		a.graph.Refresh()
		return
	}
	if a.createsCycle(fn, tn) {
		a.setStatus(i18n.T("gui.status.cycle"))
		a.graph.Refresh()
		return
	}
	var keep []engine.Edge
	for _, e := range a.p.Edges {
		if e.To != to {
			keep = append(keep, e)
		}
	}
	a.p.Edges = append(keep, engine.Edge{From: from, To: to})
	a.afterGraphChange()
}

func clone[T any](v T) T {
	var out T
	b, _ := json.Marshal(v)
	json.Unmarshal(b, &out)
	return out
}

// ------------------------------------------------------------------ esecuzione

func (a *App) scheduleRun(d time.Duration) {
	if !a.live.Checked || !a.trusted {
		return
	}
	if a.debounce != nil {
		a.debounce.Stop()
	}
	a.runPending = true
	a.debounce = time.AfterFunc(d, func() {
		fyne.Do(func() {
			a.runPending = false
			if a.live.Checked && a.trusted {
				a.run(engine.ModeSample)
			}
		})
	})
}

func (a *App) run(mode string) { a.runWith(mode, "") }

// runWith esegue la pipeline; con until solo fino a quel nodo (compreso).
func (a *App) runWith(mode, until string) {
	if a.p == nil {
		return
	}
	if a.debounce != nil {
		a.debounce.Stop()
		a.runPending = false
	}
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.runGen++
	gen := a.runGen
	p := clone(a.p)
	p.Dir = a.p.Dir
	a.stale = map[string]bool{}
	var keep map[string]bool
	if until != "" {
		keep = engine.Ancestors(a.p, until)
	}
	for _, n := range a.p.Nodes {
		if keep == nil || keep[n.ID] {
			a.stale[n.ID] = true
		}
	}
	a.runStart = time.Now()
	a.runWhat = i18n.T("gui.run.preview")
	if until != "" {
		a.runWhat = i18n.T("gui.run.until", nodeTitle(a.p.NodeByID(until)))
		a.setStatus(a.runWhat + "…")
	} else if mode == engine.ModeFull {
		a.runWhat = i18n.T("gui.run.full")
		a.setStatus(i18n.T("gui.status.full_running"))
	} else {
		a.setStatus("aggiornamento…")
	}
	a.stopBtn.Enable()
	a.graph.Refresh()
	hits0 := a.cache.Hits()
	t0 := time.Now()
	pending := false
	a.runs.Add(1)
	go func() {
		defer a.runs.Done()
		got, errs := 0, 0
		opt := a.runOptions(mode)
		opt.Until = until
		outs, err := engine.Run(ctx, p, opt, func(r engine.Result) {
			fyne.Do(func() {
				if gen != a.runGen {
					return
				}
				a.results[r.Node] = r
				if r.Status == engine.StRunning {
					a.nodeStart[r.Node] = time.Now()
				}
				a.trackOutput(r)
				if r.Status != engine.StRunning {
					delete(a.stale, r.Node)
					got++
					if r.Status == engine.StError {
						errs++
					}
				}
				// nei test il driver non serializza fyne.Do: niente aggiornamenti
				// ritardati in parallelo al test (il run aggiorna tutto alla fine)
				if !pending && !syncUI && !testing.Testing() {
					pending = true
					a.runs.Add(1)
					time.AfterFunc(30*time.Millisecond, func() {
						defer a.runs.Done()
						fyne.Do(func() {
							pending = false
							a.graph.Refresh()
							a.pv.update()
						})
					})
				}
			})
		})
		if mode == engine.ModeFull && until == "" && ctx.Err() == nil && outs != nil {
			fyne.Do(func() { a.recordRun(p, t0, outs, err) })
		}
		fyne.Do(func() {
			if gen != a.runGen {
				return
			}
			a.cancel = nil
			a.runStart = time.Time{}
			a.stopBtn.Disable()
			if mode == engine.ModeFull {
				a.updateResumeButton()
			}
			a.stale = map[string]bool{}
			defer a.updateErrorButton()
			if ctx.Err() == nil && outs != nil && until != "" {
				// run parziale: si aggiornano solo i nodi eseguiti
				if a.outcomes == nil {
					a.outcomes = map[string]*engine.Outcome{}
				}
				for k, v := range outs {
					a.outcomes[k] = v
				}
			} else if ctx.Err() == nil && outs != nil {
				a.outcomes = outs
				if n := a.selectedNode(); n != nil {
					a.renderInspector() // aggiorna "Congela output"
				}
			}
			if err != nil && ctx.Err() == nil {
				a.setStatus(err.Error())
			} else if ctx.Err() == nil {
				what := i18n.T("gui.run.preview")
				if until != "" {
					what = a.runWhat
				} else if mode == engine.ModeFull {
					what = i18n.T("gui.run.full")
				}
				msg := fmt.Sprintf(i18n.T("gui.status.run_done"), what, got, time.Since(t0).Milliseconds())
				if h := a.cache.Hits() - hits0; h > 0 {
					msg += fmt.Sprintf(i18n.T("gui.status.run_cached"), h)
				}
				if errs > 0 {
					msg += fmt.Sprintf(i18n.T("gui.status.run_errors"), errs)
				}
				a.setStatus(msg)
			}
			a.graph.Refresh()
			a.pv.update()
		})
	}()
}

// runUntilNode esegue (run completo) la pipeline fino al nodo id compreso.
func (a *App) runUntilNode(id string) {
	keep := engine.Ancestors(a.p, id)
	var lines []string
	for _, n := range a.p.Nodes {
		if keep[n.ID] && n.HasEffects() {
			lines = append(lines, "• "+nodeTitle(n)+": "+summary(n))
		}
	}
	if len(lines) == 0 {
		a.runWith(engine.ModeFull, id)
		return
	}
	msg := widget.NewLabel(i18n.T("gui.full.confirm_intro") + strings.Join(lines, "\n"))
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(i18n.T("gui.run.until_title"), i18n.T("common.run"), i18n.T("common.cancel"), msg, func(ok bool) {
		if ok {
			a.runWith(engine.ModeFull, id)
		}
	}, a.win)
	d.Resize(fyne.NewSize(560, 260))
	d.Show()
}

func (a *App) fullRun() {
	var lines []string
	for _, n := range a.p.Nodes {
		if n.HasEffects() {
			lines = append(lines, "• "+nodeTitle(n)+": "+summary(n))
		}
	}
	if len(lines) == 0 {
		a.run(engine.ModeFull)
		return
	}
	msg := widget.NewLabel(i18n.T("gui.full.confirm_intro") + strings.Join(lines, "\n"))
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(i18n.T("gui.full.title"), i18n.T("common.run"), i18n.T("common.cancel"), msg, func(ok bool) {
		if ok {
			a.run(engine.ModeFull)
		}
	}, a.win)
	d.Resize(fyne.NewSize(560, 260))
	d.Show()
}

// ------------------------------------------------------------------ file

func (a *App) newPipeline() {
	do := func() {
		a.load(newPipeline(a.cwd), "")
		a.trusted = true
		a.live.SetChecked(true)
		a.scheduleRun(0)
	}
	if !a.dirty {
		do()
		return
	}
	dialog.ShowConfirm(i18n.T("gui.new.title"), i18n.T("gui.unsaved.lost"), func(ok bool) {
		if ok {
			do()
		}
	}, a.win)
}

func (a *App) openPath(path string) {
	p, err := engine.Load(path)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	abs, _ := filepath.Abs(path)
	progs := p.Programs()
	text := i18n.T("gui.trust.intro")
	if len(progs) == 0 {
		text += i18n.T("gui.trust.none")
	}
	for _, pr := range progs {
		text += "• " + pr + "\n"
	}
	text += i18n.T("gui.trust.outro")
	lbl := widget.NewLabel(text)
	lbl.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(i18n.T("gui.trust.title_prefix")+filepath.Base(abs)+"?", i18n.T("gui.trust.allow"), i18n.T("gui.trust.open_only"), lbl, func(ok bool) {
		a.load(p, abs)
		a.trusted = ok
		a.live.SetChecked(ok)
		if ok {
			a.scheduleRun(0)
		} else {
			a.setStatus(i18n.T("gui.status.suspended"))
		}
		if unk := engine.UnknownFieldsFile(abs); len(unk) > 0 {
			a.setStatus(fmt.Sprintf(i18n.T("gui.status.unknown_fields"), len(unk)))
		}
	}, a.win)
	d.Resize(fyne.NewSize(560, 380))
	d.Show()
}

func (a *App) openDialog() {
	open := func() {
		a.pickFile(pickOpts{Title: i18n.T("common.open"), Mode: pickOpen, Filters: yamlFilters(), Dir: a.dialogDir(), OnPick: func(paths []string) {
			path := paths[0]
			a.openPath(path)
		}})
	}
	if !a.dirty {
		open()
		return
	}
	dialog.ShowConfirm(i18n.T("common.open"), i18n.T("gui.unsaved.lost"), func(ok bool) {
		if ok {
			open()
		}
	}, a.win)
}

func (a *App) dialogDir() string {
	if a.path != "" {
		return filepath.Dir(a.path)
	}
	return a.p.Dir
}

func (a *App) save(as bool) {
	if a.path != "" && !as {
		a.saveTo(a.path)
		return
	}
	name := "pipeline.pipe.yaml"
	switch {
	case a.path != "":
		name = filepath.Base(a.path)
	case a.tutorialActive():
		name = tutFile // nome già pronto
	case a.p.Name != "":
		name = slug(a.p.Name) + ".pipe.yaml"
	}
	defer a.dlgOpened("save")
	a.pickFile(pickOpts{Title: i18n.T("common.save"), Mode: pickSave, Name: name, Dir: a.dialogDir(), OnClose: func() { a.dlgClosed("save") }, OnPick: func(paths []string) {
		path := paths[0]
		if !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml") {
			os.Remove(path)
			path += ".pipe.yaml"
		}
		a.saveTo(path)
	}})
}

func (a *App) saveTo(path string) {
	if _, err := a.p.Validate(); err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	if err := a.p.Save(path); err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	dirChanged := filepath.Dir(path) != a.p.Dir
	a.clearRecovery() // copia di recupero della pipeline com'era (anche senza titolo)
	a.path = path
	a.p.Dir = filepath.Dir(path)
	a.dirty = false
	a.updateTitle()
	a.renderInspector()
	a.setStatus(i18n.T("gui.status.saved_in") + path)
	if dirChanged {
		a.scheduleRun(0)
	}
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func (a *App) check() {
	probs := engine.Check(clone(a.p))
	if a.path != "" {
		// campi del file che PipeNode Studio non conosce: si perdono al salvataggio
		probs = append(engine.UnknownFieldsFile(a.path), probs...)
	}
	if len(probs) == 0 {
		dialog.ShowInformation(i18n.T("gui.check.title"), i18n.T("gui.check.ok"), a.win)
		return
	}
	sort.Strings(probs)
	lbl := widget.NewLabel("• " + strings.Join(probs, "\n• "))
	lbl.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(i18n.T("gui.check.problems"), "OK", container.NewVScroll(lbl), a.win)
	d.Resize(fyne.NewSize(600, 360))
	d.Show()
}
