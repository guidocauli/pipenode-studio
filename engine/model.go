// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Modello dei dati: pipeline, nodi, archi, variabili.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Tipi di nodo.
const (
	TypeInput     = "input"
	TypeCommand   = "command"
	TypeScript    = "script"
	TypeCondition = "condition"
	TypeMerge     = "merge"
	TypeOutput    = "output"
	TypeForEach   = "foreach"
	TypeSub       = "subpipeline"
	TypeLogic     = "logic"
	TypeRepeat    = "repeat"
	TypeNfCore    = "nfcore"
	TypeGalaxy    = "galaxy"
)

// Verifica della condizione di un nodo Ripeti.
const (
	CheckAfter  = "after"  // ripeti fino a quando: il corpo gira almeno una volta
	CheckBefore = "before" // ripeti mentre: la condizione si verifica prima di ogni giro
)

// TestConverged: la condizione "dati invariati", solo per i nodi Ripeti.
const TestConverged = "converged"

// DefaultMaxIter è il numero massimo di giri di un nodo Ripeti senza max_iter.
const DefaultMaxIter = 10

// Sorgenti di un nodo Input.
const (
	SourceFile    = "file"
	SourceText    = "text"
	SourceCommand = "command" // output di un comando con opzioni
	SourceStream  = "stream"  // device a caratteri o FIFO
)

// Operazioni delle porte logiche.
const (
	LogicUnion     = "union"     // OR: i record di tutti gli ingressi
	LogicIntersect = "intersect" // AND: i record del primo presenti in tutti
	LogicDiff      = "diff"      // primo meno gli altri
	LogicXor       = "xor"       // presenti in un solo ingresso
	LogicAtLeast   = "atleast"   // presenti in almeno K ingressi
)

// Flag dei nodi.
const (
	FlagEffects          = "effects"
	FlagNondeterministic = "nondeterministic"
	FlagFullInput        = "full_input"
)

type Pipeline struct {
	Version int    `yaml:"pipenode" json:"pipenode"`
	Name    string `yaml:"name" json:"name"`
	// Versione (semver) e descrizione della pipeline, per l'uso come modulo.
	ModVersion  string    `yaml:"version,omitempty" json:"version,omitempty"`
	Description string    `yaml:"description,omitempty" json:"description,omitempty"`
	Settings    *Settings `yaml:"settings,omitempty" json:"settings,omitempty"`
	Vars        []Var     `yaml:"vars,omitempty" json:"vars"`
	Nodes       []*Node   `yaml:"nodes" json:"nodes"`
	Edges       []Edge    `yaml:"edges" json:"edges"`
	// Groups: gruppi di nodi, solo grafici (esecuzione ed esportazioni li ignorano).
	Groups []*Group `yaml:"groups,omitempty" json:"groups,omitempty"`
	// Dir è la cartella di riferimento ({dir}, percorsi relativi). Non salvata.
	Dir string `yaml:"-" json:"dir"`
}

type Settings struct {
	SampleLines int     `yaml:"sample_lines,omitempty" json:"sample_lines,omitempty"`
	SampleKB    int     `yaml:"sample_kb,omitempty" json:"sample_kb,omitempty"`
	Timeout     float64 `yaml:"preview_timeout,omitempty" json:"preview_timeout,omitempty"`
	// Sandbox: "" (nessuna), "preview" (solo anteprima live) o "always" (anche run completo).
	Sandbox string `yaml:"sandbox,omitempty" json:"sandbox,omitempty"`
	// MaxCPUs: core usabili dalla pipeline (0 = tutti).
	MaxCPUs int `yaml:"max_cpus,omitempty" json:"max_cpus,omitempty"`
	// MaxMemory: memoria (MB) che i nodi possono prenotare insieme (0 = 90% della macchina).
	MaxMemory int `yaml:"max_memory,omitempty" json:"max_memory,omitempty"`
	// MaxQueued: job del cluster in coda o in esecuzione insieme (0 = 1000).
	// SubmitRate: sottomissioni al secondo (0 = 10).
	MaxQueued  int     `yaml:"max_queued,omitempty" json:"max_queued,omitempty"`
	SubmitRate float64 `yaml:"submit_rate,omitempty" json:"submit_rate,omitempty"`
	// Stream: nel run completo le catene lineari di comandi girano come una pipe di sistema.
	Stream bool `yaml:"stream,omitempty" json:"stream,omitempty"`
	// Provenance: registra ogni run completo in .pipenode/runs (default attivo).
	NoHistory bool `yaml:"no_history,omitempty" json:"no_history,omitempty"`
	// NoCheckpoint: il run completo non salva i risultati per la ripresa.
	NoCheckpoint bool `yaml:"no_checkpoint,omitempty" json:"no_checkpoint,omitempty"`
	// Cluster: nel run completo i nodi Comando, Script e Per ogni diventano job
	// di "slurm" o "htcondor" ("" = esecuzione locale). ClusterArgs: opzioni di
	// sbatch o righe aggiunte al file di submit di HTCondor. ClusterDir: cartella
	// dei job, su un filesystem condiviso (default <dir>/.pipenode/cluster).
	Cluster     string   `yaml:"cluster,omitempty" json:"cluster,omitempty"`
	ClusterArgs []string `yaml:"cluster_args,omitempty" json:"cluster_args,omitempty"`
	ClusterDir  string   `yaml:"cluster_dir,omitempty" json:"cluster_dir,omitempty"`
	// Executor: motore del run completo, "" (PipeNode Studio) o "nextflow"
	// (export in stile nf-core eseguito con nextflow run -resume; il profilo è
	// quello di Cluster). NextflowArgs: opzioni aggiunte a nextflow run.
	Executor     string   `yaml:"executor,omitempty" json:"executor,omitempty"`
	NextflowArgs []string `yaml:"nextflow_args,omitempty" json:"nextflow_args,omitempty"`
	// RunAs: utente di default dei programmi (vuoto: chi avvia PipeNode
	// Studio) e metodi per ottenerlo.
	RunAs *RunAs `yaml:"run_as,omitempty" json:"run_as,omitempty"`
}

type Var struct {
	Name  string   `yaml:"name" json:"name"`
	Value string   `yaml:"value" json:"value"`
	Min   *float64 `yaml:"min,omitempty" json:"min,omitempty"`
	Max   *float64 `yaml:"max,omitempty" json:"max,omitempty"`
	Step  *float64 `yaml:"step,omitempty" json:"step,omitempty"`
	// Secret: il valore non si salva nel file; si legge dal portachiavi di sistema
	// o dalla variabile d'ambiente PNS_SECRET_<NOME>.
	Secret bool `yaml:"secret,omitempty" json:"secret,omitempty"`
	// Parametro tipizzato (vedi params.go): string (default), int, float, bool,
	// choice, file, dir. Desc e Required valgono per chi usa la pipeline come
	// sotto-pipeline o modulo.
	Type     string   `yaml:"type,omitempty" json:"type,omitempty"`
	Choices  []string `yaml:"choices,omitempty" json:"choices,omitempty"`
	Desc     string   `yaml:"desc,omitempty" json:"desc,omitempty"`
	Required bool     `yaml:"required,omitempty" json:"required,omitempty"`
}

type Node struct {
	ID    string     `yaml:"id" json:"id"`
	Type  string     `yaml:"type" json:"type"`
	Label string     `yaml:"label,omitempty" json:"label,omitempty"`
	Pos   [2]float64 `yaml:"pos,flow" json:"pos"`

	// input
	Source string `yaml:"source,omitempty" json:"source,omitempty"` // file | text | command | stream
	Path   string `yaml:"path,omitempty" json:"path,omitempty"`
	Text   string `yaml:"text,omitempty" json:"text,omitempty"`
	// limiti della lettura di un comando o di uno stream (0 = nessuno)
	LimitLines   int     `yaml:"limit_lines,omitempty" json:"limit_lines,omitempty"`
	LimitBytes   int64   `yaml:"limit_bytes,omitempty" json:"limit_bytes,omitempty"`
	LimitSeconds float64 `yaml:"limit_seconds,omitempty" json:"limit_seconds,omitempty"`

	// command / script / condition(command)
	Program     string            `yaml:"program,omitempty" json:"program,omitempty"`
	Args        []string          `yaml:"args,omitempty,flow" json:"args,omitempty"`
	Input       string            `yaml:"input,omitempty" json:"input,omitempty"`   // stdin | file | none
	Output      string            `yaml:"output,omitempty" json:"output,omitempty"` // stdout | file
	OkCodes     []int             `yaml:"ok_codes,omitempty,flow" json:"ok_codes,omitempty"`
	Inputs      int               `yaml:"inputs,omitempty" json:"inputs,omitempty"`
	Timeout     float64           `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Env         map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Flags       []string          `yaml:"flags,omitempty,flow" json:"flags,omitempty"`
	CRLFToLF    bool              `yaml:"crlf_to_lf,omitempty" json:"crlf_to_lf,omitempty"`
	Lang        string            `yaml:"lang,omitempty" json:"lang,omitempty"`
	Interpreter string            `yaml:"interpreter,omitempty" json:"interpreter,omitempty"`
	Code        string            `yaml:"code,omitempty" json:"code,omitempty"`

	// condition
	Test    string `yaml:"test,omitempty" json:"test,omitempty"` // regex | exitcode | lines | empty | command
	Pattern string `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	Op      string `yaml:"op,omitempty" json:"op,omitempty"`
	Value   string `yaml:"value,omitempty" json:"value,omitempty"`

	// merge
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"` // first | concat | lines
	// JoinSep: separatore tra i rami nell'unione riga per riga (sequenze
	// \t, \n e \\ ammesse; vuoto = tabulazione).
	JoinSep string `yaml:"join_sep,omitempty" json:"join_sep,omitempty"`

	// NoHeader: nella vista a tabella e nell'esportazione la prima riga è un
	// dato, non l'intestazione delle colonne (solo visualizzazione).
	NoHeader bool `yaml:"no_header,omitempty" json:"no_header,omitempty"`

	// logic: operazione e chiave di confronto dei record (righe)
	LogicOp    string `yaml:"logic_op,omitempty" json:"logic_op,omitempty"`     // union | intersect | diff | xor | atleast
	Key        string `yaml:"key,omitempty" json:"key,omitempty"`               // line | fields | regex
	KeyFields  string `yaml:"key_fields,omitempty" json:"key_fields,omitempty"` // es. "1,3" o "2-4"
	KeySep     string `yaml:"key_sep,omitempty" json:"key_sep,omitempty"`       // "" = spazi e tabulazioni
	KeyRegex   string `yaml:"key_regex,omitempty" json:"key_regex,omitempty"`   // ERE POSIX: la chiave è la parte trovata
	IgnoreCase bool   `yaml:"ignore_case,omitempty" json:"ignore_case,omitempty"`
	TrimSpace  bool   `yaml:"trim,omitempty" json:"trim,omitempty"`
	KeepDups   bool   `yaml:"keep_dups,omitempty" json:"keep_dups,omitempty"`
	MinCount   int    `yaml:"min_count,omitempty" json:"min_count,omitempty"` // atleast

	// foreach: Split = lines | blocks | files (Glob); Body = command | script | pipeline
	Split   string `yaml:"split,omitempty" json:"split,omitempty"`
	Glob    string `yaml:"glob,omitempty" json:"glob,omitempty"`
	Body    string `yaml:"body,omitempty" json:"body,omitempty"`
	Workers int    `yaml:"workers,omitempty" json:"workers,omitempty"`
	// Batch: elementi eseguiti in sequenza in un solo job del cluster (0 o 1 = uno per job)
	Batch int `yaml:"batch,omitempty" json:"batch,omitempty"`
	// Array: sul cluster gli elementi (o i lotti) partono come un solo job array
	// (Slurm --array, HTCondor queue N) invece che come job separati.
	Array bool `yaml:"array,omitempty" json:"array,omitempty"`

	// nfcore: pipeline Nextflow da eseguire (nf-core/<nome>, URL di un
	// repository o cartella locale), revisione (tag, ramo o commit), parametri
	// (--nome valore, come testo; il tipo viene da nextflow_schema.json),
	// profili (-profile) e uso della copia scaricata per l'esecuzione offline.
	NfPipeline string            `yaml:"nf_pipeline,omitempty" json:"nf_pipeline,omitempty"`
	NfRevision string            `yaml:"nf_revision,omitempty" json:"nf_revision,omitempty"`
	NfParams   map[string]string `yaml:"nf_params,omitempty" json:"nf_params,omitempty"`
	NfProfile  string            `yaml:"nf_profile,omitempty" json:"nf_profile,omitempty"`
	NfOffline  bool              `yaml:"nf_offline,omitempty" json:"nf_offline,omitempty"`

	// galaxy: workflow Galaxy (.ga o gxformat2) da eseguire su un server
	// (gx_server, default usegalaxy.it) o in locale con Planemo
	// (gx_engine: planemo). gx_inputs: etichette degli ingressi dati del
	// workflow, nell'ordine delle porte in, in2…; gx_params: valori degli
	// ingressi parametro (etichetta -> valore); gx_history: nome della history.
	GxWorkflow string            `yaml:"gx_workflow,omitempty" json:"gx_workflow,omitempty"`
	GxServer   string            `yaml:"gx_server,omitempty" json:"gx_server,omitempty"`
	GxEngine   string            `yaml:"gx_engine,omitempty" json:"gx_engine,omitempty"`
	GxInputs   []string          `yaml:"gx_inputs,omitempty,flow" json:"gx_inputs,omitempty"`
	GxParams   map[string]string `yaml:"gx_params,omitempty" json:"gx_params,omitempty"`
	GxHistory  string            `yaml:"gx_history,omitempty" json:"gx_history,omitempty"`
	// gx_formats: tipo di dato Galaxy con cui caricare ciascun ingresso
	// (etichetta -> datatype); senza, il tipo atteso o quello riconosciuto.
	GxFormats map[string]string `yaml:"gx_formats,omitempty" json:"gx_formats,omitempty"`

	// subpipeline (e foreach con Body = pipeline)
	Pipeline   string            `yaml:"pipeline,omitempty" json:"pipeline,omitempty"`
	OutputNode string            `yaml:"output_node,omitempty" json:"output_node,omitempty"`
	SetVars    map[string]string `yaml:"set_vars,omitempty" json:"set_vars,omitempty"`

	// esecuzione remota (SSH) o in container
	Host         string `yaml:"host,omitempty" json:"host,omitempty"`
	SSHCommand   string `yaml:"ssh_command,omitempty" json:"ssh_command,omitempty"`
	Container    string `yaml:"container,omitempty" json:"container,omitempty"`
	Runtime      string `yaml:"runtime,omitempty" json:"runtime,omitempty"`
	ContainerNet bool   `yaml:"container_network,omitempty" json:"container_network,omitempty"`

	// core multipli: CPUs = core usati dal programma ({cpus} negli argomenti);
	// Parallel = parti in cui dividere l'input riga per riga (-1 = tutti i core);
	// Reduce = comando che ricompone le parti (se vuoto: concatenazione in ordine).
	CPUs     int    `yaml:"cpus,omitempty" json:"cpus,omitempty"`
	Parallel int    `yaml:"parallel,omitempty" json:"parallel,omitempty"`
	Reduce   string `yaml:"reduce,omitempty" json:"reduce,omitempty"`
	// MemLimit: memoria massima (MB) dei processi del nodo; oltre, il nodo
	// viene fermato con un errore (0 = nessun limite).
	MemLimit int `yaml:"mem_limit,omitempty" json:"mem_limit,omitempty"`
	// Conda: file .yml dell'ambiente conda in cui gira il nodo (lockfile accanto).
	Conda string `yaml:"conda,omitempty" json:"conda,omitempty"`
	// Local: con un cluster configurato il nodo gira comunque su questa macchina.
	Local bool `yaml:"local,omitempty" json:"local,omitempty"`
	// RunAs: utente con cui eseguire il programma (vuoto: quello del progetto)
	// e metodi per ottenerlo; "root" = privilegi elevati.
	RunAs *RunAs `yaml:"run_as,omitempty" json:"run_as,omitempty"`

	// Tentativi (Comando, Script, Per ogni, Ripeti; solo nel run completo):
	// Retries = tentativi aggiuntivi dopo un errore; RetryCodes = codici di
	// uscita che fanno ripetere (vuoto = qualsiasi errore; il superamento del
	// limite di memoria o del timeout fa sempre ripetere); RetryFactor = fattore
	// che moltiplica limite di memoria e timeout a ogni nuovo tentativo.
	Retries     int     `yaml:"retries,omitempty" json:"retries,omitempty"`
	RetryCodes  []int   `yaml:"retry_codes,omitempty,flow" json:"retry_codes,omitempty"`
	RetryFactor float64 `yaml:"retry_factor,omitempty" json:"retry_factor,omitempty"`

	// repeat: il corpo (Body, come per Per ogni) si ripete sui dati, che a ogni
	// giro diventano l'output del giro precedente. Check = after (ripeti
	// fino a quando la condizione è vera) | before (mentre la condizione è vera);
	// la condizione usa Test, Pattern, Op, Value, oppure TestProgram e
	// TestArgs (test "command"), o "converged" (dati invariati); Negate la
	// inverte. MaxIter limita i giri; con MaxFail il raggiungimento del limite
	// è un errore.
	Check       string   `yaml:"check,omitempty" json:"check,omitempty"`
	Negate      bool     `yaml:"negate,omitempty" json:"negate,omitempty"`
	TestProgram string   `yaml:"test_program,omitempty" json:"test_program,omitempty"`
	TestArgs    []string `yaml:"test_args,omitempty,flow" json:"test_args,omitempty"`
	MaxIter     int      `yaml:"max_iter,omitempty" json:"max_iter,omitempty"`
	MaxFail     bool     `yaml:"max_fail,omitempty" json:"max_fail,omitempty"`

	// Frozen: l'output resta quello congelato in FrozenData, senza rieseguire il nodo.
	Frozen     bool   `yaml:"frozen,omitempty" json:"frozen,omitempty"`
	FrozenFile string `yaml:"frozen_file,omitempty" json:"frozen_file,omitempty"`
}

// Edge collega "nodo.porta" -> "nodo.porta". In YAML si scrive [da, a].
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (e Edge) MarshalYAML() (interface{}, error) {
	n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	n.Content = []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: e.From},
		{Kind: yaml.ScalarNode, Value: e.To},
	}
	return n, nil
}

func (e *Edge) UnmarshalYAML(v *yaml.Node) error {
	switch v.Kind {
	case yaml.SequenceNode:
		var s []string
		if err := v.Decode(&s); err != nil {
			return err
		}
		if len(s) != 2 {
			return fmt.Errorf(i18n.T("eng.model.edge_pair"), v.Line)
		}
		e.From, e.To = s[0], s[1]
	case yaml.MappingNode:
		var m struct{ From, To string }
		if err := v.Decode(&m); err != nil {
			return err
		}
		e.From, e.To = m.From, m.To
	default:
		return fmt.Errorf(i18n.T("eng.model.edge_bad"), v.Line)
	}
	return nil
}

func (n *Node) HasFlag(f string) bool {
	for _, x := range n.Flags {
		if x == f {
			return true
		}
	}
	return false
}

// HasEffects: il nodo non va eseguito nell'anteprima live.
func (n *Node) HasEffects() bool {
	return n.Type == TypeOutput || n.HasFlag(FlagEffects)
}

func (n *Node) NumInputs() int {
	switch n.Type {
	case TypeCommand, TypeScript:
		if n.Inputs < 1 {
			return 1
		}
		return n.Inputs
	case TypeRepeat:
		// ingressi costanti (in2, in3…) solo per un corpo comando o script
		if n.Inputs < 1 || n.Body == "pipeline" {
			return 1
		}
		return n.Inputs
	case TypeMerge, TypeLogic:
		if n.Inputs < 2 {
			return 2
		}
		return n.Inputs
	case TypeCondition, TypeOutput, TypeForEach, TypeSub, TypeNfCore:
		return 1
	case TypeGalaxy:
		return len(n.GxInputs)
	}
	return 0
}

// InPorts restituisce i nomi delle porte di ingresso.
func (n *Node) InPorts() []string {
	k := n.NumInputs()
	out := make([]string, 0, k)
	for i := 1; i <= k; i++ {
		switch {
		case n.Type == TypeMerge || n.Type == TypeLogic:
			out = append(out, fmt.Sprintf("in%d", i))
		case i == 1:
			out = append(out, "in")
		default:
			out = append(out, fmt.Sprintf("in%d", i))
		}
	}
	return out
}

// OutPorts restituisce i nomi delle porte di uscita.
func (n *Node) OutPorts() []string {
	switch n.Type {
	case TypeInput, TypeMerge, TypeLogic:
		return []string{"out"}
	case TypeCommand, TypeScript, TypeForEach, TypeSub, TypeRepeat, TypeNfCore, TypeGalaxy:
		return []string{"out", "err"}
	case TypeCondition:
		return []string{"true", "false"}
	}
	return nil
}

func (n *Node) okCode(c int) bool {
	if len(n.OkCodes) == 0 {
		return c == 0
	}
	for _, x := range n.OkCodes {
		if x == c {
			return true
		}
	}
	return false
}

// HasBody: il nodo esegue un corpo (comando, script o sotto-pipeline) più volte.
func (n *Node) HasBody() bool { return n.Type == TypeForEach || n.Type == TypeRepeat }

// BodyIsPipeline: il corpo è una sotto-pipeline.
func (n *Node) BodyIsPipeline() bool { return n.HasBody() && n.Body == "pipeline" }

// BodyIsScript: il corpo è uno script (nodo Script o corpo script).
func (n *Node) BodyIsScript() bool {
	return n.Type == TypeScript || (n.HasBody() && n.Body == "script")
}

// CanRetry: il nodo ammette i tentativi ripetuti.
func (n *Node) CanRetry() bool {
	switch n.Type {
	case TypeCommand, TypeScript, TypeForEach, TypeRepeat, TypeNfCore, TypeGalaxy:
		return true
	}
	return false
}

// MaxIterations è il numero massimo di giri di un nodo Ripeti.
func (n *Node) MaxIterations() int {
	if n.MaxIter > 0 {
		return n.MaxIter
	}
	return DefaultMaxIter
}

func (n *Node) Name() string {
	if n.Label != "" {
		return n.Label
	}
	return n.ID
}

func splitRef(r string) (node, port string) {
	i := strings.LastIndex(r, ".")
	if i < 0 {
		return r, ""
	}
	return r[:i], r[i+1:]
}

func (p *Pipeline) NodeByID(id string) *Node {
	for _, n := range p.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var validVar = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate controlla struttura, porte e cicli; restituisce l'ordine topologico.
func (p *Pipeline) Validate() ([]*Node, error) {
	seen := map[string]bool{}
	for _, n := range p.Nodes {
		if !validID.MatchString(n.ID) {
			return nil, fmt.Errorf(i18n.T("eng.model.bad_id"), n.ID)
		}
		if seen[n.ID] {
			return nil, fmt.Errorf(i18n.T("eng.model.dup_id"), n.ID)
		}
		seen[n.ID] = true
		switch n.Type {
		case TypeInput, TypeCommand, TypeScript, TypeCondition, TypeMerge, TypeOutput, TypeSub:
		case TypeForEach:
			if err := n.checkForEach(); err != nil {
				return nil, fmt.Errorf("%s: %w", n.Name(), err)
			}
		case TypeLogic:
			if err := n.checkLogic(); err != nil {
				return nil, fmt.Errorf("%s: %w", n.Name(), err)
			}
		case TypeRepeat:
			if err := n.checkRepeat(); err != nil {
				return nil, fmt.Errorf("%s: %w", n.Name(), err)
			}
		case TypeGalaxy:
			if strings.TrimSpace(n.GxWorkflow) == "" {
				return nil, fmt.Errorf("%s: %s", n.Name(), i18n.T("eng.gx.no_workflow"))
			}
			if n.GxEngine != "" && n.GxEngine != "planemo" {
				return nil, fmt.Errorf(i18n.T("eng.gx.bad_engine"), n.Name(), n.GxEngine)
			}
			seen := map[string]bool{}
			for _, l := range n.GxInputs {
				if l == "" || seen[l] {
					return nil, fmt.Errorf(i18n.T("eng.gx.bad_inputs"), n.Name())
				}
				seen[l] = true
			}
		case TypeNfCore:
			if strings.TrimSpace(n.NfPipeline) == "" {
				return nil, fmt.Errorf("%s: %s", n.Name(), i18n.T("eng.nfcore.no_pipeline"))
			}
			for k := range n.NfParams {
				if !nfParamRe.MatchString(k) {
					return nil, fmt.Errorf(i18n.T("eng.nfcore.bad_param_name"), n.Name(), k)
				}
			}
		default:
			return nil, fmt.Errorf(i18n.T("eng.model.bad_type"), n.ID, n.Type)
		}
		if n.Retries < 0 || n.Retries > MaxRetries || n.RetryFactor < 0 || n.RetryFactor > 100 {
			return nil, fmt.Errorf(i18n.T("eng.retry.bad"), n.Name(), MaxRetries)
		}
		if n.Type == TypeInput {
			switch n.Source {
			case "", SourceFile, SourceText, SourceCommand, SourceStream:
			default:
				return nil, fmt.Errorf(i18n.T("eng.model.bad_source"), n.Name(), n.Source)
			}
		}
	}
	for _, v := range p.Vars {
		if !validVar.MatchString(v.Name) {
			return nil, fmt.Errorf(i18n.T("eng.model.bad_var"), v.Name)
		}
	}
	if err := p.checkVarDefs(); err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, e := range p.Edges {
		fn, fp := splitRef(e.From)
		tn, tp := splitRef(e.To)
		a, b := p.NodeByID(fn), p.NodeByID(tn)
		if a == nil || b == nil {
			return nil, fmt.Errorf(i18n.T("eng.model.edge_node"), e.From, e.To)
		}
		if !contains(a.OutPorts(), fp) {
			return nil, fmt.Errorf(i18n.T("eng.model.edge_out"), e.From, e.To, fp)
		}
		if !contains(b.InPorts(), tp) {
			return nil, fmt.Errorf(i18n.T("eng.model.edge_in"), e.From, e.To, tp)
		}
		if taken[e.To] {
			return nil, fmt.Errorf(i18n.T("eng.model.port_multi"), e.To)
		}
		taken[e.To] = true
	}
	return p.topo()
}

func (p *Pipeline) topo() ([]*Node, error) {
	indeg := map[string]int{}
	succ := map[string][]string{}
	for _, n := range p.Nodes {
		indeg[n.ID] = 0
	}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		succ[fn] = append(succ[fn], tn)
		indeg[tn]++
	}
	var queue []string
	for _, n := range p.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	var order []*Node
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, p.NodeByID(id))
		for _, s := range succ[id] {
			indeg[s]--
			if indeg[s] == 0 {
				queue = append(queue, s)
			}
		}
	}
	if len(order) != len(p.Nodes) {
		var cyc []string
		for id, d := range indeg {
			if d > 0 {
				cyc = append(cyc, id)
			}
		}
		sort.Strings(cyc)
		return nil, fmt.Errorf(i18n.T("eng.model.cycle"), strings.Join(cyc, ", "))
	}
	return order, nil
}

// Load legge un file .pipe.yaml.
func Load(path string) (*Pipeline, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		p.Dir = filepath.Dir(abs)
	}
	return p, nil
}

func Parse(b []byte) (*Pipeline, error) {
	var p Pipeline
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) > 0 {
		// prima la versione e le migrazioni, poi la lettura dei campi
		root := doc.Content[0]
		if _, err := migrate(root); err != nil {
			return nil, err
		}
		if err := root.Decode(&p); err != nil {
			return nil, err
		}
	}
	for i, n := range p.Nodes {
		if n == nil { // "- " senza contenuto nell'elenco dei nodi
			return nil, fmt.Errorf(i18n.T("eng.model.empty_node"), i+1)
		}
	}
	p.Version = FormatVersion // in memoria una pipeline è sempre alla versione attuale
	p.CleanGroups()
	return &p, nil
}

// Marshal produce lo YAML della pipeline.
func (p *Pipeline) Marshal() ([]byte, error) {
	p.CleanGroups()
	cp := *p
	cp.Version = RequiredFormat(p) // la versione più bassa che descrive la pipeline
	// I valori delle variabili segrete non finiscono mai nel file.
	cp.Vars = append([]Var(nil), p.Vars...)
	for i := range cp.Vars {
		if cp.Vars[i].Secret {
			cp.Vars[i].Value = ""
		}
	}
	var root yaml.Node
	if err := root.Encode(&cp); err != nil {
		return nil, err
	}
	safeScalars(&root)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}

// safeScalars scrive tra virgolette doppie le stringhe su più righe che lo
// stile a blocco di YAML non conserverebbe esattamente (spazi o righe vuote
// all'inizio, a capo \r, spazi a fine riga): un testo incollato che inizia
// con una riga vuota, per esempio, la perderebbe a ogni salvataggio.
func safeScalars(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && strings.ContainsAny(n.Value, "\n\r") {
		v := n.Value
		risky := strings.HasPrefix(v, "\n") || strings.HasPrefix(v, " ") || strings.HasPrefix(v, "\t") ||
			strings.Contains(v, "\r") || strings.Contains(v, " \n") || strings.Contains(v, "\t\n") ||
			strings.HasSuffix(v, " ") || strings.HasSuffix(v, "\t")
		if risky {
			n.Style = yaml.DoubleQuotedStyle
		}
	}
	for _, c := range n.Content {
		safeScalars(c)
	}
}

func (p *Pipeline) Save(path string) error {
	b, err := p.Marshal()
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Programs elenca i programmi e gli interpreti che la pipeline eseguirà.
func (p *Pipeline) Programs() []string {
	set := map[string]bool{}
	for _, n := range p.Nodes {
		switch n.Type {
		case TypeInput:
			if n.Source == SourceCommand {
				set[n.Program] = true
			}
		case TypeCommand:
			set[n.Program] = true
			if n.Host != "" {
				set["ssh → "+n.Host] = true
			}
			if n.Container != "" {
				set["container "+n.Container] = true
			}
		case TypeScript:
			if n.Interpreter != "" {
				set[n.Interpreter] = true
			} else {
				set[n.Lang+i18n.T("eng.prog.interp")] = true
			}
		case TypeCondition:
			if n.Test == "command" {
				set[n.Program] = true
			}
		case TypeForEach, TypeRepeat:
			if n.Type == TypeRepeat && n.Test == "command" {
				set[n.TestProgram] = true
			}
			switch n.Body {
			case "script":
				if n.Interpreter != "" {
					set[n.Interpreter] = true
				} else {
					set[n.Lang+i18n.T("eng.prog.interp")] = true
				}
			case "pipeline":
				set[i18n.T("eng.prog.sub")+n.Pipeline] = true
			default:
				set[n.Program] = true
			}
		case TypeSub:
			set[i18n.T("eng.prog.sub")+n.Pipeline] = true
		}
		if as := p.RunAsLabel(n); as != "" {
			// il cambio di utente si segnala in evidenza nella richiesta di fiducia
			set[fmt.Sprintf(i18n.T("eng.prog.runas"), n.Name(), as)] = true
		}
	}
	var out []string
	for k := range set {
		if strings.TrimSpace(k) != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (p *Pipeline) sampleLines() int {
	if p.Settings != nil && p.Settings.SampleLines > 0 {
		return p.Settings.SampleLines
	}
	return 1000
}

func (p *Pipeline) sampleBytes() int {
	if p.Settings != nil && p.Settings.SampleKB > 0 {
		return p.Settings.SampleKB * 1024
	}
	return 1024 * 1024
}

func (p *Pipeline) previewTimeout() float64 {
	if p.Settings != nil && p.Settings.Timeout > 0 {
		return p.Settings.Timeout
	}
	return 10
}
