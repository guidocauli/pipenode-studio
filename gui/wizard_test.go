//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// Ogni wizard arriva alla fine e crea un nodo valido.
func TestNodeWizards(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	fill := map[string]func(n *engine.Node){
		"input":       func(n *engine.Node) { n.Source, n.Path = engine.SourceFile, "x.log" },
		"command":     func(n *engine.Node) { n.Program = "grep" },
		"output":      func(n *engine.Node) {},
		"subpipeline": func(n *engine.Node) { n.Pipeline = "other.pipe.yaml" },
		"condition":   func(n *engine.Node) {},
		"nfcore":      func(n *engine.Node) { n.NfPipeline = "nf-core/demo" },
		"galaxy":      func(n *engine.Node) { n.GxWorkflow = "wf.ga" },
	}
	for _, pt := range paletteTypes() {
		before := len(a.p.Nodes)
		w := a.nodeWizard(pt.typ)
		if w == nil {
			t.Fatalf("%s: nessun wizard", pt.typ)
		}
		if f := fill[pt.typ]; f != nil {
			f(w.node)
		}
		for i := 0; i < 10 && len(a.p.Nodes) == before; i++ {
			s := w.step()
			w.next()
			if w.step() == s && len(a.p.Nodes) == before {
				t.Fatalf("%s: fermo al passo %d: %s", pt.typ, s+1, w.warn.Text)
			}
		}
		if len(a.p.Nodes) != before+1 {
			t.Fatalf("%s: nodo non creato", pt.typ)
		}
		for _, ov := range a.win.Canvas().Overlays().List() {
			a.win.Canvas().Overlays().Remove(ov)
		}
	}
	if _, err := a.p.Validate(); err != nil {
		t.Fatal(err)
	}
	// Il wizard controlla i campi obbligatori.
	w := a.nodeWizard("command")
	w.next()
	if w.step() != 0 || w.warn.Text == "" {
		t.Fatal("programma mancante non segnalato")
	}
	// Disattivato, la palette aggiunge il nodo direttamente.
	a.app.Preferences().SetBool(prefWizard, false)
	n := len(a.p.Nodes)
	a.paletteAdd("merge")
	if len(a.p.Nodes) != n+1 {
		t.Fatal("nodo non aggiunto senza wizard")
	}
	a.app.Preferences().SetBool(prefWizard, true)
}

func TestRegexFlavors(t *testing.T) {
	text := "ERROR one 10.0.0.1\nok\nerror two 192.168.1.2\n"
	ctx := context.Background()
	r := testRegex(ctx, flavorRE2, `(\d+)\.\d+\.\d+\.\d+`, false, text)
	if r.err != nil || len(r.matches) != 2 || text[r.matches[1].start:r.matches[1].end] != "192.168.1.2" || len(r.groups) != 1 || r.groups[0] != "10" {
		t.Fatalf("%+v", r)
	}
	if r := testRegex(ctx, flavorRE2, "error", true, text); len(r.matches) != 2 {
		t.Fatalf("%+v", r)
	}
	if r := testRegex(ctx, flavorRE2, "(", false, text); r.err == nil {
		t.Fatal("errore atteso")
	}
	// POSIX: la corrispondenza più lunga a sinistra, come le porte logiche
	if r := testRegex(ctx, flavorPOSIX, "e|error", true, text); len(r.matches) == 0 || text[r.matches[0].start:r.matches[0].end] != "ERROR" {
		t.Fatalf("%+v", r)
	}
	if _, err := exec.LookPath("grep"); err == nil {
		r := testRegex(ctx, flavorGrepE, "[0-9]+(\\.[0-9]+){3}", false, text)
		if r.err != nil || len(r.matches) != 2 || text[r.matches[0].start:r.matches[0].end] != "10.0.0.1" {
			t.Fatalf("%+v", r)
		}
		if r := testRegex(ctx, flavorGrepG, "\\(ERROR\\|error\\) [a-z]*", false, text); len(r.matches) != 2 {
			t.Fatalf("%+v", r)
		}
		if r := testRegex(ctx, flavorGrepE, "nothing", false, text); r.err != nil || len(r.matches) != 0 {
			t.Fatalf("%+v", r)
		}
	}
	segs := highlight(text, testRegex(ctx, flavorRE2, "o", false, text).matches)
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Textual())
	}
	if !strings.Contains(b.String(), "ERROR") {
		t.Fatal(b.String())
	}
}

// "Esegui fino a qui": gira solo il ramo che porta al nodo.
func TestRunUntil(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	waitRun(t, a)
	a.runWith(engine.ModeFull, "n3")
	waitRun(t, a)
	if a.results["n3"].Mode != engine.ModeFull || a.results["n2"].Mode != engine.ModeFull {
		t.Fatalf("%+v %+v", a.results["n3"], a.results["n2"])
	}
	if a.results["n4"].Mode == engine.ModeFull {
		t.Fatal("eseguito anche un nodo a valle")
	}
	if !strings.Contains(a.status.Text, "n3") && !strings.Contains(a.status.Text, nodeTitle(a.p.NodeByID("n3"))) {
		t.Fatal(a.status.Text)
	}
}

func TestCommandRegexPattern(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	n := &engine.Node{Program: "grep", Args: []string{"-A", "2", "-i", "-E", "fail(ed)?"}}
	args := a.argsEntry(n)
	a.commandRegexTester(n, args)
	ovs := a.win.Canvas().Overlays().List()
	if len(ovs) == 0 {
		t.Fatal("tester non aperto")
	}
	var texts []string
	collectEntries(ovs[len(ovs)-1], &texts)
	if len(texts) == 0 || texts[0] != "fail(ed)?" {
		t.Fatalf("%q", texts)
	}
}

func collectEntries(o fyne.CanvasObject, out *[]string) {
	switch w := o.(type) {
	case *widget.Entry:
		*out = append(*out, w.Text)
	case *fyne.Container:
		for _, c := range w.Objects {
			collectEntries(c, out)
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(w).Objects() {
			collectEntries(c, out)
		}
	}
}
