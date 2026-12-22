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

func TestGlobMatch(t *testing.T) {
	for _, c := range []struct {
		pat, rel string
		ok       bool
	}{
		{"**/*.fq.gz", "a/b/x.fq.gz", true},
		{"**/*.fq.gz", "x.fq.gz", true},
		{"reads/*_R?.fq", "reads/S1_R1.fq", true},
		{"reads/*_R?.fq", "other/S1_R1.fq", false},
		{"a/**/z", "a/z", true},
		{"a/**/z", "a/b/c/z", true},
		{"a/**/z", "a/b/c/y", false},
	} {
		if globMatch(c.pat, c.rel) != c.ok {
			t.Errorf("%s ~ %s: atteso %v", c.pat, c.rel, c.ok)
		}
	}
	if got := splitNames(`a.fq "b c.fq" d\ e`); strings.Join(got, "|") != `a.fq|b c.fq|d\|e` {
		t.Errorf("nomi: %q", got)
	}
	f := pickFilter{Exts: []string{".fastq.gz", ".fq"}}
	if !f.match("X.FASTQ.GZ") || f.match("x.fa") || !(pickFilter{}).match("x") {
		t.Error("filtro per estensione")
	}
}

func pickerTree(t *testing.T) string {
	dir := t.TempDir()
	for _, f := range []string{"a.ga", "b.txt", ".hidden.ga", "reads/S1_R1.fastq.gz", "reads/S1_R2.fastq.gz", "reads/deep/S2_R1.fastq.gz", ".git/x.ga"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	return dir
}

func names(es []pickEntry) string {
	var out []string
	for _, e := range es {
		n := filepath.Base(e.path)
		if e.rel != "" {
			n = filepath.ToSlash(e.rel)
		}
		out = append(out, n)
	}
	return strings.Join(out, ",")
}

func TestFilePicker(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	syncUI = true
	t.Cleanup(func() { syncUI = false })
	dir := pickerTree(t)
	a.p = &engine.Pipeline{Dir: dir}

	var got []string
	closed := 0
	fp := newFilePicker(a, pickOpts{Mode: pickOpen, Multi: true, Dir: dir,
		Filters: []pickFilter{{Label: "Galaxy", Exts: []string{".ga"}}, allFiles()},
		OnPick:  func(p []string) { got = p }, OnClose: func() { closed++ }})
	// cartelle prima, filtro .ga, nascosti esclusi
	if n := names(fp.view); n != "reads,a.ga" {
		t.Fatalf("elenco: %s", n)
	}
	fp.filter = 1
	fp.apply()
	if n := names(fp.view); n != "reads,a.ga,b.txt" {
		t.Errorf("tutti i file: %s", n)
	}
	// ricerca nella cartella e nel sottoalbero
	fp.setPattern("*.fastq.gz")
	if len(fp.view) != 0 {
		t.Errorf("ricerca senza sottocartelle: %s", names(fp.view))
	}
	fp.subtree = true
	fp.reload()
	if n := names(fp.view); n != "reads/deep/S2_R1.fastq.gz,reads/S1_R1.fastq.gz,reads/S1_R2.fastq.gz" {
		t.Errorf("ricerca: %s", n)
	}
	fp.setPattern("reads/*_R1.fastq.gz")
	if n := names(fp.view); n != "reads/S1_R1.fastq.gz" {
		t.Errorf("ricerca per percorso: %s", n)
	}
	// selezione multipla e conferma
	fp.setPattern("**/*_R?.fastq.gz")
	fp.selectAll()
	if !strings.Contains(fp.nameE.Text, filepath.Join("reads", "deep", "S2_R1.fastq.gz")) {
		t.Errorf("nomi selezionati: %q", fp.nameE.Text)
	}
	fp.accept()
	if len(got) != 3 || closed != 1 {
		t.Fatalf("scelta: %v (chiusure %d)", got, closed)
	}
	if rec := fp.recent(); len(rec) == 0 || rec[0] != filepath.Join(dir, "reads", "deep") {
		t.Errorf("recenti: %v", rec)
	}

	// percorso scritto: cartella, poi glob
	fp = newFilePicker(a, pickOpts{Mode: pickOpen, Dir: dir, OnPick: func(p []string) { got = p }})
	fp.submitPath("reads")
	if fp.dir != filepath.Join(dir, "reads") {
		t.Errorf("navigazione: %s", fp.dir)
	}
	fp.submitPath(filepath.Join(dir, "*.ga"))
	if fp.dir != dir || names(fp.view) != "a.ga" {
		t.Errorf("glob nel percorso: %s %s", fp.dir, names(fp.view))
	}
	fp.hidden = true
	fp.reload()
	if names(fp.view) != ".hidden.ga,a.ga" {
		t.Errorf("nascosti: %s", names(fp.view))
	}
	fp.submitPath("a.ga")
	if len(got) != 1 || got[0] != filepath.Join(dir, "a.ga") {
		t.Errorf("file dal percorso: %v", got)
	}

	// salvataggio: nome proposto, file nuovo
	fp = newFilePicker(a, pickOpts{Mode: pickSave, Dir: dir, Name: "nuovo.yaml", OnPick: func(p []string) { got = p }})
	fp.accept()
	if len(got) != 1 || got[0] != filepath.Join(dir, "nuovo.yaml") {
		t.Errorf("salvataggio: %v", got)
	}
	// cartella
	fp = newFilePicker(a, pickOpts{Mode: pickDir, Dir: dir, OnPick: func(p []string) { got = p }})
	if names(fp.view) != "reads" {
		t.Errorf("solo cartelle: %s", names(fp.view))
	}
	fp.tap(fp.view[0])
	fp.accept()
	if got[0] != filepath.Join(dir, "reads") {
		t.Errorf("cartella: %v", got)
	}
}
