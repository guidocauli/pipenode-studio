// PipeNode Studio — Guido Cauli

package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestNfParamsText(t *testing.T) {
	m := parseNfParams("# commento\n--genome = GRCh38\n\naligner=star_salmon\nflag=\n")
	if len(m) != 3 || m["genome"] != "GRCh38" || m["aligner"] != "star_salmon" || m["flag"] != "" {
		t.Fatalf("%v", m)
	}
	if nfParamsText(m) != "aligner=star_salmon\nflag=\ngenome=GRCh38\n" {
		t.Errorf("%q", nfParamsText(m))
	}
	if parseNfParams("  \n") != nil {
		t.Error("parametri vuoti")
	}
}

// Ispettore, modulo dei parametri e report di un nodo nf-core.
func TestNfCoreInspector(t *testing.T) {
	test.NewTempApp(t)
	t.Setenv("PNS_NFCORE_HOME", t.TempDir())
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pipe"), 0o755)
	schema := `{"title":"t","$defs":{"g":{"title":"G","required":["mode"],"properties":{
	  "n":{"type":"integer","default":2},"mode":{"type":"string","enum":["a","b"]},"skip":{"type":"boolean"},"zz":{"type":"string","hidden":true}}}},
	  "allOf":[{"$ref":"#/$defs/g"}]}`
	os.WriteFile(filepath.Join(dir, "pipe", "nextflow_schema.json"), []byte(schema), 0o644)
	a.p = &engine.Pipeline{Dir: dir, Nodes: []*engine.Node{{ID: "nf1", Type: engine.TypeNfCore, NfPipeline: "./pipe",
		NfParams: map[string]string{"n": "5", "extra": "x"}}}}
	a.results["nf1"] = engine.Result{Node: "nf1", Status: engine.StOK, Reports: map[string]string{
		engine.ReportMultiQC: filepath.Join(dir, "multiqc_report.html"), engine.ReportOutdir: dir}}
	a.selectNode("nf1")
	a.renderInspector()
	s, err := engine.NfSchemaFor(context.Background(), engine.NfRef{Local: filepath.Join(dir, "pipe")}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	a.nfParamsForm(a.p.Nodes[0], s)
	// nodo da remoto: copia offline assente, pulsante di download
	a.p.Nodes[0].NfPipeline, a.p.Nodes[0].NfOffline = "nf-core/demo", true
	a.renderInspector()
	if summary(a.p.Nodes[0]) != "nf-core/demo · offline" {
		t.Errorf("riepilogo: %q", summary(a.p.Nodes[0]))
	}
}
