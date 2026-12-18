// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esecuzione su cluster (Slurm o HTCondor). Nel run completo i nodi Comando,
// Script e Per ogni diventano job del gestore di code: PipeNode Studio scrive dati e
// script nella cartella dei job (su un filesystem condiviso con i nodi di
// calcolo), sottomette il job, ne segue lo stato (in coda, in esecuzione) e
// alla fine legge output, errori e codice di uscita. I nodi leggeri (Input,
// Condizione, Unione, Porta logica, Output) e quelli marcati "local" girano
// sulla macchina di PipeNode Studio; l'anteprima live gira sempre in locale.
package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	ClusterSlurm    = "slurm"
	ClusterHTCondor = "htcondor"
)

// ClusterPoll è l'intervallo di controllo dello stato dei job.
var ClusterPoll = 3 * time.Second

// ClusterResultGrace: quanto aspettare, dopo la fine del job, che il codice di
// uscita compaia sul filesystem condiviso (cache degli attributi NFS).
var ClusterResultGrace = 30 * time.Second

func init() {
	if d, err := time.ParseDuration(os.Getenv("PNS_CLUSTER_POLL")); err == nil && d > 0 {
		ClusterPoll = d
	}
}

// cluster è il gestore di code del run ("" = esecuzione locale).
func (r *Runner) cluster() string {
	if r.opt.Cluster != "" {
		if r.opt.Cluster == "none" || r.opt.Cluster == "local" {
			return ""
		}
		return r.opt.Cluster
	}
	if r.p.Settings != nil {
		return r.p.Settings.Cluster
	}
	return ""
}

// onCluster dice se il nodo gira come job del cluster.
func (r *Runner) onCluster(n *Node) bool {
	if r.opt.Mode != ModeFull || n.Local || n.Host != "" || r.runAs(n) != nil || r.cluster() == "" {
		return false
	}
	switch n.Type {
	case TypeCommand, TypeScript:
		return true
	case TypeForEach, TypeRepeat:
		return n.Body != "pipeline"
	}
	return false
}

// clusterDir è la cartella dei job: deve essere visibile dai nodi di calcolo.
func (r *Runner) clusterDir() string {
	d := ""
	if r.p.Settings != nil {
		d = r.p.Settings.ClusterDir
	}
	if d == "" {
		return filepath.Join(StateDir(r.p.Dir), "cluster")
	}
	return r.resolvePath(r.subst(d, nil))
}

// nodeTemp crea la cartella temporanea di un nodo: nella cartella dei job se
// il nodo gira sul cluster (script e file {in} devono essere visibili dai nodi).
func (r *Runner) nodeTemp(n *Node, suffix string) (string, error) {
	if r.onCluster(n) {
		base := r.clusterDir()
		if err := os.MkdirAll(base, 0o755); err != nil {
			return "", err
		}
		return os.MkdirTemp(base, sanitize(n.ID)+suffix+"-")
	}
	return os.MkdirTemp("", "pipenode-"+n.ID+suffix+"-")
}

// jobState è lo stato di un job letto dal gestore di code.
type jobState struct {
	queued, running, gone bool
	text                  string // stato come lo scrive il gestore
	held                  string // HTCondor: motivo della sospensione
}

type clusterJob struct {
	kind, id, dir string
}

// runCluster esegue argv come job e restituisce il risultato come runProcMax
// (con un pacchetto di output sempre presente, anche se vuoto).
func (r *Runner) runCluster(ctx context.Context, n *Node, argv []string, stdin *Packet, useStdin bool) procResult {
	pr := r.runJob(ctx, n, argv, stdin, useStdin)
	if pr.out == nil {
		pr.out = &Packet{}
	}
	return pr
}

func (r *Runner) runJob(ctx context.Context, n *Node, argv []string, stdin *Packet, useStdin bool) procResult {
	base := r.clusterDir()
	if err := os.MkdirAll(base, 0o755); err != nil {
		return procResult{err: err, code: -1}
	}
	dir, err := os.MkdirTemp(base, "job-"+sanitize(n.ID)+"-")
	if err != nil {
		return procResult{err: err, code: -1}
	}
	defer os.RemoveAll(dir)
	in := "/dev/null"
	if useStdin && stdin != nil {
		in = filepath.Join(dir, "stdin")
		if err := stdin.WriteFile(in); err != nil {
			return procResult{err: err, code: -1}
		}
	}
	var sb strings.Builder
	sb.WriteString("#!/bin/bash\n" + fmt.Sprintf(i18n.T("exp.generated"), "(job)"))
	fmt.Fprintf(&sb, "cd %s || exit 97\n", shq(r.p.Dir))
	fmt.Fprintf(&sb, "export PNS_CPUS=%d DATAPIPE_CPUS=%d\n", maxInt(n.CPUs, 1), maxInt(n.CPUs, 1))
	for k, v := range n.Env {
		fmt.Fprintf(&sb, "export %s=%s\n", k, shq(r.subst(v, nil)))
	}
	// un programma scritto senza percorso si cerca nel PATH del nodo di calcolo
	// (può stare altrove che su questa macchina)
	if (n.Type == TypeCommand || (n.Type == TypeForEach && n.Body == "command")) && n.Container == "" {
		if prog := r.subst(n.Program, nil); prog != "" && !strings.ContainsAny(prog, `/\`) {
			if resolved, err := r.lookProgram(n.Program); err == nil && resolved == argv[0] {
				argv = append([]string{prog}, argv[1:]...)
			}
		}
	}
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = shq(a)
	}
	out, errf, rc := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr"), filepath.Join(dir, "rc")
	fmt.Fprintf(&sb, "%s < %s > %s 2> %s\n", strings.Join(q, " "), shq(in), shq(out), shq(errf))
	fmt.Fprintf(&sb, "echo $? > %s.tmp && mv %s.tmp %s\n", shq(rc), shq(rc), shq(rc))
	script := filepath.Join(dir, "job.sh")
	if err := os.WriteFile(script, []byte(sb.String()), 0o755); err != nil {
		return procResult{err: err, code: -1}
	}
	jq := r.queue()
	if err := jq.acquire(ctx, 1); err != nil {
		return procResult{err: err, code: -1}
	}
	defer jq.release(1)
	job, err := r.submit(ctx, n, dir, script)
	if err != nil {
		return procResult{err: err, code: -1}
	}
	jq.track(job.id)
	defer jq.untrack(job.id)
	ns := r.statsFor(n.ID)
	ns.mu.Lock()
	ns.jobs = append(ns.jobs, job.kind+" "+job.id)
	ns.mu.Unlock()
	r.jobState(n, job, jobState{queued: true, text: "SUBMITTED"})
	state, err := r.waitJob(ctx, n, job, rc)
	if err != nil {
		r.cancelJob(job)
		return procResult{err: err, code: -1, timedOut: ctx.Err() == context.DeadlineExceeded}
	}
	r.jobStats(n, job)
	b, err := os.ReadFile(rc)
	if err != nil {
		msg := state.text
		if msg == "" {
			msg = "?"
		}
		return procResult{err: fmt.Errorf(i18n.T("eng.cluster.no_result"), job.kind, job.id, msg), code: -1, stderr: readHead(errf, 4<<20)}
	}
	code, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	pr := procResult{code: code, stderr: readHead(errf, 4<<20)}
	// lo stdout va nello spool: la cartella del job si cancella
	st, err := os.Stat(out)
	switch {
	case err != nil:
		pr.out = &Packet{}
	case st.Size() > int64(SpoolThreshold):
		sp, serr := SpoolDir()
		if serr != nil {
			pr.err = serr
			pr.out = &Packet{}
			break
		}
		dst := filepath.Join(sp, filepath.Base(dir)+"-out")
		if os.Rename(out, dst) != nil {
			if cerr := copyPacket(&Packet{File: out, Size: st.Size()}, dst); cerr != nil {
				pr.err = cerr
			}
		}
		pr.out = &Packet{File: dst, Size: st.Size()}
	default:
		data, rerr := os.ReadFile(out)
		if rerr != nil {
			pr.err = rerr
		}
		pr.out = &Packet{Data: data}
	}
	pr.stdout = pr.out.Data
	return pr
}

func readHead(path string, max int) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, int64(max)))
	return b
}

// clusterArgs sono le opzioni aggiuntive del gestore (impostazioni della pipeline).
func (r *Runner) clusterArgs() []string {
	if r.p.Settings == nil {
		return nil
	}
	var out []string
	for _, a := range r.p.Settings.ClusterArgs {
		out = append(out, r.subst(a, nil))
	}
	return out
}

func (r *Runner) jobName(n *Node) string {
	name := "dp-" + sanitize(n.ID)
	if len(name) > 40 {
		name = name[:40]
	}
	return name
}

var slurmID = regexp.MustCompile(`^\s*(\d+)`)

func (r *Runner) submit(ctx context.Context, n *Node, dir, script string) (clusterJob, error) {
	kind := r.cluster()
	job := clusterJob{kind: kind, dir: dir}
	switch kind {
	case ClusterSlurm:
		args := []string{"--parsable", "--job-name=" + r.jobName(n), "--chdir=" + r.p.Dir,
			"--output=" + filepath.Join(dir, "slurm.log"), fmt.Sprintf("--cpus-per-task=%d", maxInt(n.CPUs, 1))}
		if n.MemLimit > 0 {
			args = append(args, fmt.Sprintf("--mem=%dM", n.MemLimit))
		}
		if n.Timeout > 0 {
			args = append(args, fmt.Sprintf("--time=%d", int(n.Timeout+59)/60))
		}
		args = append(args, r.clusterArgs()...)
		args = append(args, script)
		out, err := clusterCmd(ctx, "sbatch", args...)
		if err != nil {
			return job, err
		}
		m := slurmID.FindStringSubmatch(out)
		if m == nil {
			return job, fmt.Errorf("sbatch: %s", strings.TrimSpace(out))
		}
		job.id = m[1]
	case ClusterHTCondor:
		mem := "1GB"
		if n.MemLimit > 0 {
			mem = fmt.Sprintf("%dMB", n.MemLimit)
		}
		var sub strings.Builder
		sub.WriteString(fmt.Sprintf(i18n.T("exp.generated"), "(job)"))
		fmt.Fprintf(&sub, "universe = vanilla\nexecutable = %s\ninitialdir = %s\ngetenv = true\n", script, r.p.Dir)
		fmt.Fprintf(&sub, "should_transfer_files = NO\nlog = %s\noutput = %s\nerror = %s\n",
			filepath.Join(dir, "condor.log"), filepath.Join(dir, "condor.out"), filepath.Join(dir, "condor.err"))
		fmt.Fprintf(&sub, "request_cpus = %d\nrequest_memory = %s\nbatch_name = %s\n", maxInt(n.CPUs, 1), mem, r.jobName(n))
		for _, l := range r.clusterArgs() {
			sub.WriteString(l + "\n")
		}
		sub.WriteString("queue\n")
		sf := filepath.Join(dir, "job.sub")
		if err := os.WriteFile(sf, []byte(sub.String()), 0o644); err != nil {
			return job, err
		}
		out, err := clusterCmd(ctx, "condor_submit", "-terse", sf)
		if err != nil {
			return job, err
		}
		// -terse: "123.0 - 123.0"
		f := strings.Fields(out)
		if len(f) == 0 {
			return job, fmt.Errorf("condor_submit: %s", strings.TrimSpace(out))
		}
		job.id = f[0]
	default:
		return job, fmt.Errorf(i18n.T("eng.cluster.unknown"), kind)
	}
	return job, nil
}

func clusterCmd(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var so, se bytes.Buffer
	cmd := exec.CommandContext(cctx, name, args...)
	cmd.Stdout, cmd.Stderr = &so, &se
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(se.String())
		if msg == "" {
			msg = err.Error()
		}
		return so.String(), fmt.Errorf("%s: %s", name, msg)
	}
	return so.String(), nil
}

// waitJob aspetta la fine del job; aggiorna lo stato mostrato nel canvas.
func (r *Runner) waitJob(ctx context.Context, n *Node, job clusterJob, rc string) (jobState, error) {
	t := time.NewTicker(ClusterPoll)
	defer t.Stop()
	var last jobState
	var goneAt time.Time
	fails := 0
	for {
		if _, err := os.Stat(rc); err == nil {
			return last, nil
		}
		st, err := r.queue().state(ctx, job.id)
		if err != nil {
			// un errore temporaneo del gestore non ferma il nodo
			if fails++; fails > 10 {
				return last, err
			}
		} else {
			fails = 0
			if st.held != "" {
				return st, fmt.Errorf(i18n.T("eng.cluster.held"), job.kind, job.id, st.held)
			}
			if st.gone {
				// il job è finito: il file del codice di uscita può arrivare
				// in ritardo sul filesystem condiviso
				if goneAt.IsZero() {
					goneAt = time.Now()
				} else if time.Since(goneAt) > ClusterResultGrace+2*ClusterPoll {
					if last.text == "" {
						last.text = st.text
					}
					return last, nil
				}
			} else {
				last = st
				if st.text != "" {
					r.jobState(n, job, st)
				}
			}
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-t.C:
		}
	}
}

func (r *Runner) cancelJob(job clusterJob) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch job.kind {
	case ClusterSlurm:
		clusterCmd(ctx, "scancel", job.id)
	case ClusterHTCondor:
		clusterCmd(ctx, "condor_rm", job.id)
	}
}

// jobState invia al canvas lo stato del job (in coda o in esecuzione).
func (r *Runner) jobState(n *Node, job clusterJob, st jobState) {
	if r.send == nil {
		return
	}
	r.send(Result{Node: n.ID, Mode: r.opt.Mode, Status: StRunning, Queued: st.queued,
		Job: job.kind + " " + job.id, Message: strings.ToLower(st.text)})
}

// jobStats aggiunge al profilo CPU e memoria del job, se il gestore li registra.
func (r *Runner) jobStats(n *Node, job clusterJob) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var cpu time.Duration
	var rss int64
	switch job.kind {
	case ClusterSlurm:
		out, err := clusterCmd(ctx, "sacct", "-j", job.id, "-n", "-P", "-o", "TotalCPU,MaxRSS")
		if err != nil {
			return
		}
		for _, l := range strings.Split(out, "\n") {
			f := strings.Split(strings.TrimSpace(l), "|")
			if len(f) != 2 {
				continue
			}
			if d := parseSlurmTime(f[0]); d > cpu {
				cpu = d
			}
			if m := parseSlurmMem(f[1]); m > rss {
				rss = m
			}
		}
	case ClusterHTCondor:
		out, err := clusterCmd(ctx, "condor_history", job.id, "-limit", "1", "-af", "RemoteUserCpu", "RemoteSysCpu", "ResidentSetSize_RAW")
		if err != nil {
			return
		}
		f := strings.Fields(out)
		if len(f) == 3 {
			u, _ := strconv.ParseFloat(f[0], 64)
			s, _ := strconv.ParseFloat(f[1], 64)
			kb, _ := strconv.ParseInt(f[2], 10, 64)
			cpu, rss = time.Duration((u+s)*float64(time.Second)), kb<<10
		}
	}
	if cpu == 0 && rss == 0 {
		return
	}
	st := r.statsFor(n.ID)
	st.mu.Lock()
	st.cpu += cpu
	if rss > st.rss {
		st.rss = rss
	}
	st.mu.Unlock()
}

// parseSlurmTime legge [DD-[HH:]]MM:SS[.mmm].
func parseSlurmTime(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	var days int
	if i := strings.IndexByte(s, '-'); i >= 0 {
		days, _ = strconv.Atoi(s[:i])
		s = s[i+1:]
	}
	parts := strings.Split(s, ":")
	var secs float64
	for _, p := range parts {
		v, _ := strconv.ParseFloat(p, 64)
		secs = secs*60 + v
	}
	return time.Duration((float64(days)*86400 + secs) * float64(time.Second))
}

// parseSlurmMem legge valori come 1234K, 56M, 2G.
func parseSlurmMem(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	mult := int64(1)
	switch s[len(s)-1] {
	case 'K', 'k':
		mult = 1 << 10
	case 'M', 'm':
		mult = 1 << 20
	case 'G', 'g':
		mult = 1 << 30
	case 'T', 't':
		mult = 1 << 40
	}
	if mult > 1 {
		s = s[:len(s)-1]
	}
	v, _ := strconv.ParseFloat(s, 64)
	return int64(v * float64(mult))
}

// ClusterTools sono i comandi necessari per un gestore di code.
func ClusterTools(kind string) []string {
	switch kind {
	case ClusterSlurm:
		return []string{"sbatch", "squeue", "scancel"}
	case ClusterHTCondor:
		return []string{"condor_submit", "condor_q", "condor_rm"}
	}
	return nil
}
