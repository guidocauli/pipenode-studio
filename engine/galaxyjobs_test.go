// PipeNode Studio — Guido Cauli

package engine

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Job reali di un'invocazione su usegalaxy.it (id sostituiti).
func TestGxJobsSummary(t *testing.T) {
	s, err := GxJobsSummaryFile("testdata/gxwf/jobs-usegalaxy.json")
	if err != nil {
		t.Fatal(err)
	}
	if s.Total.Jobs != 5 || len(s.Tools) != 4 || s.Total.WallS != 60 || s.Total.Cores != 1 || s.Total.AllocMB != 2048 {
		t.Fatalf("totale: %+v", s.Total)
	}
	cat := s.Tools[0]
	if cat.Tool != "cat1" || cat.Jobs != 2 || cat.WallS != 30 || int(cat.CPUS) != 16 || !cat.Oversized() {
		t.Errorf("cat1: %+v", cat)
	}
	for _, x := range s.Tools {
		if x.Tool == "__FLATTEN__" && (x.Metrics || x.WallS != 0) {
			t.Errorf("flatten: %+v", x)
		}
	}
	txt := s.Text()
	if !strings.Contains(txt, "cat1") || !strings.Contains(txt, "2.0 GB") || !strings.Contains(txt, "254 MB") {
		t.Errorf("tabella:\n%s", txt)
	}
	if l := s.Line(); !strings.Contains(l, "60 s") || !strings.Contains(l, "5") {
		t.Errorf("riga: %s", l)
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

// L'RO-Crate dell'invocazione diventa un crate annidato in quello del run.
func TestGalaxyNestedCrate(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "invocation-rocrate.zip")
	writeZip(t, z, map[string]string{"ro-crate-metadata.json": `{"@graph": []}`, "workflows/wf.ga": "{}", "jobs_attrs.txt": "[]"})
	jobs := filepath.Join(dir, "jobs.json")
	b, _ := os.ReadFile("testdata/gxwf/jobs-usegalaxy.json")
	os.WriteFile(jobs, b, 0o644)
	p := &Pipeline{Dir: dir, Nodes: []*Node{{ID: "gx", Type: TypeGalaxy, GxWorkflow: "wf.ga"}}}
	outs := map[string]*Outcome{"gx": {Result: Result{Node: "gx", Status: StOK, Reports: map[string]string{
		ReportGxCrate: z, ReportGxJobs: jobs, ReportGxHistory: "https://usegalaxy.it/histories/view?id=x"}}}}
	rec, err := Record(p, "", ModeFull, "test", time.Now(), outs, nil)
	if err != nil {
		t.Fatal(err)
	}
	nr := rec.Nodes[0]
	if nr.Reports[ReportGxCrate] != "reports/gx/galaxy-crate/" {
		t.Fatalf("report: %+v", nr.Reports)
	}
	meta, _ := CrateMetadata(rec)
	for _, want := range []string{`"reports/gx/galaxy-crate/"`, `"https://w3id.org/ro/crate"`, `"reports/gx/galaxy-crate/ro-crate-metadata.json"`} {
		if !strings.Contains(string(meta), want) {
			t.Errorf("metadati senza %s", want)
		}
	}
	for _, dest := range []string{filepath.Join(t.TempDir(), "c"), filepath.Join(t.TempDir(), "c.zip")} {
		if err := ExportCrate(rec, dest); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "c")
	ExportCrate(rec, out)
	for _, f := range []string{"reports/gx/galaxy-crate/ro-crate-metadata.json", "reports/gx/galaxy-crate/workflows/wf.ga"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	html := RunReportHTML(rec)
	if !strings.Contains(html, "cat1") || !strings.Contains(html, `class="warn"`) {
		t.Error("report HTML senza i job Galaxy")
	}
	// percorsi pericolosi rifiutati
	bad := filepath.Join(dir, "bad.zip")
	writeZip(t, bad, map[string]string{"ro-crate-metadata.json": "{}", "../../evil": "x"})
	if err := extractCrateZip(bad, filepath.Join(dir, "x")); err == nil {
		t.Error("percorso fuori dalla cartella accettato")
	}
}
