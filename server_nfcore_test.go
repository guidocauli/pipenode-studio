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

func TestNfSchemaAPI(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pipe"), 0o755)
	os.WriteFile(filepath.Join(dir, "pipe", "nextflow_schema.json"), []byte(`{"title":"t","$defs":{"g":{"title":"G","properties":{"n":{"type":"integer","default":2}}}},"allOf":[{"$ref":"#/$defs/g"}]}`), 0o644)
	s := &server{cwd: dir}
	rec := httptest.NewRecorder()
	s.handleNfSchema(rec, httptest.NewRequest("POST", "/api/nfcore/schema", strings.NewReader(`{"pipeline":"./pipe"}`)))
	var out struct {
		Params []struct{ Name, Type, Default string }
		Local  bool
		Error  string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Error != "" || !out.Local ||
		len(out.Params) != 1 || out.Params[0].Name != "n" || out.Params[0].Default != "2" {
		t.Fatalf("%v %s", err, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	s.handleNfSchema(rec, httptest.NewRequest("POST", "/api/nfcore/schema", strings.NewReader(`{"pipeline":"./missing"}`)))
	if !strings.Contains(rec.Body.String(), "error") {
		t.Errorf("cartella inesistente: %s", rec.Body.String())
	}
}
