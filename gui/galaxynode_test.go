// PipeNode Studio — Guido Cauli

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const gxTestWorkflow = `{"a_galaxy_workflow": "true", "name": "QC", "steps": {
 "0": {"id": 0, "type": "data_input", "label": "reads", "tool_state": "{\"format\": [\"fastqsanger\"]}"},
 "1": {"id": 1, "type": "data_collection_input", "label": "samples", "tool_state": "{\"collection_type\": \"list\"}"},
 "2": {"id": 2, "type": "parameter_input", "label": "trim", "tool_state": "{\"parameter_type\": \"boolean\"}"},
 "3": {"id": 3, "type": "parameter_input", "label": "minq", "tool_state": "{\"parameter_type\": \"integer\", \"default\": 20}"},
 "4": {"id": 4, "type": "tool", "tool_id": "cat1", "tool_version": "1.0.0",
   "workflow_outputs": [{"label": "report", "output_name": "out_file1"}]}}}`

// Importazione, ispettore e porte di un nodo Galaxy.
func TestGalaxyNodeInspector(t *testing.T) {
	test.NewTempApp(t)
	t.Setenv("PNS_GALAXY_KEY", "k")
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	dir := t.TempDir()
	path := filepath.Join(dir, "qc.ga")
	os.WriteFile(path, []byte(gxTestWorkflow), 0o644)
	a.p = &engine.Pipeline{Dir: dir}
	n := defaultNode(engine.TypeGalaxy)
	n.ID = "gx1"
	a.p.Nodes = append(a.p.Nodes, n, &engine.Node{ID: "in", Type: engine.TypeInput, Source: engine.SourceText, Text: "x"})
	if err := a.gxSetWorkflow(n, path); err != nil {
		t.Fatal(err)
	}
	if n.GxWorkflow != "qc.ga" || n.Label != "QC" || strings.Join(n.InPorts(), ",") != "in,in2" {
		t.Fatalf("nodo: %+v %v", n, n.InPorts())
	}
	a.p.Edges = []engine.Edge{{From: "in.out", To: "gx1.in2"}}
	info := a.gxInfo(n)
	if !strings.Contains(info, "in2 → samples (list)") || !strings.Contains(info, "in → reads (fastqsanger)") {
		t.Errorf("info: %s", info)
	}
	a.selectNode("gx1")
	a.renderInspector()
	a.results["gx1"] = engine.Result{Node: "gx1", Status: engine.StOK, Reports: map[string]string{
		engine.ReportGxInvocation: "https://usegalaxy.it/workflows/invocations/abc", engine.ReportOutdir: dir,
		engine.ReportGxJobs: filepath.Join("..", "engine", "testdata", "gxwf", "jobs-usegalaxy.json")}}
	n.GxEngine = "planemo"
	a.renderInspector()
	// il workflow perde un ingresso: le porte e gli archi si aggiornano
	os.WriteFile(path, []byte(strings.Replace(gxTestWorkflow, `"data_collection_input", "label": "samples"`, `"parameter_input", "label": "samples"`, 1)), 0o644)
	a.renderInspector()
	if err := a.gxSetWorkflow(n, path); err != nil {
		t.Fatal(err)
	}
	if strings.Join(n.InPorts(), ",") != "in" || len(a.p.Edges) != 0 {
		t.Errorf("porte %v, archi %v", n.InPorts(), a.p.Edges)
	}
	if summary(n) != "qc.ga · planemo" {
		t.Errorf("riepilogo: %q", summary(n))
	}
}

// Dati del workflow: file per un dataset, elenco di coppie per una
// collezione, URL, tipo di dato e dati di test.
func TestGalaxyData(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	dir := t.TempDir()
	ga := strings.Replace(gxTestWorkflow, `"collection_type\": \"list\"`, `"collection_type\": \"list:paired\"`, 1)
	path := filepath.Join(dir, "qc.ga")
	os.WriteFile(path, []byte(ga), 0o644)
	os.MkdirAll(filepath.Join(dir, "raw"), 0o755)
	for _, f := range []string{"S1_R1.fastq.gz", "S1_R2.fastq.gz", "S2_R1.fastq.gz", "S2_R2.fastq.gz", "ref.fa", "x.fq"} {
		os.WriteFile(filepath.Join(dir, "raw", f), []byte("@r\n"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "qc-tests.yml"), []byte(`- doc: prova
  job:
    reads:
      class: File
      location: https://example.org/r.fastqsanger
      filetype: fastqsanger
    minq: 30
`), 0o644)
	a.p = &engine.Pipeline{Dir: dir}
	n := defaultNode(engine.TypeGalaxy)
	n.ID = "gx1"
	a.p.Nodes = append(a.p.Nodes, n)
	if err := a.gxSetWorkflow(n, path); err != nil {
		t.Fatal(err)
	}
	w, _ := engine.LoadGalaxyWorkflow(n.GxWorkflow, dir)
	a.selectNode("gx1")
	a.renderInspector()

	// un FASTA dove serve FASTQ: segnalato
	a.gxBindInput(n, 0, "reads", func(x *engine.Node) { x.Source, x.Path = engine.SourceFile, "raw/ref.fa" })
	up := engine.GxUpstream(a.p, n)
	if up["reads"] == nil || up["reads"].Path != "raw/ref.fa" {
		t.Fatalf("ingresso: %+v", up)
	}
	line := a.gxStateLine(engine.GxDataStatus(a.p, n, w)[0])
	if !strings.HasPrefix(line, "⚠") {
		t.Errorf("fasta per fastq: %s", line)
	}
	// stesso nodo riusato
	a.gxBindInput(n, 0, "reads", func(x *engine.Node) { x.Path = "raw/x.fq" })
	if len(a.p.Nodes) != 2 {
		t.Errorf("nodi: %d", len(a.p.Nodes))
	}
	up = engine.GxUpstream(a.p, n)
	line = a.gxStateLine(engine.GxDataStatus(a.p, n, w)[0])
	if !strings.HasPrefix(line, "✓") || !strings.Contains(line, "fastqsanger") {
		t.Errorf("fastq: %s", line)
	}

	// collezione di coppie dai file scelti
	in := *w.Input("samples")
	var paths []string
	for _, f := range []string{"S1_R1.fastq.gz", "S1_R2.fastq.gz", "S2_R1.fastq.gz", "S2_R2.fastq.gz"} {
		paths = append(paths, filepath.Join(dir, "raw", f))
	}
	a.gxSetList(n, 1, in, strings.Join(paths, "\n"))
	up = engine.GxUpstream(a.p, n)
	if up["samples"] == nil || !strings.Contains(up["samples"].Text, "S2\traw/S2_R1.fastq.gz\traw/S2_R2.fastq.gz") {
		t.Fatalf("elenco: %+v", up["samples"])
	}
	if src := engine.GxSources(a.p, n, w)["samples"]; len(src) != 4 {
		t.Errorf("sorgenti: %v", src)
	}

	// tipo di dato forzato e verifica locale senza errori di tipo
	a.gxSetFormat(n, "reads", "fastqsanger")
	if n.GxFormats["reads"] != "fastqsanger" {
		t.Error("tipo")
	}
	if iss := engine.GxInputProblems(w, n, engine.GxSources(a.p, n, w)); len(iss) != 0 {
		t.Errorf("problemi: %+v", iss)
	}

	// dati di test: URL e parametro
	tests := engine.FindGxTests(a.gxWorkflowPath(n))
	ts, err := engine.LoadGxTests(tests)
	if err != nil {
		t.Fatal(err)
	}
	a.gxApplyTest(n, engine.PlanGxTest(ts[0], w, dir, dir))
	up = engine.GxUpstream(a.p, n)
	if up["reads"].Source != engine.SourceText || strings.TrimSpace(up["reads"].Text) != "https://example.org/r.fastqsanger" || n.GxParams["minq"] != "30" {
		t.Errorf("test: %+v %v", up["reads"], n.GxParams)
	}
	a.renderInspector()
	if engine.GxParamProblem(*w.Input("minq"), "x") == "" {
		t.Error("parametro intero non controllato")
	}
}

func TestGalaxyDescribedTypes(t *testing.T) {
	w, err := engine.ParseGalaxyWorkflow([]byte(`{"a_galaxy_workflow":"true","name":"t","steps":{
"0":{"id":0,"type":"data_collection_input","label":"reads","annotation":"paired-end raw reads in fastqsanger or fastqsanger.gz format","tool_state":"{\"collection_type\":\"list:paired\"}","inputs":[{"name":"reads"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	in := *w.Input("reads")
	if s := gxExpected(in); !strings.Contains(s, "fastqsanger, fastqsanger.gz") || !strings.Contains(s, i18n.T("cli.gx.described")) {
		t.Errorf("atteso: %s", s)
	}
	f := gxFilters(in)
	if len(f) != 2 || !f[0].match("S1_R1.fq.gz") || f[0].match("ref.fa") {
		t.Errorf("filtri: %+v", f)
	}
}
