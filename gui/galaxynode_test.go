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
