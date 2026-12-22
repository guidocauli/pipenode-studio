//go:build !nogui

// PipeNode Studio — Guido Cauli

package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func groupApp(t *testing.T) *App {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	// niente esecuzioni automatiche: le anteprime che arrivano in parallelo
	// cambierebbero l'altezza dei nodi (e delle cornici) durante il test
	a.live.SetChecked(false)
	a.p.Nodes = []*engine.Node{
		{ID: "in1", Type: engine.TypeInput, Source: "text", Text: "b\na\n", Pos: [2]float64{0, 100}},
		{ID: "c1", Type: engine.TypeCommand, Program: "sort", Pos: [2]float64{300, 100}},
		{ID: "c2", Type: engine.TypeCommand, Program: "uniq", Pos: [2]float64{600, 100}},
		{ID: "out1", Type: engine.TypeOutput, Path: "x.txt", Pos: [2]float64{900, 100}},
	}
	a.p.Edges = []engine.Edge{{From: "in1.out", To: "c1.in"}, {From: "c1.out", To: "c2.in"}, {From: "c2.out", To: "out1.in"}}
	// l'adattamento ritardato della vista (load) deve finire prima di
	// fissare la vista del test
	a.bg.Wait()
	a.graph.offX, a.graph.offY, a.graph.k = 0, 0, 1
	a.recordUndo()
	return a
}

func TestGUIGroups(t *testing.T) {
	a := groupApp(t)
	g := a.graph
	// un solo nodo: niente gruppo
	a.selectNode("c1")
	a.groupSelection()
	if len(a.p.Groups) != 0 {
		t.Fatal("gruppo di un solo nodo")
	}
	a.selectMany([]string{"c1", "c2"})
	a.groupSelection()
	if len(a.p.Groups) != 1 {
		t.Fatal("gruppo non creato")
	}
	gr := a.p.Groups[0]
	if a.selectedGroup() != gr || !strings.Contains(inspectorText(a), i18n.T("gui.group.title")) {
		t.Fatal("gruppo non selezionato nell'ispettore")
	}
	// la cornice: testata e triangolo
	x, y, _, _, _ := a.groupRect(gr)
	if h := g.hitTest(fyne.NewPos(x+60, y+10)); h.kind != hitGroup || h.group != gr.ID {
		t.Fatalf("testata: %+v", h)
	}
	if h := g.hitTest(fyne.NewPos(x+10, y+10)); h.kind != hitGroupToggle {
		t.Fatalf("triangolo: %+v", h)
	}
	// i nodi restano cliccabili dentro la cornice
	if h := g.hitTest(fyne.NewPos(310, 105)); h.kind != hitHead || h.node != "c1" {
		t.Fatalf("nodo nella cornice: %+v", h)
	}
	// clic sul triangolo: comprime
	g.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(x+10, y+10)}, Button: desktop.MouseButtonPrimary})
	g.MouseUp(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(x+10, y+10)}, Button: desktop.MouseButtonPrimary})
	if !gr.Collapsed || a.hiddenIn("c1") != gr || a.hiddenIn("in1") != nil {
		t.Fatal("gruppo non compresso")
	}
	// arco interno nascosto, archi esterni sulle porte di confine
	if _, ok := g.edgeWorld(a.p.Edges[1]); ok {
		t.Error("arco interno visibile")
	}
	pts, ok := g.edgeWorld(a.p.Edges[0])
	px, py := a.groupPortPos(gr, 0, true)
	if !ok || pts[len(pts)-1] != [2]float32{px, py} {
		t.Errorf("arco verso il gruppo: %v (%v,%v)", pts[len(pts)-1], px, py)
	}
	if h := g.hitTest(fyne.NewPos(px, py)); h.kind != hitIn || h.node != "c1" || h.port != "in" {
		t.Errorf("porta di ingresso del gruppo: %+v", h)
	}
	ox, oy := a.groupPortPos(gr, 0, false)
	if h := g.hitTest(fyne.NewPos(ox, oy)); h.kind != hitOut || h.node != "c2" || h.port != "out" {
		t.Errorf("porta di uscita del gruppo: %+v", h)
	}
	// i nodi nascosti non si colpiscono
	if h := g.hitTest(fyne.NewPos(610, 105)); h.node == "c2" {
		t.Error("nodo nascosto cliccabile")
	}
	// trascinamento del gruppo compresso: si spostano i nodi
	bx, by, _, _, _ := a.groupRect(gr)
	g.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(bx+100, by+40)}, Button: desktop.MouseButtonPrimary})
	g.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(bx+140, by+90)}, Dragged: fyne.Delta{DX: 40, DY: 50}})
	g.DragEnd()
	if a.p.NodeByID("c1").Pos != [2]float64{340, 150} || a.p.NodeByID("c2").Pos != [2]float64{640, 150} || a.p.NodeByID("in1").Pos != [2]float64{0, 100} {
		t.Fatalf("spostamento: %v %v", a.p.NodeByID("c1").Pos, a.p.NodeByID("c2").Pos)
	}
	// salvataggio: gruppi nel file, esecuzione invariata
	b, _ := a.p.Marshal()
	if !strings.Contains(string(b), "collapsed: true") {
		t.Error("gruppo non salvato")
	}
	// eliminazione di un nodo del gruppo
	a.recordUndo()
	a.deleteNodes([]string{"c2"})
	if len(gr.Nodes) != 1 || gr.Nodes[0] != "c1" {
		t.Fatalf("pulizia: %v", gr.Nodes)
	}
	// annulla: torna il nodo
	a.recordUndo()
	a.doUndo()
	if a.p.NodeByID("c2") == nil || len(a.p.Groups) != 1 || len(a.p.Groups[0].Nodes) != 2 {
		t.Fatalf("annullamento: %+v", a.p.Groups)
	}
	// separa
	a.selectGroup(a.p.Groups[0].ID)
	a.ungroupSelection()
	if len(a.p.Groups) != 0 || a.hiddenIn("c1") != nil {
		t.Fatal("separazione")
	}
}

// Il gruppo selezionato modifica insieme le opzioni comuni dei suoi nodi.
func TestGUIGroupInspector(t *testing.T) {
	a := groupApp(t)
	a.selectMany([]string{"c1", "c2"})
	a.groupSelection()
	gr := a.p.Groups[0]
	if a.mproxy == nil {
		t.Fatal("opzioni comuni assenti nell'ispettore del gruppo")
	}
	a.mproxy.n.Timeout = 9
	a.onEdit(false)
	if a.p.NodeByID("c1").Timeout != 9 || a.p.NodeByID("c2").Timeout != 9 {
		t.Fatal("modifica comune")
	}
	// un clic su un nodo del gruppo torna all'ispettore del nodo
	a.selectNode("c1")
	if a.selectedGroup() != nil {
		t.Fatal("gruppo ancora selezionato")
	}
	// colore e nome
	a.selectGroup(gr.ID)
	gr.Name = "Ordina"
	a.renderInspector()
	if !strings.Contains(inspectorText(a), i18n.T("gui.group.collapse")) {
		t.Error("pulsante Comprimi assente")
	}
	a.toggleGroup(gr.ID)
	if !gr.Collapsed || !strings.Contains(inspectorText(a), i18n.T("gui.group.expand")) {
		t.Error("pulsante Espandi assente")
	}
}
