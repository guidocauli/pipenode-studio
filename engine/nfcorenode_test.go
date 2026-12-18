// PipeNode Studio — Guido Cauli
// Test del nodo nf-core: riferimenti, catalogo, schema dei parametri,
// esecuzione con un nextflow finto, export e (PNS_TEST_NEXTFLOW=1) un run
// reale con Nextflow su una pipeline locale.

package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseNfRef(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mypipe"), 0o755)
	cases := []struct {
		in, run, repo string
		local, bad    bool
	}{
		{in: "rnaseq", run: "nf-core/rnaseq", repo: "nf-core/rnaseq"},
		{in: "nf-core/sarek", run: "nf-core/sarek", repo: "nf-core/sarek"},
		{in: "owner/repo", run: "owner/repo", repo: "owner/repo"},
		{in: "https://github.com/owner/repo.git", run: "https://github.com/owner/repo.git", repo: "owner/repo"},
		{in: "https://gitlab.com/group/pipe", run: "https://gitlab.com/group/pipe"},
		{in: "mypipe", local: true},
		{in: "./missing", bad: true},
		{in: "", bad: true},
		{in: "a b/c", bad: true},
	}
	for _, c := range cases {
		r, err := ParseNfRef(c.in, dir)
		if c.bad {
			if err == nil {
				t.Errorf("%q: errore atteso", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if c.local {
			if r.Local != filepath.Join(dir, "mypipe") {
				t.Errorf("%q: cartella locale %q", c.in, r.Local)
			}
			continue
		}
		if r.Run != c.run || r.Repo != c.repo {
			t.Errorf("%q: run %q repo %q", c.in, r.Run, r.Repo)
		}
	}
	if r, _ := ParseNfRef("nf-core/demo", ""); !r.IsNfCore() || r.URL != "https://github.com/nf-core/demo" {
		t.Errorf("nf-core/demo: %+v", r)
	}
}

const testSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "test pipeline parameters",
  "type": "object",
  "$defs": {
    "zeta_options": {"title": "Zeta", "type": "object", "properties": {
      "zz": {"type": "string", "hidden": true}}},
    "input_output_options": {"title": "Input/output options", "type": "object", "required": ["input", "outdir"],
      "properties": {
        "input": {"type": "string", "format": "file-path", "description": "Samplesheet", "pattern": "^\\S+\\.csv$"},
        "outdir": {"type": "string", "format": "directory-path"},
        "n": {"type": "integer", "default": 1, "description": "Repeat"},
        "ratio": {"type": "number", "default": 0.5},
        "skip_qc": {"type": "boolean", "default": false},
        "aligner": {"type": "string", "enum": ["star", "hisat2"], "default": "star"}
      }}
  },
  "allOf": [{"$ref": "#/$defs/input_output_options"}, {"$ref": "#/$defs/zeta_options"}]
}`

func TestParseNfSchema(t *testing.T) {
	s, err := ParseNfSchema([]byte(testSchema))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range s.Params {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "input,outdir,n,ratio,skip_qc,aligner,zz" {
		t.Fatalf("ordine dei parametri: %s", got)
	}
	in := s.Param("input")
	if !in.Required || in.Format != "file-path" || in.Group != "Input/output options" {
		t.Errorf("input: %+v", in)
	}
	if a := s.Param("aligner"); len(a.Enum) != 2 || a.Default != "star" {
		t.Errorf("aligner: %+v", a)
	}
	if !s.Param("zz").Hidden || s.Param("n").Default != "1" {
		t.Errorf("zz/n: %+v %+v", s.Param("zz"), s.Param("n"))
	}
	v, err := NfParamsJSON(map[string]string{"n": "07", "ratio": "2.50", "skip_qc": "true", "aligner": "star", "other": "false"}, s)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"aligner":"star","n":7,"other":false,"ratio":2.5,"skip_qc":true}` {
		t.Errorf("parametri tipizzati: %s", b)
	}
	if _, err := NfParamsJSON(map[string]string{"n": "x"}, s); err == nil {
		t.Error("valore non intero accettato")
	}
}

func TestNfCatalogAndSchemaFetch(t *testing.T) {
	t.Setenv("PNS_NFCORE_HOME", t.TempDir())
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pipelines.json":
			hits++
			w.Write([]byte(`{"remote_workflows":[
			 {"name":"rnaseq","description":"RNA sequencing analysis","topics":["rna","rna-seq"],"stargazers_count":9,
			  "releases":[{"tag_name":"dev","published_at":"2030-01-01T00:00:00Z"},{"tag_name":"3.27.0","published_at":"2026-05-01T00:00:00Z"},{"tag_name":"3.28.0","published_at":"2026-09-01T00:00:00Z"}]},
			 {"name":"oldpipe","description":"Archived","archived":true,"releases":[]}]}`))
		case "/nf-core/rnaseq/3.28.0/nextflow_schema.json":
			w.Write([]byte(testSchema))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	NfCoreCatalogURL, NfRawURL = srv.URL+"/pipelines.json", srv.URL
	defer func() {
		NfCoreCatalogURL, NfRawURL = "https://nf-co.re/pipelines.json", "https://raw.githubusercontent.com"
	}()

	c, err := NfCatalog(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 2 || c[1].Name != "rnaseq" || strings.Join(c[1].Releases, ",") != "3.28.0,3.27.0" || c[1].Latest() != "3.28.0" {
		t.Fatalf("catalogo: %+v", c)
	}
	if _, err := NfCatalog(context.Background(), false); err != nil || hits != 1 {
		t.Errorf("catalogo non letto dalla copia salvata (%d richieste, %v)", hits, err)
	}
	if got := SearchNfCatalog(c, "RNA seq", false); len(got) != 1 {
		t.Errorf("ricerca: %+v", got)
	}
	if got := SearchNfCatalog(c, "", false); len(got) != 1 {
		t.Errorf("archiviate non escluse: %+v", got)
	}
	ref, _ := ParseNfRef("rnaseq", "")
	s, err := NfSchemaFor(context.Background(), ref, "3.28.0", true)
	if err != nil || s.Param("aligner") == nil {
		t.Fatalf("schema: %v", err)
	}
	// dalla copia salvata, senza rete
	srv.Close()
	if s, err := NfSchemaFor(context.Background(), ref, "3.28.0", false); err != nil || s.Param("n") == nil {
		t.Errorf("schema dalla copia salvata: %v", err)
	}
	if c, err := NfCatalog(context.Background(), true); err != nil || len(c) != 2 {
		t.Errorf("senza rete il catalogo salvato va riusato: %v", err)
	}
}

// fakeNextflow scrive un nextflow finto: registra gli argomenti, stampa le
// righe dei processi, scrive il trace, il report MultiQC e copia il samplesheet.
func fakeNextflow(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "nextflow")
	script := `#!/bin/bash
printf '%s\n' "$@" > "$PWD/args.txt"
pf=""; out=""; in=""
while [ $# -gt 0 ]; do
  case "$1" in -params-file) pf="$2"; shift ;; --outdir) out="$2"; shift ;; --input) in="$2"; shift ;; esac
  shift
done
[ -n "$out" ] || out=$(sed -n 's/.*"outdir": "\(.*\)".*/\1/p' "$pf")
[ -n "$in" ] || in=$(sed -n 's/.*"input": "\(.*\)".*/\1/p' "$pf")
echo "N E X T F L O W  ~  finto"
echo "[PROCESS ab/123456] PIPE:FASTQC (s1)"
echo "[PROCESS cd/654321] PIPE:MULTIQC"; sleep 0.3
mkdir -p "$out/multiqc" "$out/pipeline_info" "$out/fastqc"
echo report > "$out/multiqc/multiqc_report.html"
echo exec > "$out/pipeline_info/execution_report_2026-01-01.html"
echo exec2 > "$out/pipeline_info/execution_report_2026-02-01.html"
[ -n "$in" ] && cp "$in" "$out/fastqc/sheet.copy"
printf 'task_id\thash\tname\tprocess\ttag\tstatus\texit\tattempt\tworkdir\tstart\trealtime\tpeak_rss\n' > "$PWD/trace.tsv"
printf '1\tab/123456\tPIPE:FASTQC (s1)\tPIPE:FASTQC\ts1\tCOMPLETED\t0\t1\t/w\t0\t10\t0\n' >> "$PWD/trace.tsv"
if [ -n "${FAKE_FAIL:-}" ]; then
  printf '2\tcd/654321\tPIPE:MULTIQC\tPIPE:MULTIQC\t-\tFAILED\t137\t1\t/w\t0\t10\t0\n' >> "$PWD/trace.tsv"
  echo "ERROR ~ Error executing process > 'PIPE:MULTIQC'"
  exit 1
fi
printf '2\tcd/654321\tPIPE:MULTIQC\tPIPE:MULTIQC\t-\tCACHED\t0\t1\t/w\t0\t10\t0\n' >> "$PWD/trace.tsv"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func nfCorePipe(t *testing.T) *Pipeline {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pipe"), 0o755)
	os.WriteFile(filepath.Join(dir, "pipe", "nextflow_schema.json"), []byte(testSchema), 0o644)
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "s1.fq"), []byte("@r\nACGT\n+\nIIII\n"), 0o644)
	return &Pipeline{Dir: dir, Nodes: []*Node{
		{ID: "sheet", Type: TypeInput, Source: SourceText, Text: "sample,fastq\ns1,data/s1.fq\n"},
		{ID: "nf", Type: TypeNfCore, NfPipeline: "./pipe", NfRevision: "1.0", NfProfile: "test, docker",
			NfParams: map[string]string{"n": "3", "skip_qc": "true", "aligner": "{var:al}"}},
	}, Edges: []Edge{{From: "sheet.out", To: "nf.in"}}, Vars: []Var{{Name: "al", Value: "hisat2"}}}
}

func TestNfCoreNodeFake(t *testing.T) {
	t.Setenv("PNS_NEXTFLOW", fakeNextflow(t))
	t.Setenv("PNS_NFCORE_HOME", t.TempDir())
	NextflowPoll = 20 * time.Millisecond
	defer func() { NextflowPoll = time.Second }()
	p := nfCorePipe(t)
	var progress []string
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, func(r Result) {
		if r.Node == "nf" && r.Status == StRunning && r.Message != "" {
			progress = append(progress, r.Message)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	oc := outs["nf"]
	if oc.Result.Status != StOK {
		t.Fatalf("stato %s: %s", oc.Result.Status, oc.Result.Message)
	}
	launch := NfLaunchDir(p, "nf")
	args, _ := os.ReadFile(filepath.Join(launch, "args.txt"))
	for _, want := range []string{"run\n" + filepath.Join(p.Dir, "pipe") + "\n", "-profile\ntest,docker\n", "-resume\n", "-params-file\n"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("argomenti di nextflow senza %q:\n%s", want, args)
		}
	}
	if strings.Contains(string(args), "-r\n") {
		t.Errorf("-r con una cartella locale:\n%s", args)
	}
	var params map[string]interface{}
	b, _ := os.ReadFile(filepath.Join(launch, "params.json"))
	json.Unmarshal(b, &params)
	if params["n"] != 3.0 || params["skip_qc"] != true || params["aligner"] != "hisat2" || params["monochrome_logs"] != nil {
		t.Errorf("parametri: %s", b)
	}
	outdir := filepath.Join(launch, "results")
	sheet, _ := os.ReadFile(filepath.Join(outdir, "fastqc", "sheet.copy"))
	if !strings.Contains(string(sheet), filepath.Join(p.Dir, "data", "s1.fq")) {
		t.Errorf("percorso relativo del samplesheet non reso assoluto:\n%s", sheet)
	}
	got := string(oc.Outputs["out"].Data)
	if strings.Count(got, "\n") != 4 || !strings.Contains(got, filepath.Join(outdir, "multiqc", "multiqc_report.html")) {
		t.Errorf("elenco dei file:\n%s", got)
	}
	rep := oc.Result.Reports
	if rep[ReportMultiQC] != filepath.Join(outdir, "multiqc", "multiqc_report.html") ||
		!strings.HasSuffix(rep[ReportExec], "2026-02-01.html") || rep[ReportOutdir] != outdir {
		t.Errorf("report: %+v", rep)
	}
	if !strings.Contains(oc.Result.Message, "2") || !strings.Contains(oc.Result.Message, "multiqc_report.html") {
		t.Errorf("messaggio: %s", oc.Result.Message)
	}
	if len(progress) == 0 {
		t.Error("nessun avanzamento dei processi")
	}
	h := NfHistory(p, "nf")
	if len(h) != 1 || !h[0].OK || h[0].Processes != 2 || h[0].Cached != 1 {
		t.Errorf("cronologia: %+v", h)
	}
	// storico e RO-Crate con i report
	rec, err := Record(p, "", ModeFull, "test", time.Now(), outs, nil)
	if err != nil {
		t.Fatal(err)
	}
	var nr NodeRecord
	for _, x := range rec.Nodes {
		if x.ID == "nf" {
			nr = x
		}
	}
	if nr.Reports[ReportMultiQC] == "" || nr.Outdir != outdir || !strings.HasPrefix(nr.Command, "nextflow run ./pipe -r 1.0") {
		t.Errorf("storico: %+v", nr)
	}
	meta, _ := CrateMetadata(rec)
	if !strings.Contains(string(meta), nr.Reports[ReportMultiQC]) || !strings.Contains(string(meta), "text/html") {
		t.Errorf("RO-Crate senza il report MultiQC")
	}
	crate := filepath.Join(t.TempDir(), "crate")
	if err := ExportCrate(rec, crate); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(crate, filepath.FromSlash(nr.Reports[ReportMultiQC]))); err != nil {
		t.Errorf("report assente nell'RO-Crate: %v", err)
	}

	// errore: processi non riusciti nel messaggio
	t.Setenv("FAKE_FAIL", "1")
	outs, _ = Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	oc = outs["nf"]
	if oc.Result.Status != StError || !strings.Contains(oc.Result.Message, "PIPE:MULTIQC (exit 137)") {
		t.Errorf("errore: %s %s", oc.Result.Status, oc.Result.Message)
	}
	if h := NfHistory(p, "nf"); len(h) != 2 || h[0].OK || h[0].Failed != 1 {
		t.Errorf("cronologia dopo l'errore: %+v", h)
	}

	// anteprima: il nodo non parte
	outs, _ = Run(context.Background(), p, Options{Mode: ModeSample}, nil)
	if outs["nf"].Result.Status != StWaiting {
		t.Errorf("anteprima: %s", outs["nf"].Result.Status)
	}
}

func TestNfCoreValidateAndFormat(t *testing.T) {
	p := &Pipeline{Nodes: []*Node{{ID: "nf", Type: TypeNfCore}}}
	if _, err := p.Validate(); err == nil {
		t.Error("nodo senza pipeline accettato")
	}
	p.Nodes[0].NfPipeline = "nf-core/demo"
	p.Nodes[0].NfParams = map[string]string{"bad name": "x"}
	if _, err := p.Validate(); err == nil {
		t.Error("nome di parametro non valido accettato")
	}
	p.Nodes[0].NfParams = map[string]string{"genome": "GRCh38"}
	if _, err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if RequiredFormat(p) != 7 {
		t.Errorf("formato %d", RequiredFormat(p))
	}
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	q, err := Parse(b)
	if err != nil || q.Nodes[0].NfParams["genome"] != "GRCh38" || q.Nodes[0].NfPipeline != "nf-core/demo" {
		t.Errorf("rilettura: %v\n%s", err, b)
	}
}

func TestNfCoreExport(t *testing.T) {
	p := nfCorePipe(t)
	p.Nodes = append(p.Nodes, &Node{ID: "cnt", Type: TypeCommand, Program: "wc", Args: []string{"-l"}})
	p.Edges = append(p.Edges, Edge{From: "nf.out", To: "cnt.in"})
	sh, err := ExportBash(p, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sh, `'-profile' 'test,docker' '-params-file' 'params.json' '-resume'`) || !strings.Contains(sh, `"n": 3`) ||
		!strings.Contains(sh, `--aligner "$1"`) || !strings.Contains(sh, `"${V_al}"`) {
		t.Errorf("script bash senza il lancio di nextflow:\n%s", sh)
	}
	if b, err := exec.Command("bash", "-n", "-c", sh).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, b)
	}
	for _, f := range []string{FormatNextflow, FormatSnakemake, FormatMake, FormatCWL} {
		if _, err := ExportFiles(p, "test", f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if p.Nodes[1].Type != TypeNfCore {
		t.Error("l'export ha modificato la pipeline")
	}
	// esecuzione dello script esportato con il nextflow finto
	t.Setenv("PNS_NEXTFLOW", fakeNextflow(t))
	cmd := exec.Command("bash", "-c", sh)
	cmd.Dir = p.Dir
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script esportato: %v\n%s", err, b)
	}
	if strings.Count(string(b), "\n") != 1 || strings.TrimSpace(string(b)) != "4" {
		t.Errorf("output dello script esportato: %q", b)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "nfcore", "nf", "results", "multiqc", "multiqc_report.html")); err != nil {
		t.Errorf("risultati dello script esportato: %v", err)
	}
}

// Run reale con Nextflow di una pipeline locale con schema e samplesheet.
func TestNfCoreNodeNextflow(t *testing.T) {
	if os.Getenv("PNS_TEST_NEXTFLOW") == "" {
		t.Skip("PNS_TEST_NEXTFLOW non impostata")
	}
	if _, err := exec.LookPath("nextflow"); err != nil {
		t.Skip("nextflow non disponibile")
	}
	p := nfCorePipe(t)
	os.WriteFile(filepath.Join(p.Dir, "data", "s2.fq"), []byte("@a\nAC\n+\nII\n@b\nGT\n+\nII\n"), 0o644)
	p.Nodes[0].Text = "sample,fastq\ns1,data/s1.fq\ns2,data/s2.fq\n"
	p.Nodes[1].NfProfile = ""
	p.Nodes[1].NfParams = map[string]string{"n": "3"}
	main := `params.input = null
params.outdir = 'results'
params.n = 1
process COUNT {
    tag "$id"
    publishDir params.outdir, mode: 'copy'
    input:
    tuple val(id), path(fq)
    output:
    path "${id}.txt"
    script:
    """
    wc -l < ${fq} > ${id}.txt
    echo ${params.n + 1} >> ${id}.txt
    """
}
workflow {
    Channel.fromPath(params.input).splitCsv(header: true).map { row -> [row.sample, file(row.fastq)] } | COUNT
}
`
	os.WriteFile(filepath.Join(p.Dir, "pipe", "main.nf"), []byte(main), 0o644)
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	oc := outs["nf"]
	if oc.Result.Status != StOK {
		t.Fatalf("%s: %s\n%s", oc.Result.Status, oc.Result.Message, oc.Result.Err.Text)
	}
	outdir := filepath.Join(NfLaunchDir(p, "nf"), "results")
	b, _ := os.ReadFile(filepath.Join(outdir, "s2.txt"))
	if string(b) != "8\n4\n" {
		t.Errorf("s2.txt: %q", b)
	}
	if !strings.Contains(string(oc.Outputs["out"].Data), "s1.txt") {
		t.Errorf("elenco: %s", oc.Outputs["out"].Data)
	}
	// ripresa: i task restano nella cache di Nextflow
	outs, _ = Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if h := NfHistory(p, "nf"); len(h) != 2 || h[0].Cached != 2 {
		t.Errorf("ripresa: %+v (%s)", h, outs["nf"].Result.Message)
	}
}

// Sul cluster Nextflow usa l'esecutore del cluster con il controllo della
// coda; un nodo "su questa macchina" resta locale.
func TestNfCoreClusterConfig(t *testing.T) {
	t.Setenv("PNS_NEXTFLOW", fakeNextflow(t))
	t.Setenv("PNS_NFCORE_HOME", t.TempDir())
	p := nfCorePipe(t)
	p.Settings = &Settings{Cluster: ClusterSlurm, MaxQueued: 50, SubmitRate: 2, ClusterArgs: []string{"--account=bio"}}
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if outs["nf"].Result.Status != StOK {
		t.Fatalf("%s", outs["nf"].Result.Message)
	}
	cfg, _ := os.ReadFile(filepath.Join(NfLaunchDir(p, "nf"), "pipenode.config"))
	for _, want := range []string{"process.executor = 'slurm'", "queueSize = 50", "submitRateLimit = '120/1min'", "clusterOptions = '--account=bio'"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("configurazione senza %q:\n%s", want, cfg)
		}
	}
	p.Nodes[1].Local = true
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	cfg, _ = os.ReadFile(filepath.Join(NfLaunchDir(p, "nf"), "pipenode.config"))
	if strings.Contains(string(cfg), "slurm") || !strings.Contains(string(cfg), "resourceLimits") {
		t.Errorf("nodo locale:\n%s", cfg)
	}
}
