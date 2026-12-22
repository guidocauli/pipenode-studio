// PipeNode Studio — Guido Cauli
// Test del nodo Galaxy: lettura dei workflow (.ga e gxformat2), verifica sul
// server, esecuzione su un server Galaxy simulato e con un Planemo finto,
// export.

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const tsAwk = "toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_awk_tool/"
const tsBowtie = "toolshed.g2.bx.psu.edu/repos/devteam/bowtie2/bowtie2/"

func testGa() string {
	state := func(m map[string]any) string { b, _ := json.Marshal(m); return string(b) }
	wf := map[string]any{
		"a_galaxy_workflow": "true", "format-version": "0.1", "name": "RNA counts", "annotation": "test",
		"steps": map[string]any{
			"0": map[string]any{"id": 0, "type": "data_input", "label": "reference", "tool_state": state(map[string]any{"optional": false, "format": []string{"fasta"}})},
			"1": map[string]any{"id": 1, "type": "data_collection_input", "label": "reads", "tool_state": state(map[string]any{"optional": false, "collection_type": "list:paired"})},
			"2": map[string]any{"id": 2, "type": "parameter_input", "label": "min_len", "tool_state": state(map[string]any{"parameter_type": "integer", "optional": false})},
			"3": map[string]any{"id": 3, "type": "tool", "tool_id": tsAwk + "9.11+galaxy0", "tool_version": "9.11+galaxy0",
				"workflow_outputs": []any{map[string]any{"label": "counts", "output_name": "outfile"}}},
			"4": map[string]any{"id": 4, "type": "tool", "label": "join", "tool_id": "cat1", "tool_version": "1.0.0",
				"workflow_outputs": []any{map[string]any{"label": "per_sample", "output_name": "out_file1"}}},
			"5": map[string]any{"id": 5, "type": "subworkflow", "label": "align", "subworkflow": map[string]any{
				"name": "align", "steps": map[string]any{
					"0": map[string]any{"id": 0, "type": "data_input", "label": "in"},
					"1": map[string]any{"id": 1, "type": "tool", "tool_id": tsBowtie + "2.5.3+galaxy0", "tool_version": "2.5.3+galaxy0"},
				}}},
		},
	}
	b, _ := json.MarshalIndent(wf, "", " ")
	return string(b)
}

func TestParseGalaxyWorkflow(t *testing.T) {
	w, err := ParseGalaxyWorkflow([]byte(testGa()))
	if err != nil {
		t.Fatal(err)
	}
	if w.Name != "RNA counts" || len(w.Inputs) != 3 || len(w.Steps) != 3 || strings.Join(w.Outputs, ",") != "counts,per_sample" {
		t.Fatalf("%+v", w)
	}
	if got := strings.Join(w.DataInputs(), ","); got != "reference,reads" {
		t.Errorf("ingressi dati: %s", got)
	}
	if r := w.Input("reads"); r.Kind != GxInCollection || r.CollectionType != "list:paired" {
		t.Errorf("reads: %+v", r)
	}
	if m := w.Input("min_len"); m.Kind != GxInParameter || m.ParamType != "integer" {
		t.Errorf("min_len: %+v", m)
	}
	if w.Input("reference").Formats[0] != "fasta" || w.Steps[2].Sub != "align" {
		t.Errorf("formati/sottoworkflow: %+v %+v", w.Input("reference"), w.Steps[2])
	}
	f2 := `class: GalaxyWorkflow
label: Format2 test
inputs:
  - id: sheet
    type: data
    format: tabular
  - id: samples
    type: collection
    collection_type: list
  - id: threshold
    type: float
    default: 0.5
    optional: true
outputs:
  - id: result
    outputSource: cut/out_file1
steps:
  cut:
    tool_id: Cut1
    tool_version: 1.0.2
  sub:
    run:
      class: GalaxyWorkflow
      inputs: {}
      steps:
        - tool_id: sort1
          tool_version: 1.2.0
`
	w, err = ParseGalaxyWorkflow([]byte(f2))
	if err != nil {
		t.Fatal(err)
	}
	if !w.Format2 || w.Name != "Format2 test" || strings.Join(w.DataInputs(), ",") != "sheet,samples" ||
		w.Input("threshold").Default != "0.5" || len(w.Steps) != 2 || w.Outputs[0] != "result" {
		t.Errorf("gxformat2: %+v", w)
	}
	if _, err := ParseGalaxyWorkflow([]byte("nodes: []")); err == nil {
		t.Error("file qualsiasi accettato come workflow")
	}
}

// Workflow reale dell'Intergalactic Workflow Commission (licenza MIT).
func TestParseIWCWorkflow(t *testing.T) {
	w, err := LoadGalaxyWorkflow("testdata/gxwf/rnaseq-pe.ga", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Inputs) != 11 || w.Inputs[0].Kind != GxInCollection || w.Inputs[0].CollectionType != "list:paired" ||
		len(w.DataInputs()) != 3 || len(w.Steps) < 30 || len(w.Outputs) == 0 {
		t.Errorf("%s: %d ingressi, %d dati, %d passi, %d uscite", w.Name, len(w.Inputs), len(w.DataInputs()), len(w.Steps), len(w.Outputs))
	}
}

func TestGalaxyWorkflowURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://usegalaxy.eu/published/workflow?id=f2db41e1fa331b3e":     "https://usegalaxy.eu/api/workflows/f2db41e1fa331b3e/download?format=json-download",
		"https://usegalaxy.it/workflows/run?id=abc123":                    "https://usegalaxy.it/api/workflows/abc123/download?format=json-download",
		"https://usegalaxy.org/api/workflows/abc":                         "https://usegalaxy.org/api/workflows/abc/download?format=json-download",
		"https://github.com/galaxyproject/iwc/blob/main/workflows/x/x.ga": "https://raw.githubusercontent.com/galaxyproject/iwc/main/workflows/x/x.ga",
		"https://example.org/wf.ga":                                       "https://example.org/wf.ga",
	} {
		if got := GalaxyWorkflowURL(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// fakeGalaxy simula le API di Galaxy usate dal nodo.
type fakeGalaxy struct {
	mu          sync.Mutex
	srv         *httptest.Server
	tools       []GalaxyTool
	datasets    map[string][]byte
	names       map[string]string
	collections map[string][]map[string]any
	workflows   int
	invInputs   map[string]any
	polls       int
	failJob     bool
	cancelled   bool
	next        int
}

func newFakeGalaxy(t *testing.T) *fakeGalaxy {
	g := &fakeGalaxy{datasets: map[string][]byte{}, names: map[string]string{}, collections: map[string][]map[string]any{},
		tools: []GalaxyTool{{ID: tsAwk + "9.10+galaxy0", Version: "9.10+galaxy0"}, {ID: "cat1", Version: "1.0.0"}}}
	id := func(p string) string { g.next++; return fmt.Sprintf("%s%04d", p, g.next) }
	js := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.Header.Get("x-api-key") != "k3y" && r.URL.Path != "/api/version" {
			http.Error(w, `{"err_msg":"auth"}`, 403)
			return
		}
		p := r.URL.Path
		switch {
		case p == "/api/version":
			js(w, map[string]string{"version_major": "25.1"})
		case p == "/api/tools" && r.Method == "GET":
			js(w, g.tools)
		case p == "/api/tools" && r.Method == "POST":
			if r.ContentLength <= 0 {
				http.Error(w, "length required", 411) // come il server WSGI di Galaxy
				return
			}
			if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				var body struct {
					Tool   string            `json:"tool_id"`
					Hist   string            `json:"history_id"`
					Inputs map[string]string `json:"inputs"`
				}
				json.NewDecoder(r.Body).Decode(&body)
				u := body.Inputs["files_0|url_paste"]
				if body.Tool != "upload1" || body.Hist == "" || !strings.HasPrefix(u, "https://") {
					http.Error(w, "bad url upload", 400)
					return
				}
				d := id("d")
				g.datasets[d], g.names[d] = []byte(u), body.Inputs["files_0|NAME"]+"|"+body.Inputs["file_type"]
				js(w, map[string]any{"outputs": []any{map[string]string{"id": d}}})
				return
			}
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			var in map[string]string
			json.Unmarshal([]byte(r.FormValue("inputs")), &in)
			f, _, err := r.FormFile("files_0|file_data")
			if err != nil || r.FormValue("tool_id") != "upload1" || r.FormValue("history_id") == "" {
				http.Error(w, "bad upload", 400)
				return
			}
			b, _ := io.ReadAll(f)
			d := id("d")
			g.datasets[d], g.names[d] = b, in["files_0|NAME"]+"|"+in["file_type"]
			js(w, map[string]any{"outputs": []any{map[string]string{"id": d}}})
		case p == "/api/workflows" && r.Method == "POST":
			g.workflows++
			js(w, map[string]string{"id": "wf1"})
		case p == "/api/workflows/wf1":
			js(w, map[string]any{"inputs": map[string]any{"0": map[string]string{"label": "reference"},
				"1": map[string]string{"label": "reads"}, "2": map[string]string{"label": "min_len"}}})
		case p == "/api/histories" && r.Method == "POST":
			js(w, map[string]string{"id": id("h")})
		case strings.HasSuffix(p, "/contents") && r.Method == "POST":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			c := id("c")
			for _, e := range body["element_identifiers"].([]any) {
				g.collections[c] = append(g.collections[c], e.(map[string]any))
			}
			g.collections[c+"type"] = []map[string]any{{"type": body["collection_type"]}}
			js(w, map[string]string{"id": c})
		case p == "/api/workflows/wf1/invocations":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			g.invInputs = body["inputs"].(map[string]any)
			if body["allow_tool_state_corrections"] != true {
				http.Error(w, `{"err_msg":"Workflow step has upgrade messages"}`, 400)
				return
			}
			g.polls = 0
			js(w, map[string]string{"id": "inv1", "state": "new"})
		case p == "/api/invocations/inv1" && r.Method == "DELETE":
			g.cancelled = true
			js(w, map[string]string{})
		case p == "/api/invocations/inv1":
			g.polls++
			st := "ready"
			if g.polls > 1 {
				st = "scheduled"
			}
			js(w, map[string]any{"state": st, "outputs": map[string]any{"counts": map[string]string{"id": "o1", "src": "hda"}},
				"output_collections": map[string]any{"per_sample": map[string]string{"id": "oc1", "src": "hdca"}}})
		case p == "/api/invocations/inv1/jobs_summary":
			s := map[string]int{"running": 1, "queued": 1}
			if g.polls > 1 {
				s = map[string]int{"ok": 3}
				if g.failJob {
					s = map[string]int{"ok": 1, "error": 1, "paused": 1}
				}
			}
			js(w, map[string]any{"states": s})
		case p == "/api/jobs" && r.URL.Query().Get("state") == "error":
			js(w, []any{map[string]string{"id": "j9", "tool_id": tsBowtie + "2.5.3+galaxy0", "state": "error"}})
		case p == "/api/jobs/j9":
			js(w, map[string]any{"exit_code": 137, "tool_stderr": "line1\nout of memory"})
		case p == "/api/jobs":
			js(w, []any{map[string]string{"id": "j1", "tool_id": "cat1", "state": "ok"}})
		case p == "/api/jobs/j1/metrics":
			js(w, []any{map[string]string{"name": "runtime_seconds", "value": "12"}})
		case p == "/api/invocations/inv1/report":
			js(w, map[string]string{"markdown": "# Report\n", "title": "r"})
		case p == "/api/invocations/inv1/prepare_store_download":
			js(w, map[string]string{"storage_request_id": "s1"})
		case p == "/api/short_term_storage/s1/ready":
			w.Write([]byte("true"))
		case p == "/api/short_term_storage/s1":
			w.Write([]byte("PKzip"))
		case strings.HasPrefix(p, "/api/datasets/d"):
			js(w, gxDataset{ID: "d", Name: "up", Extension: "txt", State: "ok"})
		case p == "/api/datasets/o1":
			js(w, gxDataset{ID: "o1", Name: "counts", Extension: "tabular", State: "ok"})
		case p == "/api/datasets/o1/display":
			w.Write([]byte("gene\t5\n"))
		case strings.HasPrefix(p, "/api/datasets/e") && !strings.HasSuffix(p, "/display"):
			js(w, gxDataset{ID: "x", Name: "x", Extension: "txt", State: "ok"})
		case strings.HasPrefix(p, "/api/datasets/e"):
			w.Write([]byte(strings.TrimSuffix(strings.TrimPrefix(p, "/api/datasets/"), "/display")))
		case p == "/api/dataset_collections/oc1":
			el := func(name, id string) map[string]any {
				return map[string]any{"element_identifier": name, "element_type": "hda", "object": map[string]string{"id": id}}
			}
			js(w, map[string]any{"elements": []any{el("S1", "e1"), el("S2", "e2"),
				map[string]any{"element_identifier": "nested", "element_type": "dataset_collection",
					"object": map[string]any{"elements": []any{el("deep", "e3")}}}}})
		default:
			http.Error(w, "not found: "+r.Method+" "+p, 404)
		}
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func galaxyEnv(t *testing.T) {
	t.Setenv("PNS_GALAXY_KEY", "k3y")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	GalaxyPoll = 10 * time.Millisecond
	t.Cleanup(func() { GalaxyPoll = 5 * time.Second })
}

func TestCheckGalaxyWorkflow(t *testing.T) {
	galaxyEnv(t)
	g := newFakeGalaxy(t)
	w, _ := ParseGalaxyWorkflow([]byte(testGa()))
	n := &Node{Type: TypeGalaxy, GxParams: map[string]string{"min_len": "20"}}
	c := CheckGalaxyWorkflow(context.Background(), w, n, g.srv.URL, map[string]bool{"reference": true, "reads": true})
	if c.Verdict != GxBlocked || c.Missing != 1 || c.Other != 1 {
		t.Fatalf("%+v\n%s", c, c.Text())
	}
	txt := c.Text()
	for _, want := range []string{"bowtie2", "9.10+galaxy0", "align ›"} {
		if !strings.Contains(txt, want) {
			t.Errorf("verifica senza %q:\n%s", want, txt)
		}
	}
	// con bowtie2 installato: solo una differenza di versione
	g.tools = append(g.tools, GalaxyTool{ID: tsBowtie + "2.5.3+galaxy0", Version: "2.5.3+galaxy0"})
	galaxyToolList(context.Background(), g.srv.URL, true)
	c = CheckGalaxyWorkflow(context.Background(), w, n, g.srv.URL, map[string]bool{"reference": true, "reads": true})
	if c.Verdict != GxDiffers {
		t.Errorf("atteso eseguibile con differenze:\n%s", c.Text())
	}
	// ingresso scollegato e parametro mancante
	c = CheckGalaxyWorkflow(context.Background(), w, &Node{}, g.srv.URL, map[string]bool{"reference": true})
	if c.Verdict != GxBlocked || !strings.Contains(c.Text(), "reads") || !strings.Contains(c.Text(), "min_len") {
		t.Errorf("ingressi:\n%s", c.Text())
	}
}

func galaxyPipe(t *testing.T, server string) *Pipeline {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "rna.ga"), []byte(testGa()), 0o644)
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	for _, f := range []string{"S1_R1.fastq.gz", "S1_R2.fastq.gz", "S2_1.fq", "S2_2.fq"} {
		os.WriteFile(filepath.Join(dir, "data", f), []byte("@"+f+"\n"), 0o644)
	}
	w, _ := ParseGalaxyWorkflow([]byte(testGa()))
	n := NewGalaxyNode("rna.ga", w, server)
	n.GxServer = server
	n.GxParams = map[string]string{"min_len": "{var:minlen}"}
	return &Pipeline{Dir: dir, Vars: []Var{{Name: "minlen", Value: "20"}}, Nodes: []*Node{
		{ID: "ref", Type: TypeInput, Source: SourceText, Text: ">chr1\nACGT\n"},
		{ID: "reads", Type: TypeInput, Source: SourceText, Text: "data/S1_R1.fastq.gz\ndata/S1_R2.fastq.gz\ndata/S2_1.fq\ndata/S2_2.fq\n"},
		n,
	}, Edges: []Edge{{From: "ref.out", To: n.ID + ".in"}, {From: "reads.out", To: n.ID + ".in2"}}}
}

func TestGalaxyNodeRun(t *testing.T) {
	galaxyEnv(t)
	g := newFakeGalaxy(t)
	p := galaxyPipe(t, g.srv.URL)
	id := p.Nodes[2].ID
	if id != "gx_rna_counts" || strings.Join(p.Nodes[2].InPorts(), ",") != "in,in2" {
		t.Fatalf("nodo: %s %v", id, p.Nodes[2].InPorts())
	}
	var progress []string
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, func(r Result) {
		if r.Node == id && r.Status == StRunning && r.Message != "" {
			progress = append(progress, r.Message)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	oc := outs[id]
	if oc.Result.Status != StOK {
		t.Fatalf("%s: %s", oc.Result.Status, oc.Result.Message)
	}
	// caricamenti: riferimento in fasta, letture come lista di coppie
	var names []string
	for _, v := range g.names {
		names = append(names, v)
	}
	sort.Strings(names)
	if strings.Join(names, " ") != "S1_R1.fastq.gz|fastqsanger.gz S1_R2.fastq.gz|fastqsanger.gz S2_1.fq|fastqsanger S2_2.fq|fastqsanger reference|fasta" {
		t.Errorf("caricamenti: %v", names)
	}
	var pairs []string
	for k, els := range g.collections {
		if strings.HasSuffix(k, "type") {
			continue
		}
		for _, e := range els {
			sub := e["element_identifiers"].([]any)
			pairs = append(pairs, fmt.Sprintf("%s:%s/%s", e["name"], sub[0].(map[string]any)["name"], sub[1].(map[string]any)["name"]))
		}
	}
	sort.Strings(pairs)
	if strings.Join(pairs, " ") != "S1:forward/reverse S2:forward/reverse" {
		t.Errorf("coppie: %v", pairs)
	}
	if v := g.invInputs["2"]; v != 20.0 {
		t.Errorf("parametro min_len: %#v (%v)", v, g.invInputs)
	}
	if src := g.invInputs["1"].(map[string]any)["src"]; src != "hdca" {
		t.Errorf("collezione: %v", g.invInputs["1"])
	}
	// uscite
	outdir := filepath.Join(GxLaunchDir(p, id), "outputs")
	want := []string{"counts.tabular", "per_sample/S1.txt", "per_sample/S2.txt", "per_sample/nested/deep.txt"}
	got := string(oc.Outputs["out"].Data)
	for _, f := range want {
		if !strings.Contains(got, filepath.Join(outdir, f)+"\n") {
			t.Errorf("uscita %s assente:\n%s", f, got)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(outdir, "counts.tabular")); string(b) != "gene\t5\n" {
		t.Errorf("counts: %q", b)
	}
	rep := oc.Result.Reports
	if !strings.HasSuffix(rep[ReportGxInvocation], "/workflows/invocations/inv1") || !strings.Contains(rep[ReportGxHistory], "/histories/view?id=") ||
		rep[ReportGxReport] == "" || rep[ReportGxCrate] == "" || rep[ReportGxJobs] == "" {
		t.Errorf("report: %+v", rep)
	}
	jb, _ := os.ReadFile(rep[ReportGxJobs])
	if !strings.Contains(string(jb), "runtime_seconds") {
		t.Errorf("metriche dei job: %s", jb)
	}
	if len(progress) < 3 {
		t.Errorf("avanzamento: %v", progress)
	}
	h := GxHistory(p, id)
	if len(h) != 1 || !h[0].OK || h[0].Pipeline != "RNA counts" {
		t.Errorf("cronologia: %+v", h)
	}
	// storico: link al server e report copiati
	rec, err := Record(p, "", ModeFull, "test", time.Now(), outs, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, nr := range rec.Nodes {
		if nr.ID == id {
			if nr.Reports[ReportGxInvocation] != rep[ReportGxInvocation] || !strings.HasPrefix(nr.Reports[ReportGxReport], "reports/") ||
				!strings.Contains(nr.Command, "@ "+g.srv.URL) {
				t.Errorf("storico: %+v", nr)
			}
		}
	}
	if err := ExportCrate(rec, filepath.Join(t.TempDir(), "crate")); err != nil {
		t.Errorf("RO-Crate: %v", err)
	}

	// secondo run: il workflow già caricato viene riusato
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if g.workflows != 1 {
		t.Errorf("workflow caricato %d volte", g.workflows)
	}
	// job non riuscito
	g.failJob = true
	outs, _ = Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	oc = outs[id]
	if oc.Result.Status != StError || !strings.Contains(oc.Result.Message, "bowtie2 (exit 137): line1 · out of memory") {
		t.Errorf("errore: %s %s", oc.Result.Status, oc.Result.Message)
	}
	// anteprima: il nodo non parte
	outs, _ = Run(context.Background(), p, Options{Mode: ModeSample}, nil)
	if outs[id].Result.Status != StWaiting {
		t.Errorf("anteprima: %s", outs[id].Result.Status)
	}
}

func TestGalaxyNodeCancel(t *testing.T) {
	galaxyEnv(t)
	g := newFakeGalaxy(t)
	p := galaxyPipe(t, g.srv.URL)
	GalaxyPoll = time.Second
	g.polls = -1000 // l'invocazione resta in corso
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			time.Sleep(20 * time.Millisecond)
			g.mu.Lock()
			started := g.invInputs != nil
			g.polls = -1000
			g.mu.Unlock()
			if started {
				cancel()
				return
			}
		}
	}()
	outs, _ := Run(ctx, p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if st := outs[p.Nodes[2].ID].Result.Status; st != StCancelled {
		t.Errorf("stato: %s %s", st, outs[p.Nodes[2].ID].Result.Message)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.cancelled {
		t.Error("invocazione non annullata sul server")
	}
}

func TestGalaxyNodePlanemo(t *testing.T) {
	galaxyEnv(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "planemo")
	os.WriteFile(bin, []byte(`#!/bin/sh
cp "$3" "$PWD/job.seen"
while [ $# -gt 0 ]; do [ "$1" = "--output_directory" ] && out="$2"; shift; done
mkdir -p "$out" && echo done > "$out/counts.tabular"
`), 0o755)
	t.Setenv("PNS_PLANEMO", bin)
	p := galaxyPipe(t, "")
	n := p.Nodes[2]
	n.GxEngine, n.GxServer = "planemo", ""
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	oc := outs[n.ID]
	if oc.Result.Status != StOK || !strings.Contains(string(oc.Outputs["out"].Data), "counts.tabular") {
		t.Fatalf("%s %s", oc.Result.Status, oc.Result.Message)
	}
	job, _ := os.ReadFile(filepath.Join(GxLaunchDir(p, n.ID), "job.seen"))
	for _, want := range []string{"min_len: 20", "class: Collection", "collection_type: list:paired", "collection_type: paired", "identifier: S1", "identifier: forward", "filetype: fastqsanger.gz", "class: File", "filetype: fasta"} {
		if !strings.Contains(string(job), want) {
			t.Errorf("job.yml senza %q:\n%s", want, job)
		}
	}
}

func TestGalaxyNodeExportAndFormat(t *testing.T) {
	p := galaxyPipe(t, "https://usegalaxy.eu")
	if RequiredFormat(p) != 8 {
		t.Errorf("formato %d", RequiredFormat(p))
	}
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	q, err := Parse(b)
	if err != nil || strings.Join(q.Nodes[2].GxInputs, ",") != "reference,reads" || q.Nodes[2].GxParams["min_len"] != "{var:minlen}" {
		t.Fatalf("rilettura: %v\n%s", err, b)
	}
	sh, err := ExportBash(p, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"galaxy run", "--server", "--input 'reference'=", "--input 'reads'=", "--param 'min_len'="} {
		if !strings.Contains(sh, want) {
			t.Errorf("script senza %q", want)
		}
	}
	if b, err := exec.Command("bash", "-n", "-c", sh).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, b)
	}
	for _, f := range []string{FormatNextflow, FormatSnakemake, FormatCWL} {
		if _, err := ExportFiles(p, "test", f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	p.Nodes[2].GxWorkflow = ""
	if _, err := p.Validate(); err == nil {
		t.Error("nodo senza workflow accettato")
	}
}

// Riferimento da URL, letture da file e da URL nella stessa collezione.
func TestGalaxyNodeRunURL(t *testing.T) {
	galaxyEnv(t)
	g := newFakeGalaxy(t)
	p := galaxyPipe(t, g.srv.URL)
	p.Nodes[0].Text = "https://example.org/ref/genome.fa?dl=1\n"
	p.Nodes[1].Text = "S1\tdata/S1_R1.fastq.gz\tdata/S1_R2.fastq.gz\nW\thttps://example.org/W_1.fq.gz\thttps://example.org/W_2.fq.gz\n"
	id := p.Nodes[2].ID
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := outs[id].Result; r.Status != StOK {
		t.Fatalf("%s: %s", r.Status, r.Message)
	}
	var names []string
	for _, v := range g.names {
		names = append(names, v)
	}
	sort.Strings(names)
	want := "S1_R1.fastq.gz|fastqsanger.gz S1_R2.fastq.gz|fastqsanger.gz W_1.fq.gz|fastqsanger.gz W_2.fq.gz|fastqsanger.gz genome.fa|fasta"
	if strings.Join(names, " ") != want {
		t.Errorf("caricamenti: %v", names)
	}
}
