// PipeNode Studio — Guido Cauli
//
// Nodo Galaxy: esegue un workflow Galaxy importato su un server (API di
// Galaxy con la chiave dell'utente) o in locale con Planemo. Gli ingressi dei
// nodi a monte vengono caricati in una history dedicata (le collezioni come
// liste o liste di coppie), il workflow viene invocato e seguito job per job,
// le uscite vengono scaricate nella cartella del nodo e l'uscita out è
// l'elenco dei file. Report dell'invocazione, RO-Crate di Galaxy, metriche
// dei job e collegamenti alla history vanno nello storico.

package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// GalaxyPoll è l'intervallo di controllo dello stato dell'invocazione.
var GalaxyPoll = 5 * time.Second

// Chiavi dei report di un nodo Galaxy (Result.Reports), oltre a outdir.
const (
	ReportGxInvocation = "invocation" // pagina dell'invocazione sul server
	ReportGxHistory    = "history"    // pagina della history
	ReportGxReport     = "gx_report"  // report dell'invocazione (Markdown)
	ReportGxCrate      = "gx_crate"   // RO-Crate dell'invocazione esportato da Galaxy
	ReportGxJobs       = "gx_jobs"    // job con tool, stato, tempi e metriche
)

// GxLaunchDir è la cartella di lavoro di un nodo Galaxy.
func GxLaunchDir(p *Pipeline, id string) string {
	return filepath.Join(StateDir(p.Dir), "galaxy", id)
}

// gxClient: richieste a un server con la chiave dell'utente.
type gxClient struct {
	u, key string
}

func (c *gxClient) do(ctx context.Context, method, path string, body, out any) error {
	return galaxyRequest(ctx, method, c.u+path, c.key, body, out)
}

// gxState: workflow già caricato sul server (per non ricaricarlo a ogni run).
type gxState struct {
	Server     string `json:"server"`
	Hash       string `json:"hash"`
	WorkflowID string `json:"workflow_id"`
}

func (r *Runner) execGalaxy(ctx context.Context, n *Node, ins []inPkt) *Outcome {
	w, err := LoadGalaxyWorkflow(r.subst(n.GxWorkflow, nil), r.p.Dir)
	if err != nil {
		return fail(err.Error())
	}
	pk := map[string]*Packet{}
	connected := map[string]bool{}
	for i, label := range n.GxInputs {
		port := "in"
		if i > 0 {
			port = fmt.Sprintf("in%d", i+1)
		}
		for _, ip := range ins {
			if ip.port == port && ip.connected && ip.pkt != nil {
				pk[label], connected[label] = ip.pkt, true
			}
		}
	}
	for _, label := range w.DataInputs() {
		if !contains(n.GxInputs, label) {
			return fail(i18n.T("eng.gx.inputs_changed"))
		}
	}
	params := map[string]string{}
	for k, v := range n.GxParams {
		params[k] = r.subst(v, nil)
	}
	launch := GxLaunchDir(r.p, n.ID)
	outdir := filepath.Join(launch, "outputs")
	os.RemoveAll(outdir)
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return fail(err.Error())
	}
	if d := r.timeout(n); d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	send, _ := r.sends.Load(n.ID)
	progress := func(msg string) {
		if f, ok := send.(func(Result)); ok {
			f(Result{Node: n.ID, Mode: r.opt.Mode, Status: StRunning, Job: "galaxy", Message: msg})
		}
	}
	t0 := time.Now()
	var res Result
	var outs map[string]*Packet
	jobs := 0
	if n.GxEngine == "planemo" {
		res, outs = r.runPlanemo(ctx, n, w, pk, params, launch, outdir, progress)
	} else {
		res, outs, jobs = r.runGalaxyServer(ctx, n, w, pk, params, launch, outdir, progress)
	}
	if res.Reports == nil {
		res.Reports = map[string]string{}
	}
	res.Reports[ReportOutdir] = outdir
	gxHistoryAppend(launch, NfHistoryEntry{Start: t0, End: time.Now(), Pipeline: w.Name, Revision: n.GxEngine,
		Profile: res.Reports[ReportGxHistory], OK: res.Status == StOK, Error: firstLine(res.Message),
		Processes: jobs, Outdir: outdir})
	if ctx.Err() != nil && res.Status != StOK {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			res.Status, res.TimedOut = StError, true
			res.Message = fmt.Sprintf(i18n.T("eng.msg.timeout"), r.timeout(n))
		} else {
			res.Status = StCancelled
		}
	}
	if res.Status == StOK {
		files, err := listFiles(outdir)
		if err != nil {
			return fail(err.Error())
		}
		out := &Packet{Data: []byte(strings.Join(files, "\n") + nlIf(len(files) > 0))}
		res.Out = previewPacket(out)
		if outs == nil {
			outs = map[string]*Packet{}
		}
		outs["out"] = out
		res.Message += "\n" + i18n.T("eng.gx.files", len(files), outdir)
	} else if res.Status == StError && res.ExitCode == 0 {
		res.ExitCode = 1
	}
	return &Outcome{Result: res, Outputs: outs}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func gxHistoryAppend(launch string, e NfHistoryEntry) {
	b, _ := json.Marshal(e)
	f, err := os.OpenFile(filepath.Join(launch, "history.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// GxHistory legge la cronologia dei run di un nodo Galaxy, dal più recente
// (Pipeline = nome del workflow, Profile = pagina della history, Processes =
// job completati).
func GxHistory(p *Pipeline, id string) []NfHistoryEntry {
	b, err := os.ReadFile(filepath.Join(GxLaunchDir(p, id), "history.jsonl"))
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

// ---------------------------------------------------------------- server

func (r *Runner) runGalaxyServer(ctx context.Context, n *Node, w *GxWorkflow, pk map[string]*Packet, params map[string]string,
	launch, outdir string, progress func(string)) (Result, map[string]*Packet, int) {
	failR := func(msg string) (Result, map[string]*Packet, int) {
		return Result{Status: StError, Message: msg}, nil, 0
	}
	if GalaxyOffline() {
		return failR(i18n.T("galaxy.err.offline"))
	}
	u, err := NormalizeGalaxyURL(orDefault(r.subst(n.GxServer, nil), DefaultGalaxyURL))
	if err != nil {
		return failR(err.Error())
	}
	key := GalaxyKey(u)
	if key == "" {
		return failR(i18n.T("galaxy.err.no_key", galaxyHost(u)))
	}
	c := &gxClient{u: u, key: key}

	// 1. workflow sul server (riusato se identico)
	progress(i18n.T("eng.gx.st_workflow", galaxyHost(u)))
	wid, err := c.ensureWorkflow(ctx, w, launch)
	if err != nil {
		return failR(err.Error())
	}
	// 2. history e caricamento degli ingressi
	hname := strings.TrimSpace(r.subst(n.GxHistory, nil))
	if hname == "" {
		hname = fmt.Sprintf("PipeNode · %s · %s", w.Name, time.Now().Format("2006-01-02 15:04"))
	}
	var hist struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, "POST", "/api/histories", map[string]any{"name": hname}, &hist); err != nil {
		return failR(err.Error())
	}
	reports := map[string]string{ReportGxHistory: u + "/histories/view?id=" + url.QueryEscape(hist.ID)}
	inputs := map[string]any{}
	var wfInfo struct {
		Inputs map[string]struct {
			Label string `json:"label"`
		} `json:"inputs"`
	}
	if err := c.do(ctx, "GET", "/api/workflows/"+wid, nil, &wfInfo); err != nil {
		return failR(err.Error())
	}
	stepOf := map[string]string{}
	for idx, in := range wfInfo.Inputs {
		stepOf[in.Label] = idx
	}
	uploaded := map[string]bool{}
	for _, in := range w.Inputs {
		idx := stepOf[in.Label]
		if idx == "" {
			idx = fmt.Sprint(in.Index)
		}
		switch in.Kind {
		case GxInParameter:
			if v, ok := params[in.Label]; ok && v != "" {
				inputs[idx] = gxParamValue(v, in.ParamType)
			}
		default:
			p := pk[in.Label]
			if p == nil {
				if in.Optional {
					continue
				}
				return failR(i18n.T("eng.gx.input_missing_run", in.Label))
			}
			progress(i18n.T("eng.gx.st_upload", in.Label))
			ref, ids, err := c.uploadInput(ctx, hist.ID, in, p, r.p.Dir)
			if err != nil {
				return failR(i18n.T("eng.gx.upload_failed", in.Label, err))
			}
			for _, id := range ids {
				uploaded[id] = true
			}
			inputs[idx] = ref
		}
	}
	// 3. invocazione
	var inv json.RawMessage
	err = c.do(ctx, "POST", "/api/workflows/"+wid+"/invocations", map[string]any{
		"history_id": hist.ID, "inputs": inputs, "inputs_by": "step_index",
		// versioni diverse dei tool o stato da aggiornare: Galaxy corregge lo
		// stato invece di rifiutare l'invocazione (come nell'interfaccia web)
		"require_exact_tool_versions": false, "allow_tool_state_corrections": true}, &inv)
	if err != nil {
		return failR(i18n.T("eng.gx.invoke_failed", err))
	}
	iid := gxInvocationID(inv)
	if iid == "" {
		return failR(i18n.T("galaxy.err.reply", "invocation id"))
	}
	reports[ReportGxInvocation] = u + "/workflows/invocations/" + url.QueryEscape(iid)
	os.WriteFile(filepath.Join(launch, "invocation.txt"), []byte(iid+"\n"+reports[ReportGxInvocation]+"\n"), 0o644)

	// 4. stato dei job fino alla fine
	st, err := c.waitInvocation(ctx, iid, progress)
	if err != nil {
		if ctx.Err() != nil {
			c.do(context.Background(), "DELETE", "/api/invocations/"+iid, nil, nil)
		}
		res := Result{Status: StError, Message: err.Error(), Reports: reports}
		return res, nil, 0
	}
	res := Result{Reports: reports}
	jobs := st.States["ok"]
	// report e job anche in caso di errore
	c.saveReports(ctx, iid, launch, reports)
	jobsLine := ""
	if p := reports[ReportGxJobs]; p != "" {
		if s, err := GxJobsSummaryFile(p); err == nil && s.Total.Jobs > 0 {
			jobsLine = "\n" + s.Line()
		}
	}
	if st.failed() {
		res.Status = StError
		res.Message = i18n.T("eng.gx.failed", w.Name, st.text(), c.failedJobs(ctx, iid)) + jobsLine
		return res, nil, jobs
	}
	// 5. uscite
	progress(i18n.T("eng.gx.st_download"))
	_, err = c.downloadOutputs(ctx, iid, hist.ID, uploaded, outdir)
	if err != nil {
		res.Status, res.Message = StError, i18n.T("eng.gx.download_failed", err)
		return res, nil, jobs
	}
	res.Status = StOK
	res.Message = i18n.T("eng.gx.done", w.Name, galaxyHost(u), jobs) + jobsLine
	return res, nil, jobs
}

func gxInvocationID(raw json.RawMessage) string {
	var one struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &one) == nil && one.ID != "" {
		return one.ID
	}
	var many []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		return many[0].ID
	}
	return ""
}

// gxParamValue converte il valore di un ingresso parametro nel suo tipo.
func gxParamValue(v, typ string) any {
	switch typ {
	case "integer", "int":
		var i int64
		if _, err := fmt.Sscan(v, &i); err == nil {
			return i
		}
	case "float":
		var f float64
		if _, err := fmt.Sscan(v, &f); err == nil {
			return f
		}
	case "boolean":
		return v == "true" || v == "yes" || v == "1"
	}
	return v
}

func hashBytes(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func (c *gxClient) ensureWorkflow(ctx context.Context, w *GxWorkflow, launch string) (string, error) {
	h := hashBytes(w.Raw)
	sp := filepath.Join(launch, "state.json")
	var st gxState
	if b, err := os.ReadFile(sp); err == nil && json.Unmarshal(b, &st) == nil &&
		st.Server == c.u && st.Hash == h && st.WorkflowID != "" {
		var info struct {
			Deleted bool `json:"deleted"`
		}
		if err := c.do(ctx, "GET", "/api/workflows/"+st.WorkflowID, nil, &info); err == nil && !info.Deleted {
			return st.WorkflowID, nil
		}
	}
	var dict map[string]any
	if w.Format2 {
		if err := yaml.Unmarshal(w.Raw, &dict); err != nil {
			return "", err
		}
	} else if err := json.Unmarshal(w.Raw, &dict); err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, "POST", "/api/workflows", map[string]any{"workflow": dict}, &out); err != nil {
		return "", errors.New(i18n.T("eng.gx.import_failed", err))
	}
	if out.ID == "" {
		return "", errors.New(i18n.T("galaxy.err.reply", "id"))
	}
	b, _ := json.Marshal(gxState{Server: c.u, Hash: h, WorkflowID: out.ID})
	os.WriteFile(sp, b, 0o644)
	return out.ID, nil
}

// gxFiles: il pacchetto come elenco di file esistenti (uno per riga), o nil.
func gxFiles(p *Packet, base string) []string {
	if p.Len() > 4<<20 {
		return nil // troppo grande per un elenco di file
	}
	b, err := p.Bytes()
	if err != nil || len(b) == 0 || len(b) > 4<<20 {
		return nil
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !filepath.IsAbs(l) {
			l = filepath.Join(base, l)
		}
		st, err := os.Stat(l)
		if err != nil || st.IsDir() {
			return nil
		}
		out = append(out, l)
	}
	return out
}

var gxPairRe = regexp.MustCompile(`^(.*?)[._-](R?[12])(?:_001)?(\.[^/]*)?$`)

// uploadInput carica un ingresso: un dataset, oppure (collezioni) un dataset
// per file con la lista o la lista di coppie (forward/reverse da _1/_2 o
// _R1/_R2). Restituisce il riferimento per l'invocazione e gli id caricati.
func (c *gxClient) uploadInput(ctx context.Context, hid string, in GxInput, p *Packet, base string) (map[string]any, []string, error) {
	ext := "auto"
	if len(in.Formats) == 1 {
		ext = in.Formats[0]
	}
	if in.Kind == GxInData {
		f, err := p.Open()
		if err != nil {
			return nil, nil, err
		}
		defer f.Close()
		id, err := c.upload(ctx, hid, in.Label, ext, f, p.Len())
		if err != nil {
			return nil, nil, err
		}
		if err := c.waitDatasets(ctx, []string{id}); err != nil {
			return nil, nil, err
		}
		return map[string]any{"src": "hda", "id": id}, []string{id}, nil
	}
	files := gxFiles(p, base)
	if len(files) == 0 {
		return nil, nil, errors.New(i18n.T("eng.gx.need_files", in.CollectionType))
	}
	var ids []string
	upl := func(path string) (string, error) {
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return "", err
		}
		id, err := c.upload(ctx, hid, filepath.Base(path), ext, f, st.Size())
		if err == nil {
			ids = append(ids, id)
		}
		return id, err
	}
	ident := func(path string) string {
		b := filepath.Base(path)
		for _, x := range []string{".gz", ".bz2"} {
			b = strings.TrimSuffix(b, x)
		}
		return strings.TrimSuffix(b, filepath.Ext(b))
	}
	var elems []map[string]any
	switch in.CollectionType {
	case "list":
		for _, f := range files {
			id, err := upl(f)
			if err != nil {
				return nil, nil, err
			}
			elems = append(elems, map[string]any{"name": ident(f), "src": "hda", "id": id})
		}
	case "list:paired", "paired":
		pairs := map[string][2]string{}
		var order []string
		for _, f := range files {
			m := gxPairRe.FindStringSubmatch(filepath.Base(f))
			if m == nil {
				return nil, nil, fmt.Errorf(i18n.T("eng.gx.not_paired"), filepath.Base(f))
			}
			pr := pairs[m[1]]
			if _, ok := pairs[m[1]]; !ok {
				order = append(order, m[1])
			}
			if strings.HasSuffix(m[2], "1") {
				pr[0] = f
			} else {
				pr[1] = f
			}
			pairs[m[1]] = pr
		}
		for _, name := range order {
			pr := pairs[name]
			if pr[0] == "" || pr[1] == "" {
				return nil, nil, fmt.Errorf(i18n.T("eng.gx.not_paired"), name)
			}
			fw, err := upl(pr[0])
			if err != nil {
				return nil, nil, err
			}
			rv, err := upl(pr[1])
			if err != nil {
				return nil, nil, err
			}
			pair := []map[string]any{{"name": "forward", "src": "hda", "id": fw}, {"name": "reverse", "src": "hda", "id": rv}}
			if in.CollectionType == "paired" {
				elems = pair
				break
			}
			elems = append(elems, map[string]any{"name": name, "src": "new_collection", "collection_type": "paired",
				"element_identifiers": pair})
		}
	default:
		return nil, nil, fmt.Errorf(i18n.T("eng.gx.collection_type"), in.CollectionType)
	}
	// gli elementi copiati nella collezione devono avere già il formato
	// riconosciuto: si aspetta la fine dei caricamenti
	if err := c.waitDatasets(ctx, ids); err != nil {
		return nil, nil, err
	}
	var coll struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, "POST", "/api/histories/"+hid+"/contents", map[string]any{
		"type": "dataset_collection", "collection_type": in.CollectionType, "name": in.Label,
		"element_identifiers": elems, "copy_elements": true}, &coll)
	if err != nil {
		return nil, nil, err
	}
	return map[string]any{"src": "hdca", "id": coll.ID}, ids, nil
}

// upload carica un file nella history con il tool upload1 (multipart). La
// richiesta ha una lunghezza dichiarata: il server WSGI di Galaxy non legge
// i corpi a blocchi (Transfer-Encoding: chunked).
func (c *gxClient) upload(ctx context.Context, hid, name, ext string, data io.Reader, size int64) (string, error) {
	var head, tail bytes.Buffer
	mw := multipart.NewWriter(&head)
	inputs, _ := json.Marshal(map[string]any{"files_0|NAME": name, "files_0|type": "upload_dataset",
		"dbkey": "?", "file_type": ext, "files_0|to_posix_lines": "false"})
	mw.WriteField("tool_id", "upload1")
	mw.WriteField("history_id", hid)
	mw.WriteField("inputs", string(inputs))
	if _, err := mw.CreateFormFile("files_0|file_data", name); err != nil {
		return "", err
	}
	boundary := mw.Boundary()
	fmt.Fprintf(&tail, "\r\n--%s--\r\n", boundary)
	body := io.MultiReader(bytes.NewReader(head.Bytes()), io.LimitReader(data, size), bytes.NewReader(tail.Bytes()))
	req, err := http.NewRequestWithContext(ctx, "POST", c.u+"/api/tools", body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(head.Len()) + size + int64(tail.Len())
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", GalaxyUserAgent)
	resp, err := gxTransfer.Do(req)
	if err != nil {
		return "", errors.New(i18n.T("galaxy.err.connect", err))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return "", errors.New(i18n.T("galaxy.err.http", resp.StatusCode, strings.TrimSpace(string(b))))
	}
	var out struct {
		Outputs []struct {
			ID string `json:"id"`
		} `json:"outputs"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Outputs) == 0 {
		return "", errors.New(i18n.T("galaxy.err.reply", "outputs"))
	}
	return out.Outputs[0].ID, nil
}

// waitDatasets aspetta che i dataset caricati siano pronti (o non riusciti).
func (c *gxClient) waitDatasets(ctx context.Context, ids []string) error {
	for _, id := range ids {
		for {
			var ds struct {
				State string `json:"state"`
				Name  string `json:"name"`
				Info  string `json:"misc_info"`
			}
			if err := c.do(ctx, "GET", "/api/datasets/"+id, nil, &ds); err != nil {
				return err
			}
			if ds.State == "ok" || ds.State == "" || ds.State == "deferred" {
				break // deferred: materializzato da Galaxy quando serve
			}
			// paused: caricamento sospeso (per esempio quota superata)
			if ds.State == "error" || ds.State == "failed_metadata" || ds.State == "discarded" || ds.State == "paused" {
				return errors.New(i18n.T("eng.gx.dataset_failed", ds.Name, ds.State, strings.TrimSpace(ds.Info)))
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(GalaxyPoll / 2):
			}
		}
	}
	return nil
}

// gxTransfer: caricamenti e download senza limite di tempo complessivo
// (dataset grandi); l'interruzione arriva dal contesto.
var gxTransfer = &http.Client{}

// gxStatus: stato dell'invocazione e conteggio dei job per stato.
type gxStatus struct {
	State  string
	States map[string]int
}

var gxActive = []string{"new", "queued", "running", "waiting", "upload", "setting_metadata", "deleting"}

func (s *gxStatus) active() int {
	n := 0
	for _, k := range gxActive {
		n += s.States[k]
	}
	return n
}

func (s *gxStatus) failed() bool {
	return s.State == "failed" || s.State == "cancelled" || s.States["error"] > 0 || s.States["failed"] > 0
}

func (s *gxStatus) text() string {
	return i18n.T("eng.gx.progress", s.States["ok"], s.States["running"], s.States["queued"]+s.States["new"]+s.States["waiting"],
		s.States["error"]+s.States["failed"], s.States["paused"])
}

func (c *gxClient) waitInvocation(ctx context.Context, iid string, progress func(string)) (*gxStatus, error) {
	last := ""
	for {
		var inv struct {
			State    string `json:"state"`
			Messages []struct {
				Reason string `json:"reason"`
				Detail string `json:"details"`
			} `json:"messages"`
		}
		if err := c.do(ctx, "GET", "/api/invocations/"+iid, nil, &inv); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		var sum struct {
			States map[string]int `json:"states"`
		}
		if err := c.do(ctx, "GET", "/api/invocations/"+iid+"/jobs_summary", nil, &sum); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		st := &gxStatus{State: inv.State, States: sum.States}
		if st.States == nil {
			st.States = map[string]int{}
		}
		if msg := i18n.T("eng.gx.invocation_state", inv.State) + " · " + st.text(); msg != last {
			last = msg
			progress(msg)
		}
		if inv.State == "failed" || inv.State == "cancelled" {
			var reasons []string
			for _, m := range inv.Messages {
				reasons = append(reasons, strings.TrimSpace(m.Reason+" "+m.Detail))
			}
			if len(reasons) > 0 {
				return nil, errors.New(i18n.T("eng.gx.invocation_failed", inv.State, strings.Join(reasons, "; ")))
			}
			return st, nil
		}
		// pianificata e senza job in corso: finita (i job in pausa
		// dipendono da un job non riuscito)
		if inv.State == "scheduled" && st.active() == 0 {
			return st, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(GalaxyPoll):
		}
	}
}

func (c *gxClient) failedJobs(ctx context.Context, iid string) string {
	var jobs []struct {
		ID     string `json:"id"`
		ToolID string `json:"tool_id"`
		State  string `json:"state"`
	}
	if c.do(ctx, "GET", "/api/jobs?invocation_id="+url.QueryEscape(iid)+"&state=error", nil, &jobs) != nil {
		return "-"
	}
	var lines []string
	for i, j := range jobs {
		if i == 3 {
			lines = append(lines, "…")
			break
		}
		var full struct {
			ExitCode *int   `json:"exit_code"`
			Stderr   string `json:"tool_stderr"`
			Info     string `json:"job_messages_text"`
		}
		c.do(ctx, "GET", "/api/jobs/"+j.ID+"?full=true", nil, &full)
		code := "-"
		if full.ExitCode != nil {
			code = fmt.Sprint(*full.ExitCode)
		}
		l := fmt.Sprintf("%s (exit %s)", shortToolID(j.ToolID), code)
		if e := strings.TrimSpace(tailLines(full.Stderr, 3)); e != "" {
			l += ": " + strings.ReplaceAll(e, "\n", " · ")
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return "-"
	}
	return strings.Join(lines, "\n")
}

// saveReports: report dell'invocazione, job e RO-Crate esportato da Galaxy
// (quando il server lo consente); ogni passo è facoltativo.
func (c *gxClient) saveReports(ctx context.Context, iid, launch string, reports map[string]string) {
	var rep struct {
		Markdown string `json:"markdown"`
		Title    string `json:"title"`
	}
	if c.do(ctx, "GET", "/api/invocations/"+iid+"/report", nil, &rep) == nil && rep.Markdown != "" {
		p := filepath.Join(launch, "invocation_report.md")
		if os.WriteFile(p, []byte(rep.Markdown), 0o644) == nil {
			reports[ReportGxReport] = p
		}
	}
	var jobs []map[string]any
	if c.do(ctx, "GET", "/api/jobs?invocation_id="+url.QueryEscape(iid)+"&view=collection", nil, &jobs) == nil {
		for _, j := range jobs {
			id := str(j["id"])
			var metrics []map[string]any
			if id != "" && c.do(ctx, "GET", "/api/jobs/"+id+"/metrics", nil, &metrics) == nil {
				j["metrics"] = metrics
			}
		}
		b, _ := json.MarshalIndent(jobs, "", "  ")
		p := filepath.Join(launch, "jobs.json")
		if os.WriteFile(p, b, 0o644) == nil {
			reports[ReportGxJobs] = p
		}
	}
	var req struct {
		ID string `json:"storage_request_id"`
	}
	if c.do(ctx, "POST", "/api/invocations/"+iid+"/prepare_store_download",
		map[string]any{"model_store_format": "rocrate.zip", "include_files": false}, &req) != nil || req.ID == "" {
		return
	}
	deadline := time.Now().Add(GxCrateWait)
	for time.Now().Before(deadline) {
		var ready bool
		if c.do(ctx, "GET", "/api/short_term_storage/"+req.ID+"/ready", nil, &ready) != nil {
			return
		}
		if ready {
			p := filepath.Join(launch, "invocation-rocrate.zip")
			if c.download(ctx, "/api/short_term_storage/"+req.ID, p) == nil {
				reports[ReportGxCrate] = p
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(GalaxyPoll / 2):
		}
	}
}

// GxCrateWait: attesa massima dell'RO-Crate preparato da Galaxy.
var GxCrateWait = 2 * time.Minute

func (c *gxClient) download(ctx context.Context, path, dest string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.u+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("User-Agent", GalaxyUserAgent)
	resp, err := gxTransfer.Do(req)
	if err != nil {
		return errors.New(i18n.T("galaxy.err.connect", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return errors.New(i18n.T("galaxy.err.http", resp.StatusCode, strings.TrimSpace(string(b))))
	}
	os.MkdirAll(filepath.Dir(dest), 0o755)
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

type gxDataset struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Extension string `json:"extension"`
	State     string `json:"state"`
}

var gxNameRe = regexp.MustCompile(`[^A-Za-z0-9._+-]+`)

func gxFileName(name, ext string) string {
	name = strings.Trim(gxNameRe.ReplaceAllString(name, "_"), "_.")
	if name == "" {
		name = "dataset"
	}
	if ext != "" && ext != "auto" && !strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(ext)) {
		name += "." + ext
	}
	return name
}

func (c *gxClient) downloadDataset(ctx context.Context, id, dest string) error {
	var ds gxDataset
	if err := c.do(ctx, "GET", "/api/datasets/"+id, nil, &ds); err != nil {
		return err
	}
	if ds.State != "" && ds.State != "ok" {
		return nil // dataset non riuscito o saltato: niente da scaricare
	}
	dest = filepath.Join(filepath.Dir(dest), gxFileName(filepath.Base(dest), ds.Extension))
	return c.download(ctx, "/api/datasets/"+id+"/display?to_ext="+url.QueryEscape(ds.Extension), dest)
}

func (c *gxClient) downloadCollection(ctx context.Context, id, dir string) error {
	var hdca struct {
		Elements []gxElement `json:"elements"`
	}
	if err := c.do(ctx, "GET", "/api/dataset_collections/"+id+"?instance_type=history", nil, &hdca); err != nil {
		return err
	}
	return c.downloadElements(ctx, hdca.Elements, dir)
}

type gxElement struct {
	Identifier string `json:"element_identifier"`
	Type       string `json:"element_type"`
	Object     struct {
		ID       string      `json:"id"`
		Elements []gxElement `json:"elements"`
	} `json:"object"`
}

func (c *gxClient) downloadElements(ctx context.Context, els []gxElement, dir string) error {
	for _, e := range els {
		name := gxFileName(e.Identifier, "")
		if e.Type == "dataset_collection" {
			if err := c.downloadElements(ctx, e.Object.Elements, filepath.Join(dir, name)); err != nil {
				return err
			}
			continue
		}
		if err := c.downloadDataset(ctx, e.Object.ID, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// downloadOutputs scarica le uscite etichettate dell'invocazione o, senza
// etichette, i dataset visibili della history non caricati da PipeNode.
func (c *gxClient) downloadOutputs(ctx context.Context, iid, hid string, uploaded map[string]bool, outdir string) (int, error) {
	var inv struct {
		Outputs map[string]struct {
			ID string `json:"id"`
		} `json:"outputs"`
		Collections map[string]struct {
			ID string `json:"id"`
		} `json:"output_collections"`
	}
	if err := c.do(ctx, "GET", "/api/invocations/"+iid, nil, &inv); err != nil {
		return 0, err
	}
	if len(inv.Outputs)+len(inv.Collections) > 0 {
		for _, label := range sortedKeysAny(inv.Outputs) {
			if err := c.downloadDataset(ctx, inv.Outputs[label].ID, filepath.Join(outdir, gxFileName(label, ""))); err != nil {
				return 0, err
			}
		}
		for _, label := range sortedKeysAny(inv.Collections) {
			if err := c.downloadCollection(ctx, inv.Collections[label].ID, filepath.Join(outdir, gxFileName(label, ""))); err != nil {
				return 0, err
			}
		}
	} else {
		var items []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			HID     int    `json:"hid"`
			Type    string `json:"history_content_type"`
			Visible bool   `json:"visible"`
			Deleted bool   `json:"deleted"`
		}
		if err := c.do(ctx, "GET", "/api/histories/"+hid+"/contents?visible=true&deleted=false", nil, &items); err != nil {
			return 0, err
		}
		for _, it := range items {
			if uploaded[it.ID] || it.Deleted {
				continue
			}
			dest := filepath.Join(outdir, fmt.Sprintf("%03d_%s", it.HID, gxFileName(it.Name, "")))
			var err error
			if it.Type == "dataset_collection" {
				err = c.downloadCollection(ctx, it.ID, dest)
			} else {
				err = c.downloadDataset(ctx, it.ID, dest)
			}
			if err != nil {
				return 0, err
			}
		}
	}
	files, err := listFiles(outdir)
	return len(files), err
}

func sortedKeysAny[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------- Planemo

// runPlanemo esegue il workflow in locale con planemo run (Galaxy temporaneo,
// tool installati dal ToolShed): job.yml dagli ingressi, uscite nella
// cartella del nodo.
func (r *Runner) runPlanemo(ctx context.Context, n *Node, w *GxWorkflow, pk map[string]*Packet, params map[string]string,
	launch, outdir string, progress func(string)) (Result, map[string]*Packet) {
	bin := os.Getenv("PNS_PLANEMO")
	if bin == "" {
		bin = "planemo"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return Result{Status: StError, Message: i18n.T("eng.gx.no_planemo")}, nil
	}
	job := map[string]any{}
	indir := filepath.Join(launch, "inputs")
	os.RemoveAll(indir)
	os.MkdirAll(indir, 0o755)
	for _, in := range w.Inputs {
		switch in.Kind {
		case GxInParameter:
			if v, ok := params[in.Label]; ok && v != "" {
				job[in.Label] = gxParamValue(v, in.ParamType)
			}
		case GxInData:
			p := pk[in.Label]
			if p == nil {
				continue
			}
			path := p.File
			if path == "" || p.Off != 0 {
				path = filepath.Join(indir, gxFileName(in.Label, ""))
				b, err := p.Bytes()
				if err != nil {
					return Result{Status: StError, Message: err.Error()}, nil
				}
				os.WriteFile(path, b, 0o644)
			}
			e := map[string]any{"class": "File", "path": path}
			if len(in.Formats) == 1 {
				e["filetype"] = in.Formats[0]
			}
			job[in.Label] = e
		case GxInCollection:
			p := pk[in.Label]
			if p == nil {
				continue
			}
			files := gxFiles(p, r.p.Dir)
			if len(files) == 0 {
				return Result{Status: StError, Message: i18n.T("eng.gx.need_files", in.CollectionType)}, nil
			}
			var els []map[string]any
			for _, f := range files {
				b := filepath.Base(f)
				els = append(els, map[string]any{"class": "File", "identifier": strings.TrimSuffix(b, filepath.Ext(b)), "path": f})
			}
			job[in.Label] = map[string]any{"class": "Collection", "collection_type": "list", "elements": els}
		}
	}
	jb, _ := yaml.Marshal(job)
	jobPath := filepath.Join(launch, "job.yml")
	if err := os.WriteFile(jobPath, jb, 0o644); err != nil {
		return Result{Status: StError, Message: err.Error()}, nil
	}
	wf := filepath.Join(launch, "workflow"+map[bool]string{true: ".gxwf.yml", false: ".ga"}[w.Format2])
	os.WriteFile(wf, w.Raw, 0o644)
	progress(i18n.T("eng.gx.st_planemo"))
	cmd := exec.CommandContext(ctx, bin, "run", wf, jobPath, "--engine", "galaxy", "--output_directory", outdir,
		"--output_json", filepath.Join(launch, "outputs.json"), "--download_outputs")
	cmd.Dir = launch
	setProcGroup(cmd) // all'interruzione termina anche il Galaxy avviato da Planemo
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	err := cmd.Run()
	os.WriteFile(filepath.Join(launch, "planemo.out"), log.Bytes(), 0o644)
	res := Result{Err: previewText(tailLines(log.String(), 200)), Reports: map[string]string{}}
	if err != nil {
		res.Status = StError
		res.Message = i18n.T("eng.gx.planemo_failed", tailLines(log.String(), 12))
		return res, map[string]*Packet{"err": {Data: log.Bytes()}}
	}
	res.Status = StOK
	res.Message = i18n.T("eng.gx.planemo_done", w.Name)
	return res, map[string]*Packet{"err": {Data: log.Bytes()}}
}
