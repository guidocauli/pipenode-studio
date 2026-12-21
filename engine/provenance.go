// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Provenance e storico: ogni run completo lascia una traccia verificabile in
// .pipenode/runs/<id>/ (pipeline, versioni dei programmi, hash, output).
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxSavedOutput = 16 << 20
	maxSavedTotal  = 256 << 20
)

type NodeRecord struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Status   string            `json:"status"`
	Message  string            `json:"message,omitempty"`
	ExitCode int               `json:"exit_code"`
	Ms       float64           `json:"ms"`
	Command  string            `json:"command,omitempty"`
	Where    string            `json:"where,omitempty"`
	Tool     string            `json:"tool,omitempty"`
	Version  string            `json:"tool_version,omitempty"`
	Outputs  map[string]Digest `json:"outputs,omitempty"`
	Inputs   map[string]string `json:"inputs,omitempty"` // porta -> nodo.porta
	Frozen   bool              `json:"frozen,omitempty"`
	Cached   bool              `json:"cached,omitempty"`  // risultato riusato dalla cache, non rieseguito
	Resumed  bool              `json:"resumed,omitempty"` // ripreso da un run interrotto
	// Attempt: tentativo con cui il nodo è terminato (da 2 in poi);
	// Iterations: giri eseguiti da un nodo Ripeti.
	Attempt    int `json:"attempt,omitempty"`
	Iterations int `json:"iterations,omitempty"`
	// profilo: inizio rispetto al run, tempo di CPU, picco di memoria, core
	StartMs float64 `json:"start_ms,omitempty"`
	CPUMs   float64 `json:"cpu_ms,omitempty"`
	MaxRSS  int64   `json:"max_rss,omitempty"`
	Cores   int     `json:"cores,omitempty"`
	// Stderr: inizio dello stderr di un nodo non riuscito; Job: job del cluster o task di Nextflow
	Stderr string `json:"stderr,omitempty"`
	Job    string `json:"job,omitempty"`
	// Reports: report di un nodo nf-core salvati con il run (chiave -> file
	// relativo alla cartella del run); Outdir: cartella dei risultati.
	Reports map[string]string `json:"reports,omitempty"`
	Outdir  string            `json:"outdir,omitempty"`
}

type Digest struct {
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Saved  string `json:"saved,omitempty"` // file relativo alla cartella del run
}

type RunRecord struct {
	ID         string            `json:"id"`
	Dir        string            `json:"-"`
	Pipeline   string            `json:"pipeline"`
	File       string            `json:"file,omitempty"`
	FileSHA256 string            `json:"file_sha256"`
	Mode       string            `json:"mode"`
	Start      time.Time         `json:"start"`
	End        time.Time         `json:"end"`
	Host       string            `json:"host"`
	User       string            `json:"user"`
	OS         string            `json:"os"`
	PipeNode   string            `json:"pipenode"`           // versione del programma
	Legacy     string            `json:"datapipe,omitempty"` // versione, nei run registrati da DataPipe
	Vars       map[string]string `json:"vars,omitempty"`
	OK         bool              `json:"ok"`
	Error      string            `json:"error,omitempty"`
	Nodes      []NodeRecord      `json:"nodes"`
}

func newRunID(t time.Time) string {
	b := make([]byte, 3)
	rand.Read(b)
	return t.Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

var badVersionOut = regexp.MustCompile(`(?i)illegal option|invalid option|unrecognized option|unknown option|not recognized|usage:`)

// toolVersion prova --version e restituisce la prima riga non vuota.
func toolVersion(prog string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, flag := range []string{"--version", "-V"} {
		out, err := exec.CommandContext(ctx, prog, flag).CombinedOutput()
		if err != nil && (len(out) == 0 || badVersionOut.Match(out)) {
			continue // opzione non riconosciuta (dash: "Illegal option --")
		}
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				if len(l) > 160 {
					l = l[:160]
				}
				return l
			}
		}
	}
	return ""
}

// Record registra un'esecuzione nella cartella della pipeline. path è il file
// della pipeline (può essere vuoto per una pipeline non salvata).
func Record(p *Pipeline, path, mode, version string, start time.Time, outs map[string]*Outcome, runErr error) (*RunRecord, error) {
	if p.Settings != nil && p.Settings.NoHistory {
		return nil, nil
	}
	order, err := p.Validate()
	if err != nil {
		return nil, err
	}
	rec := &RunRecord{ID: newRunID(start), Pipeline: p.Name, File: path, Mode: mode, Start: start, End: time.Now(),
		OS: runtime.GOOS + "/" + runtime.GOARCH, PipeNode: version, Vars: map[string]string{}, OK: runErr == nil}
	if runErr != nil {
		rec.Error = runErr.Error()
	}
	rec.Host, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		rec.User = u.Username
	}
	for _, v := range p.Vars {
		if v.Secret {
			rec.Vars[v.Name] = "(segreta)"
		} else {
			rec.Vars[v.Name] = v.Value
		}
	}
	yamlBytes, err := p.Marshal()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(yamlBytes)
	rec.FileSHA256 = hex.EncodeToString(sum[:])
	dir := filepath.Join(StateDir(p.Dir), "runs", rec.ID)
	rec.Dir = dir
	if err := os.MkdirAll(filepath.Join(dir, "outputs"), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "pipeline.pipe.yaml"), yamlBytes, 0o644); err != nil {
		return nil, err
	}
	edgeTo := map[string]string{}
	for _, e := range p.Edges {
		edgeTo[e.To] = e.From
	}
	versions := map[string]string{}
	total := 0
	// Hash di tutti gli output in parallelo (sui file grandi è la parte lenta).
	hashes := map[*Packet]string{}
	{
		var pks []*Packet
		for _, oc := range outs {
			if oc == nil {
				continue
			}
			for _, pk := range oc.Outputs {
				if pk != nil {
					pks = append(pks, pk)
				}
			}
		}
		res := make([]string, len(pks))
		var wg sync.WaitGroup
		sem := make(chan struct{}, runtime.NumCPU())
		for i, pk := range pks {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, pk *Packet) {
				defer wg.Done()
				defer func() { <-sem }()
				res[i] = pk.Hash()
			}(i, pk)
		}
		wg.Wait()
		for i, pk := range pks {
			hashes[pk] = res[i]
		}
	}
	for _, n := range order {
		oc := outs[n.ID]
		nr := NodeRecord{ID: n.ID, Name: n.Name(), Type: n.Type, Frozen: n.Frozen, Inputs: map[string]string{}}
		for _, port := range n.InPorts() {
			if src, ok := edgeTo[n.ID+"."+port]; ok {
				nr.Inputs[port] = src
			}
		}
		switch n.Type {
		case TypeCommand:
			nr.Command = strings.TrimSpace(n.Program + " " + JoinArgs(n.Args))
			nr.Tool = n.Program
		case TypeScript:
			nr.Command = n.Lang + " script"
			if i, err := ResolveInterpreter(n); err == nil {
				nr.Tool = i
			}
			h := sha256.Sum256([]byte(n.Code))
			nr.Command += " sha256:" + hex.EncodeToString(h[:8])
		case TypeInput:
			switch n.Source {
			case SourceText:
			case SourceCommand:
				nr.Command = n.Program + " " + JoinArgs(n.Args)
				nr.Tool = n.Program
			case SourceStream:
				nr.Command = i18n.T("eng.prov.stream") + n.Path
			default:
				nr.Command = i18n.T("eng.prov.file") + n.Path
			}
		case TypeGalaxy:
			nr.Command = "galaxy run " + n.GxWorkflow
			if n.GxEngine == "planemo" {
				nr.Command += " (planemo)"
				nr.Tool = "planemo"
			} else {
				nr.Command += " @ " + orDefault(n.GxServer, DefaultGalaxyURL)
				nr.Tool = "galaxy"
			}
		case TypeNfCore:
			nr.Command = NfCommand(n)
			nr.Tool = "nextflow"
			if b := os.Getenv("PNS_NEXTFLOW"); b != "" {
				nr.Tool = b
			}
		case TypeSub, TypeForEach, TypeRepeat:
			nr.Command = summaryLine(n)
			// sotto-pipeline o modulo: il file e la versione usati davvero
			if n.Pipeline != "" && (n.Type == TypeSub || n.Body == "pipeline") && !strings.Contains(n.Pipeline, "{") {
				if sp, err := ResolveSub(n.Pipeline, p.Dir); err == nil {
					nr.Tool = sp
					if sub, err := Load(sp); err == nil {
						nr.Version = sub.ModVersion
					}
				}
			}
		}
		switch {
		case n.Host != "":
			nr.Where = "ssh " + n.Host
		case n.Container != "":
			nr.Where = "container " + n.Container
		}
		if nr.Tool != "" && nr.Where == "" {
			if p, err := exec.LookPath(nr.Tool); err == nil {
				if _, ok := versions[p]; !ok {
					versions[p] = toolVersion(p)
				}
				nr.Tool, nr.Version = p, versions[p]
			}
		}
		if oc != nil {
			r := oc.Result
			nr.Status, nr.Message, nr.ExitCode, nr.Ms = r.Status, r.Message, r.ExitCode, r.Duration
			nr.Cached, nr.Resumed = r.Cached, r.Resumed
			nr.Attempt, nr.Iterations = r.Attempt, r.Iterations
			nr.StartMs, nr.CPUMs, nr.MaxRSS, nr.Cores = r.Start, r.CPU, r.MaxRSS, r.Cores
			nr.Job = r.Job
			for k, src := range r.Reports {
				if k == ReportOutdir {
					nr.Outdir = src
					continue
				}
				if strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
					if nr.Reports == nil {
						nr.Reports = map[string]string{}
					}
					nr.Reports[k] = src // pagina sul server (history, invocazione)
					continue
				}
				st, err := os.Stat(src)
				if err != nil || st.IsDir() || st.Size() > maxSavedReport {
					continue
				}
				if k == ReportGxCrate {
					// RO-Crate di Galaxy: estratto come crate annidato
					sub := filepath.Join("reports", n.ID, "galaxy-crate")
					if extractCrateZip(src, filepath.Join(dir, sub)) == nil {
						if nr.Reports == nil {
							nr.Reports = map[string]string{}
						}
						nr.Reports[k] = filepath.ToSlash(sub) + "/"
						continue
					}
				}
				name := filepath.Join("reports", n.ID, k+"-"+filepath.Base(src))
				if os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755) == nil &&
					copyPacket(&Packet{File: src, Size: st.Size()}, filepath.Join(dir, name)) == nil {
					if nr.Reports == nil {
						nr.Reports = map[string]string{}
					}
					nr.Reports[k] = filepath.ToSlash(name)
				}
			}
			if r.Status == StError && r.Err != nil {
				nr.Stderr = r.Err.Text
				if len(nr.Stderr) > maxRecordStderr {
					nr.Stderr = nr.Stderr[:maxRecordStderr] + "…"
				}
			}
			if r.Status == StError || r.Status == StBlocked {
				rec.OK = false
			}
			ports := make([]string, 0, len(oc.Outputs))
			for port := range oc.Outputs {
				ports = append(ports, port)
			}
			sort.Strings(ports)
			nr.Outputs = map[string]Digest{}
			for _, port := range ports {
				pk := oc.Outputs[port]
				if pk == nil {
					continue
				}
				size := pk.Len()
				d := Digest{SHA256: hashes[pk], Size: int(size)}
				if size <= maxSavedOutput && total+int(size) <= maxSavedTotal && (size > 0 || port == "out") {
					name := filepath.Join("outputs", n.ID+"."+port)
					if pk.WriteFile(filepath.Join(dir, name)) == nil {
						d.Saved = filepath.ToSlash(name)
						total += int(size)
					}
				}
				nr.Outputs[port] = d
			}
		}
		rec.Nodes = append(rec.Nodes, nr)
	}
	b, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "run.json"), b, 0o644); err != nil {
		return nil, err
	}
	return rec, nil
}

// maxSavedReport: dimensione massima di un report nf-core salvato con il run.
const maxSavedReport = 64 << 20

// maxRecordStderr: byte di stderr conservati nello storico per un nodo non riuscito.
const maxRecordStderr = 8 << 10

func summaryLine(n *Node) string {
	if n.Type == TypeSub {
		return i18n.T("eng.prog.sub") + n.Pipeline
	}
	body := n.Program + " " + JoinArgs(n.Args)
	switch n.Body {
	case "script":
		body = n.Lang + " script"
	case "pipeline":
		body = i18n.T("eng.prog.sub") + n.Pipeline
	}
	if n.Type == TypeRepeat {
		return strings.TrimSpace(body) + " — " + RepeatSummary(n)
	}
	what := map[string]string{"files": i18n.T("eng.prov.file") + n.Glob, "blocks": i18n.T("eng.prov.block"),
		SplitSamplesheet: i18n.T("eng.prov.sample"), SplitGroups: i18n.T("eng.prov.group")}[n.Split]
	if what == "" {
		what = i18n.T("eng.prov.line")
	}
	return fmt.Sprintf(i18n.T("eng.prov.foreach"), what, strings.TrimSpace(body))
}

// ListRuns elenca le esecuzioni registrate, dalla più recente.
func ListRuns(pipelineDir string) ([]*RunRecord, error) {
	// la cartella attuale e quella di DataPipe, se ci sono entrambe
	var out []*RunRecord
	for _, sd := range stateDirs(pipelineDir) {
		base := filepath.Join(sd, "runs")
		entries, err := os.ReadDir(base)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			r, err := LoadRun(filepath.Join(base, e.Name()))
			if err == nil {
				out = append(out, r)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out, nil
}

func LoadRun(dir string) (*RunRecord, error) {
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return nil, err
	}
	var r RunRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if r.PipeNode == "" {
		r.PipeNode, r.Legacy = r.Legacy, ""
	}
	r.Dir = dir
	return &r, nil
}

// SavedOutput legge l'output salvato di un nodo in un run.
func (r *RunRecord) SavedOutput(node, port string) ([]byte, error) {
	for _, n := range r.Nodes {
		if n.ID == node {
			d, ok := n.Outputs[port]
			if !ok || d.Saved == "" {
				return nil, fmt.Errorf(i18n.T("eng.prov.not_saved"), d.Size)
			}
			return os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(d.Saved)))
		}
	}
	return nil, fmt.Errorf(i18n.T("eng.prov.no_node"), node)
}

// Verify ricalcola gli hash degli output salvati.
func (r *RunRecord) Verify() []string {
	var bad []string
	for _, n := range r.Nodes {
		for port, d := range n.Outputs {
			if d.Saved == "" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(d.Saved)))
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s.%s: %v", n.ID, port, err))
				continue
			}
			h := sha256.Sum256(b)
			if hex.EncodeToString(h[:]) != d.SHA256 {
				bad = append(bad, fmt.Sprintf(i18n.T("eng.prov.hash_diff"), n.ID, port))
			}
		}
	}
	return bad
}
