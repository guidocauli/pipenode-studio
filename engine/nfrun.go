// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Run completo eseguito da Nextflow: la pipeline viene esportata (export in
// stile nf-core) in <dir>/.pipenode/nextflow/project e lanciata con
// nextflow run -resume; lo stato dei task (righe del file di trace) diventa lo
// stato dei nodi, e gli output si leggono dalle cartelle dei task. Così il run
// completo eredita da Nextflow esecutori (cloud, Kubernetes, code di cluster),
// resume per task e report, senza cambiare il resto del programma: storico,
// anteprime e interfaccia ricevono gli stessi Outcome del motore interno.

package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// ExecNextflow è il motore del run completo affidato a Nextflow.
const ExecNextflow = "nextflow"

// Version è la versione del programma, scritta negli export generati dal
// run con Nextflow (la imposta main).
var Version = "dev"

// NextflowPoll è l'intervallo di lettura del file di trace.
var NextflowPoll = time.Second

// executor è il motore del run completo: Options.Executor ha la precedenza
// sulle impostazioni della pipeline ("local" o "none" forzano il motore interno).
func executor(p *Pipeline, opt Options) string {
	switch opt.Executor {
	case "local", "none":
		return ""
	case "":
		if p.Settings != nil {
			return p.Settings.Executor
		}
		return ""
	}
	return opt.Executor
}

// NextflowDir è la cartella del run con Nextflow (progetto esportato, work,
// trace e cronologia delle sessioni per -resume).
func NextflowDir(p *Pipeline) string { return filepath.Join(StateDir(p.Dir), "nextflow") }

type nfTask struct {
	id, status, workdir string
	exit, attempt       int
	realtime            float64
	start               int64 // epoca in ms
	peakRSS             int64
	seq                 int
}

func runNextflow(ctx context.Context, p *Pipeline, opt Options, cb func(Result)) (map[string]*Outcome, error) {
	bin := os.Getenv("PNS_NEXTFLOW")
	if bin == "" {
		bin = "nextflow"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return nil, errors.New(i18n.T("eng.nf.not_found"))
	}
	files, err := ExportFiles(p, Version, FormatNextflow)
	if err != nil {
		return nil, err
	}
	base := NextflowDir(p)
	proj := filepath.Join(base, "project")
	if err := syncDir(files, proj); err != nil {
		return nil, err
	}
	// valori delle variabili come stringhe in un file di parametri: dalla riga
	// di comando Nextflow convertirebbe "07" o "2.50" in numeri
	// le variabili sono già controllate (CheckParamValues): nf-schema non le
	// riconvalida, perché qui sono stringhe
	vals := map[string]interface{}{"dir": p.Dir, "outdir": filepath.Join(base, "results"), "publish_all": false,
		"validate_params": false, "monochrome_logs": true}
	env := os.Environ()
	var secrets []string
	for _, v := range p.Vars {
		val := v.Value
		if v.Secret {
			s, err := LookupSecret(v.Name)
			if err != nil && v.Value == "" {
				return nil, err
			}
			if err == nil {
				val = s
			}
			env = append(env, v.Name+"="+val)
			if len(val) >= 4 {
				secrets = append(secrets, val)
			}
			continue
		}
		if nfParamRe.MatchString(v.Name) && !nfReserved[v.Name] {
			vals[v.Name] = val
		}
	}
	pj, _ := json.MarshalIndent(vals, "", "  ")
	paramsFile := filepath.Join(base, "params.json")
	trace := filepath.Join(base, "trace.tsv")
	cfg := filepath.Join(base, "pipenode.config")
	os.Remove(trace)
	cfgText := fmt.Sprintf("trace {\n    enabled = true\n    file = %s\n    overwrite = true\n    raw = true\n    fields = 'task_id,name,status,exit,attempt,workdir,start,realtime,peak_rss'\n}\n", groovyStr(trace))
	if err := os.WriteFile(paramsFile, pj, 0o644); err != nil {
		return nil, err
	}
	profile := (&Runner{p: p, opt: opt}).cluster()
	if profile == "" {
		// in locale le richieste dei moduli non superano le risorse della macchina
		mem := maxInt(int(TotalMemory()>>20)*9/10, 1024)
		cfgText += fmt.Sprintf("executor {\n    cpus = %d\n    memory = '%d MB'\n}\nprocess.resourceLimits = [ cpus: %d, memory: '%d MB' ]\n", runtime.NumCPU(), mem, runtime.NumCPU(), mem)
	}
	if err := os.WriteFile(cfg, []byte(cfgText), 0o644); err != nil {
		return nil, err
	}
	work := filepath.Join(base, "work")
	if p.Settings != nil && p.Settings.ClusterDir != "" {
		r := &Runner{p: p, opt: opt, vars: map[string]string{}}
		for _, v := range p.Vars {
			r.vars[v.Name] = v.Value
		}
		work = filepath.Join(r.clusterDir(), "nextflow-work") // visibile dai nodi di calcolo
	}
	args := []string{"run", filepath.Join(proj, "main.nf"), "-resume", "-ansi-log", "false",
		"-work-dir", work, "-c", cfg, "-params-file", paramsFile}
	if profile != "" {
		args = append(args, "-profile", profile)
	}
	if p.Settings != nil {
		args = append(args, p.Settings.NextflowArgs...)
	}
	t0 := time.Now()
	hide := func(res *Result) {
		for _, sec := range secrets {
			res.Message = strings.ReplaceAll(res.Message, sec, "••••••")
			for _, pv := range []*Preview{res.Out, res.Err} {
				if pv != nil {
					pv.Text = strings.ReplaceAll(pv.Text, sec, "••••••")
				}
			}
		}
	}
	startOf := func(t *nfTask) float64 {
		if t.start <= 0 {
			return 0
		}
		return math.Max(0, float64(t.start-t0.UnixMilli()))
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = base
	cmd.Env = env
	var log bytes.Buffer
	pr, pw := io.Pipe()
	cmd.Stdout = io.MultiWriter(pw, &limitedBuf{b: &log, max: 1 << 20})
	cmd.Stderr = cmd.Stdout
	setProcGroup(cmd)
	cmd.Cancel = nil // l'interruzione è gestita sotto (SIGINT, poi kill del gruppo)
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	byProc := map[string]string{}
	for _, n := range p.Nodes {
		byProc[nfName(n.ID)] = n.ID
	}
	outs := map[string]*Outcome{}
	final := map[string]bool{}
	var mu sync.Mutex
	send := func(res Result) {
		mu.Lock()
		defer mu.Unlock()
		cb(res)
	}
	// stato "in corso" dalle righe di Nextflow (Submitted process > N_x (…))
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			l := sc.Text()
			var name string
			if i := strings.Index(l, "Submitted process > "); i >= 0 {
				name = nfProcName(strings.TrimPrefix(l[i:], "Submitted process > "))
			} else if m := nfTaskLineRe.FindStringSubmatch(l); m != nil {
				name = nfProcName(m[1]) // Nextflow 26: "[PROCESS ab/123456] NOME (tag)"
			} else {
				continue
			}
			if id, ok := byProc[name]; ok {
				send(Result{Node: id, Mode: ModeFull, Status: StRunning, Job: "nextflow"})
			}
		}
	}()
	// stato finale dei task dal file di trace
	seen := 0
	tasks := map[string]*nfTask{}
	poll := func() {
		rows := readTrace(trace, byProc)
		for i := seen; i < len(rows); i++ {
			t := rows[i]
			if old := tasks[t.id]; old == nil || old.seq < t.seq {
				tasks[t.id] = t
			}
			if t.status == "COMPLETED" || t.status == "CACHED" {
				oc := nfOutcome(p, t, outs)
				oc.Result.Start = startOf(t)
				if t.status == "CACHED" { // ripreso dalla cache: in questo run non ha lavorato
					oc.Result.Start = float64(time.Since(t0).Milliseconds())
					oc.Result.Duration, oc.Result.MaxRSS = 0, 0
				}
				hide(&oc.Result)
				outs[t.id] = oc
				final[t.id] = true
				send(oc.Result)
			} else if t.status == "FAILED" || t.status == "ABORTED" {
				send(Result{Node: t.id, Mode: ModeFull, Status: StRunning, Job: "nextflow", Attempt: t.attempt + 1,
					Message: fmt.Sprintf(i18n.T("eng.nf.attempt_failed"), t.attempt, t.exit)})
			}
		}
		seen = len(rows)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(NextflowPoll)
	defer tick.Stop()
	var werr error
	cancelled := false
loop:
	for {
		select {
		case werr = <-done:
			break loop
		case <-tick.C:
			poll()
		case <-ctx.Done():
			if !cancelled {
				cancelled = true
				// Nextflow ferma i task e cancella i job del cluster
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
	poll()
	// errori: l'ultimo tentativo fallito di ogni nodo non completato
	failedAt := ""
	ids := make([]string, 0, len(tasks))
	for id := range tasks {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return tasks[ids[i]].seq < tasks[ids[j]].seq })
	for _, id := range ids {
		t := tasks[id]
		if final[id] {
			continue
		}
		oc := nfFailed(p, t, cancelled)
		oc.Result.Start = startOf(t)
		hide(&oc.Result)
		outs[id] = oc
		final[id] = true
		if oc.Result.Status == StError && failedAt == "" {
			failedAt = oc.FailedAt
		}
		send(oc.Result)
	}
	for _, n := range p.Nodes {
		if final[n.ID] {
			continue
		}
		res := Result{Node: n.ID, Mode: ModeFull, Status: StBlocked}
		switch {
		case cancelled:
			res.Status = StCancelled
		case failedAt == "" && werr == nil:
			res.Status = StSkipped
		}
		oc := &Outcome{Result: res, FailedAt: failedAt}
		outs[n.ID] = oc
		send(res)
	}
	if cancelled {
		return outs, ctx.Err()
	}
	if werr != nil && failedAt == "" {
		return outs, fmt.Errorf(i18n.T("eng.nf.failed"), tailLines(log.String(), 15))
	}
	return outs, nil
}

// readTrace legge il file di trace (separato da tabulazioni, con intestazione).
func readTrace(path string, byProc map[string]string) []*nfTask {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) < 2 {
		return nil
	}
	col := map[string]int{}
	for i, h := range strings.Split(lines[0], "\t") {
		col[h] = i
	}
	get := func(f []string, k string) string {
		if i, ok := col[k]; ok && i < len(f) {
			return f[i]
		}
		return ""
	}
	var out []*nfTask
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) < len(col) {
			continue // riga ancora in scrittura
		}
		id, ok := byProc[nfProcName(get(f, "name"))]
		if !ok {
			continue
		}
		t := &nfTask{id: id, status: get(f, "status"), workdir: get(f, "workdir")}
		t.seq, _ = strconv.Atoi(get(f, "task_id"))
		t.exit, _ = strconv.Atoi(get(f, "exit"))
		t.attempt, _ = strconv.Atoi(get(f, "attempt"))
		t.realtime, _ = strconv.ParseFloat(get(f, "realtime"), 64)
		t.start, _ = strconv.ParseInt(get(f, "start"), 10, 64)
		t.peakRSS, _ = strconv.ParseInt(get(f, "peak_rss"), 10, 64)
		out = append(out, t)
	}
	return out
}

// nfOutcome ricostruisce il risultato di un nodo dai file del suo task.
func nfOutcome(p *Pipeline, t *nfTask, outs map[string]*Outcome) *Outcome {
	n := p.NodeByID(t.id)
	res := Result{Node: n.ID, Mode: ModeFull, Status: StOK, Cached: t.status == "CACHED", Duration: t.realtime,
		MaxRSS: t.peakRSS, Job: "nextflow"}
	if t.attempt > 1 {
		res.Attempt = t.attempt
	}
	if b, err := os.ReadFile(filepath.Join(t.workdir, n.ID+".rc")); err == nil {
		res.ExitCode, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	oc := &Outcome{Result: res, Outputs: map[string]*Packet{}}
	any := false
	for _, port := range n.OutPorts() {
		if _, err := os.Stat(filepath.Join(t.workdir, n.ID+"."+port+".on")); err != nil {
			continue
		}
		any = true
		f := filepath.Join(t.workdir, n.ID+"."+port)
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			oc.Outputs[port] = &Packet{File: f, Size: st.Size(), Code: res.ExitCode}
			continue
		}
		// Condizione: i dati attraversano il nodo senza copia (come nel motore)
		if pk := nfUpstream(p, n, outs); pk != nil {
			cp := *pk
			oc.Outputs[port] = &cp
		} else {
			oc.Outputs[port] = &Packet{}
		}
	}
	if n.Type == TypeCondition {
		for _, b := range []string{"true", "false"} {
			if oc.Outputs[b] != nil {
				oc.Result.Branch = b
			}
		}
	}
	if !any && len(n.OutPorts()) > 0 && len(n.InPorts()) > 0 {
		oc.Result.Status = StSkipped // ramo non attivo
	}
	oc.Result.Active = map[string]bool{}
	for k := range oc.Outputs {
		oc.Result.Active[k] = true
	}
	main := oc.Outputs["out"]
	if main == nil {
		for _, port := range n.OutPorts() {
			if oc.Outputs[port] != nil && port != "err" {
				main = oc.Outputs[port]
				break
			}
		}
	}
	if main != nil {
		oc.Result.Out = previewPacket(main)
	}
	if e := oc.Outputs["err"]; e != nil && e.Size > 0 {
		oc.Result.Err = previewPacket(e)
	}
	return oc
}

// nfUpstream è il pacchetto che arriva al primo ingresso collegato di n.
func nfUpstream(p *Pipeline, n *Node, outs map[string]*Outcome) *Packet {
	for _, port := range n.InPorts() {
		for _, e := range p.Edges {
			if e.To != n.ID+"."+port {
				continue
			}
			fn, fp := splitRef(e.From)
			if up := outs[fn]; up != nil && up.Outputs[fp] != nil {
				return up.Outputs[fp]
			}
		}
	}
	return nil
}

// nfFailed è il risultato di un nodo il cui ultimo task non è riuscito.
func nfFailed(p *Pipeline, t *nfTask, cancelled bool) *Outcome {
	n := p.NodeByID(t.id)
	res := Result{Node: n.ID, Mode: ModeFull, Status: StError, ExitCode: t.exit, Duration: t.realtime, Job: "nextflow"}
	if t.attempt > 1 {
		res.Attempt = t.attempt
	}
	if cancelled || t.status == "ABORTED" {
		res.Status = StCancelled
		return &Outcome{Result: res}
	}
	errText, _ := os.ReadFile(filepath.Join(t.workdir, ".command.err"))
	res.Err = makePreview(errText)
	res.Message = fmt.Sprintf(i18n.T("eng.nf.task_failed"), t.exit, t.workdir)
	return &Outcome{Result: res, FailedAt: n.Name()}
}

// syncDir scrive i file dell'export in dir lasciando invariati quelli che non
// cambiano (Nextflow considera la data degli script in bin/ per il resume) e
// togliendo quelli che non fanno più parte dell'export.
func syncDir(files map[string]string, dir string) error {
	want := map[string]bool{}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		want[path] = true
		mode := os.FileMode(0o644)
		if strings.HasSuffix(rel, ".sh") {
			mode = 0o755
		}
		if old, err := os.ReadFile(path); err == nil && string(old) == content {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			return err
		}
		os.Chmod(path, mode)
	}
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && !want[path] {
			os.Remove(path)
		}
		return nil
	})
}

type limitedBuf struct {
	b   *bytes.Buffer
	max int
}

func (l *limitedBuf) Write(p []byte) (int, error) {
	if l.b.Len() < l.max {
		l.b.Write(p)
	}
	return len(p), nil
}

func tailLines(s string, n int) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return strings.Join(ls, "\n")
}

var nfTaskLineRe = regexp.MustCompile(`^\[PROCESS [0-9a-f]{2}/[0-9a-f]{6}\] (.+)$`)

// nfProcName è il nome semplice del processo in una riga di Nextflow
// ("PIPENODE_X:X:N_NODO (tag)" -> "N_NODO").
func nfProcName(name string) string {
	if j := strings.Index(name, " ("); j >= 0 {
		name = name[:j]
	}
	if j := strings.LastIndex(name, ":"); j >= 0 {
		name = name[j+1:]
	}
	return strings.TrimSpace(name)
}
