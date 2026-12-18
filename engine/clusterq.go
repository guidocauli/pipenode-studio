// PipeNode Studio — Guido Cauli
//
// Controllo della coda del cluster per i run grandi: un massimo di job in
// coda o in esecuzione insieme (max_queued), un ritmo di sottomissione
// (submit_rate) e lo stato di tutti i job letto con un solo comando per ciclo
// (squeue o condor_q per l'insieme dei job), invece di una richiesta per job.

package engine

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// Valori di default del controllo della coda.
const (
	DefaultMaxQueued  = 1000
	DefaultSubmitRate = 10.0 // sottomissioni al secondo
	queryChunk        = 400  // job per comando di stato
)

type jobQueue struct {
	kind  string
	slots chan struct{}

	rateMu   sync.Mutex
	next     time.Time
	interval time.Duration

	mu       sync.Mutex
	tracked  map[string]int // id -> riferimenti
	states   map[string]jobState
	pollErr  error
	lastPoll time.Time
	pollMu   sync.Mutex
}

// queue restituisce il controllo della coda del run (creato al primo uso).
func (r *Runner) queue() *jobQueue {
	r.queueOnce.Do(func() {
		maxQ, rate := DefaultMaxQueued, DefaultSubmitRate
		if s := r.p.Settings; s != nil {
			if s.MaxQueued > 0 {
				maxQ = s.MaxQueued
			}
			if s.SubmitRate > 0 {
				rate = s.SubmitRate
			}
		}
		r.jobq = &jobQueue{kind: r.cluster(), slots: make(chan struct{}, maxQ),
			interval: time.Duration(float64(time.Second) / rate),
			tracked:  map[string]int{}, states: map[string]jobState{}}
	})
	return r.jobq
}

// acquire aspetta un posto in coda (n posti per un job array) e il turno di
// sottomissione.
func (q *jobQueue) acquire(ctx context.Context, n int) error {
	if n > cap(q.slots) {
		n = cap(q.slots)
	}
	for i := 0; i < n; i++ {
		select {
		case q.slots <- struct{}{}:
		case <-ctx.Done():
			q.release(i)
			return ctx.Err()
		}
	}
	q.rateMu.Lock()
	wait := time.Until(q.next)
	if wait < 0 {
		wait = 0
	}
	q.next = time.Now().Add(wait + q.interval)
	q.rateMu.Unlock()
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			q.release(n)
			return ctx.Err()
		}
	}
	return nil
}

func (q *jobQueue) release(n int) {
	for i := 0; i < n; i++ {
		select {
		case <-q.slots:
		default:
		}
	}
}

func (q *jobQueue) track(id string) {
	q.mu.Lock()
	q.tracked[id]++
	q.mu.Unlock()
}

func (q *jobQueue) untrack(id string) {
	q.mu.Lock()
	if q.tracked[id]--; q.tracked[id] <= 0 {
		delete(q.tracked, id)
		delete(q.states, id)
	}
	q.mu.Unlock()
}

// state è lo stato del job: un solo comando di stato per ciclo di controllo,
// condiviso da tutti i job seguiti.
func (q *jobQueue) state(ctx context.Context, id string) (jobState, error) {
	q.pollMu.Lock()
	if time.Since(q.lastPoll) >= ClusterPoll*9/10 {
		q.poll(ctx)
		q.lastPoll = time.Now()
	}
	q.pollMu.Unlock()
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pollErr != nil {
		return jobState{}, q.pollErr
	}
	st, ok := q.states[id]
	if !ok {
		return jobState{gone: true}, nil
	}
	return st, nil
}

func (q *jobQueue) poll(ctx context.Context) {
	q.mu.Lock()
	ids := make([]string, 0, len(q.tracked))
	for id := range q.tracked {
		ids = append(ids, id)
	}
	q.mu.Unlock()
	sort.Strings(ids)
	states := map[string]jobState{}
	var err error
	for i := 0; i < len(ids) && err == nil; i += queryChunk {
		e := i + queryChunk
		if e > len(ids) {
			e = len(ids)
		}
		switch q.kind {
		case ClusterSlurm:
			err = slurmStates(ctx, ids[i:e], states)
		case ClusterHTCondor:
			err = condorStates(ctx, ids[i:e], states)
		}
	}
	if err == nil {
		// stato finale dei job usciti dalla coda (Slurm: sacct, un comando)
		var gone []string
		for _, id := range ids {
			if _, ok := states[id]; !ok {
				gone = append(gone, id)
			}
		}
		if q.kind == ClusterSlurm && len(gone) > 0 {
			for id, s := range slurmFinals(ctx, gone) {
				states[id] = jobState{gone: true, text: s}
			}
		}
	}
	q.mu.Lock()
	q.pollErr = err
	if err == nil {
		for id := range states {
			if _, ok := q.tracked[id]; !ok {
				delete(states, id)
			}
		}
		q.states = states
	}
	q.mu.Unlock()
}

// slurmStates legge lo stato dei job (anche elementi di job array, "123_4").
func slurmStates(ctx context.Context, ids []string, out map[string]jobState) error {
	res, err := clusterCmd(ctx, "squeue", "-h", "-r", "-o", "%i %T", "-j", strings.Join(ids, ","))
	if err != nil {
		// un job già uscito dalla coda dà errore con alcune versioni
		if strings.Contains(err.Error(), "Invalid job id") {
			return nil
		}
		return err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, l := range strings.Split(res, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 || !want[f[0]] {
			continue
		}
		switch s := f[1]; s {
		case "PENDING", "CONFIGURING", "REQUEUED":
			out[f[0]] = jobState{queued: true, text: s}
		default:
			out[f[0]] = jobState{running: true, text: s}
		}
	}
	return nil
}

// slurmFinals legge da sacct lo stato finale dei job usciti dalla coda.
func slurmFinals(ctx context.Context, ids []string) map[string]string {
	res := map[string]string{}
	for i := 0; i < len(ids); i += queryChunk {
		e := i + queryChunk
		if e > len(ids) {
			e = len(ids)
		}
		o, err := clusterCmd(ctx, "sacct", "-n", "-X", "-P", "-o", "JobID,State", "-j", strings.Join(ids[i:e], ","))
		if err != nil {
			continue
		}
		for _, l := range strings.Split(o, "\n") {
			f := strings.SplitN(strings.TrimSpace(l), "|", 2)
			if len(f) == 2 {
				res[f[0]] = strings.Fields(f[1] + " ")[0]
			}
		}
	}
	return res
}

// condorStates legge lo stato dei job HTCondor ("123.0", "123.7").
func condorStates(ctx context.Context, ids []string, out map[string]jobState) error {
	clusters := map[string]bool{}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
		clusters[strings.SplitN(id, ".", 2)[0]] = true
	}
	args := []string{}
	for c := range clusters {
		args = append(args, c)
	}
	sort.Strings(args)
	args = append(args, "-af:t", "ClusterId", "ProcId", "JobStatus", "HoldReason")
	res, err := clusterCmd(ctx, "condor_q", args...)
	if err != nil {
		return err
	}
	for _, l := range strings.Split(res, "\n") {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(f) < 3 {
			continue
		}
		id := strings.TrimSpace(f[0]) + "." + strings.TrimSpace(f[1])
		if !want[id] {
			continue
		}
		hold := ""
		if len(f) > 3 && f[3] != "undefined" {
			hold = f[3]
		}
		switch strings.TrimSpace(f[2]) {
		case "1":
			out[id] = jobState{queued: true, text: "IDLE"}
		case "2", "6":
			out[id] = jobState{running: true, text: "RUNNING"}
		case "5":
			out[id] = jobState{held: hold}
		case "3":
			out[id] = jobState{gone: true, text: "REMOVED"}
		case "4":
			out[id] = jobState{gone: true, text: "COMPLETED"}
		default:
			out[id] = jobState{running: true, text: f[2]}
		}
	}
	return nil
}
