// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Nodi "Per ogni" e "Sotto-pipeline".
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const maxDepth = 8

// sampleFiles è il numero massimo di file elaborati da un Per ogni nell'anteprima.
const sampleFiles = 20

func (r *Runner) globFiles(n *Node) ([]string, error) {
	pat := r.resolvePath(r.subst(n.Glob, nil))
	if pat == "" {
		return nil, errors.New(i18n.T("eng.err.no_glob"))
	}
	files, err := filepath.Glob(pat)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out, nil
}

type item struct {
	text []byte            // dati passati su stdin
	name string            // {item}
	file string            // {file}
	cols map[string]string // {col:NOME} (samplesheet)
}

// splitItems divide l'input del nodo negli elementi da elaborare.
func (r *Runner) splitItems(n *Node, data []byte) ([]item, bool, error) {
	var items []item
	cut := false
	switch n.Split {
	case "files":
		files, err := r.globFiles(n)
		if err != nil {
			return nil, false, err
		}
		if r.opt.Mode == ModeSample && len(files) > sampleFiles {
			files, cut = files[:sampleFiles], true
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, false, err
			}
			if r.opt.Mode == ModeSample {
				var c bool
				b, c = cutSample(b, r.p.sampleLines(), r.p.sampleBytes())
				cut = cut || c
			}
			items = append(items, item{text: b, name: f, file: f})
		}
	case SplitSamplesheet:
		its, err := n.sheetItems(data)
		if err != nil {
			return nil, false, err
		}
		items = its
	case SplitGroups:
		its, err := n.groupItems(data, func(s string) string { return r.subst(s, nil) })
		if err != nil {
			return nil, false, err
		}
		items = its
	case "blocks":
		norm := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		for _, blk := range bytes.Split(norm, []byte("\n\n")) {
			blk = bytes.Trim(blk, "\n")
			if len(bytes.TrimSpace(blk)) == 0 {
				continue
			}
			b := append(append([]byte{}, blk...), '\n')
			items = append(items, item{text: b, name: string(blk)})
		}
	default: // lines
		for _, l := range strings.SplitAfter(string(data), "\n") {
			if strings.TrimRight(l, "\r\n") == "" {
				continue
			}
			line := strings.TrimRight(l, "\r\n")
			items = append(items, item{text: []byte(line + "\n"), name: line})
		}
	}
	return items, cut, nil
}

type itemResult struct {
	out, err []byte
	outFile  string // output grande: su disco (spool o checkpoint) invece che in out
	outSize  int64
	code     int
	fail     string
	timedOut bool
	memLimit bool
}

func (r *Runner) execForEach(ctx context.Context, n *Node, ip inPkt, sample bool) *Outcome {
	var data []byte
	if ip.pkt != nil && n.Split != "files" {
		var err error
		if data, err = ip.pkt.Bytes(); err != nil {
			return fail(err.Error())
		}
	}
	items, cut, err := r.splitItems(n, data)
	if err != nil {
		return fail(err.Error())
	}
	workers := n.Workers
	if workers <= 0 {
		workers = 1
	}
	if workers > 32 {
		workers = 32
	}
	if r.runAsPrompts(n) {
		workers = 1 // una richiesta di autenticazione alla volta
	}
	results := make([]itemResult, len(items))
	// elementi già riusciti (tentativo precedente o run ripreso)
	var keys []string
	var todo []int
	resumed := 0
	if r.itemResumable(n) {
		keys = make([]string, len(items))
		for i, it := range items {
			keys[i] = r.itemKey(n, it)
			if ir, ok := r.doneItem(n, keys[i]); ok {
				results[i] = ir
				resumed++
				continue
			}
			todo = append(todo, i)
		}
	} else {
		for i := range items {
			todo = append(todo, i)
		}
	}
	batch := 1
	if n.Batch > 1 && n.Body != "pipeline" {
		batch = n.Batch
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	if n.Array && n.Body != "pipeline" && r.onCluster(n) {
		// tutti i lotti come compiti di un job array
		var groups [][]int
		for b := 0; b < len(todo); b += batch {
			e := b + batch
			if e > len(todo) {
				e = len(todo)
			}
			groups = append(groups, todo[b:e])
		}
		var mu sync.Mutex
		r.runArray(ctx, n, items, groups, func(i int, ir itemResult) {
			r.spillItem(&ir)
			mu.Lock()
			results[i] = ir
			mu.Unlock()
			if keys != nil && ctx.Err() == nil {
				r.saveItem(n, keys[i], ir)
			}
		})
		todo = nil
	}
	for b := 0; b < len(todo); b += batch {
		if ctx.Err() != nil {
			break
		}
		e := b + batch
		if e > len(todo) {
			e = len(todo)
		}
		group := todo[b:e]
		wg.Add(1)
		sem <- struct{}{}
		go func(group []int) {
			defer wg.Done()
			defer func() { <-sem }()
			// in locale ogni lotto prenota core e memoria nel pool, come un nodo
			if n.Body != "pipeline" && !r.onCluster(n) && r.opt.Pool != nil {
				mem := 0
				if n.MemLimit > 0 {
					mem = n.MemLimit
				}
				got, gotMem, err := r.opt.Pool.AcquireRes(ctx, maxInt(n.CPUs, 1), mem, r.prio[n.ID])
				if err != nil {
					for _, i := range group {
						results[i] = itemResult{fail: err.Error(), code: -1}
					}
					return
				}
				defer r.opt.Pool.ReleaseRes(got, gotMem)
			}
			done := func(i int, ir itemResult) {
				r.spillItem(&ir)
				results[i] = ir
				if keys != nil && ctx.Err() == nil {
					r.saveItem(n, keys[i], ir)
				}
			}
			if len(group) == 1 {
				done(group[0], r.runItem(ctx, n, items[group[0]], group[0]))
				return
			}
			// gli elementi di un lotto sono consecutivi solo se nessuno è stato ripreso
			its := make([]item, len(group))
			for k, i := range group {
				its[k] = items[i]
			}
			for k, ir := range r.runBatchIdx(ctx, n, its, group) {
				done(group[k], ir)
			}
		}(group)
	}
	wg.Wait()
	out := &spoolWriter{}
	var errb bytes.Buffer
	failed := 0
	firstFail := ""
	var first itemResult
	for i, res := range results {
		if res.outFile != "" {
			if f, err := os.Open(res.outFile); err == nil {
				io.Copy(out, f)
				f.Close()
			} else if res.fail == "" {
				res.fail = err.Error()
				results[i] = res
			}
		} else {
			out.Write(res.out)
		}
		if len(res.err) > 0 {
			errb.Write(res.err)
		}
		if res.fail != "" {
			failed++
			if firstFail == "" {
				name := items[i].name
				if items[i].file != "" {
					name = filepath.Base(items[i].file)
				}
				firstFail = fmt.Sprintf(i18n.T("eng.foreach.item_failed"), i+1, short(name), res.fail)
				first = res
			}
		}
	}
	res := Result{Sample: cut}
	msg := fmt.Sprintf(i18n.T("eng.foreach.items"), len(items))
	if len(items) == 1 {
		msg = i18n.T("eng.foreach.one_item")
	}
	if resumed > 0 {
		msg += fmt.Sprintf(i18n.T("eng.foreach.resumed_items"), resumed)
	}
	if cut {
		msg += fmt.Sprintf(i18n.T("eng.foreach.preview_files"), sampleFiles)
	}
	outPk, err := out.packet(0, sample || cut)
	if err != nil {
		return fail(err.Error())
	}
	res.Out = previewPacket(outPk)
	res.Err = makePreview(errb.Bytes())
	if failed > 0 {
		res.Status = StError
		res.Message = fmt.Sprintf(i18n.T("eng.foreach.failed"), failed, len(items), firstFail)
		// codice e causa del primo elemento non riuscito (per i tentativi)
		res.ExitCode, res.TimedOut, res.MemLimit = first.code, first.timedOut, first.memLimit
		return &Outcome{Result: res, Outputs: map[string]*Packet{}}
	}
	res.Status = StOK
	res.Message = msg
	return &Outcome{Result: res, Outputs: map[string]*Packet{
		"out": outPk,
		"err": {Data: errb.Bytes(), Sample: sample || cut},
	}}
}

func short(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len([]rune(s)) > 40 {
		return string([]rune(s)[:40]) + "…"
	}
	return s
}

func (r *Runner) runItem(ctx context.Context, n *Node, it item, idx int) itemResult {
	if n.Body == "pipeline" {
		extra := itemExtra(it, idx)
		oc := r.execSub(ctx, n, &Packet{Data: it.text}, extra, false)
		ir := itemResult{code: oc.Result.ExitCode}
		if p := oc.Outputs["out"]; p != nil {
			ir.out, _ = p.Bytes()
		}
		if p := oc.Outputs["err"]; p != nil {
			ir.err, _ = p.Bytes()
		}
		if oc.Result.Status != StOK {
			ir.fail = oc.Result.Message
		}
		return ir
	}
	tmp, err := r.nodeTemp(n, "")
	if err != nil {
		return itemResult{fail: err.Error()}
	}
	defer os.RemoveAll(tmp)
	inF := filepath.Join(tmp, "in")
	if err := os.WriteFile(inF, it.text, 0o600); err != nil {
		return itemResult{fail: err.Error()}
	}
	extra := itemExtra(it, idx)
	extra["tmp"], extra["in"], extra["cpus"] = tmp, inF, strconv.Itoa(maxInt(n.CPUs, 1))
	outF := filepath.Join(tmp, "out")
	if n.Output == "file" {
		extra["out"] = outF
	}
	argv, err := r.buildArgv(n, n.Body == "script", tmp, extra)
	if err != nil {
		return itemResult{fail: err.Error()}
	}
	pr := r.runProc(ctx, n, argv, &Packet{Data: it.text}, n.Input != "none" && n.Input != "file")
	itemOut, _ := pr.out.Bytes()
	ir := itemResult{out: itemOut, err: pr.stderr, code: pr.code}
	switch {
	case pr.err != nil:
		ir.fail = pr.err.Error()
		ir.memLimit = errors.Is(pr.err, ErrMemLimit)
		ir.code = -1
	case pr.timedOut:
		ir.fail = "timeout"
		ir.timedOut = true
	case !n.okCode(pr.code):
		ir.fail = fmt.Sprintf(i18n.T("eng.msg.exit_code"), pr.code)
	}
	if n.Output == "file" && ir.fail == "" {
		b, err := os.ReadFile(outF)
		if err != nil {
			ir.fail = i18n.T("eng.msg.no_out")
		}
		ir.out = b
	}
	if n.CRLFToLF {
		ir.out = bytes.ReplaceAll(ir.out, []byte("\r\n"), []byte("\n"))
	}
	return ir
}

// execSub esegue una pipeline salvata come se fosse un nodo: data va al primo
// nodo Input, il risultato è l'output del nodo indicato o dei nodi finali.
func (r *Runner) execSub(ctx context.Context, n *Node, in *Packet, extra map[string]string, sample bool) *Outcome {
	if r.opt.depth >= maxDepth {
		return fail(fmt.Sprintf(i18n.T("eng.err.too_deep"), maxDepth))
	}
	path, err := r.subPath(n, extra)
	if err != nil {
		return fail(err.Error())
	}
	sub, err := Load(path)
	if err != nil {
		return fail(err.Error())
	}
	order, err := sub.Validate()
	if err != nil {
		return fail(err.Error())
	}
	// Variabili passate dal nodo padre, controllate sui parametri della figlia.
	set := map[string]string{}
	for k, v := range n.SetVars {
		set[k] = r.subst(v, extra)
	}
	if err := sub.ApplySetVars(set, r.p.Dir); err != nil {
		return fail(err.Error())
	}
	fed := false
	for _, sn := range order {
		if sn.Type == TypeInput {
			if in != nil && in.File != "" {
				sn.Source, sn.Text, sn.Path = "file", "", in.File
			} else {
				var data []byte
				if in != nil {
					data = in.Data
				}
				sn.Source, sn.Text, sn.Path = "text", string(data), ""
			}
			fed = true
			break
		}
	}
	_ = fed
	// Nell'anteprima il campione è già stato preso dal padre: niente secondo taglio.
	if sub.Settings == nil {
		sub.Settings = &Settings{}
	}
	sub.Settings.SampleLines = 1 << 30
	sub.Settings.SampleKB = 1 << 21
	sub.Settings.Timeout = r.p.previewTimeout()
	opt := r.opt
	opt.depth++
	opt.Parallel = 1
	opt.Checkpoint, opt.Resume = nil, false // la sotto-pipeline si salva come un nodo solo
	outs, err := Run(ctx, sub, opt, nil)
	r.addSubStats(n.ID, outs)
	if err != nil {
		return fail(err.Error())
	}
	res := Result{}
	var errb bytes.Buffer
	var failed []string
	for _, sn := range order {
		oc := outs[sn.ID]
		if oc == nil {
			continue
		}
		if oc.Result.Status == StError {
			failed = append(failed, sn.Name()+": "+oc.Result.Message)
			if oc.Result.Err != nil {
				errb.WriteString(oc.Result.Err.Text)
			}
		}
		if p := oc.Outputs["err"]; p != nil {
			if b, err := p.Bytes(); err == nil {
				errb.Write(b)
			}
		}
	}
	if len(failed) > 0 {
		res.Status = StError
		res.Message = i18n.T("eng.sub.inside") + strings.Join(failed, "; ")
		res.Err = makePreview(errb.Bytes())
		return &Outcome{Result: res, Outputs: map[string]*Packet{}}
	}
	var parts []*Packet
	if n.OutputNode != "" {
		if outs[n.OutputNode] == nil && sub.NodeByID(n.OutputNode) == nil {
			return fail(i18n.T("eng.sub.out_node") + n.OutputNode + i18n.T("eng.sub.out_node_missing"))
		}
		parts = append(parts, ResultPacket(sub, outs, n.OutputNode))
	} else {
		for _, id := range ResultNodes(sub) {
			parts = append(parts, ResultPacket(sub, outs, id))
		}
	}
	// i rami non attivi non contribuiscono
	k := 0
	for _, pk := range parts {
		if pk != nil {
			parts[k] = pk
			k++
		}
	}
	parts = parts[:k]
	var outPk *Packet
	if len(parts) == 1 && parts[0] != nil {
		cp := *parts[0]
		outPk = &cp
	} else {
		sw := &spoolWriter{}
		for _, pk := range parts {
			if rc, err := pk.Open(); err == nil {
				io.Copy(sw, rc)
				rc.Close()
			}
		}
		if outPk, err = sw.packet(0, sample); err != nil {
			return fail(err.Error())
		}
	}
	outPk.Sample = sample
	res.Status = StOK
	res.Out = previewPacket(outPk)
	res.Err = makePreview(errb.Bytes())
	res.Message = fmt.Sprintf(i18n.T("eng.sub.label"), filepath.Base(path))
	return &Outcome{Result: res, Outputs: map[string]*Packet{
		"out": outPk,
		"err": {Data: errb.Bytes(), Sample: sample},
	}}
}

func firstOutput(oc *Outcome) *Packet {
	for _, port := range []string{"out", "true", "false"} {
		if p := oc.Outputs[port]; p != nil {
			return p
		}
	}
	return nil
}

// ResultNodes restituisce i nodi che danno il risultato di una pipeline usata
// come sotto-pipeline: i nodi Output, se ci sono, altrimenti i nodi finali.
func ResultNodes(p *Pipeline) []string {
	var out []string
	for _, n := range p.Nodes {
		if n.Type == TypeOutput {
			out = append(out, n.ID)
		}
	}
	if len(out) == 0 {
		return Sinks(p)
	}
	sort.Strings(out)
	return out
}

// ResultPacket restituisce il dato di un nodo; per un nodo Output, quello che
// riceve.
func ResultPacket(p *Pipeline, outs map[string]*Outcome, id string) *Packet {
	if n := p.NodeByID(id); n != nil && n.Type == TypeOutput {
		for _, e := range p.Edges {
			if e.To == id+".in" {
				fn, port := splitRef(e.From)
				if oc := outs[fn]; oc != nil {
					return oc.Outputs[port]
				}
			}
		}
		return nil
	}
	if oc := outs[id]; oc != nil {
		return firstOutput(oc)
	}
	return nil
}

// Sinks restituisce, in ordine, i nodi senza archi in uscita (escluso Output).
func Sinks(p *Pipeline) []string {
	used := map[string]bool{}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		used[fn] = true
	}
	var out []string
	for _, n := range p.Nodes {
		if !used[n.ID] && n.Type != TypeOutput {
			out = append(out, n.ID)
		}
	}
	sort.Strings(out)
	return out
}
