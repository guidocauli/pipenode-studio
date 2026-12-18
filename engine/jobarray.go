// PipeNode Studio — Guido Cauli
//
// Job array: con l'opzione array, gli elementi di un Per ogni sul cluster
// (o i lotti, se c'è un lotto) partono come un solo job array (Slurm
// --array=0-N%W, HTCondor queue N con max_materialize = W): una sola
// sottomissione per centinaia o migliaia di elementi. Gli array più grandi
// del massimo di job in coda si dividono in più array sottomessi man mano
// che la coda si libera. Ogni elemento ha il proprio esito e si salva per la
// ripresa appena il suo compito finisce.

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// runArray esegue i gruppi di elementi (groups: posizioni in items) come
// compiti di job array; done riceve il risultato di ogni elemento.
func (r *Runner) runArray(ctx context.Context, n *Node, items []item, groups [][]int, done func(int, itemResult)) {
	failGroup := func(g []int, msg string) {
		for _, i := range g {
			done(i, itemResult{fail: msg, code: -1})
		}
	}
	base, err := r.nodeTemp(n, "-array")
	if err != nil {
		for _, g := range groups {
			failGroup(g, err.Error())
		}
		return
	}
	defer os.RemoveAll(base)
	// uno script per compito: task_<k>.sh esegue gli elementi del gruppo k
	dirs := make([][]string, len(groups))
	for k, g := range groups {
		its := make([]item, len(g))
		for j, i := range g {
			its[j] = items[i]
		}
		taskDir := filepath.Join(base, fmt.Sprintf("t%d", k))
		if err := os.MkdirAll(taskDir, 0o755); err != nil {
			failGroup(g, err.Error())
			continue
		}
		if _, dirs[k], err = r.writeBatch(n, its, g, taskDir, "task.sh"); err != nil {
			failGroup(g, err.Error())
			dirs[k] = nil
		}
	}
	// il job array esegue t<indice + offset>/task.sh e scrive il codice di uscita
	script := filepath.Join(base, "array.sh")
	var sb strings.Builder
	sb.WriteString("#!/bin/bash\n" + fmt.Sprintf(i18n.T("exp.generated"), "(job array)"))
	fmt.Fprintf(&sb, "cd %s || exit 97\n", shq(r.p.Dir))
	fmt.Fprintf(&sb, "export PNS_CPUS=%d DATAPIPE_CPUS=%d\n", maxInt(n.CPUs, 1), maxInt(n.CPUs, 1))
	for k, v := range n.Env {
		fmt.Fprintf(&sb, "export %s=%s\n", k, shq(r.subst(v, nil)))
	}
	sb.WriteString("i=$(( ${SLURM_ARRAY_TASK_ID:-$1} + ${2:-${PNS_ARRAY_OFFSET:-0}} ))\n")
	fmt.Fprintf(&sb, "t=%s/t$i\n", shq(base))
	sb.WriteString("sh \"$t/task.sh\"\nrc=$?\necho $rc > \"$t/rc.tmp\" && mv \"$t/rc.tmp\" \"$t/rc\"\n")
	if err := os.WriteFile(script, []byte(sb.String()), 0o755); err != nil {
		for k, g := range groups {
			if dirs[k] != nil {
				failGroup(g, err.Error())
			}
		}
		return
	}
	jq := r.queue()
	maxQ := cap(jq.slots)
	var wg sync.WaitGroup
	for off := 0; off < len(groups); off += maxQ {
		end := off + maxQ
		if end > len(groups) {
			end = len(groups)
		}
		cnt := end - off
		if err := jq.acquire(ctx, cnt); err != nil {
			for k := off; k < len(groups); k++ {
				if dirs[k] != nil {
					failGroup(groups[k], err.Error())
				}
			}
			break
		}
		job, err := r.submitArray(ctx, n, base, script, off, cnt)
		if err != nil {
			jq.release(cnt)
			for k := off; k < end; k++ {
				if dirs[k] != nil {
					failGroup(groups[k], err.Error())
				}
			}
			continue
		}
		ns := r.statsFor(n.ID)
		ns.mu.Lock()
		ns.jobs = append(ns.jobs, fmt.Sprintf("%s %s [%d]", job.kind, job.id, cnt))
		ns.mu.Unlock()
		r.jobState(n, job, jobState{queued: true, text: "SUBMITTED"})
		for k := off; k < end; k++ {
			if dirs[k] == nil {
				jq.release(1)
				continue
			}
			task := clusterJob{kind: job.kind, dir: base, id: arrayTaskID(job, k-off)}
			jq.track(task.id)
			wg.Add(1)
			go func(k int, task clusterJob) {
				defer wg.Done()
				defer jq.release(1)
				defer jq.untrack(task.id)
				rc := filepath.Join(base, fmt.Sprintf("t%d", k), "rc")
				st, err := r.waitJob(ctx, n, task, rc)
				pr := procResult{}
				if err != nil {
					pr.err = err
				} else if _, serr := os.Stat(rc); serr != nil {
					msg := st.text
					if msg == "" {
						msg = "?"
					}
					pr.err = fmt.Errorf(i18n.T("eng.cluster.no_result"), task.kind, task.id, msg)
				}
				for j, ir := range r.collectBatch(n, dirs[k], pr) {
					done(groups[k][j], ir)
				}
			}(k, task)
		}
		if ctx.Err() != nil {
			r.cancelJob(job)
		}
	}
	wg.Wait()
	if ctx.Err() != nil {
		// i compiti ancora in coda si cancellano
		r.cancelArrays(n)
	}
}

// arrayTaskID è l'identificativo del compito k di un job array.
func arrayTaskID(job clusterJob, k int) string {
	if job.kind == ClusterHTCondor {
		return strings.SplitN(job.id, ".", 2)[0] + "." + fmt.Sprint(k)
	}
	return job.id + "_" + fmt.Sprint(k)
}

// cancelArrays cancella i job array del nodo ancora in coda.
func (r *Runner) cancelArrays(n *Node) {
	ns := r.statsFor(n.ID)
	ns.mu.Lock()
	jobs := append([]string(nil), ns.jobs...)
	ns.mu.Unlock()
	for _, j := range jobs {
		f := strings.Fields(j)
		if len(f) >= 2 {
			r.cancelJob(clusterJob{kind: f[0], id: f[1]})
		}
	}
}

// submitArray sottomette un job array di cnt compiti (indici offset…offset+cnt-1).
func (r *Runner) submitArray(ctx context.Context, n *Node, dir, script string, offset, cnt int) (clusterJob, error) {
	kind := r.cluster()
	job := clusterJob{kind: kind, dir: dir}
	throttle := ""
	if n.Workers > 1 {
		throttle = fmt.Sprint(n.Workers)
	}
	batch := maxInt(n.Batch, 1)
	switch kind {
	case ClusterSlurm:
		arr := fmt.Sprintf("--array=0-%d", cnt-1)
		if throttle != "" {
			arr += "%" + throttle
		}
		args := []string{"--parsable", "--job-name=" + r.jobName(n), "--chdir=" + r.p.Dir, arr,
			"--output=" + filepath.Join(dir, "slurm_%A_%a.log"), fmt.Sprintf("--cpus-per-task=%d", maxInt(n.CPUs, 1)),
			fmt.Sprintf("--export=ALL,PNS_ARRAY_OFFSET=%d", offset)}
		if n.MemLimit > 0 {
			args = append(args, fmt.Sprintf("--mem=%dM", n.MemLimit))
		}
		if n.Timeout > 0 {
			args = append(args, fmt.Sprintf("--time=%d", int(n.Timeout*float64(batch)+59)/60))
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
		sub.WriteString(fmt.Sprintf(i18n.T("exp.generated"), "(job array)"))
		fmt.Fprintf(&sub, "universe = vanilla\nexecutable = %s\narguments = $(Process) %d\ninitialdir = %s\ngetenv = true\n", script, offset, r.p.Dir)
		fmt.Fprintf(&sub, "should_transfer_files = NO\nlog = %s\noutput = %s\nerror = %s\n",
			filepath.Join(dir, "condor.log"), filepath.Join(dir, "condor_$(Process).out"), filepath.Join(dir, "condor_$(Process).err"))
		fmt.Fprintf(&sub, "request_cpus = %d\nrequest_memory = %s\nbatch_name = %s\n", maxInt(n.CPUs, 1), mem, r.jobName(n))
		if throttle != "" {
			fmt.Fprintf(&sub, "max_materialize = %s\n", throttle)
		}
		for _, l := range r.clusterArgs() {
			sub.WriteString(l + "\n")
		}
		fmt.Fprintf(&sub, "queue %d\n", cnt)
		sf := filepath.Join(dir, fmt.Sprintf("array_%d.sub", offset))
		if err := os.WriteFile(sf, []byte(sub.String()), 0o644); err != nil {
			return job, err
		}
		out, err := clusterCmd(ctx, "condor_submit", "-terse", sf)
		if err != nil {
			return job, err
		}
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
