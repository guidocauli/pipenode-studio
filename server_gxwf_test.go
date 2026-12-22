// PipeNode Studio — Guido Cauli

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGxDataAPI(t *testing.T) {
	dir := t.TempDir()
	b, err := os.ReadFile(filepath.Join("engine", "testdata", "gxwf", "filter-matrix.ga"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "fm.ga"), b, 0o644)
	os.WriteFile(filepath.Join(dir, "m.csv"), []byte("g,a\nx,1\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "fm-tests.yml"), []byte("- doc: t\n  job:\n    input table:\n      class: File\n      path: m.csv\n    number of features to keep: 2\n"), 0o644)
	body := `{"node":"gx","pipeline":{"name":"p","dir":` + jsonStr(dir) + `,"nodes":[
{"id":"m","type":"input","source":"file","path":"m.csv","pos":[0,0]},
{"id":"gx","type":"galaxy","gx_workflow":"fm.ga","gx_inputs":["input table"],"pos":[300,0]}],
"edges":[{"from":"m.out","to":"gx.in"}]}}`
	s := &server{cwd: dir}
	rec := httptest.NewRecorder()
	s.handleGxData(rec, httptest.NewRequest("POST", "/api/gxwf/data", strings.NewReader(body)))
	var out struct {
		States []struct {
			Label, State string
			Expected     []string
			Inferred     bool
		}
		Tests []struct {
			Doc    string
			Inputs []struct{ Label, Path string }
			Params map[string]string
		}
		Error string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Error != "" {
		t.Fatalf("%v %s", err, rec.Body.String())
	}
	if len(out.States) != 1 || out.States[0].State != "convert" || !out.States[0].Inferred || out.States[0].Expected[0] != "tabular" {
		t.Errorf("stato: %s", rec.Body.String())
	}
	if len(out.Tests) != 1 || out.Tests[0].Inputs[0].Path != "m.csv" || out.Tests[0].Params["number of features to keep"] != "2" {
		t.Errorf("test: %s", rec.Body.String())
	}
}

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
