// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Versioni del formato .pipe.yaml e migrazioni.
//
// Il campo "pipenode" di un file è la versione del formato. Un file si salva
// con la versione più bassa che descrive tutto quello che contiene: una
// pipeline che non usa funzioni nuove resta leggibile dalle versioni di
// PipeNode Studio precedenti, mentre una che le usa dichiara la versione nuova, e
// un PipeNode Studio più vecchio la rifiuta con un messaggio chiaro invece di
// ignorare in silenzio i campi che non conosce.
//
// Un file di una versione precedente si porta alla versione attuale
// applicando in ordine le migrazioni registrate, sull'albero YAML, prima di
// leggerlo.
//
//	1  PipeNode Studio 2026.12.0–2026.12.4
//	2  parametri tipizzati, moduli e versioni (version, description, type,
//	   choices, desc, required, module:…, vincoli @), ambienti conda (conda),
//	   limite di memoria (mem_limit), cluster (cluster, cluster_args,
//	   cluster_dir, local), no_checkpoint. Solo campi nuovi: un file 1 è già
//	   un file 2 valido.
//	3  nodo Ripeti (repeat: check, negate, test_program, test_args, max_iter,
//	   max_fail) e tentativi (retries, retry_codes, retry_factor). Solo
//	   campi nuovi.
//	4  Per ogni su samplesheet e gruppi (split: samplesheet | groups, con la
//	   chiave key, key_fields, key_sep, key_regex), lotti (batch), motore
//	   del run completo (executor, nextflow_args). Solo campi o valori nuovi.
//	5  Esegui come (run_as: user, linux, macos, windows) nei nodi e nelle
//	   impostazioni. Solo campi nuovi: una versione precedente eseguirebbe i
//	   programmi con l'utente sbagliato.
//	6  Unione riga per riga (mode: lines, join_sep). Solo valori e campi
//	   nuovi: una versione precedente prenderebbe solo il primo ramo.
//	7  Nodo nf-core (type: nfcore: nf_pipeline, nf_revision, nf_params,
//	   nf_profile, nf_offline), job array (array), limiti di scheduling
//	   (max_memory, max_queued, submit_rate). Tipo e campi nuovi: una
//	   versione precedente non saprebbe eseguire il nodo o ignorerebbe i
//	   limiti delle risorse.
//	8  Nodo Galaxy (type: galaxy: gx_workflow, gx_server, gx_engine,
//	   gx_inputs, gx_params, gx_history). Tipo nuovo.
//
// I gruppi di nodi (groups: id, name, desc, color, nodes, collapsed) sono
// solo grafici e non cambiano la versione: una versione precedente li
// segnala come campo sconosciuto ed esegue la pipeline nello stesso modo.
package engine

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
	"gopkg.in/yaml.v3"
)

// FormatVersion è la versione più recente del formato che PipeNode Studio legge e scrive.
const FormatVersion = 8

// migration porta l'albero YAML di un file dalla versione from a from+1.
type migration struct {
	from int
	desc string
	run  func(root *yaml.Node) error
}

// migrations: in ordine di versione. La 1→2 non cambia la struttura.
var migrations = []migration{
	{from: 1, desc: "parametri tipizzati, moduli, conda, cluster: solo campi nuovi", run: func(*yaml.Node) error { return nil }},
	{from: 2, desc: "nodo Ripeti e tentativi: solo campi nuovi", run: func(*yaml.Node) error { return nil }},
	{from: 3, desc: "samplesheet, gruppi, lotti, motore Nextflow: solo campi e valori nuovi", run: func(*yaml.Node) error { return nil }},
	{from: 4, desc: "Esegui come: solo campi nuovi", run: func(*yaml.Node) error { return nil }},
	{from: 5, desc: "Unione riga per riga: solo valori e campi nuovi", run: func(*yaml.Node) error { return nil }},
}

// mapGet restituisce il valore di una chiave di un nodo mappa YAML.
func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// legacyKey porta al nome attuale il campo della versione scritto da
// DataPipe ("datapipe: 2" diventa "pipenode: 2").
func legacyKey(root *yaml.Node) {
	if root == nil || root.Kind != yaml.MappingNode || mapGet(root, CommandName) != nil {
		return
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == legacyName {
			root.Content[i].Value = CommandName
			return
		}
	}
}

// fileVersion legge la versione del formato dall'albero (0 se manca).
func fileVersion(root *yaml.Node) (int, error) {
	legacyKey(root)
	v := mapGet(root, "pipenode")
	if v == nil || v.Value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v.Value))
	if err != nil || n < 0 {
		return 0, fmt.Errorf(i18n.T("eng.format.bad_version"), v.Value)
	}
	return n, nil
}

// migrate porta l'albero alla versione attuale; restituisce la versione di partenza.
func migrate(root *yaml.Node) (int, error) {
	from, err := fileVersion(root)
	if err != nil {
		return 0, err
	}
	if from > FormatVersion {
		return from, fmt.Errorf(i18n.T("eng.model.version"), from, FormatVersion)
	}
	v := from
	if v == 0 {
		v = 1 // file senza versione: il primo formato
	}
	for _, m := range migrations {
		if m.from < v {
			continue
		}
		if m.from != v {
			return from, fmt.Errorf(i18n.T("eng.format.no_migration"), v)
		}
		if err := m.run(root); err != nil {
			return from, fmt.Errorf(i18n.T("eng.format.migration"), m.from, m.from+1, err)
		}
		v++
	}
	return from, nil
}

// RequiredFormat è la versione del formato più bassa che descrive la
// pipeline: quella con cui si salva.
func RequiredFormat(p *Pipeline) int {
	for _, n := range p.Nodes {
		if n.Type == TypeGalaxy {
			return 8
		}
	}
	if s := p.Settings; s != nil && (s.MaxMemory != 0 || s.MaxQueued != 0 || s.SubmitRate != 0) {
		return 7
	}
	for _, n := range p.Nodes {
		if n.Type == TypeNfCore || n.Array {
			return 7
		}
	}
	for _, n := range p.Nodes {
		if n.Type == TypeMerge && n.Mode == MergeLines {
			return 6
		}
	}
	if p.Settings != nil && p.Settings.RunAs != nil {
		return 5
	}
	for _, n := range p.Nodes {
		if n.RunAs != nil {
			return 5
		}
	}
	if s := p.Settings; s != nil && (s.Executor != "" || len(s.NextflowArgs) > 0) {
		return 4
	}
	for _, n := range p.Nodes {
		if n.Type == TypeForEach && (n.Split == SplitSamplesheet || n.Split == SplitGroups || n.Batch != 0) {
			return 4
		}
	}
	for _, n := range p.Nodes {
		if n.Type == TypeRepeat || n.Retries != 0 || len(n.RetryCodes) > 0 || n.RetryFactor != 0 {
			return 3
		}
	}
	if p.ModVersion != "" || p.Description != "" {
		return 2
	}
	if s := p.Settings; s != nil && (s.Cluster != "" || len(s.ClusterArgs) > 0 || s.ClusterDir != "" || s.NoCheckpoint) {
		return 2
	}
	for _, v := range p.Vars {
		if v.Type != "" || len(v.Choices) > 0 || v.Desc != "" || v.Required {
			return 2
		}
	}
	for _, n := range p.Nodes {
		if n.Conda != "" || n.Local || n.MemLimit != 0 {
			return 2
		}
		if n.Pipeline != "" {
			if r := ParseSubRef(n.Pipeline); r.Module || r.Constraint != "" {
				return 2
			}
		}
	}
	return 1
}

// --- campi sconosciuti -----------------------------------------------------

// yamlKeys elenca le chiavi YAML dei campi di una struttura.
func yamlKeys(t reflect.Type) map[string]bool {
	keys := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("yaml")
		name := strings.Split(tag, ",")[0]
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		keys[name] = true
	}
	return keys
}

// UnknownFields elenca i campi di un file .pipe.yaml che PipeNode Studio non conosce
// (errori di battitura, campi di una versione più recente): riga, posizione e
// nome del campo.
func UnknownFields(b []byte) []string {
	var doc yaml.Node
	if yaml.Unmarshal(b, &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	legacyKey(root)
	var out []string
	check := func(m *yaml.Node, keys map[string]bool, where string) {
		if m == nil || m.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			k := m.Content[i]
			if !keys[k.Value] {
				w := where
				if w != "" {
					w = " (" + w + ")"
				}
				out = append(out, fmt.Sprintf(i18n.T("eng.format.unknown"), k.Line, k.Value, w))
			}
		}
	}
	check(root, yamlKeys(reflect.TypeOf(Pipeline{})), "")
	check(mapGet(root, "settings"), yamlKeys(reflect.TypeOf(Settings{})), "settings")
	if vars := mapGet(root, "vars"); vars != nil && vars.Kind == yaml.SequenceNode {
		for _, v := range vars.Content {
			name := ""
			if n := mapGet(v, "name"); n != nil {
				name = n.Value
			}
			check(v, yamlKeys(reflect.TypeOf(Var{})), "vars: "+name)
		}
	}
	if nodes := mapGet(root, "nodes"); nodes != nil && nodes.Kind == yaml.SequenceNode {
		for _, n := range nodes.Content {
			id := ""
			if x := mapGet(n, "id"); x != nil {
				id = x.Value
			}
			check(n, yamlKeys(reflect.TypeOf(Node{})), "node "+id)
		}
	}
	if groups := mapGet(root, "groups"); groups != nil && groups.Kind == yaml.SequenceNode {
		for _, g := range groups.Content {
			id := ""
			if x := mapGet(g, "id"); x != nil {
				id = x.Value
			}
			check(g, yamlKeys(reflect.TypeOf(Group{})), "group "+id)
		}
	}
	if edges := mapGet(root, "edges"); edges != nil && edges.Kind == yaml.SequenceNode {
		for _, e := range edges.Content {
			check(e, map[string]bool{"from": true, "to": true}, "edges")
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return lineOf(out[i]) < lineOf(out[j]) })
	return out
}

func lineOf(s string) int {
	f := strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(f[0])
	return n
}

// UnknownFieldsFile è UnknownFields del file indicato (nil se non si legge).
func UnknownFieldsFile(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return UnknownFields(b)
}
