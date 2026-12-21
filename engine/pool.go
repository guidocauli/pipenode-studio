// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Pool delle risorse: ogni nodo prenota i core e la memoria che usa; quando
// le risorse libere non bastano per tutti, passa prima chi sta sul percorso
// critico. Le richieste più piccole possono scavalcare quelle che non entrano
// (backfill), ma una richiesta scavalcata troppe volte prenota le risorse che
// si liberano finché non parte: nessun nodo grande resta fermo per sempre.
package engine

import (
	"context"
	"runtime"
	"sort"
	"sync"
)

type CPUPool struct {
	mu       sync.Mutex
	total    int
	free     int
	memTotal int // MB (0 = memoria non contata)
	memFree  int
	waiters  []*cpuWaiter
	seq      int
}

type cpuWaiter struct {
	need, mem, prio, seq int
	skipped              int // volte in cui è stata scavalcata
	ch                   chan struct{}
}

// poolMaxSkips: dopo quante precedenze concesse ad altri una richiesta
// blocca il backfill.
const poolMaxSkips = 32

// SetMemory imposta la memoria del pool in MB (0 = non contata).
func (p *CPUPool) SetMemory(mb int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	used := p.memTotal - p.memFree
	p.memTotal = mb
	p.memFree = mb - used
	p.dispatch()
}

// MemTotal è la memoria del pool in MB (0 = non contata).
func (p *CPUPool) MemTotal() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.memTotal
}

// MemInUse è la memoria prenotata in MB.
func (p *CPUPool) MemInUse() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.memTotal - p.memFree
}

// Waiting è il numero di richieste in attesa.
func (p *CPUPool) Waiting() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.waiters)
}

// NewCPUPool crea un pool con n core (0 = tutti quelli della macchina).
func NewCPUPool(n int) *CPUPool {
	if n <= 0 {
		n = runtime.NumCPU()
	}
	return &CPUPool{total: n, free: n}
}

func (p *CPUPool) Total() int { return p.total }

// InUse restituisce i core prenotati in questo momento.
func (p *CPUPool) InUse() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.total - p.free
}

// clamp limita una richiesta alle dimensioni del pool.
func (p *CPUPool) clamp(need int) int {
	if need < 1 {
		need = 1
	}
	if need > p.total {
		need = p.total
	}
	return need
}

// Acquire prenota need core; restituisce i core effettivamente prenotati
// (da passare a Release) o un errore se ctx viene annullato.
func (p *CPUPool) Acquire(ctx context.Context, need, prio int) (int, error) {
	got, _, err := p.AcquireRes(ctx, need, 0, prio)
	return got, err
}

// AcquireRes prenota need core e mem MB; restituisce le risorse prenotate (da
// passare a ReleaseRes) o un errore se ctx viene annullato. Una richiesta più
// grande del pool si riduce al pool.
func (p *CPUPool) AcquireRes(ctx context.Context, need, mem, prio int) (int, int, error) {
	need = p.clamp(need)
	p.mu.Lock()
	if mem < 0 || p.memTotal <= 0 {
		mem = 0
	}
	if mem > p.memTotal {
		mem = p.memTotal
	}
	p.seq++
	w := &cpuWaiter{need: need, mem: mem, prio: prio, seq: p.seq, ch: make(chan struct{})}
	p.waiters = append(p.waiters, w)
	sort.SliceStable(p.waiters, func(i, j int) bool {
		a, b := p.waiters[i], p.waiters[j]
		if a.prio != b.prio {
			return a.prio > b.prio
		}
		return a.seq < b.seq
	})
	p.dispatch()
	p.mu.Unlock()
	select {
	case <-w.ch:
		return need, mem, nil
	case <-ctx.Done():
		p.mu.Lock()
		for i, x := range p.waiters {
			if x == w {
				p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
				p.dispatch() // una richiesta che bloccava il backfill se ne va
				p.mu.Unlock()
				return 0, 0, ctx.Err()
			}
		}
		p.mu.Unlock()
		// Già concessi nel frattempo: si restituiscono.
		p.ReleaseRes(need, mem)
		return 0, 0, ctx.Err()
	}
}

// dispatch concede i core in ordine di priorità; chi non entra lascia passare
// le richieste più piccole che stanno nei core liberi.
func (p *CPUPool) dispatch() {
	var blocked *cpuWaiter // richiesta scavalcata troppe volte: niente backfill
	for i := 0; i < len(p.waiters); {
		w := p.waiters[i]
		if w.need <= p.free && w.mem <= p.memFree {
			p.free -= w.need
			p.memFree -= w.mem
			close(w.ch)
			p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
			if blocked == nil {
				// chi aspetta davanti è stato scavalcato
				for _, x := range p.waiters[:i] {
					x.skipped++
				}
			}
			continue
		}
		if w.skipped >= poolMaxSkips {
			blocked = w
			break
		}
		i++
	}
}

func (p *CPUPool) Release(n int) { p.ReleaseRes(n, 0) }

// ReleaseRes restituisce core e memoria prenotati con AcquireRes.
func (p *CPUPool) ReleaseRes(n, mem int) {
	if n <= 0 && mem <= 0 {
		return
	}
	p.mu.Lock()
	p.free += n
	if p.free > p.total {
		p.free = p.total
	}
	p.memFree += mem
	if p.memFree > p.memTotal {
		p.memFree = p.memTotal
	}
	p.dispatch()
	p.mu.Unlock()
}

// criticalPath calcola per ogni nodo la lunghezza (in core per nodo) del
// percorso più lungo verso un nodo finale: chi ha più lavoro a valle parte prima.
func criticalPath(p *Pipeline, order []*Node) map[string]int {
	succ := map[string][]string{}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		succ[fn] = append(succ[fn], tn)
	}
	prio := map[string]int{}
	for i := len(order) - 1; i >= 0; i-- {
		n := order[i]
		best := 0
		for _, s := range succ[n.ID] {
			if prio[s] > best {
				best = prio[s]
			}
		}
		prio[n.ID] = best + 1
	}
	return prio
}

// cpuNeed restituisce i core che un nodo prenota.
func (r *Runner) cpuNeed(n *Node, in *Packet) int {
	need := n.CPUs
	if need < 1 {
		need = 1
	}
	if r.onCluster(n) {
		return 0 // i core sono quelli del nodo di calcolo, non di questa macchina
	}
	switch n.Type {
	case TypeSub:
		// I nodi della sotto-pipeline prenotano i core da sé: niente prenotazione
		// qui, altrimenti con pochi core il padre bloccherebbe i figli.
		return 0
	case TypeRepeat:
		if n.Body == "pipeline" {
			return 0
		}
	case TypeForEach:
		// gli elementi prenotano core e memoria uno per uno (execForEach)
		return 0
	case TypeGalaxy:
		// sul server non occupa core; con Planemo il Galaxy locale li usa tutti
		if n.GxEngine != "planemo" {
			return 0
		}
		if r.opt.Pool != nil {
			return r.opt.Pool.Total()
		}
	case TypeNfCore:
		// Nextflow esegue i processi in locale: core del nodo o tutti quelli
		// della macchina (sul cluster prenota solo il processo principale)
		if r.nfCluster(n) != "" {
			return 1
		}
		if n.CPUs < 1 && r.opt.Pool != nil {
			return r.opt.Pool.Total()
		}
	case TypeCommand, TypeScript:
		if k := r.chunksFor(n, in); k > 1 {
			need *= k
		}
	case TypeInput, TypeCondition, TypeMerge, TypeOutput, TypeLogic:
		need = 1
	}
	if chain := r.chains[n.ID]; chain != nil {
		need = 0
		for _, m := range chain {
			c := m.CPUs
			if c < 1 {
				c = 1
			}
			need += c
		}
	}
	return need
}

// PoolMemory è la memoria (MB) che i nodi di una pipeline possono prenotare:
// l'impostazione max_memory o il 90% della memoria della macchina.
func PoolMemory(p *Pipeline) int {
	if p != nil && p.Settings != nil && p.Settings.MaxMemory > 0 {
		return p.Settings.MaxMemory
	}
	return int(TotalMemory() / (1 << 20) * 9 / 10)
}

// memNeed è la memoria (MB) che un nodo prenota: il suo limite di memoria,
// per ogni esecuzione contemporanea. Senza limite non si prenota niente.
func (r *Runner) memNeed(n *Node) int {
	if n.MemLimit <= 0 || r.onCluster(n) {
		return 0
	}
	switch n.Type {
	case TypeForEach:
		if n.Body == "pipeline" {
			return 0
		}
		return 0 // gli elementi prenotano da sé (execForEach)
	case TypeCommand, TypeScript, TypeRepeat:
		return n.MemLimit
	}
	return 0
}
