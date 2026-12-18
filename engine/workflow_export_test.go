// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Test degli export Nextflow e CWL: struttura sempre, esecuzione reale
// con nextflow/cwltool solo se richiesta (PNS_TEST_NEXTFLOW, PNS_TEST_CWL).

package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func examplesEN(t *testing.T) (string, []string) {
	t.Helper()
	src := filepath.Join("..", "examples", "en")
	dir := t.TempDir()
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	var pipes []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(src, e.Name()))
		os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644)
		if strings.HasSuffix(e.Name(), ".pipe.yaml") {
			pipes = append(pipes, e.Name())
		}
	}
	return dir, pipes
}

func TestExportNextflow(t *testing.T) {
	dir, pipes := examplesEN(t)
	for _, name := range pipes {
		p, err := Load(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files, err := ExportFiles(p, "t", FormatNextflow)
		if err != nil {
			t.Fatal(err)
		}
		nf, cfg := nfSources(files), files["nextflow.config"]
		if strings.Contains(nf, "enable.dsl") {
			t.Errorf("%s: direttiva DSL non necessaria\n%s", name, nf)
		}
		for _, prof := range []string{"slurm", "htcondor", "conda", "docker", "test"} {
			if !strings.Contains(cfg, prof+" ") {
				t.Errorf("%s: profilo %s mancante", name, prof)
			}
		}
		// struttura del template nf-core
		slug := nfSlug(p.Name)
		for _, f := range []string{".nf-core.yml", ".gitattributes", "LICENSE", "README.md", "CHANGELOG.md", "CITATIONS.md",
			"conf/base.config", "conf/modules.config", "conf/test.config", "conf/test_full.config", "docs/README.md",
			"docs/usage.md", "docs/output.md", "modules.json", "nf-test.config", "tests/default.nf.test",
			"workflows/" + slug + ".nf", "subworkflows/local/utils_nfcore_" + slug + "_pipeline/main.nf",
			"subworkflows/nf-core/utils_nfschema_plugin/main.nf"} {
			if _, ok := files[f]; !ok {
				t.Errorf("%s: %s mancante", name, f)
			}
		}
		for f, c := range files {
			if strings.Contains(c, nfTokName) || strings.Contains(c, nfTokDesc) || strings.Contains(c, nfTokAuthor) || strings.Contains(c, "TODO nf-core") {
				t.Errorf("%s: segnaposto o TODO del template in %s", name, f)
			}
		}
		if !strings.Contains(cfg, "params.outdir") || !strings.Contains(cfg, "input                      = null") {
			t.Errorf("%s: parametri nf-core mancanti", name)
		}
		var schema map[string]interface{}
		if err := json.Unmarshal([]byte(files["nextflow_schema.json"]), &schema); err != nil || schema["$defs"] == nil {
			t.Errorf("%s: nextflow_schema.json: %v", name, err)
		}
		order, _ := p.Validate()
		for _, n := range order {
			if _, ok := files["bin/pns_"+sanitize(n.ID)+".sh"]; !ok {
				t.Errorf("%s: bin/pns_%s.sh mancante", name, n.ID)
			}
			mod := files[nfModule(n.ID)]
			if !strings.Contains(mod, "pns_"+sanitize(n.ID)+".sh") || !strings.Contains(files["workflows/"+slug+".nf"], "include { "+nfName(n.ID)+" }") ||
				!strings.Contains(files["conf/modules.config"], "withName: '"+nfName(n.ID)+"'") || files[strings.TrimSuffix(nfModule(n.ID), "main.nf")+"meta.yml"] == "" {
				t.Errorf("%s: il modulo del nodo %s non esegue il suo passo", name, n.ID)
			}
		}
		if os.Getenv("PNS_TEST_NEXTFLOW") == "" {
			continue
		}
		if _, err := exec.LookPath("nextflow"); err != nil {
			t.Skip("nextflow non disponibile")
		}
		withPipeNodeBinary(t)
		outs := run(t, p, Options{Mode: ModeFull, RunEffects: true})
		out := t.TempDir()
		if err := WriteSteps(files, out); err != nil {
			t.Fatal(err)
		}
		lint := exec.Command("nextflow", "lint", ".")
		lint.Dir = out
		if b, err := lint.CombinedOutput(); err != nil || !strings.Contains(string(b), "had no errors") {
			t.Errorf("%s: nextflow lint: %v\n%s", name, err, b)
		}
		cmd := exec.Command("nextflow", "-q", "run", "main.nf", "--outdir", "results", "--publish_all", "true")
		cmd.Dir = out
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: nextflow: %v\n%s", name, err, b)
		}
		compareWork(t, name, p, outs, filepath.Join(out, "results"))
	}
}

func compareWork(t *testing.T, name string, p *Pipeline, outs map[string]*Outcome, work string) {
	t.Helper()
	order, _ := p.Validate()
	for _, n := range order {
		oc := outs[n.ID]
		if oc == nil || oc.Outputs == nil || oc.Outputs["out"] == nil || n.Type == TypeCondition {
			continue
		}
		got, _ := os.ReadFile(filepath.Join(work, n.ID+".out"))
		if string(got) != string(oc.Outputs["out"].Data) {
			t.Errorf("%s nodo %s: %q, motore %q", name, n.ID, got, oc.Outputs["out"].Data)
		}
	}
}

// withPipeNodeBinary compila pipenode e lo mette nel PATH: i passi dei nodi
// "for each" e delle sotto-pipeline lo richiamano.
var dpBin string

func withPipeNodeBinary(t *testing.T) {
	t.Helper()
	if dpBin == "" {
		d, err := os.MkdirTemp("", "dpbin")
		if err != nil {
			t.Fatal(err)
		}
		if b, err := exec.Command("go", "build", "-o", filepath.Join(d, "pipenode"), "..").CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, b)
		}
		dpBin = d
	}
	t.Setenv("PATH", dpBin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestExportCWL(t *testing.T) {
	dir, pipes := examplesEN(t)
	for _, name := range pipes {
		p, err := Load(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files, err := ExportFiles(p, "t", FormatCWL)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Version string                   `yaml:"cwlVersion"`
			Graph   []map[string]interface{} `yaml:"$graph"`
		}
		if err := yaml.Unmarshal([]byte(files["workflow.cwl"]), &doc); err != nil {
			t.Fatalf("%s: workflow.cwl non è YAML valido: %v", name, err)
		}
		if doc.Version != "v1.2" {
			t.Errorf("%s: cwlVersion %q", name, doc.Version)
		}
		var main map[string]interface{}
		ids := map[string]bool{}
		for _, g := range doc.Graph {
			id, _ := g["id"].(string)
			if ids[id] {
				t.Errorf("%s: id duplicato %s nel $graph", name, id)
			}
			ids[id] = true
			if id == "main" || id == "#main" {
				main = g
			}
		}
		if main == nil || main["class"] != "Workflow" {
			t.Fatalf("%s: workflow main mancante", name)
		}
		if len(main["outputs"].(map[string]interface{})) == 0 {
			t.Errorf("%s: nessuna uscita del workflow", name)
		}
		var job map[string]interface{}
		if err := yaml.Unmarshal([]byte(files["inputs.yml"]), &job); err != nil {
			t.Errorf("%s: inputs.yml: %v", name, err)
		}
		if os.Getenv("PNS_TEST_CWL") == "" {
			continue
		}
		if _, err := exec.LookPath("cwltool"); err != nil {
			t.Skip("cwltool non disponibile")
		}
		outs := run(t, p, Options{Mode: ModeFull})
		wd := t.TempDir()
		for k, v := range files {
			os.WriteFile(filepath.Join(wd, k), []byte(v), 0o644)
		}
		cmd := exec.Command("cwltool", "--quiet", "--outdir", filepath.Join(wd, "out"), "workflow.cwl", "inputs.yml")
		cmd.Dir = wd
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: cwltool: %v\n%s", name, err, b)
		}
		var res map[string]struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatalf("%s: uscita di cwltool: %v\n%s", name, err, b)
		}
		checked := 0
		for _, n := range p.Nodes {
			r, ok := res[cwlID(n.ID)]
			if !ok || r.Path == "" {
				continue
			}
			got, _ := os.ReadFile(r.Path)
			var want []byte
			if n.Type == TypeOutput {
				// il nodo Output salva il dato che riceve
				for _, e := range p.Edges {
					if strings.HasPrefix(e.To, n.ID+".") {
						src := strings.SplitN(e.From, ".", 2)
						want = outs[src[0]].Outputs[src[1]].Data
					}
				}
			} else if oc := outs[n.ID]; oc != nil && oc.Outputs["out"] != nil {
				want = oc.Outputs["out"].Data
			}
			if string(got) != string(want) {
				t.Errorf("%s: uscita %s: %q, motore %q", name, n.ID, got, want)
			}
			checked++
		}
		if checked == 0 {
			t.Errorf("%s: nessuna uscita confrontata: %s", name, b)
		}
	}
}

// nfSources concatena i file .nf di un export Nextflow.
func nfSources(files map[string]string) string {
	var keys []string
	for k := range files {
		if strings.HasSuffix(k, ".nf") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(files[k])
	}
	return sb.String()
}
