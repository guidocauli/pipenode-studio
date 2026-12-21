// PipeNode Studio — Guido Cauli
//
// Nodo nf-core: esegue una pipeline Nextflow (nf-core o un repository
// qualsiasi) con nextflow run. Il samplesheet arriva dal nodo a monte, i
// parametri vengono convertiti nei tipi di nextflow_schema.json, lo stato dei
// processi si legge dal file di trace e l'output del nodo è l'elenco dei file
// della cartella dei risultati. La cartella di lancio resta tra un run e
// l'altro: -resume riprende dai task già completati.

package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Chiavi dei report di un nodo nf-core (Result.Reports).
const (
	ReportMultiQC  = "multiqc"
	ReportExec     = "report"
	ReportTimeline = "timeline"
	ReportDAG      = "dag"
	ReportTrace    = "trace"
	ReportParams   = "params"
	ReportOutdir   = "outdir"
	ReportVersions = "versions"
)

// NfLaunchDir è la cartella di lancio di un nodo nf-core (work, cache di
// -resume, trace, risultati e cronologia).
func NfLaunchDir(p *Pipeline, id string) string {
	return filepath.Join(StateDir(p.Dir), "nfcore", id)
}

func nextflowBin() (string, error) {
	bin := os.Getenv("PNS_NEXTFLOW")
	if bin == "" {
		bin = "nextflow"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "", errors.New(i18n.T("eng.nfcore.no_nextflow"))
	}
	return bin, nil
}

// nfPlan è ciò che serve per lanciare la pipeline di un nodo.
type nfPlan struct {
	ref     NfRef
	rev     string
	target  string // argomento di nextflow run
	launch  string
	outdir  string
	work    string
	trace   string
	params  map[string]interface{}
	cfg     string
	args    []string
	env     []string
	offline bool
}

func (r *Runner) nfPlan(ctx context.Context, n *Node, in *Packet) (*nfPlan, error) {
	ref, err := ParseNfRef(r.subst(n.NfPipeline, nil), r.p.Dir)
	if err != nil {
		return nil, err
	}
	pl := &nfPlan{ref: ref, rev: strings.TrimSpace(r.subst(n.NfRevision, nil)), offline: n.NfOffline}
	pl.launch = NfLaunchDir(r.p, n.ID)
	if err := os.MkdirAll(pl.launch, 0o755); err != nil {
		return nil, err
	}
	pl.target = ref.Run
	configs := ""
	if n.NfOffline && ref.Local == "" {
		main, cf, err := ref.OfflineMain(pl.rev)
		if err != nil {
			return nil, err
		}
		pl.target, configs = filepath.Dir(main), cf
	}
	schema, _ := NfSchemaFor(ctx, ref, pl.rev, false)
	vals := map[string]string{}
	for k, v := range n.NfParams {
		vals[k] = r.subst(v, nil)
	}
	// parametri con percorsi: relativi alla cartella della pipeline
	for k, v := range vals {
		if p := schema.Param(k); p != nil && strings.Contains(p.Format, "path") && v != "" && !isURL(v) {
			vals[k] = r.resolvePath(v)
		}
	}
	if v, ok := vals["outdir"]; ok && v != "" {
		pl.outdir = r.resolvePath(v)
	} else {
		pl.outdir = filepath.Join(pl.launch, "results")
	}
	vals["outdir"] = pl.outdir
	if v := vals["input"]; v != "" && !isURL(v) {
		vals["input"] = r.resolvePath(v)
	} else if v == "" && in != nil {
		sheet, err := r.nfSamplesheet(in, pl.launch)
		if err != nil {
			return nil, err
		}
		vals["input"] = sheet
	}
	if configs != "" {
		if _, ok := vals["custom_config_base"]; !ok {
			vals["custom_config_base"] = configs
		}
	}
	pl.params, err = NfParamsJSON(vals, schema)
	if err != nil {
		return nil, err
	}
	if schema == nil || schema.Param("monochrome_logs") != nil {
		pl.params["monochrome_logs"] = true
	}

	pl.work = filepath.Join(pl.launch, "work")
	if r.nfCluster(n) != "" && r.p.Settings != nil && r.p.Settings.ClusterDir != "" {
		pl.work = filepath.Join(r.clusterDir(), "nfcore-work", n.ID) // visibile dai nodi di calcolo
	}
	pl.trace = filepath.Join(pl.launch, "trace.tsv")
	pl.cfg = filepath.Join(pl.launch, "pipenode.config")
	pl.args = []string{"run", pl.target}
	if pl.rev != "" && ref.Local == "" && !n.NfOffline {
		pl.args = append(pl.args, "-r", pl.rev)
	}
	if prof := strings.TrimSpace(r.subst(n.NfProfile, nil)); prof != "" {
		pl.args = append(pl.args, "-profile", strings.ReplaceAll(prof, " ", ""))
	}
	pl.args = append(pl.args, "-params-file", filepath.Join(pl.launch, "params.json"), "-c", pl.cfg,
		"-work-dir", pl.work, "-resume", "-ansi-log", "false")
	for _, a := range n.Args {
		pl.args = append(pl.args, r.subst(a, nil))
	}
	pl.env = append(os.Environ(), "NXF_ANSI_LOG=false")
	if os.Getenv("NXF_SYNTAX_PARSER") == "" && n.Env["NXF_SYNTAX_PARSER"] == "" {
		// il parser rigoroso (predefinito da Nextflow 25.10) rifiuta le
		// configurazioni delle release nf-core precedenti
		pl.env = append(pl.env, "NXF_SYNTAX_PARSER=v1")
	}
	if n.NfOffline {
		pl.env = append(pl.env, "NXF_OFFLINE=true")
	}
	for k, v := range n.Env {
		pl.env = append(pl.env, k+"="+r.subst(v, nil))
	}
	return pl, nil
}

func isURL(s string) bool { return strings.Contains(s, "://") }

// nfSamplesheet scrive il samplesheet del nodo a monte nella cartella di
// lancio. Nei CSV/TSV i percorsi relativi di file esistenti diventano
// assoluti (relativi alla cartella della pipeline, non a quella di lancio).
func (r *Runner) nfSamplesheet(in *Packet, launch string) (string, error) {
	b, err := in.Bytes()
	if err != nil {
		return "", err
	}
	trim := bytes.TrimSpace(b)
	if len(trim) == 0 {
		return "", errors.New(i18n.T("eng.nfcore.empty_sheet"))
	}
	ext := ".csv"
	first := string(trim)
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	switch {
	case trim[0] == '[' || trim[0] == '{':
		ext = ".json"
	case strings.Contains(first, "\t"):
		ext = ".tsv"
	}
	if ext != ".json" {
		comma := ','
		if ext == ".tsv" {
			comma = '\t'
		}
		cr := csv.NewReader(bytes.NewReader(b))
		cr.Comma = comma
		cr.FieldsPerRecord = -1
		cr.LazyQuotes = true
		rows, err := cr.ReadAll()
		if err == nil && len(rows) > 1 {
			for _, row := range rows[1:] {
				for i, c := range row {
					c = strings.TrimSpace(c)
					if c == "" || filepath.IsAbs(c) || isURL(c) || !strings.ContainsAny(c, "./") {
						continue
					}
					if p := r.resolvePath(c); fileExists(p) {
						row[i] = p
					}
				}
			}
			var buf bytes.Buffer
			cw := csv.NewWriter(&buf)
			cw.Comma = comma
			cw.WriteAll(rows)
			b = buf.Bytes()
		}
	}
	path := filepath.Join(launch, "samplesheet"+ext)
	return path, os.WriteFile(path, b, 0o644)
}

// nfCluster: il cluster su cui Nextflow manda i processi del nodo ("" =
// esecuzione locale, anche per un nodo segnato "su questa macchina").
func (r *Runner) nfCluster(n *Node) string {
	if n.Local || r.opt.Mode != ModeFull {
		return ""
	}
	return r.cluster()
}

// nfConfig: trace leggibile da PipeNode, risorse locali o esecutore del cluster.
func (r *Runner) nfConfig(n *Node, pl *nfPlan, cores int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "trace {\n    enabled = true\n    file = %s\n    overwrite = true\n    raw = true\n    fields = 'task_id,hash,name,process,tag,status,exit,attempt,workdir,start,realtime,peak_rss'\n}\n", groovyStr(pl.trace))
	switch r.nfCluster(n) {
	case "":
		mem := n.MemLimit
		if mem <= 0 {
			mem = PoolMemory(r.p)
		}
		// stessi valori per l'esecutore locale e per i limiti dei processi:
		// una richiesta oltre la memoria vista da Nextflow fermerebbe il run
		fmt.Fprintf(&b, "executor {\n    cpus = %d\n    memory = '%d MB'\n}\nprocess.resourceLimits = [ cpus: %d, memory: '%d MB' ]\n",
			maxInt(cores, 1), maxInt(mem, 1024), maxInt(cores, 1), maxInt(mem, 1024))
	default:
		ex := "slurm"
		if r.nfCluster(n) == ClusterHTCondor {
			ex = "condor"
		}
		maxQ, rate := DefaultMaxQueued, DefaultSubmitRate
		if s := r.p.Settings; s != nil {
			if s.MaxQueued > 0 {
				maxQ = s.MaxQueued
			}
			if s.SubmitRate > 0 {
				rate = s.SubmitRate
			}
		}
		fmt.Fprintf(&b, "process.executor = '%s'\nexecutor {\n    queueSize = %d\n    submitRateLimit = '%d/1min'\n    pollInterval = '15 sec'\n}\n",
			ex, maxQ, maxInt(int(rate*60), 1))
		if s := r.p.Settings; s != nil && len(s.ClusterArgs) > 0 && ex == "slurm" {
			fmt.Fprintf(&b, "process.clusterOptions = %s\n", groovyStr(strings.Join(s.ClusterArgs, " ")))
		}
	}
	return b.String()
}

// nfStatus riassume lo stato dei processi di un run.
type nfStatus struct {
	submitted map[string]bool // hash dei task avviati (dal log)
	tasks     map[string]*nfTrace
}

type nfTrace struct {
	hash, name, process, status string
	exit, attempt               int
}

func (s *nfStatus) counts() (done, cached, running, failed int) {
	finished := map[string]bool{}
	for h, t := range s.tasks {
		finished[h] = true
		switch t.status {
		case "COMPLETED":
			done++
		case "CACHED":
			done++
			cached++
		case "FAILED", "ABORTED":
			failed++
		}
	}
	for h := range s.submitted {
		if !finished[h] {
			running++
		}
	}
	return
}

func (s *nfStatus) message() string {
	done, cached, running, failed := s.counts()
	return i18n.T("eng.nfcore.progress", done, cached, running, failed)
}

func readNfTrace(path string, s *nfStatus) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var cols map[string]int
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if cols == nil {
			cols = map[string]int{}
			for i, c := range parts {
				cols[c] = i
			}
			continue
		}
		get := func(k string) string {
			if i, ok := cols[k]; ok && i < len(parts) {
				return parts[i]
			}
			return ""
		}
		t := &nfTrace{hash: get("hash"), name: get("name"), process: get("process"), status: get("status")}
		fmt.Sscan(get("exit"), &t.exit)
		fmt.Sscan(get("attempt"), &t.attempt)
		if t.hash == "" {
			continue
		}
		s.tasks[t.hash] = t
	}
}

var nfHashRe = func() func(string) (string, bool) {
	return func(l string) (string, bool) {
		// "[ab/123456] Submitted process > NOME" o (Nextflow 26) "[PROCESS ab/123456] NOME"
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "[") {
			return "", false
		}
		end := strings.IndexByte(l, ']')
		if end < 0 {
			return "", false
		}
		inner := strings.TrimPrefix(l[1:end], "PROCESS ")
		if len(inner) == 9 && inner[2] == '/' && (strings.Contains(l, "Submitted process") || strings.HasPrefix(l, "[PROCESS ") || strings.Contains(l, "Cached process")) {
			return inner, true
		}
		return "", false
	}
}()

func (r *Runner) execNfCore(ctx context.Context, n *Node, ins []inPkt) *Outcome {
	bin, err := nextflowBin()
	if err != nil {
		return fail(err.Error())
	}
	var in *Packet
	for _, ip := range ins {
		if ip.port == "in" && ip.connected {
			in = ip.pkt
		}
	}
	pl, err := r.nfPlan(ctx, n, in)
	if err != nil {
		return fail(err.Error())
	}
	if d := r.timeout(n); d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	cores := runtime.NumCPU()
	if v, ok := r.granted.Load(n.ID); ok {
		cores = v.(int)
	}
	pj, _ := json.MarshalIndent(pl.params, "", "  ")
	if err := os.WriteFile(filepath.Join(pl.launch, "params.json"), pj, 0o644); err != nil {
		return fail(err.Error())
	}
	if err := os.WriteFile(pl.cfg, []byte(r.nfConfig(n, pl, cores)), 0o644); err != nil {
		return fail(err.Error())
	}
	os.Remove(pl.trace)
	if pl.outdir == filepath.Join(pl.launch, "results") {
		// risultati di run precedenti (altri campioni, altri parametri): la
		// cache di Nextflow ripubblica comunque quelli ancora validi
		os.RemoveAll(pl.outdir)
	}
	send, _ := r.sends.Load(n.ID)
	progress := func(msg string) {
		if f, ok := send.(func(Result)); ok {
			f(Result{Node: n.ID, Mode: r.opt.Mode, Status: StRunning, Job: "nextflow", Message: msg})
		}
	}

	cmd := exec.Command(bin, pl.args...)
	cmd.Dir = pl.launch
	cmd.Env = pl.env
	logFile, err := os.Create(filepath.Join(pl.launch, "nextflow.out"))
	if err != nil {
		return fail(err.Error())
	}
	defer logFile.Close()
	var logBuf bytes.Buffer
	pr, pw := io.Pipe()
	cmd.Stdout = io.MultiWriter(pw, logFile, &limitedBuf{b: &logBuf, max: 1 << 20})
	cmd.Stderr = cmd.Stdout
	setProcGroup(cmd)
	cmd.Cancel = nil // l'interruzione è gestita sotto (SIGINT, poi kill del gruppo)
	t0 := time.Now()
	if err := cmd.Start(); err != nil {
		return fail(err.Error())
	}
	st := &nfStatus{submitted: map[string]bool{}, tasks: map[string]*nfTrace{}}
	var mu sync.Mutex
	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			if h, ok := nfHashRe(sc.Text()); ok {
				mu.Lock()
				st.submitted[h] = true
				mu.Unlock()
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(NextflowPoll)
	defer tick.Stop()
	var werr error
	cancelled := false
	last := ""
	report := func() {
		mu.Lock()
		readNfTrace(pl.trace, st)
		msg := st.message()
		mu.Unlock()
		if msg != last {
			last = msg
			progress(msg)
		}
	}
loop:
	for {
		select {
		case werr = <-done:
			break loop
		case <-tick.C:
			report()
		case <-ctx.Done():
			if !cancelled {
				cancelled = true
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					killGroup(cmd)
				}
				go func() {
					time.Sleep(30 * time.Second)
					killGroup(cmd)
				}()
			}
		}
	}
	pw.Close()
	<-scanDone
	readNfTrace(pl.trace, st)
	doneN, cached, _, failed := st.counts()

	res := Result{ExitCode: 0}
	logText := logBuf.String()
	res.Err = previewText(tailLines(logText, 200))
	res.Reports = nfReports(pl)
	r.nfHistory(n, pl, t0, werr, doneN, cached, failed)
	if cancelled {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			res.Status, res.ExitCode, res.TimedOut = StError, -1, true
			res.Message = fmt.Sprintf(i18n.T("eng.msg.timeout"), r.timeout(n))
			return &Outcome{Result: res}
		}
		res.Status = StCancelled
		return &Outcome{Result: res}
	}
	if werr != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitCode()
		}
		res.Status, res.ExitCode = StError, code
		res.Message = i18n.T("eng.nfcore.failed", pl.ref.Name(), code, nfFailedProcs(st), tailLines(nfErrorLines(logText), 12))
		return &Outcome{Result: res, Outputs: map[string]*Packet{"err": &Packet{Data: []byte(logText), Code: code}}}
	}
	files, err := listFiles(pl.outdir)
	if err != nil {
		return fail(err.Error())
	}
	out := &Packet{Data: []byte(strings.Join(files, "\n") + nlIf(len(files) > 0))}
	res.Status = StOK
	res.Out = previewPacket(out)
	name := pl.ref.Name()
	if pl.rev != "" {
		name += " " + pl.rev
	}
	res.Message = i18n.T("eng.nfcore.done", name, doneN, cached, len(files), pl.outdir)
	if m := res.Reports[ReportMultiQC]; m != "" {
		res.Message += "\n" + i18n.T("eng.nfcore.multiqc", m)
	}
	return &Outcome{Result: res, Outputs: map[string]*Packet{"out": out, "err": &Packet{Data: []byte(logText)}}}
}

func nlIf(b bool) string {
	if b {
		return "\n"
	}
	return ""
}

func previewText(s string) *Preview {
	return previewPacket(&Packet{Data: []byte(s)})
}

func nfFailedProcs(st *nfStatus) string {
	set := map[string]bool{}
	for _, t := range st.tasks {
		if t.status == "FAILED" {
			name := t.name
			if name == "" {
				name = t.process
			}
			set[fmt.Sprintf("%s (exit %d)", name, t.exit)] = true
		}
	}
	if len(set) == 0 {
		return "-"
	}
	var l []string
	for k := range set {
		l = append(l, k)
	}
	sort.Strings(l)
	if len(l) > 5 {
		l = append(l[:5], "…")
	}
	return strings.Join(l, ", ")
}

// nfErrorLines: le righe del log dal primo errore (o tutto il log).
func nfErrorLines(log string) string {
	for _, k := range []string{"ERROR ~", "[ERROR]", "Error ", "ERROR"} {
		if i := strings.Index(log, k); i >= 0 {
			return log[i:]
		}
	}
	return log
}

// listFiles elenca i file di una cartella (percorsi assoluti, in ordine).
func listFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// nfReports trova i report del run: MultiQC, report di esecuzione, timeline,
// DAG e versioni (gli ultimi per data nel nome), trace e parametri.
func nfReports(pl *nfPlan) map[string]string {
	rep := map[string]string{ReportOutdir: pl.outdir}
	if fileExists(pl.trace) {
		rep[ReportTrace] = pl.trace
	}
	rep[ReportParams] = filepath.Join(pl.launch, "params.json")
	latest := func(pattern string) string {
		m, _ := filepath.Glob(filepath.Join(pl.outdir, "pipeline_info", pattern))
		sort.Strings(m)
		if len(m) > 0 {
			return m[len(m)-1]
		}
		return ""
	}
	for k, pat := range map[string]string{ReportExec: "execution_report*.html", ReportTimeline: "execution_timeline*.html",
		ReportDAG: "pipeline_dag*.html", ReportVersions: "*software*versions.yml"} {
		if f := latest(pat); f != "" {
			rep[k] = f
		}
	}
	best, depth := "", 1<<30
	filepath.WalkDir(pl.outdir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "multiqc_report.html" {
			if k := strings.Count(p, string(filepath.Separator)); k < depth {
				best, depth = p, k
			}
		}
		return nil
	})
	if best != "" {
		rep[ReportMultiQC] = best
	}
	return rep
}

// NfHistoryEntry è un run di un nodo nf-core (history.jsonl nella cartella di lancio).
type NfHistoryEntry struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Pipeline  string    `json:"pipeline"`
	Revision  string    `json:"revision,omitempty"`
	Profile   string    `json:"profile,omitempty"`
	Offline   bool      `json:"offline,omitempty"`
	OK        bool      `json:"ok"`
	Error     string    `json:"error,omitempty"`
	Processes int       `json:"processes"`
	Cached    int       `json:"cached,omitempty"`
	Failed    int       `json:"failed,omitempty"`
	Outdir    string    `json:"outdir"`
}

func (r *Runner) nfHistory(n *Node, pl *nfPlan, t0 time.Time, werr error, done, cached, failed int) {
	e := NfHistoryEntry{Start: t0, End: time.Now(), Pipeline: pl.ref.Name(), Revision: pl.rev,
		Profile: n.NfProfile, Offline: n.NfOffline, OK: werr == nil, Processes: done, Cached: cached,
		Failed: failed, Outdir: pl.outdir}
	if werr != nil {
		e.Error = werr.Error()
	}
	b, _ := json.Marshal(e)
	f, err := os.OpenFile(filepath.Join(pl.launch, "history.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// NfHistory legge la cronologia dei run di un nodo nf-core, dal più recente.
func NfHistory(p *Pipeline, id string) []NfHistoryEntry {
	b, err := os.ReadFile(filepath.Join(NfLaunchDir(p, id), "history.jsonl"))
	if err != nil {
		return nil
	}
	var out []NfHistoryEntry
	for _, l := range strings.Split(string(b), "\n") {
		var e NfHistoryEntry
		if json.Unmarshal([]byte(l), &e) == nil && !e.Start.IsZero() {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}

// NfCommand è la riga di comando del nodo (storico, esportazioni, anteprima).
func NfCommand(n *Node) string {
	parts := []string{"nextflow", "run", n.NfPipeline}
	if n.NfRevision != "" {
		parts = append(parts, "-r", n.NfRevision)
	}
	if n.NfProfile != "" {
		parts = append(parts, "-profile", n.NfProfile)
	}
	keys := make([]string, 0, len(n.NfParams))
	for k := range n.NfParams {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, "--"+k, n.NfParams[k])
	}
	parts = append(parts, n.Args...)
	return JoinArgs(parts[:1]) + " " + JoinArgs(parts[1:])
}

// LowerExternal restituisce una copia della pipeline in cui ogni nodo nf-core è
// un nodo Script bash che lancia nextflow run: così gli export (bash, make,
// Snakemake, DAGMan, Nextflow, CWL, Galaxy, Python) lo trattano come un passo
// qualsiasi. Senza nodi nf-core restituisce la pipeline stessa.
func LowerExternal(p *Pipeline) *Pipeline {
	has := false
	for _, n := range p.Nodes {
		if n.Type == TypeNfCore || n.Type == TypeGalaxy {
			has = true
			break
		}
	}
	if !has {
		return p
	}
	cp := *p
	cp.Nodes = make([]*Node, len(p.Nodes))
	connected := map[string]bool{}
	for _, e := range p.Edges {
		connected[e.To] = true
	}
	for i, n := range p.Nodes {
		if n.Type == TypeGalaxy {
			s := *n
			s.Type, s.Lang, s.Interpreter = TypeScript, "bash", ""
			s.Code, s.Args = gxScript(p, n)
			s.Input, s.Output, s.Inputs = "file", "", len(n.GxInputs)
			if s.Inputs == 0 {
				s.Input = "none"
			}
			s.GxWorkflow, s.GxServer, s.GxEngine, s.GxInputs, s.GxParams, s.GxHistory = "", "", "", nil, nil, ""
			cp.Nodes[i] = &s
			continue
		}
		if n.Type != TypeNfCore {
			cp.Nodes[i] = n
			continue
		}
		s := *n
		s.Type, s.Lang, s.Interpreter = TypeScript, "bash", ""
		s.Code, s.Args = nfCoreScript(p, n, connected[n.ID+".in"])
		s.Input = ""
		if !connected[n.ID+".in"] {
			s.Input = "none"
		}
		s.Output = ""
		s.NfPipeline, s.NfRevision, s.NfParams, s.NfProfile, s.NfOffline = "", "", nil, "", false
		cp.Nodes[i] = &s
	}
	return &cp
}

// nfCoreScript è lo script bash equivalente a un nodo nf-core, con gli
// argomenti dello script: i valori con segnaposto ({var:x}, {dir}) arrivano
// come argomenti, che l'export sostituisce, e diventano --nome sulla riga di
// comando; gli altri parametri vanno nel file di parametri con il loro tipo.
func nfCoreScript(p *Pipeline, n *Node, hasInput bool) (string, []string) {
	var b strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&b, f, a...) }
	var args []string
	dyn := func(v string) string {
		if !placeholderRe.MatchString(v) {
			return shq(v)
		}
		args = append(args, v)
		return fmt.Sprintf("\"$%d\"", len(args))
	}
	target := n.NfPipeline
	ref, err := ParseNfRef(n.NfPipeline, p.Dir)
	if err == nil && ref.Local != "" {
		target = ref.Local
	}
	if n.NfOffline && err == nil && ref.Local == "" {
		if main, _, err := ref.OfflineMain(n.NfRevision); err == nil {
			target = filepath.Dir(main)
		}
	}
	w("# nf-core: %s\nset -eu\n", strings.ReplaceAll(NfCommand(n), "\n", " "))
	w("launch=\"${PNS_NFCORE_DIR:-$PWD/nfcore}/%s\"\nmkdir -p \"$launch\"\n", n.ID)
	var schema *NfSchema
	if err == nil {
		schema, _ = NfSchemaFor(context.Background(), ref, n.NfRevision, false)
	}
	static := map[string]string{}
	var dynKeys []string
	for k, v := range n.NfParams {
		switch {
		case k == "input" || k == "outdir":
		case placeholderRe.MatchString(v):
			dynKeys = append(dynKeys, k)
		default:
			static[k] = v
		}
	}
	sort.Strings(dynKeys)
	vals, perr := NfParamsJSON(static, schema)
	if perr != nil {
		vals = map[string]interface{}{}
		for k, v := range static {
			vals[k] = v
		}
	}
	pj, _ := json.MarshalIndent(vals, "", "  ")
	w("cat > \"$launch/params.json\" <<'PNS_PARAMS'\n%s\nPNS_PARAMS\n", pj)
	cmd := []string{shq("run"), dyn(target)}
	if n.NfRevision != "" && !n.NfOffline && (err != nil || ref.Local == "") {
		cmd = append(cmd, shq("-r"), dyn(n.NfRevision))
	}
	if n.NfProfile != "" {
		cmd = append(cmd, shq("-profile"), dyn(strings.ReplaceAll(n.NfProfile, " ", "")))
	}
	cmd = append(cmd, shq("-params-file"), shq("params.json"), shq("-resume"), shq("-ansi-log"), shq("false"))
	for _, a := range n.Args {
		cmd = append(cmd, dyn(a))
	}
	for _, k := range dynKeys {
		cmd = append(cmd, "--"+k, dyn(n.NfParams[k]))
	}
	switch v := n.NfParams["input"]; {
	case v != "":
		cmd = append(cmd, "--input", dyn(v))
	case hasInput:
		w("sheet=\"$launch/samplesheet.csv\"\ncat > \"$launch/sheet.in\"\n")
		w("case \"$(head -c 1 \"$launch/sheet.in\")\" in\n  \"[\"|\"{\") sheet=\"$launch/samplesheet.json\" ;;\n  *) if head -n 1 \"$launch/sheet.in\" | grep -q \"$(printf '\\t')\"; then sheet=\"$launch/samplesheet.tsv\"; fi ;;\nesac\nmv \"$launch/sheet.in\" \"$sheet\"\n")
		cmd = append(cmd, "--input", "\"$sheet\"")
	}
	outdir := "\"$launch/results\""
	if v := n.NfParams["outdir"]; v != "" {
		outdir = dyn(v)
	}
	cmd = append(cmd, "--outdir", outdir)
	w("export NXF_ANSI_LOG=false NXF_SYNTAX_PARSER=\"${NXF_SYNTAX_PARSER:-v1}\"\n")
	if n.NfOffline {
		w("export NXF_OFFLINE=true\n")
	}
	w("set -o pipefail\n")
	w("(cd \"$launch\" && \"${PNS_NEXTFLOW:-nextflow}\" %s) >&2\n", strings.Join(cmd, " "))
	w("find %s -type f | LC_ALL=C sort\n", outdir)
	return b.String(), args
}

// gxScript è lo script bash equivalente a un nodo Galaxy: pipenode galaxy run
// con gli ingressi del nodo ({in}, {in2}… come argomenti) e i parametri.
func gxScript(p *Pipeline, n *Node) (string, []string) {
	var b strings.Builder
	var args []string
	arg := func(v string) string {
		args = append(args, v)
		return fmt.Sprintf("\"$%d\"", len(args))
	}
	wf := n.GxWorkflow
	if !filepath.IsAbs(wf) && p.Dir != "" && !placeholderRe.MatchString(wf) {
		wf = filepath.Join(p.Dir, wf)
	}
	cmd := []string{`"${PNS_PIPENODE:-pipenode}"`, "galaxy", "run", arg(wf)}
	if n.GxEngine == "planemo" {
		cmd = append(cmd, "--planemo")
	} else {
		cmd = append(cmd, "--server", arg(orDefault(n.GxServer, DefaultGalaxyURL)))
	}
	for i, l := range n.GxInputs {
		ph := "{in}"
		if i > 0 {
			ph = fmt.Sprintf("{in%d}", i+1)
		}
		args = append(args, ph)
		cmd = append(cmd, "--input", fmt.Sprintf("%s=\"$%d\"", shq(l), len(args)))
	}
	for _, k := range sortedKeys(n.GxParams) {
		cmd = append(cmd, "--param", shq(k)+"="+arg(n.GxParams[k]))
	}
	if n.GxHistory != "" {
		cmd = append(cmd, "--history", arg(n.GxHistory))
	}
	fmt.Fprintf(&b, "# Galaxy: %s\nset -eu\n", strings.ReplaceAll(n.GxWorkflow, "\n", " "))
	fmt.Fprintf(&b, "out=\"${PNS_GALAXY_DIR:-$PWD/galaxy}/%s\"\nmkdir -p \"$out\"\n", n.ID)
	fmt.Fprintf(&b, "%s -o \"$out\"\n", strings.Join(cmd, " "))
	return b.String(), args
}
