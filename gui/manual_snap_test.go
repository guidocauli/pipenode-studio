//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"encoding/json"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/examples"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// TestManualScreenshots produce le immagini del manuale PDF, in italiano e in
// inglese, nella cartella PNS_MANUAL_IMG (docs/pdf/build.sh). Senza la
// variabile il test non fa niente.
func TestManualScreenshots(t *testing.T) {
	out := os.Getenv("PNS_MANUAL_IMG")
	if out == "" {
		t.Skip("PNS_MANUAL_IMG non impostata")
	}
	defer i18n.SetLang(i18n.Italian)
	t.Setenv("PNS_GALAXY_OFFLINE", "1")
	t.Setenv("PNS_GALAXY_SERVERS", filepath.Join(t.TempDir(), "servers.json"))

	// copia degli esempi (pipeline e dati)
	root, bioRoot := t.TempDir(), t.TempDir()
	copyTreeGUI(t, filepath.Join("..", "examples", "advanced"), root)
	copyTreeGUI(t, filepath.Join("..", "examples", "bio"), bioRoot)
	authLog, _ := os.ReadFile(filepath.Join(root, "data", "auth.log"))
	authSample := strings.Join(strings.SplitN(string(authLog), "\n", 16)[:15], "\n")

	files := map[string][3]string{
		i18n.Italian: {"traffico-web.pipe.yaml", "correlazione-sicurezza.pipe.yaml", "verifica-inventario.pipe.yaml"},
		i18n.English: {"web-traffic.pipe.yaml", "security-correlation.pipe.yaml", "inventory-check.pipe.yaml"},
	}
	for _, lang := range []string{i18n.Italian, i18n.English} {
		i18n.SetLang(lang)
		test.NewTempApp(t)
		a := newApp(fyne.CurrentApp(), "test")
		t.Cleanup(a.shutdown)
		a.win.Resize(fyne.NewSize(1480, 900))
		bar := snapMenuBar(a)
		shot := func(name string) {
			t.Helper()
			f, err := os.Create(filepath.Join(out, lang+"-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, a.win.Canvas().Capture())
			f.Close()
		}
		clear := func() {
			for _, ov := range a.win.Canvas().Overlays().List() {
				a.win.Canvas().Overlays().Remove(ov)
			}
		}
		open := func(name string) {
			t.Helper()
			path := filepath.Join(root, lang, name)
			p, err := engine.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			a.load(p, path)
			a.graph.fit()
			a.run(engine.ModeSample)
			waitRun(t, a)
		}
		fl := files[lang]

		open(fl[0])
		a.selectNode("many")
		shot("main")
		// menu File aperto, come nella barra vera
		snapOpenMenu(a, bar, 0)
		shot("menu")
		clear()
		a.selectNode("hourly")
		shot("script")
		a.exportDialogFormat("galaxy")
		shot("galaxy")
		clear()

		open(fl[1])
		a.selectNode("toban")
		shot("logic")
		a.nodeWizard("logic").next()
		shot("wizard")
		clear()
		a.regexTester(regexTest{pattern: "[0-9]+(\\.[0-9]+){3}", flavor: flavorPOSIX, sample: authSample, apply: func(string, bool) {}})
		shot("regex")
		clear()
		a.run(engine.ModeFull)
		waitRun(t, a)
		a.historyDialog()
		shot("history")
		clear()
		a.profileDialog()
		shot("profile")
		clear()
		a.exportDialog()
		shot("export")
		clear()

		open(fl[2])
		a.selectNode("summary")
		a.pv.tab = "out"
		a.pv.update()
		shot("json")
		a.selectNode("")
		a.renderInspector()
		shot("settings")

		// nodo Ripeti (esempio della decodifica ripetuta)
		open(map[string]string{i18n.Italian: "decodifica-url.pipe.yaml", i18n.English: "url-decoding.pipe.yaml"}[lang])
		a.selectNode("dec")
		shot("repeat")

		// Esegui come: utente specifico di un nodo
		for _, n := range a.p.Nodes {
			if n.Type == engine.TypeCommand {
				n.RunAs = &engine.RunAs{User: "root", Linux: engine.ElevateOS{Method: "sudo", Flags: []string{"-n"}}}
				a.selectNode(n.ID)
				a.inspector.ScrollToBottom()
				a.inspector.ScrollToOffset(fyne.NewPos(0, a.inspector.Offset.Y-200))
				shot("runas")
				n.RunAs = nil
				break
			}
		}

		// gruppo di nodi: due nodi vicini dello stesso tipo, cornice e ispettore del gruppo
		open(files[lang][0])
		var pair []string
		best := math.MaxFloat64
		for i, f := range a.p.Nodes {
			for _, g := range a.p.Nodes[i+1:] {
				if f.Type != g.Type || (f.Type != engine.TypeCommand && f.Type != engine.TypeScript) {
					continue
				}
				if d := math.Hypot(f.Pos[0]-g.Pos[0], f.Pos[1]-g.Pos[1]); d < best {
					best, pair = d, []string{f.ID, g.ID}
				}
			}
		}
		if pair != nil {
			a.selectMany(pair)
			a.groupSelection()
			a.p.Groups[0].Name = map[string]string{i18n.Italian: "Analisi del traffico", i18n.English: "Traffic analysis"}[lang]
			a.selectGroup(a.p.Groups[0].ID)
			a.setStatus("")
			a.graph.fit()
			shot("groups")
			a.p.Groups = nil
		}

		// nodo nf-core: samplesheet, pipeline del catalogo, ispettore con parametri, report e cronologia
		{
			dir := t.TempDir()
			p := &engine.Pipeline{Dir: dir, Nodes: []*engine.Node{
				{ID: "sheet", Type: engine.TypeInput, Label: "samplesheet.csv", Pos: [2]float64{40, 160}, Source: engine.SourceText,
					Text: "sample,fastq_1,fastq_2,strandedness\nWT_REP1,data/wt1_R1.fastq.gz,data/wt1_R2.fastq.gz,auto\nKO_REP1,data/ko1_R1.fastq.gz,data/ko1_R2.fastq.gz,auto\n"},
				{ID: "nf_rnaseq", Type: engine.TypeNfCore, Label: "nf-core/rnaseq", Pos: [2]float64{340, 160}, NfPipeline: "nf-core/rnaseq",
					NfRevision: "3.28.0", NfProfile: "singularity", NfParams: map[string]string{"genome": "GRCh38", "aligner": "star_salmon", "pseudo_aligner": "salmon"}},
				{ID: "bam", Type: engine.TypeCommand, Label: "BAM", Pos: [2]float64{640, 160}, Program: "grep",
					Args: []string{`\.markdup\.sorted\.bam$`}, Input: "stdin", Output: "stdout"},
			}, Edges: []engine.Edge{{From: "sheet.out", To: "nf_rnaseq.in"}, {From: "nf_rnaseq.out", To: "bam.in"}}}
			path := filepath.Join(dir, "rnaseq.pipe.yaml")
			p.Save(path)
			a.load(p, path)
			a.graph.fit()
			res := map[string]string{i18n.Italian: "/home/utente/rnaseq", i18n.English: "/home/user/rnaseq"}[lang] + "/.pipenode/nfcore/nf_rnaseq/results"
			a.results["sheet"] = engine.Result{Node: "sheet", Status: engine.StOK, Mode: engine.ModeFull}
			a.results["nf_rnaseq"] = engine.Result{Node: "nf_rnaseq", Status: engine.StOK, Mode: engine.ModeFull, Duration: 5_412_000,
				Message: i18n.T("eng.nfcore.done", "nf-core/rnaseq 3.28.0", 214, 131, 1873, res), Reports: map[string]string{
					engine.ReportMultiQC:  filepath.Join(res, "multiqc", "star_salmon", "multiqc_report.html"),
					engine.ReportExec:     filepath.Join(res, "pipeline_info", "execution_report.html"),
					engine.ReportTimeline: filepath.Join(res, "pipeline_info", "execution_timeline.html"),
					engine.ReportOutdir:   res}}
			hist := filepath.Join(dir, ".pipenode", "nfcore", "nf_rnaseq")
			os.MkdirAll(hist, 0o755)
			now := time.Date(2026, 12, 17, 16, 5, 0, 0, time.Local)
			var lines []string
			for i, e := range []engine.NfHistoryEntry{
				{Start: now.Add(-26 * time.Hour), Pipeline: "nf-core/rnaseq", Revision: "3.28.0", OK: false, Processes: 131, Failed: 1},
				{Start: now, Pipeline: "nf-core/rnaseq", Revision: "3.28.0", OK: true, Processes: 214, Cached: 131},
			} {
				e.End = e.Start.Add(time.Duration(i+1) * time.Hour)
				e.Outdir = res
				b, _ := json.Marshal(e)
				lines = append(lines, string(b))
			}
			os.WriteFile(filepath.Join(hist, "history.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
			a.sectionOpen("", false)
			for _, k := range []string{"gui.nf.sec_params", "gui.nf.sec_reports", "gui.nf.sec_history"} {
				a.secOpen[i18n.T(k)] = true
			}
			a.selectNode("nf_rnaseq")
			a.graph.Refresh()
			shot("nfcore")
		}

		// nodo Galaxy: workflow importato, ingressi dai nodi a monte, parametri e report
		{
			dir := t.TempDir()
			wf := filepath.Join("..", "engine", "testdata", "gxwf", "rnaseq-pe.ga")
			b, err := os.ReadFile(wf)
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, "rnaseq-pe.ga"), b, 0o644)
			w, err := engine.ParseGalaxyWorkflow(b)
			if err != nil {
				t.Fatal(err)
			}
			g := engine.NewGalaxyNode("rnaseq-pe.ga", w, "")
			g.Pos = [2]float64{360, 160}
			g.GxParams = map[string]string{"Reference genome": "hg38", "Strandedness": "reverse", "Use featureCounts for generating count tables": "true"}
			reads := map[string]string{i18n.Italian: "letture appaiate", i18n.English: "paired reads"}[lang]
			p := &engine.Pipeline{Dir: dir, Nodes: []*engine.Node{
				{ID: "reads", Type: engine.TypeInput, Label: reads, Pos: [2]float64{40, 100}, Source: engine.SourceText,
					Text: "data/WT1_R1.fastq.gz\ndata/WT1_R2.fastq.gz\ndata/KO1_R1.fastq.gz\ndata/KO1_R2.fastq.gz\n"},
				{ID: "gtf", Type: engine.TypeInput, Label: "genes.gtf", Pos: [2]float64{40, 260}, Source: engine.SourceText, Text: "chr1\tHAVANA\tgene\t11869\t14409\n"},
				g,
			}, Edges: []engine.Edge{{From: "reads.out", To: g.ID + ".in"}, {From: "gtf.out", To: g.ID + ".in2"}}}
			path := filepath.Join(dir, "rnaseq.pipe.yaml")
			p.Save(path)
			a.load(p, path)
			a.graph.fit()
			a.results["reads"] = engine.Result{Node: "reads", Status: engine.StOK, Mode: engine.ModeFull}
			a.results["gtf"] = engine.Result{Node: "gtf", Status: engine.StOK, Mode: engine.ModeFull}
			a.results[g.ID] = engine.Result{Node: g.ID, Status: engine.StOK, Mode: engine.ModeFull, Duration: 3_960_000,
				Message: i18n.T("eng.gx.done", w.Name, "usegalaxy.it", 78) + "\n" + i18n.T("eng.gx.files", 41, "outputs"), Reports: map[string]string{
					engine.ReportGxInvocation: "https://usegalaxy.it/workflows/invocations/5f1c0a9b2d3e4f60",
					engine.ReportGxHistory:    "https://usegalaxy.it/histories/view?id=8a7b6c5d4e3f2a10",
					engine.ReportGxReport:     filepath.Join(dir, "invocation_report.md"),
					engine.ReportGxJobs:       filepath.Join(dir, "jobs.json"),
					engine.ReportOutdir:       filepath.Join(dir, ".pipenode", "galaxy", g.ID, "outputs")}}
			a.sectionOpen("", false)
			for _, k := range []string{"gui.gx.sec_run", "gui.gx.sec_params", "gui.nf.sec_reports"} {
				a.secOpen[i18n.T(k)] = true
			}
			a.secOpen[i18n.T("gui.gxd.sec")] = false
			a.selectNode(g.ID)
			a.graph.Refresh()
			shot("galaxynode")
		}

		// nodo Galaxy dopo un run su usegalaxy.it: report e riepilogo dei job
		{
			dir := t.TempDir()
			b, err := os.ReadFile(filepath.Join("..", "engine", "testdata", "gxwf", "pns-test.ga"))
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, "pns-test.ga"), b, 0o644)
			w, err := engine.ParseGalaxyWorkflow(b)
			if err != nil {
				t.Fatal(err)
			}
			g := engine.NewGalaxyNode("pns-test.ga", w, "")
			g.Pos = [2]float64{340, 170}
			g.GxParams = map[string]string{"n": "3"}
			p := &engine.Pipeline{Dir: dir, Nodes: []*engine.Node{
				{ID: "text", Type: engine.TypeInput, Label: "text.txt", Pos: [2]float64{40, 60}, Source: engine.SourceFile, Path: "text.txt"},
				{ID: "samples", Type: engine.TypeInput, Label: "samples.lst", Pos: [2]float64{40, 200}, Source: engine.SourceFile, Path: "samples.lst"},
				{ID: "pairs", Type: engine.TypeInput, Label: "pairs.lst", Pos: [2]float64{40, 340}, Source: engine.SourceFile, Path: "pairs.lst"},
				g,
				{ID: "count", Type: engine.TypeCommand, Label: "wc -l", Pos: [2]float64{640, 170}, Program: "wc", Args: []string{"-l"}, Input: "stdin", Output: "stdout"},
			}, Edges: []engine.Edge{{From: "text.out", To: g.ID + ".in"}, {From: "samples.out", To: g.ID + ".in2"},
				{From: "pairs.out", To: g.ID + ".in3"}, {From: g.ID + ".out", To: "count.in"}}}
			path := filepath.Join(dir, "test.pipe.yaml")
			p.Save(path)
			a.load(p, path)
			a.graph.fit()
			jobs := filepath.Join("..", "engine", "testdata", "gxwf", "jobs-usegalaxy.json")
			sum, _ := engine.GxJobsSummaryFile(jobs)
			for _, id := range []string{"text", "samples", "pairs", "count"} {
				a.results[id] = engine.Result{Node: id, Status: engine.StOK, Mode: engine.ModeFull}
			}
			a.results[g.ID] = engine.Result{Node: g.ID, Status: engine.StOK, Mode: engine.ModeFull, Duration: 227_743,
				Message: i18n.T("eng.gx.done", w.Name, "usegalaxy.it", 5) + "\n" + sum.Line() + "\n" + i18n.T("eng.gx.files", 8, "outputs"),
				Reports: map[string]string{
					engine.ReportGxInvocation: "https://usegalaxy.it/workflows/invocations/5f1c0a9b2d3e4f60",
					engine.ReportGxHistory:    "https://usegalaxy.it/histories/view?id=3a54a1976eb1e0c7",
					engine.ReportGxJobs:       jobs,
					engine.ReportGxCrate:      filepath.Join(dir, "invocation-rocrate.zip"),
					engine.ReportOutdir:       filepath.Join(dir, ".pipenode", "galaxy", g.ID, "outputs")}}
			a.sectionOpen("", false)
			for _, k := range []string{"gui.gx.sec_run", "gui.gx.sec_params", "gui.nf.sec_reports"} {
				a.secOpen[i18n.T(k)] = false
			}
			a.secOpen[i18n.T("gui.gx.sec_jobs")] = true
			a.secOpen[i18n.T("gui.gxd.sec")] = false
			a.selectNode(g.ID)
			a.graph.Refresh()
			shot("galaxyjobs")
		}

		// dati del workflow: tabella CSV convertita, parametro con limiti
		{
			dir := t.TempDir()
			b, err := os.ReadFile(filepath.Join("..", "engine", "testdata", "gxwf", "filter-matrix.ga"))
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, "filter-matrix.ga"), b, 0o644)
			os.MkdirAll(filepath.Join(dir, "data"), 0o755)
			os.WriteFile(filepath.Join(dir, "data", "expression.csv"), []byte("gene,s1,s2\nA,1,2\n"), 0o644)
			w, err := engine.ParseGalaxyWorkflow(b)
			if err != nil {
				t.Fatal(err)
			}
			g := engine.NewGalaxyNode("filter-matrix.ga", w, "")
			g.Pos = [2]float64{360, 160}
			g.GxParams = map[string]string{"number of features to keep": "1000"}
			p := &engine.Pipeline{Dir: dir, Nodes: []*engine.Node{
				{ID: "matrix", Type: engine.TypeInput, Label: "expression.csv", Pos: [2]float64{40, 160}, Source: engine.SourceFile, Path: "data/expression.csv"},
				g,
			}, Edges: []engine.Edge{{From: "matrix.out", To: g.ID + ".in"}}}
			path := filepath.Join(dir, "matrix.pipe.yaml")
			p.Save(path)
			a.load(p, path)
			a.graph.fit()
			a.results = map[string]engine.Result{}
			a.sectionOpen("", false)
			for _, k := range []string{"gui.gx.sec_run", "gui.nf.sec_reports", "gui.gx.sec_jobs"} {
				a.secOpen[i18n.T(k)] = false
			}
			a.secOpen[i18n.T("gui.gxd.sec")] = true
			a.secOpen[i18n.T("gui.gx.sec_params")] = true
			a.selectNode(g.ID)
			a.graph.Refresh()
			shot("galaxydata")

			// selettore di file: letture grezze cercate nel sottoalbero
			for _, f := range []string{"raw/run1/WT1_R1.fastq.gz", "raw/run1/WT1_R2.fastq.gz", "raw/run1/KO1_R1.fastq.gz",
				"raw/run1/KO1_R2.fastq.gz", "raw/run2/WT2_R1.fastq.gz", "raw/run2/WT2_R2.fastq.gz", "raw/notes.txt", "ref/genome.fa"} {
				fp := filepath.Join(dir, f)
				os.MkdirAll(filepath.Dir(fp), 0o755)
				os.WriteFile(fp, []byte(strings.Repeat("@r\nACGT\n+\nIIII\n", 4000)), 0o644)
			}
			syncUI = true
			fp := a.pickFile(pickOpts{Title: i18n.T("gui.gxd.pick_title", "paired reads"), Mode: pickOpen, Multi: true, Dir: dir,
				Filters: []pickFilter{{Label: "fastqsanger.gz", Exts: engine.GalaxyExtsFor([]string{"fastqsanger.gz"})}, allFiles()}})
			fp.subC.SetChecked(true)
			fp.searchE.SetText("*_R?.fastq.gz")
			fp.setPattern("*_R?.fastq.gz")
			fp.selectAll()
			syncUI = false
			shot("filepicker")
			fp.close()
			clear()
		}

		// tutorial: il pannello del passo dentro il wizard del nodo Input
		a.dirty = false
		a.startTutorial()
		a.tutorialGo(1)
		a.paletteAdd(engine.TypeInput)
		a.checkModals()
		a.wiz.node.Source = engine.SourceText
		a.wiz.next()
		a.tutorialCheck()
		shot("tutorial")
		a.closeModals()
		a.stopTutorial()

		// Apri esempio…, con un esempio bioinformatico selezionato
		t.Setenv("PNS_EXAMPLES", "/home/user/PipeNodeStudio/examples") // la finestra non scrive nulla
		a.examplesDialog()
		snapSelectExample(t, a, examples.GroupBio, 1)
		shot("examples")
		clear()

		// esempio bioinformatico, se c'è l'ambiente micromamba
		if bioEnvReady() {
			bio := map[string]string{i18n.Italian: "confronto-varianti.pipe.yaml", i18n.English: "variant-comparison.pipe.yaml"}[lang]
			path := filepath.Join(bioRoot, lang, bio)
			p, err := engine.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			a.load(p, path)
			a.graph.fit()
			a.run(engine.ModeSample)
			waitRun(t, a)
			a.selectNode("shared")
			shot("bio")
			a.selectNode("fa")
			shot("conda")
		}
	}
}

// snapMenuBar disegna sopra la finestra la barra dei menu: il driver dei test
// non la mostra (nel programma la disegna il driver della finestra).
func snapMenuBar(a *App) *fyne.Container {
	const h, pad = 26, 10
	size := theme.TextSize()
	var objs []fyne.CanvasObject
	x := float32(pad / 2)
	for _, m := range a.win.MainMenu().Items {
		txt := canvas.NewText(m.Label, theme.Color(theme.ColorNameForeground))
		txt.TextSize = size
		ms := txt.MinSize()
		txt.Move(fyne.NewPos(x+pad/2, (h-ms.Height)/2))
		txt.Resize(ms)
		objs = append(objs, txt)
		x += ms.Width + pad
	}
	labels := container.NewWithoutLayout(objs...)
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameHeaderBackground))
	bg.SetMinSize(fyne.NewSize(x, h))
	head := container.NewStack(bg, labels)
	a.win.SetContent(container.NewBorder(head, nil, nil, nil, a.win.Content()))
	return head
}

// snapOpenMenu apre il menu i-esimo sotto la sua etichetta, come un menu a tendina.
func snapOpenMenu(a *App, bar *fyne.Container, i int) {
	labels := bar.Objects[1].(*fyne.Container).Objects
	m := widget.NewMenu(a.win.MainMenu().Items[i])
	pos := fyne.NewPos(labels[i].Position().X-5, bar.Size().Height)
	m.Resize(m.MinSize())
	m.Move(pos)
	a.win.Canvas().Overlays().Add(container.NewWithoutLayout(m))
}

// snapSelectExample seleziona l'esempio n (da 0) di un gruppo nella finestra degli esempi.
func snapSelectExample(t *testing.T, a *App, group string, n int) {
	t.Helper()
	var lst *widget.List
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if l, ok := o.(*widget.List); ok {
			lst = l
		}
		if c, ok := o.(*fyne.Container); ok {
			for _, ch := range c.Objects {
				walk(ch)
			}
		}
		if wr, ok := o.(fyne.Widget); ok {
			for _, ch := range test.WidgetRenderer(wr).Objects() {
				walk(ch)
			}
		}
	}
	walk(a.win.Canvas().Overlays().Top())
	if lst == nil {
		t.Fatal("elenco degli esempi non trovato")
	}
	row, last := 0, ""
	for _, ex := range examples.List(i18n.Lang()) {
		if ex.Group != last {
			last = ex.Group
			row++
		}
		if ex.Group == group {
			if n == 0 {
				lst.Select(row)
				lst.ScrollToBottom()
				return
			}
			n--
		}
		row++
	}
}

func copyTreeGUI(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if d.Name() == "results" || d.Name() == ".pipenode" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// bioEnvReady dice se si può creare l'ambiente conda degli esempi bioinformatici.
func bioEnvReady() bool {
	_, err := engine.CondaFrontend()
	return err == nil
}
