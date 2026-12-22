// PipeNode Studio — Guido Cauli

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGalaxyFormats(t *testing.T) {
	for name, want := range map[string]string{
		"a.fastq.gz": "fastqsanger.gz", "b.fq": "fastqsanger", "r.fa": "fasta",
		"t.tsv": "tabular", "c.csv": "csv", "v.vcf.gz": "vcf_bgzip", "x.unknown": "",
	} {
		if got := DetectGalaxyFormat(name); got != want {
			t.Errorf("%s: %q, atteso %q", name, got, want)
		}
	}
	// CSV atteso come tabulare: convertito
	c := CheckGalaxyFormat("m.csv", []string{"tabular"}, "")
	if !c.OK || c.Convert != GxConvCSVTab || c.Upload != "tabular" {
		t.Errorf("csv→tabular: %+v", c)
	}
	// FASTA dove serve FASTQ: incompatibile
	if c := CheckGalaxyFormat("r.fa", []string{"fastqsanger"}, ""); c.OK {
		t.Errorf("fasta per fastq: %+v", c)
	}
	// tipo scelto dall'utente
	if c := CheckGalaxyFormat("x.dat", []string{"tabular"}, "tabular"); !c.OK || c.Upload != "tabular" {
		t.Errorf("tipo forzato: %+v", c)
	}
	// nessun tipo atteso: si accetta quello riconosciuto
	if c := CheckGalaxyFormat("a.fq.gz", nil, ""); !c.OK || c.Upload != "fastqsanger.gz" {
		t.Errorf("senza attesi: %+v", c)
	}
	exts := strings.Join(GalaxyExtsFor([]string{"tabular"}), ",")
	if !strings.Contains(exts, ".tsv") || !strings.Contains(exts, ".csv") {
		t.Errorf("estensioni tabular: %s", exts)
	}
}

func TestConvertDelimited(t *testing.T) {
	b, err := convertDelimited(strings.NewReader("gene,\"a,b\",s2\ng1,1,2\n"), GxConvCSVTab)
	if err != nil || string(b) != "gene\ta,b\ts2\ng1\t1\t2\n" {
		t.Errorf("csv→tab: %q %v", b, err)
	}
	b, err = convertDelimited(strings.NewReader("a\tb\n1\t2\n"), GxConvTabCSV)
	if err != nil || string(b) != "a,b\n1,2\n" {
		t.Errorf("tab→csv: %q %v", b, err)
	}
}

func TestParseGxElements(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"S1_R1.fastq.gz", "S1_R2.fastq.gz", "S2_1.fq", "S2_2.fq", "x.fq"} {
		os.WriteFile(filepath.Join(dir, f), []byte("@r\n"), 0o644)
	}
	els, err := ParseGxElements("S1_R1.fastq.gz\nS1_R2.fastq.gz\nS2_1.fq\nS2_2.fq\n", dir, "list:paired")
	if err != nil || len(els) != 2 || els[0].ID != "S1" || els[1].ID != "S2" || els[1].Rev == "" {
		t.Fatalf("coppie per suffisso: %+v %v", els, err)
	}
	txt := GxElementsText(els, dir)
	again, err := ParseGxElements(txt, dir, "list:paired")
	if err != nil || len(again) != 2 || again[0].Src != els[0].Src {
		t.Errorf("andata e ritorno:\n%s\n%+v %v", txt, again, err)
	}
	// identificatori espliciti e URL
	els, err = ParseGxElements("campione\tx.fq\nweb\thttps://example.org/a.fq.gz\n", dir, "list")
	if err != nil || len(els) != 2 || els[0].ID != "campione" || els[1].Src != "https://example.org/a.fq.gz" {
		t.Errorf("identificatori: %+v %v", els, err)
	}
	// glob, anche per le coppie
	els, err = ParseGxElements("S*_R?.fastq.gz\nS2_?.fq\n", dir, "list:paired")
	if err != nil || len(els) != 2 || els[0].ID != "S1" || els[1].ID != "S2" {
		t.Errorf("glob: %+v %v", els, err)
	}
	if _, err := ParseGxElements("x.fq\nnulla*.fq\n", dir, "list"); err == nil {
		t.Error("glob senza corrispondenze non segnalato")
	}
	if _, err := ParseGxElements("x.fq\nmanca.fq\n", dir, "list"); err == nil {
		t.Error("file mancante non segnalato")
	}
	// testo che non è un elenco di file
	if els, err := ParseGxElements(">chr1\nACGT\n", dir, "list"); els != nil || err != nil {
		t.Errorf("non elenco: %+v %v", els, err)
	}
}

const gxTestsYml = `- doc: test di prova
  job:
    input table:
      class: File
      path: data/matrix.tsv
      filetype: tabular
    reads:
      class: Collection
      collection_type: list:paired
      elements:
      - class: Collection
        type: paired
        identifier: S1
        elements:
        - identifier: forward
          class: File
          location: https://example.org/S1_1.fq.gz
          filetype: fastqsanger.gz
        - identifier: reverse
          class: File
          location: https://example.org/S1_2.fq.gz
    number of features to keep: 3
    sconosciuto: 1
`

func TestPlanGxTest(t *testing.T) {
	dir := t.TempDir()
	wfPath := filepath.Join(dir, "wf.ga")
	ga := `{"a_galaxy_workflow":"true","name":"t","steps":{
"0":{"id":0,"type":"data_input","label":"input table","tool_state":"{}","inputs":[{"name":"input table"}]},
"1":{"id":1,"type":"data_collection_input","label":"reads","tool_state":"{\"collection_type\":\"list:paired\"}","inputs":[{"name":"reads"}]},
"2":{"id":2,"type":"parameter_input","label":"number of features to keep","tool_state":"{\"parameter_type\":\"integer\",\"default\":500,\"validators\":[{\"type\":\"in_range\",\"min\":1}]}","inputs":[{"name":"number of features to keep"}]}}}`
	os.WriteFile(wfPath, []byte(ga), 0o644)
	os.WriteFile(filepath.Join(dir, "wf-tests.yml"), []byte(gxTestsYml), 0o644)
	w, err := ParseGalaxyWorkflow([]byte(ga))
	if err != nil {
		t.Fatal(err)
	}
	f := FindGxTests(wfPath)
	if f == "" {
		t.Fatal("file dei test non trovato")
	}
	tests, err := LoadGxTests(f)
	if err != nil || len(tests) != 1 {
		t.Fatalf("test: %v %v", tests, err)
	}
	plan := PlanGxTest(tests[0], w, dir, dir)
	if plan.Params["number of features to keep"] != "3" || len(plan.Warnings) != 1 || len(plan.Inputs) != 2 {
		t.Fatalf("piano: %+v", plan)
	}
	for _, in := range plan.Inputs {
		switch in.Label {
		case "input table":
			if in.Path != filepath.Join("data", "matrix.tsv") || in.Format != "tabular" {
				t.Errorf("tabella: %+v", in)
			}
		case "reads":
			if in.Items != 1 || !strings.Contains(in.Text, "S1\thttps://example.org/S1_1.fq.gz\thttps://example.org/S1_2.fq.gz") || in.Format != "fastqsanger.gz" {
				t.Errorf("letture: %+v", in)
			}
		}
	}
	// validazione dei parametri
	in := w.Input("number of features to keep")
	if in.Min == nil || *in.Min != 1 {
		t.Fatalf("limiti: %+v", in)
	}
	for v, ok := range map[string]bool{"5": true, "0": false, "2.5": false, "abc": false, "{var:n}": true} {
		if (GxParamProblem(*in, v) == "") != ok {
			t.Errorf("parametro %q: %q", v, GxParamProblem(*in, v))
		}
	}
}

func TestGxSources(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "m.csv"), []byte("a,b\n"), 0o644)
	ga := `{"a_galaxy_workflow":"true","name":"t","steps":{
"0":{"id":0,"type":"data_input","label":"table","tool_state":"{\"format\":[\"tabular\"]}","inputs":[{"name":"table"}]}}}`
	w, _ := ParseGalaxyWorkflow([]byte(ga))
	n := NewGalaxyNode("wf.ga", w, "")
	p := &Pipeline{Dir: dir, Nodes: []*Node{{ID: "i", Type: TypeInput, Source: SourceFile, Path: "m.csv"}, n},
		Edges: []Edge{{From: "i.out", To: n.ID + ".in"}}}
	src := GxSources(p, n, w)
	if len(src["table"]) != 1 {
		t.Fatalf("sorgenti: %v", src)
	}
	iss := GxInputProblems(w, n, src)
	if len(iss) != 1 || iss[0].Level != GxIssueInfo {
		t.Errorf("csv convertibile: %+v", iss)
	}
	p.Nodes[0].Path = "r.fa"
	os.WriteFile(filepath.Join(dir, "r.fa"), []byte(">x\n"), 0o644)
	iss = GxInputProblems(w, n, GxSources(p, n, w))
	if len(iss) != 1 || iss[0].Level != GxIssueErr {
		t.Errorf("fasta per tabular: %+v", iss)
	}
}

func TestGxTypesInText(t *testing.T) {
	for text, want := range map[string]string{
		"paired-end raw reads in `fastqsanger` or `fastqsanger.gz` format": "fastqsanger,fastqsanger.gz",
		"Illumina fastqsanger(.gz) files":                                   "fastqsanger,fastqsanger.gz",
		"A BAM file and a GTF annotation":                                   "bam,gtf",
		"Matrix with features as rows":                                      "",
		"see reads.fastqsanger.gz or my_bed_file":                           "",
		"Reference genome (fasta)":                                          "fasta",
	} {
		if got := strings.Join(gxTypesInText(text), ","); got != want {
			t.Errorf("%q: %q, atteso %q", text, got, want)
		}
	}
	w, err := ParseGalaxyWorkflow([]byte(`{"a_galaxy_workflow":"true","name":"t","steps":{
"0":{"id":0,"type":"data_collection_input","label":"reads","annotation":"paired-end raw reads in fastqsanger or fastqsanger.gz format, Q &gt;= 20","tool_state":"{\"collection_type\":\"list:paired\"}","inputs":[{"name":"reads"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	in := w.Input("reads")
	if strings.Join(in.Expected(), ",") != "fastqsanger,fastqsanger.gz" || in.ExpectedFrom() != "described" || !strings.Contains(in.Annotation, ">= 20") {
		t.Errorf("ingresso: %+v", in)
	}
}
