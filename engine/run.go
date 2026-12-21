// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esecuzione della pipeline: ordine topologico, parallelismo, cache, processi.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	ModeSample = "sample"
	ModeFull   = "full"

	previewBytes = 64 * 1024
)

// Stati di un nodo.
const (
	StOK        = "ok"
	StError     = "error"
	StSkipped   = "skipped"
	StBlocked   = "blocked"
	StWaiting   = "waiting" // nodo con effetti non eseguito nel live
	StRunning   = "running"
	StCancelled = "cancelled"
)

// Packet è ciò che viaggia su un arco.
type Packet struct {
	Data   []byte // dati in memoria (vuoto se File è impostato)
	File   string // dati su disco, per gli output grandi
	Off    int64  // inizio dei dati nel file (parti di un input diviso)
	Size   int64  // dimensione quando i dati sono su disco
	Code   int    // exit code del nodo che l'ha prodotto
	Sample bool   // deriva da un input troncato
}

type Preview struct {
	Text      string `json:"text"`
	Size      int    `json:"size"`
	Lines     int    `json:"lines"`
	Binary    bool   `json:"binary,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Result è lo stato di un nodo, inviato all'interfaccia.
type Result struct {
	Node     string          `json:"node"`
	Status   string          `json:"status"`
	Mode     string          `json:"mode"`
	Cached   bool            `json:"cached,omitempty"`
	ExitCode int             `json:"exit_code"`
	Out      *Preview        `json:"out,omitempty"`
	Err      *Preview        `json:"err,omitempty"`
	Message  string          `json:"message,omitempty"`
	Branch   string          `json:"branch,omitempty"`
	Duration float64         `json:"ms"`
	Sample   bool            `json:"sample,omitempty"`
	Partial  bool            `json:"partial,omitempty"`
	Active   map[string]bool `json:"active,omitempty"`
	Resumed  bool            `json:"resumed,omitempty"`   // ripreso da un run interrotto
	Queued   bool            `json:"queued,omitempty"`    // job del cluster in coda
	Job      string          `json:"job,omitempty"`       // job del cluster ("slurm 1234")
	TimedOut bool            `json:"timed_out,omitempty"` // fermato per il timeout
	MemLimit bool            `json:"mem_limit,omitempty"` // fermato per il limite di memoria
	// Attempt: tentativo in corso o riuscito (da 2 in poi); Iterations: giri
	// eseguiti da un nodo Ripeti.
	Attempt    int `json:"attempt,omitempty"`
	Iterations int `json:"iterations,omitempty"`

	// Profilo: inizio rispetto al run (ms), tempo di CPU dei processi (ms),
	// picco di memoria residente (byte) e core concessi.
	Start  float64 `json:"start_ms,omitempty"`
	CPU    float64 `json:"cpu_ms,omitempty"`
	MaxRSS int64   `json:"max_rss,omitempty"`
	Cores  int     `json:"cores,omitempty"`

	// Reports: report di un nodo nf-core (MultiQC, esecuzione, timeline…),
	// chiave -> percorso del file.
	Reports map[string]string `json:"reports,omitempty"`
}

// Outcome è il risultato interno completo di un nodo.
type Outcome struct {
	Result   Result
	Outputs  map[string]*Packet // nil = porta non attiva
	FailedAt string             // nodo all'origine di un errore o di un blocco
}

type Options struct {
	Mode       string
	Until      string // se non vuoto: solo questo nodo e quelli da cui dipende
	RunEffects bool   // nel run completo i nodi con effetti girano
	Cache      *Cache
	Parallel   int      // core usabili (0 = impostazione della pipeline o tutti)
	Pool       *CPUPool // pool condiviso tra più esecuzioni (sweep, GUI); nil = nuovo
	Stream     bool     // run completo: le catene lineari di comandi girano come una pipe
	// Checkpoint: nel run completo i risultati dei nodi riusciti si salvano qui;
	// con Resume i nodi già completati in un run interrotto non si rieseguono.
	Checkpoint *Checkpoint
	Resume     bool
	// Cluster: gestore di code ("slurm", "htcondor", "none") al posto di
	// quello delle impostazioni della pipeline.
	Cluster string
	// Executor: motore del run completo ("nextflow"; "local" o "none" per il
	// motore interno) al posto di quello delle impostazioni della pipeline.
	Executor string
	depth    int // annidamento delle sotto-pipeline
}

type Runner struct {
	p     *Pipeline
	opt   Options
	order []*Node
	vars  map[string]string

	secrets   []string        // valori da mascherare nelle anteprime
	secretVar map[string]bool // nomi delle variabili segrete

	prio    map[string]int // priorità di schedulazione (percorso critico)
	granted sync.Map       // id nodo -> core concessi

	chains    map[string][]*Node // testa -> catena in streaming
	memberOf  map[string]string  // membro (non testa) -> testa
	chainOuts map[string]*Outcome

	mu       sync.Mutex
	outcomes map[string]*Outcome
	done     map[string]chan struct{}

	send     func(Result) // invio dei risultati (stato dei job del cluster)
	ctx      context.Context
	t0       time.Time // inizio del run (profilo)
	rssMu    sync.Mutex
	rss      int64
	rssAt    time.Time
	stats    sync.Map // id nodo -> *nodeStats
	rkeys    sync.Map // id nodo -> chiave di ripresa
	ckptKeep sync.Map // chiavi del checkpoint usate o scritte in questo run
	// itemsDone: elementi dei Per ogni riusciti in questo run (chiave → itemResult)
	itemsDone sync.Map
	queueOnce sync.Once
	jobq      *jobQueue // controllo della coda del cluster
	spillMu   sync.Mutex
	spills    []string // output di elementi su disco, cancellati a fine run
	sends     sync.Map // id nodo -> func(Result): avanzamento durante l'esecuzione
}

// Run esegue la pipeline. cb riceve ogni risultato appena pronto (anche "running").
func Run(ctx context.Context, p *Pipeline, opt Options, cb func(Result)) (map[string]*Outcome, error) {
	order, err := p.Validate()
	if err != nil {
		return nil, err
	}
	if opt.Mode == "" {
		opt.Mode = ModeSample
	}
	if opt.Mode == ModeFull && opt.depth == 0 {
		if err := p.CheckParamValues(); err != nil {
			return nil, err
		}
	}
	if opt.Mode == ModeFull && opt.depth == 0 && opt.Until == "" && executor(p, opt) == ExecNextflow {
		if cb == nil {
			cb = func(Result) {}
		}
		return runNextflow(ctx, p, opt, cb)
	}
	if opt.Until != "" {
		if p.NodeByID(opt.Until) == nil {
			return nil, fmt.Errorf(i18n.T("eng.err.until_node"), opt.Until)
		}
		keep := Ancestors(p, opt.Until)
		var sub []*Node
		for _, n := range order {
			if keep[n.ID] {
				sub = append(sub, n)
			}
		}
		order = sub
		opt.Stream = false
	}
	if opt.Pool == nil {
		n := opt.Parallel
		if n <= 0 && p.Settings != nil {
			n = p.Settings.MaxCPUs
		}
		opt.Pool = NewCPUPool(n)
		opt.Pool.SetMemory(PoolMemory(p))
	}
	if cb == nil {
		cb = func(Result) {}
	}
	r := &Runner{p: p, opt: opt, order: order, vars: map[string]string{},
		outcomes: map[string]*Outcome{}, done: map[string]chan struct{}{}, t0: time.Now()}
	for _, v := range p.Vars {
		r.vars[v.Name] = v.Value
		if v.Secret {
			val, err := LookupSecret(v.Name)
			if err != nil && v.Value == "" {
				return nil, err
			}
			if err == nil {
				r.vars[v.Name] = val
			}
			if len(r.vars[v.Name]) >= 4 {
				r.secrets = append(r.secrets, r.vars[v.Name])
				if r.secretVar == nil {
					r.secretVar = map[string]bool{}
				}
				r.secretVar[v.Name] = true
			}
		}
	}
	for _, n := range order {
		r.done[n.ID] = make(chan struct{})
	}
	if opt.Mode == ModeFull && opt.Until == "" && (opt.Stream || (p.Settings != nil && p.Settings.Stream)) {
		r.findChains(order)
	}
	r.prio = criticalPath(p, order)
	var cbMu sync.Mutex
	send := func(res Result) {
		cbMu.Lock()
		defer cbMu.Unlock()
		cb(res)
	}
	r.send = send
	r.ctx = ctx
	defer r.cleanSpills()
	var wg sync.WaitGroup
	for _, n := range order {
		wg.Add(1)
		go func(n *Node) {
			defer wg.Done()
			defer close(r.done[n.ID])
			var oc *Outcome
			if head, ok := r.memberOf[n.ID]; ok {
				// Membro di una catena in streaming: lo esegue il nodo di testa.
				select {
				case <-r.done[head]:
				case <-ctx.Done():
				}
				oc = r.chainOutcome(n, head)
			} else {
				oc = r.runNode(ctx, n, send)
				if k, ok := r.rkeys.Load(n.ID); ok && r.chains[n.ID] == nil && ctx.Err() == nil {
					r.saveCheckpoint(n, k.(string), oc)
				}
			}
			r.mu.Lock()
			r.outcomes[n.ID] = oc
			r.mu.Unlock()
			send(oc.Result)
		}(n)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return r.outcomes, ctx.Err()
	}
	r.finishCheckpoint()
	return r.outcomes, nil
}

// Ancestors restituisce il nodo id e tutti quelli da cui dipende.
func Ancestors(p *Pipeline, id string) map[string]bool {
	from := map[string][]string{}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		from[tn] = append(from[tn], fn)
	}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, f := range from[n] {
			visit(f)
		}
	}
	visit(id)
	return seen
}

type inPkt struct {
	port      string
	connected bool
	pkt       *Packet  // nil se non attivo
	upstream  *Outcome // nil se non collegato
	upNode    string
}

func (r *Runner) inputs(ctx context.Context, n *Node) ([]inPkt, error) {
	var res []inPkt
	for _, port := range n.InPorts() {
		ip := inPkt{port: port}
		for _, e := range r.p.Edges {
			if e.To != n.ID+"."+port {
				continue
			}
			fn, fp := splitRef(e.From)
			select {
			case <-r.done[fn]:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			r.mu.Lock()
			up := r.outcomes[fn]
			r.mu.Unlock()
			ip.connected = true
			ip.upstream = up
			ip.upNode = fn
			if up != nil {
				ip.pkt = up.Outputs[fp]
			}
		}
		res = append(res, ip)
	}
	return res, nil
}

func (r *Runner) runNode(ctx context.Context, n *Node, send func(Result)) *Outcome {
	base := Result{Node: n.ID, Mode: r.opt.Mode}
	ins, err := r.inputs(ctx, n)
	if err != nil {
		base.Status = StCancelled
		return &Outcome{Result: base}
	}
	rkey := ""
	if r.opt.Checkpoint != nil {
		rkey = r.resumeKey(n, ins)
	}

	// Stato degli ingressi: saltato, bloccato o pronto.
	var active []inPkt
	failedUp, skippedUp := "", ""
	for _, ip := range ins {
		if !ip.connected {
			continue
		}
		if ip.pkt != nil {
			active = append(active, ip)
			continue
		}
		st := ""
		if ip.upstream != nil {
			st = ip.upstream.Result.Status
		}
		switch st {
		case StError, StBlocked, StCancelled:
			failedUp = ip.upstream.FailedAt
			if failedUp == "" {
				failedUp = r.p.NodeByID(ip.upNode).Name()
			}
		default:
			skippedUp = r.p.NodeByID(ip.upNode).Name()
		}
	}
	if n.Type == TypeMerge || n.Type == TypeLogic {
		if len(active) == 0 {
			if failedUp != "" {
				base.Status, base.Message = StBlocked, i18n.T("eng.msg.blocked")+failedUp
				return &Outcome{Result: base, FailedAt: failedUp}
			}
			base.Status, base.Message = StSkipped, i18n.T("eng.msg.no_branch")
			return &Outcome{Result: base}
		}
	} else if failedUp != "" {
		base.Status, base.Message = StBlocked, i18n.T("eng.msg.blocked")+failedUp
		return &Outcome{Result: base, FailedAt: failedUp}
	} else if skippedUp != "" {
		base.Status, base.Message = StSkipped, i18n.T("eng.msg.skipped")+skippedUp+i18n.T("eng.msg.skipped_suffix")
		return &Outcome{Result: base}
	}

	sample := false
	for _, ip := range active {
		sample = sample || ip.pkt.Sample
	}

	if n.Frozen {
		oc := r.frozenOutcome(n)
		oc.Result.Node, oc.Result.Mode = n.ID, r.opt.Mode
		if oc.Result.Status == StError {
			oc.FailedAt = n.Name()
		}
		return oc
	}

	if rkey != "" {
		if oc := r.tryResume(n, rkey, ins); oc != nil {
			return oc
		}
	}

	if n.HasEffects() && !(r.opt.Mode == ModeFull && r.opt.RunEffects) {
		base.Status = StWaiting
		base.Message = i18n.T("eng.msg.effects")
		return &Outcome{Result: base}
	}
	if (n.Type == TypeNfCore || n.Type == TypeGalaxy) && r.opt.Mode != ModeFull {
		base.Status = StWaiting
		base.Message = i18n.T(map[bool]string{true: "eng.nfcore.full_only", false: "eng.gx.full_only"}[n.Type == TypeNfCore])
		return &Outcome{Result: base}
	}
	if r.opt.Mode != ModeFull && r.previewBlocked(n) {
		base.Status = StWaiting
		base.Message = fmt.Sprintf(i18n.T("eng.runas.preview"), r.runAs(n).User)
		return &Outcome{Result: base}
	}

	// Cache.
	key, dkey := "", ""
	cacheable := r.opt.Cache != nil && n.Type != TypeNfCore && n.Type != TypeGalaxy && !n.HasFlag(FlagNondeterministic) && !n.HasEffects() && r.runAs(n) == nil && r.chains[n.ID] == nil
	if cacheable {
		key, err = r.cacheKey(n, ins)
		if err != nil {
			cacheable = false
		}
	}
	if cacheable {
		for {
			if oc := r.opt.Cache.Get(key); oc != nil {
				oc.Result.Cached = true
				oc.Result.Mode = r.opt.Mode
				return oc
			}
			wait := r.opt.Cache.Begin(key)
			if wait == nil {
				defer r.opt.Cache.End(key)
				if r.opt.Cache.Disk() != nil && r.persistable(n) {
					dkey = r.diskKey(n, key)
					if oc := r.opt.Cache.getDisk(key, dkey); oc != nil {
						oc.Result.Cached = true
						oc.Result.Mode = r.opt.Mode
						return oc
					}
				}
				break
			}
			select {
			case <-wait:
			case <-ctx.Done():
				base.Status = StCancelled
				return &Outcome{Result: base}
			}
		}
	}

	var inPk *Packet
	for _, ip := range ins {
		if ip.port == "in" {
			inPk = ip.pkt
		}
	}
	if need := r.cpuNeed(n, inPk); need > 0 {
		got, gotMem, err := r.opt.Pool.AcquireRes(ctx, need, r.memNeed(n), r.prio[n.ID])
		if err != nil {
			base.Status = StCancelled
			return &Outcome{Result: base}
		}
		defer r.opt.Pool.ReleaseRes(got, gotMem)
		r.granted.Store(n.ID, got)
	}

	run := base
	run.Status = StRunning
	send(run)
	r.sends.Store(n.ID, send)
	defer r.sends.Delete(n.ID)

	t0 := time.Now()
	var oc *Outcome
	if chain := r.chains[n.ID]; chain != nil {
		oc = r.execChain(ctx, chain, ins[0].pkt, sample, send)
	} else {
		oc = r.execAttempts(ctx, n, ins, active, sample, send)
	}
	r.mask(oc)
	oc.Result.Node = n.ID
	oc.Result.Mode = r.opt.Mode
	oc.Result.Duration = float64(time.Since(t0).Microseconds()) / 1000
	r.profile(n, &oc.Result, t0)
	oc.Result.Sample = oc.Result.Sample || sample
	if sample && n.HasFlag(FlagFullInput) {
		oc.Result.Partial = true
	}
	if ctx.Err() != nil {
		oc.Result.Status = StCancelled
		oc.Outputs = nil
		return oc
	}
	if oc.Result.Status == StError {
		oc.FailedAt = n.Name()
	}
	oc.Result.Active = map[string]bool{}
	for k, v := range oc.Outputs {
		if v != nil {
			oc.Result.Active[k] = true
		}
	}
	if cacheable && oc.Result.Status == StOK {
		r.opt.Cache.Put(key, oc)
		if dkey != "" && time.Since(t0) >= MinPersistDuration {
			r.opt.Cache.Disk().Put(dkey, oc) // best effort: un errore di disco non ferma il run
		}
	}
	return oc
}

func (r *Runner) cacheKey(n *Node, ins []inPkt) (string, error) {
	cp := *n
	cp.Pos = [2]float64{}
	cp.Label = ""
	h := sha256.New()
	b, err := json.Marshal(cp)
	if err != nil {
		return "", err
	}
	h.Write(b)
	// La lingua entra nella chiave: i messaggi dei risultati sono tradotti.
	fmt.Fprintf(h, "|mode=%s|dir=%s|lang=%s", r.opt.Mode, r.p.Dir, i18n.Lang())
	// Variabili effettivamente usate dal nodo.
	for _, m := range varRe.FindAllStringSubmatch(string(b), -1) {
		fmt.Fprintf(h, "|var:%s=%s", m[1], r.vars[m[1]])
	}
	if n.Type == TypeInput {
		fmt.Fprintf(h, "|lines=%d|bytes=%d", r.p.sampleLines(), r.p.sampleBytes())
		switch n.Source {
		case SourceStream:
			return "", errors.New("stream") // uno stream non si mette in cache
		case SourceCommand:
			fmt.Fprintf(h, "|timeout=%v", r.p.previewTimeout())
			r.argFilesKey(h, n)
		}
		if n.Source != SourceText && n.Source != SourceCommand {
			path := r.resolvePath(r.subst(n.Path, nil))
			if st, err := os.Stat(path); err == nil {
				fmt.Fprintf(h, "|%d|%d", st.Size(), st.ModTime().UnixNano())
			} else {
				return "", err
			}
		}
	}
	if n.Type == TypeCommand || n.Type == TypeScript || n.HasBody() || (n.Type == TypeCondition && n.Test == "command") {
		fmt.Fprintf(h, "|timeout=%v", r.p.previewTimeout())
	}
	if n.Type == TypeCommand || n.Type == TypeScript || n.HasBody() {
		r.argFilesKey(h, n)
		if n.Conda != "" {
			fmt.Fprintf(h, "|conda=%s", r.condaKey(n))
		}
	}
	if n.Type == TypeForEach && n.Split == "files" {
		files, _ := r.globFiles(n)
		for _, f := range files {
			if st, err := os.Stat(f); err == nil {
				fmt.Fprintf(h, "|%s:%d:%d", f, st.Size(), st.ModTime().UnixNano())
			}
		}
	}
	if n.Type == TypeSub || n.BodyIsPipeline() {
		sp, err := r.subPath(n, nil)
		if err != nil {
			return "", err
		}
		b, err := os.ReadFile(sp)
		if err != nil {
			return "", err
		}
		d := sha256.Sum256(b)
		fmt.Fprintf(h, "|sub=%x", d)
		for k, v := range n.SetVars {
			fmt.Fprintf(h, "|sv:%s=%s", k, r.subst(v, nil))
		}
	}
	for _, ip := range ins {
		fmt.Fprintf(h, "|%s:", ip.port)
		if ip.pkt == nil {
			h.Write([]byte("-"))
			continue
		}
		fmt.Fprintf(h, "%s:%d:%v", ip.pkt.Hash(), ip.pkt.Code, ip.pkt.Sample)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// argFilesKey aggiunge alla chiave dimensione e data dei file citati negli
// argomenti (es. grep -f patterns.txt, --config=x.yml): se cambiano, il
// risultato in cache non vale più.
func (r *Runner) argFilesKey(h io.Writer, n *Node) {
	seen := map[string]bool{}
	for _, a := range n.Args {
		a = r.subst(a, nil)
		if len(a) > 4096 || strings.ContainsAny(a, "{\n") {
			continue
		}
		cands := []string{a}
		if i := strings.IndexByte(a, '='); i > 0 {
			cands = append(cands, a[i+1:])
		}
		for _, c := range cands {
			if c == "" || c == "-" || seen[c] {
				continue
			}
			seen[c] = true
			if st, err := os.Stat(r.resolvePath(c)); err == nil && st.Mode().IsRegular() {
				fmt.Fprintf(h, "|af:%s:%d:%d", c, st.Size(), st.ModTime().UnixNano())
			}
		}
	}
}

var varRe = regexp.MustCompile(`\{var:([A-Za-z_][A-Za-z0-9_]*)\}`)

// subst sostituisce {var:x}, {dir} e i segnaposto in extra.
func (r *Runner) subst(s string, extra map[string]string) string {
	s = varRe.ReplaceAllStringFunc(s, func(m string) string {
		name := varRe.FindStringSubmatch(m)[1]
		return r.vars[name]
	})
	if d, ok := extra["dir"]; ok {
		s = strings.ReplaceAll(s, "{dir}", d)
	} else {
		s = strings.ReplaceAll(s, "{dir}", r.p.Dir)
	}
	for k, v := range extra {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}

// subPath risolve il file della sotto-pipeline del nodo (file o modulo,
// con l'eventuale vincolo di versione).
func (r *Runner) subPath(n *Node, extra map[string]string) (string, error) {
	return ResolveSub(r.subst(n.Pipeline, extra), r.p.Dir)
}

func (r *Runner) resolvePath(p string) string {
	if p == "" || filepath.IsAbs(p) || r.p.Dir == "" {
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return filepath.Join(r.p.Dir, p)
}

func fail(msg string) *Outcome {
	return &Outcome{Result: Result{Status: StError, Message: msg, ExitCode: -1}}
}

func ok(out *Packet, res Result) *Outcome {
	res.Status = StOK
	res.Out = previewPacket(out)
	res.ExitCode = out.Code
	return &Outcome{Result: res, Outputs: map[string]*Packet{"out": out}}
}

func (r *Runner) exec(ctx context.Context, n *Node, ins []inPkt, active []inPkt, sample bool) *Outcome {
	switch n.Type {
	case TypeInput:
		switch n.Source {
		case SourceCommand:
			return r.execInputCommand(ctx, n)
		case SourceStream:
			return r.execInputStream(ctx, n)
		}
		return r.execInput(n)
	case TypeCommand, TypeScript:
		return r.execProcess(ctx, n, ins, sample)
	case TypeCondition:
		return r.execCondition(ctx, n, ins[0], sample)
	case TypeForEach:
		return r.execForEach(ctx, n, ins[0], sample)
	case TypeRepeat:
		return r.execRepeat(ctx, n, ins, sample)
	case TypeSub:
		return r.execSub(ctx, n, ins[0].pkt, nil, sample)
	case TypeNfCore:
		return r.execNfCore(ctx, n, ins)
	case TypeGalaxy:
		return r.execGalaxy(ctx, n, ins)
	case TypeLogic:
		return r.execLogic(n, ins, sample)
	case TypeMerge:
		res := Result{}
		if n.Mode == MergeLines {
			return r.execMergeLines(n, active, sample)
		}
		if n.Mode != "concat" {
			ip := active[0]
			res.Message = i18n.T("eng.msg.branch") + ip.port
			pk := *ip.pkt
			pk.Sample = sample
			return ok(&pk, res)
		}
		sw := &spoolWriter{}
		code := 0
		for _, ip := range active {
			rc, err := ip.pkt.Open()
			if err != nil {
				return fail(err.Error())
			}
			io.Copy(sw, rc)
			rc.Close()
			code = ip.pkt.Code
		}
		res.Message = fmt.Sprintf(i18n.T("eng.msg.concat"), len(active))
		pk, err := sw.packet(code, sample)
		if err != nil {
			return fail(err.Error())
		}
		return ok(pk, res)
	case TypeOutput:
		pk := ins[0].pkt
		path := r.resolvePath(r.subst(n.Path, nil))
		if path == "" {
			return fail(i18n.T("eng.err.no_out_path"))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(err.Error())
		}
		if pk != nil && pk.File != "" && sameFile(pk.File, path) {
			return fail(i18n.T("eng.err.out_is_input"))
		}
		tmp := path + ".pipenode-tmp"
		if err := pk.WriteFile(tmp); err != nil {
			return fail(err.Error())
		}
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(tmp)
			return fail(err.Error())
		}
		res := Result{Status: StOK, Message: fmt.Sprintf(i18n.T("eng.msg.written"), pk.Len(), path)}
		res.Out = previewPacket(pk)
		return &Outcome{Result: res, Outputs: map[string]*Packet{}}
	}
	return fail(i18n.T("eng.err.node_type"))
}

func (r *Runner) execLogic(n *Node, ins []inPkt, sample bool) *Outcome {
	var pkts []*Packet
	for _, ip := range ins {
		if ip.connected {
			pkts = append(pkts, ip.pkt) // nil: ramo non attivo, vale come vuoto
		}
	}
	rs, closeAll, err := logicReaders(pkts)
	if err != nil {
		return fail(err.Error())
	}
	defer closeAll()
	sw := &spoolWriter{}
	st, err := RunLogic(n, rs, func(s string) string { return r.subst(s, nil) }, sw)
	if err != nil {
		return fail(err.Error())
	}
	pk, err := sw.packet(0, sample)
	if err != nil {
		return fail(err.Error())
	}
	parts := make([]string, len(st.In))
	for i, c := range st.In {
		parts[i] = strconv.Itoa(c)
	}
	return ok(pk, Result{Message: i18n.T("eng.logic.result", LogicSummary(n), strings.Join(parts, " + "), st.Out)})
}

func (r *Runner) execInput(n *Node) *Outcome {
	var data []byte
	if n.Source != "text" && r.opt.Mode == ModeFull {
		// Run completo: i file grandi non si caricano in memoria.
		path := r.resolvePath(r.subst(n.Path, nil))
		if path == "" {
			return fail(i18n.T("eng.err.no_file"))
		}
		st, err := os.Stat(path)
		if err != nil {
			return fail(err.Error())
		}
		if st.Size() > int64(SpoolThreshold) {
			return ok(fileFromPath(path, st.Size()), Result{Message: i18n.T("eng.msg.read_disk") + fmtBytes(st.Size())})
		}
	}
	if n.Source == "text" {
		data = []byte(n.Text)
	} else {
		path := r.resolvePath(r.subst(n.Path, nil))
		if path == "" {
			return fail(i18n.T("eng.err.no_file"))
		}
		f, err := os.Open(path)
		if err != nil {
			return fail(err.Error())
		}
		defer f.Close()
		if r.opt.Mode == ModeSample {
			data, err = io.ReadAll(io.LimitReader(f, int64(r.p.sampleBytes())+1))
		} else {
			data, err = io.ReadAll(f)
		}
		if err != nil {
			return fail(err.Error())
		}
	}
	truncated := false
	if r.opt.Mode == ModeSample {
		data, truncated = cutSample(data, r.p.sampleLines(), r.p.sampleBytes())
	}
	res := Result{Sample: truncated}
	if truncated {
		res.Message = fmt.Sprintf(i18n.T("eng.msg.sample"), r.p.sampleLines(), r.p.sampleBytes()/1024)
	}
	return ok(&Packet{Data: data, Sample: truncated}, res)
}

func cutSample(data []byte, lines, max int) ([]byte, bool) {
	cut := false
	if len(data) > max {
		data = data[:max]
		cut = true
		if i := bytes.LastIndexByte(data, '\n'); i > 0 {
			data = data[:i+1]
		}
	}
	idx := 0
	for i := 0; i < lines; i++ {
		j := bytes.IndexByte(data[idx:], '\n')
		if j < 0 {
			return data, cut
		}
		idx += j + 1
	}
	if idx < len(data) {
		return data[:idx], true
	}
	return data, cut
}

// interpreters elenca gli interpreti da cercare per ogni linguaggio di script.
var interpreters = map[string][]string{
	"bash":   {"bash"},
	"sh":     {"sh"},
	"python": {"python3", "python", "py"},
	"pwsh":   {"pwsh", "powershell"},
	"node":   {"node"},
	"perl":   {"perl"},
	"ruby":   {"ruby"},
}

var scriptExt = map[string]string{
	"bash": ".sh", "sh": ".sh", "python": ".py", "pwsh": ".ps1", "node": ".js", "perl": ".pl", "ruby": ".rb",
}

// ResolveInterpreter trova l'interprete per un nodo Script.
func ResolveInterpreter(n *Node) (string, error) {
	if n.Interpreter != "" {
		return exec.LookPath(n.Interpreter)
	}
	cands, ok := interpreters[n.Lang]
	if !ok {
		return "", fmt.Errorf(i18n.T("eng.err.unknown_lang"), n.Lang)
	}
	for _, c := range cands {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf(i18n.T("eng.err.no_interp"), n.Lang, strings.Join(cands, ", "))
}

func (r *Runner) lookProgram(prog string) (string, error) {
	prog = r.subst(strings.TrimSpace(prog), nil)
	if prog == "" {
		return "", errors.New(i18n.T("eng.err.no_program"))
	}
	if strings.ContainsAny(prog, `/\`) {
		prog = r.resolvePath(prog)
	}
	p, err := exec.LookPath(prog)
	if err != nil {
		return "", fmt.Errorf(i18n.T("eng.err.prog_not_found"), prog)
	}
	return p, nil
}

type procResult struct {
	out            *Packet // stdout completo (in memoria o su disco)
	stdout, stderr []byte
	outTrunc       bool
	code           int
	err            error
	timedOut       bool
}

func (r *Runner) timeout(n *Node) time.Duration {
	if n.Timeout > 0 {
		return time.Duration(n.Timeout * float64(time.Second))
	}
	if r.opt.Mode == ModeSample {
		return time.Duration(r.p.previewTimeout() * float64(time.Second))
	}
	return 0
}

func (r *Runner) runProc(ctx context.Context, n *Node, argv []string, stdin *Packet, useStdin bool) procResult {
	return r.runProcMax(ctx, n, argv, stdin, useStdin, r.outLimit())
}

// outLimit è il tetto dello stdout conservato: nell'anteprima basta la parte iniziale.
func (r *Runner) outLimit() int64 {
	if r.opt.Mode == ModeSample {
		return 16 << 20
	}
	return 0
}

func (r *Runner) runProcMax(ctx context.Context, n *Node, argv []string, stdin *Packet, useStdin bool, max int64) procResult {
	if d := r.timeout(n); d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	if r.onCluster(n) {
		return r.runCluster(ctx, n, argv, stdin, useStdin)
	}
	if r.sandboxed(n) {
		var err error
		if argv, err = sandboxArgv(argv, r.p.Dir); err != nil {
			return procResult{err: err, code: -1}
		}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = r.p.Dir
	cmd.Env = append(os.Environ(), cpusEnv(maxInt(n.CPUs, 1))...)
	for k, v := range n.Env {
		cmd.Env = append(cmd.Env, k+"="+r.subst(v, nil))
	}
	if useStdin {
		rc, err := stdin.Open()
		if err != nil {
			return procResult{err: err, code: -1}
		}
		defer rc.Close()
		cmd.Stdin = rc
	}
	so := &spoolWriter{max: max}
	se := &spoolWriter{max: 4 << 20}
	cmd.Stdout, cmd.Stderr = so, se
	setProcGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	var err error
	var w *procWatch
	if w, err = r.startProc(n, cmd); err == nil {
		err = w.wait()
	}
	pr := procResult{stderr: se.buf.Bytes(), outTrunc: so.trunc}
	if cmd.ProcessState != nil {
		pr.code = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() == context.DeadlineExceeded {
		pr.timedOut = true
	}
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || errors.Is(err, ErrMemLimit)) {
		pr.err = err
	}
	out, perr := so.packet(pr.code, false)
	if perr != nil && pr.err == nil {
		pr.err = perr
	}
	if out == nil {
		out = &Packet{}
	}
	pr.out = out
	pr.stdout = out.Data
	return pr
}

// buildArgv prepara la riga di comando di un nodo Comando o Script
// (o del corpo di un Per ogni), locale, remota via SSH o in container.
func (r *Runner) buildArgv(n *Node, script bool, tmp string, extra map[string]string) ([]string, error) {
	argv, err := r.plainArgv(n, script, tmp, extra)
	if err != nil || r.runAs(n) == nil {
		return argv, err
	}
	if n.Host != "" || n.Container != "" {
		return nil, errors.New(i18n.T("eng.runas.remote"))
	}
	return r.applyRunAs(n, argv, tmp, extra)
}

// plainArgv è la riga di comando senza elevazione.
func (r *Runner) plainArgv(n *Node, script bool, tmp string, extra map[string]string) ([]string, error) {
	switch {
	case n.Host != "" && n.Conda != "":
		return nil, errors.New(i18n.T("eng.conda.with_ssh"))
	case n.Host != "" && n.Container != "":
		return nil, errors.New(i18n.T("eng.err.ssh_and_container"))
	case n.Host != "":
		return r.sshArgv(n, script, extra)
	case n.Container != "":
		if n.Conda != "" {
			return nil, errors.New(i18n.T("eng.conda.with_container"))
		}
		return r.containerArgv(n, script, tmp, extra)
	case n.Conda != "":
		return r.condaNodeArgv(n, script, tmp, extra)
	}
	var argv []string
	if script {
		interp, err := ResolveInterpreter(n)
		if err != nil {
			return nil, err
		}
		sp := filepath.Join(tmp, "script"+scriptExt[n.Lang])
		if err := os.WriteFile(sp, []byte(n.Code), 0o700); err != nil {
			return nil, err
		}
		argv = []string{interp}
		if filepath.Base(interp) == "py" || strings.HasPrefix(filepath.Base(interp), "py.") {
			argv = append(argv, "-3")
		}
		if n.Lang == "pwsh" {
			argv = append(argv, "-NoProfile", "-File")
		}
		argv = append(argv, sp)
	} else {
		prog, err := r.lookProgram(n.Program)
		if err != nil {
			return nil, err
		}
		argv = []string{prog}
	}
	for _, a := range n.Args {
		argv = append(argv, r.subst(a, extra))
	}
	return argv, nil
}

func (r *Runner) execProcess(ctx context.Context, n *Node, ins []inPkt, sample bool) *Outcome {
	tmp, err := r.nodeTemp(n, "")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(tmp)

	extra := map[string]string{"tmp": tmp, "cpus": strconv.Itoa(maxInt(n.CPUs, 1))}
	var primary *Packet
	for _, ip := range ins {
		if ip.port == "in" {
			primary = ip.pkt
		}
		f := filepath.Join(tmp, ip.port)
		// Il file si scrive solo se il comando lo usa davvero ({in} o input da file).
		if r.usesPlaceholder(n, ip.port) || (ip.port == "in" && n.Input == "file") {
			if err := ip.pkt.WriteFile(f); err != nil {
				return fail(err.Error())
			}
		}
		extra[ip.port] = f
	}
	outFile := filepath.Join(tmp, "out")
	if n.Output == "file" {
		extra["out"] = outFile
	}

	if k := r.chunksFor(n, primary); k > 1 {
		return r.execParallel(ctx, n, primary, k, sample)
	}
	useStdin := n.Input != "none" && n.Input != "file"
	var pr procResult
	if n.Host != "" && n.Container == "" && sshNeedsFiles(n) {
		// Nodo remoto con file: dati e risultati viaggiano in un archivio tar.
		pr = r.runSSHFiles(ctx, n, ins, primary, useStdin, tmp, outFile)
	} else {
		argv, err := r.buildArgv(n, n.Type == TypeScript, tmp, extra)
		if err != nil {
			return fail(err.Error())
		}
		pr = r.runProc(ctx, n, argv, primary, useStdin)
	}
	res := Result{ExitCode: pr.code}
	switch {
	case pr.err != nil:
		res.Status, res.Message, res.ExitCode = StError, pr.err.Error(), -1
		res.MemLimit = errors.Is(pr.err, ErrMemLimit)
	case pr.timedOut:
		res.Status, res.Message = StError, fmt.Sprintf(i18n.T("eng.msg.timeout"), r.timeout(n))
		res.TimedOut = true
	case !n.okCode(pr.code):
		res.Status, res.Message = StError, fmt.Sprintf(i18n.T("eng.msg.exit_code"), pr.code)
	default:
		res.Status = StOK
	}
	out := pr.out
	if n.Output == "file" && res.Status == StOK {
		st, err := os.Stat(outFile)
		switch {
		case err != nil:
			res.Status, res.Message = StError, i18n.T("eng.msg.no_out_err")+err.Error()
		case st.Size() > int64(SpoolThreshold):
			// Il file sta nella cartella temporanea del nodo: lo si sposta nello spool.
			if dir, err := SpoolDir(); err == nil {
				dst := filepath.Join(dir, filepath.Base(tmp)+"-out")
				if os.Rename(outFile, dst) == nil {
					out = &Packet{File: dst, Size: st.Size()}
					break
				}
			}
			fallthrough
		default:
			b, err := os.ReadFile(outFile)
			if err != nil {
				res.Status, res.Message = StError, err.Error()
			}
			out = &Packet{Data: b}
		}
	}
	if n.CRLFToLF && out.File == "" {
		out = &Packet{Data: bytes.ReplaceAll(out.Data, []byte("\r\n"), []byte("\n"))}
	}
	out.Code, out.Sample = pr.code, sample
	res.Out = previewPacket(out)
	res.Err = makePreview(pr.stderr)
	if pr.outTrunc {
		res.Out.Truncated = true
		if res.Message == "" {
			res.Message = i18n.T("eng.msg.truncated")
		}
	}
	oc := &Outcome{Result: res, Outputs: map[string]*Packet{}}
	if res.Status == StOK {
		oc.Outputs["out"] = out
		oc.Outputs["err"] = &Packet{Data: pr.stderr, Code: pr.code, Sample: sample}
	}
	return oc
}

func compare(a float64, op string, b float64) (bool, error) {
	switch op {
	case "=", "==", "":
		return a == b, nil
	case "!=":
		return a != b, nil
	case "<":
		return a < b, nil
	case "<=":
		return a <= b, nil
	case ">":
		return a > b, nil
	case ">=":
		return a >= b, nil
	}
	return false, fmt.Errorf(i18n.T("eng.err.bad_op"), op)
}

func countLines(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	n := bytes.Count(b, []byte{'\n'})
	if b[len(b)-1] != '\n' {
		n++
	}
	return n
}

func (r *Runner) execCondition(ctx context.Context, n *Node, ip inPkt, sample bool) *Outcome {
	pkt := ip.pkt
	if pkt == nil {
		pkt = &Packet{}
	}
	var verdict bool
	res := Result{ExitCode: pkt.Code}
	switch n.Test {
	case "regex", "":
		re, err := regexp.Compile(r.subst(n.Pattern, nil))
		if err != nil {
			return fail(i18n.T("eng.err.bad_regex") + err.Error())
		}
		rc, err := pkt.Open()
		if err != nil {
			return fail(err.Error())
		}
		verdict = re.MatchReader(bufio.NewReaderSize(rc, 1<<20))
		rc.Close()
	case "exitcode", "lines":
		v, err := strconv.ParseFloat(strings.TrimSpace(r.subst(n.Value, nil)), 64)
		if err != nil {
			return fail(fmt.Sprintf(i18n.T("eng.err.not_number"), r.subst(n.Value, nil)))
		}
		a := float64(pkt.Code)
		if n.Test == "lines" {
			rc, err := pkt.Open()
			if err != nil {
				return fail(err.Error())
			}
			a = float64(countLinesReader(rc))
			rc.Close()
		}
		verdict, err = compare(a, n.Op, v)
		if err != nil {
			return fail(err.Error())
		}
		res.Message = fmt.Sprintf("%g %s %g", a, opOrEq(n.Op), v)
	case "empty":
		verdict = pkt.Len() == 0
	case "command":
		prog, err := r.lookProgram(n.Program)
		if err != nil {
			return fail(err.Error())
		}
		argv := []string{prog}
		for _, a := range n.Args {
			argv = append(argv, r.subst(a, nil))
		}
		pr := r.runProc(ctx, n, argv, pkt, true)
		if pr.err != nil {
			return fail(pr.err.Error())
		}
		if pr.timedOut {
			return fail(i18n.T("eng.err.test_timeout"))
		}
		verdict = pr.code == 0
		res.Err = makePreview(pr.stderr)
		res.Message = fmt.Sprintf(i18n.T("eng.err.test_exit"), pr.code)
	default:
		return fail(i18n.T("eng.err.unknown_test") + n.Test)
	}
	out := *pkt
	out.Sample = sample
	res.Status = StOK
	res.Out = previewPacket(pkt)
	oc := &Outcome{Result: res, Outputs: map[string]*Packet{}}
	if verdict {
		oc.Result.Branch = "true"
		oc.Outputs["true"] = &out
	} else {
		oc.Result.Branch = "false"
		oc.Outputs["false"] = &out
	}
	return oc
}

func opOrEq(op string) string {
	if op == "" {
		return "="
	}
	return op
}

func makePreview(b []byte) *Preview {
	p := &Preview{Size: len(b), Lines: countLines(b)}
	head := b
	if len(head) > previewBytes {
		head = head[:previewBytes]
		p.Truncated = true
	}
	probe := head
	if len(probe) > 8192 {
		probe = probe[:8192]
	}
	binary := bytes.IndexByte(probe, 0) >= 0
	if !binary && !utf8.Valid(probe) {
		// Un carattere multibyte tagliato alla fine del campione non conta.
		trim := probe
		for i := 0; i < 3 && len(trim) > 0 && !utf8.Valid(trim); i++ {
			trim = trim[:len(trim)-1]
		}
		binary = !utf8.Valid(trim)
	}
	if binary {
		p.Binary = true
		p.Text = hexDump(head, 1024)
		return p
	}
	p.Text = strings.ToValidUTF8(string(head), "�")
	return p
}

func hexDump(b []byte, max int) string {
	if len(b) > max {
		b = b[:max]
	}
	var sb strings.Builder
	for off := 0; off < len(b); off += 16 {
		end := off + 16
		if end > len(b) {
			end = len(b)
		}
		fmt.Fprintf(&sb, "%08x  ", off)
		for i := off; i < off+16; i++ {
			if i < end {
				fmt.Fprintf(&sb, "%02x ", b[i])
			} else {
				sb.WriteString("   ")
			}
		}
		sb.WriteString(" |")
		for i := off; i < end; i++ {
			c := b[i]
			if c < 32 || c > 126 {
				c = '.'
			}
			sb.WriteByte(c)
		}
		sb.WriteString("|\n")
	}
	return sb.String()
}

// usesPlaceholder dice se gli argomenti (o l'interprete) del nodo citano {port}.
func (r *Runner) usesPlaceholder(n *Node, port string) bool {
	ph := "{" + port + "}"
	for _, a := range n.Args {
		if strings.Contains(a, ph) {
			return true
		}
	}
	for _, v := range n.Env {
		if strings.Contains(v, ph) {
			return true
		}
	}
	return false
}

func sameFile(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func fmtBytes(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
}
