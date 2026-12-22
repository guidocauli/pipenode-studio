// PipeNode Studio — Guido Cauli
//
// Dati per i workflow Galaxy: tipi di dato (datatype) di Galaxy ed
// estensioni, riconoscimento del tipo di un file, compatibilità con il tipo
// atteso e conversioni (CSV <-> tabulare), elenchi per le collezioni (file,
// URL, identificatori, coppie forward/reverse) e dati di test dei file
// -tests.yml (Intergalactic Workflow Commission, Planemo).

package engine

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// GxDatatype è un tipo di dato di Galaxy con le estensioni dei file.
type GxDatatype struct {
	Name string
	Exts []string // con il punto, dalla più specifica
}

// GxDatatypes: i tipi di dato più usati nei workflow, con le estensioni
// riconosciute. L'ordine conta: le estensioni composte prima delle semplici.
var GxDatatypes = []GxDatatype{
	{"fastqsanger.gz", []string{".fastqsanger.gz", ".fastq.gz", ".fq.gz"}},
	{"fastqsanger.bz2", []string{".fastqsanger.bz2", ".fastq.bz2", ".fq.bz2"}},
	{"fastqsanger", []string{".fastqsanger", ".fastq", ".fq"}},
	{"fasta.gz", []string{".fasta.gz", ".fa.gz", ".fna.gz", ".faa.gz"}},
	{"fasta", []string{".fasta", ".fa", ".fna", ".faa", ".ffn", ".frn"}},
	{"vcf_bgzip", []string{".vcf.gz", ".vcf.bgz"}},
	{"vcf", []string{".vcf"}},
	{"bcf", []string{".bcf"}},
	{"bam", []string{".bam"}},
	{"cram", []string{".cram"}},
	{"sam", []string{".sam"}},
	{"bed", []string{".bed"}},
	{"bedgraph", []string{".bedgraph", ".bdg"}},
	{"bigwig", []string{".bigwig", ".bw"}},
	{"gtf", []string{".gtf", ".gtf.gz"}},
	{"gff3", []string{".gff3", ".gff"}},
	{"genbank", []string{".gbk", ".genbank", ".gb"}},
	{"tabular", []string{".tabular", ".tsv", ".tab"}},
	{"csv", []string{".csv"}},
	{"json", []string{".json"}},
	{"yaml", []string{".yaml", ".yml"}},
	{"h5ad", []string{".h5ad"}},
	{"h5", []string{".h5", ".hdf5"}},
	{"loom", []string{".loom"}},
	{"mzml", []string{".mzml"}},
	{"mgf", []string{".mgf"}},
	{"pdb", []string{".pdb"}},
	{"newick", []string{".nwk", ".newick", ".tre"}},
	{"xlsx", []string{".xlsx"}},
	{"pdf", []string{".pdf"}},
	{"png", []string{".png"}},
	{"html", []string{".html", ".htm"}},
	{"zip", []string{".zip"}},
	{"tar", []string{".tar", ".tar.gz", ".tgz"}},
	{"txt", []string{".txt", ".text"}},
}

// DetectGalaxyFormat riconosce il tipo di dato dal nome (o URL) di un file;
// "" se non è riconosciuto.
func DetectGalaxyFormat(name string) string {
	if i := strings.IndexAny(name, "?#"); i > 0 && isURL(name) {
		name = name[:i]
	}
	low := strings.ToLower(filepath.Base(name))
	best, bestLen := "", 0
	for _, d := range GxDatatypes {
		for _, e := range d.Exts {
			if strings.HasSuffix(low, e) && len(e) > bestLen {
				best, bestLen = d.Name, len(e)
			}
		}
	}
	return best
}

// GalaxyExtsFor restituisce le estensioni dei tipi di dato indicati (per i
// filtri del selettore di file); nil se nessuno è noto.
func GalaxyExtsFor(formats []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range formats {
		for _, d := range GxDatatypes {
			if d.Name == f || strings.TrimSuffix(d.Name, ".gz") == f {
				for _, e := range d.Exts {
					if !seen[e] {
						seen[e] = true
						out = append(out, e)
					}
				}
			}
		}
		if f == "tabular" && !seen[".csv"] {
			// un CSV si converte in tabulare al caricamento
			seen[".csv"] = true
			out = append(out, ".csv", ".txt")
		}
	}
	return out
}

// Conversioni applicate al caricamento.
const (
	GxConvNone   = ""
	GxConvCSVTab = "csv-tabular"
	GxConvTabCSV = "tabular-csv"
)

// GxCompat è l'esito del confronto tra un file e il tipo atteso.
type GxCompat struct {
	Detected string // tipo riconosciuto dal nome ("" = sconosciuto)
	Upload   string // tipo con cui caricare il dataset ("auto" = lo decide Galaxy)
	Convert  string // conversione da applicare
	OK       bool   // compatibile (anche dopo la conversione)
}

// gxFamily: tipi equivalenti per la compatibilità (Galaxy converte da sé tra
// la forma compressa e quella non compressa).
func gxFamily(t string) string {
	t = strings.TrimSuffix(strings.TrimSuffix(t, ".gz"), ".bz2")
	switch t {
	case "fastq", "fastqsanger", "fastqillumina", "fastqsolexa", "fastqcssanger":
		return "fastq"
	case "vcf_bgzip":
		return "vcf"
	case "interval", "bed6", "bed12":
		return "bed"
	case "gff":
		return "gff3"
	}
	return t
}

// CheckGalaxyFormat confronta il nome di un file con i tipi attesi
// (dichiarati o dedotti) e l'eventuale tipo scelto dall'utente.
func CheckGalaxyFormat(name string, expected []string, override string) GxCompat {
	c := GxCompat{Detected: DetectGalaxyFormat(name), Upload: "auto", OK: true}
	if override != "" && override != "auto" {
		c.Upload = override
		if c.Detected == "csv" && override == "tabular" {
			c.Convert = GxConvCSVTab
		} else if c.Detected == "tabular" && override == "csv" {
			c.Convert = GxConvTabCSV
		}
		return c
	}
	if len(expected) == 0 {
		if c.Detected != "" {
			c.Upload = c.Detected
		}
		return c
	}
	for _, e := range expected {
		switch {
		case c.Detected == e:
			c.Upload = e
			return c
		case c.Detected != "" && gxFamily(c.Detected) == gxFamily(e):
			c.Upload = c.Detected // Galaxy converte tra forma compressa e no
			return c
		}
	}
	for _, e := range expected {
		switch {
		case c.Detected == "csv" && e == "tabular":
			c.Upload, c.Convert = "tabular", GxConvCSVTab
			return c
		case c.Detected == "tabular" && e == "csv":
			c.Upload, c.Convert = "csv", GxConvTabCSV
			return c
		case c.Detected == "" || c.Detected == "txt":
			// estensione non indicativa: si dichiara il tipo atteso
			c.Upload = e
			return c
		}
	}
	c.Upload, c.OK = c.Detected, false
	return c
}

// convertDelimited converte tra CSV e tabulare (TSV) rispettando le
// virgolette del CSV.
func convertDelimited(r io.Reader, conv string) ([]byte, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	switch conv {
	case GxConvCSVTab:
		recs, err := cr.ReadAll()
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			for i, f := range rec {
				rec[i] = strings.NewReplacer("\t", " ", "\n", " ", "\r", "").Replace(f)
			}
			buf.WriteString(strings.Join(rec, "\t") + "\n")
		}
		return buf.Bytes(), nil
	case GxConvTabCSV:
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
			cw.Write(strings.Split(strings.TrimRight(l, "\r"), "\t"))
		}
		cw.Flush()
		return buf.Bytes(), cw.Error()
	}
	return io.ReadAll(r)
}

// ---------------------------------------------------------------- collezioni

// GxElem è un elemento di una collezione: file locale o URL, con il suo
// identificatore; Rev è il secondo file di una coppia.
type GxElem struct {
	ID  string `json:"id"`
	Src string `json:"src"`
	Rev string `json:"rev,omitempty"`
}

func isRemote(s string) bool {
	low := strings.ToLower(s)
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "ftp://")
}

func gxIdent(path string) string {
	if isRemote(path) {
		if i := strings.IndexAny(path, "?#"); i > 0 {
			path = path[:i]
		}
	}
	b := filepath.Base(path)
	for _, x := range []string{".gz", ".bz2"} {
		b = strings.TrimSuffix(b, x)
	}
	b = strings.TrimSuffix(b, filepath.Ext(b))
	if strings.HasSuffix(strings.ToLower(b), ".fastqsanger") {
		b = b[:len(b)-len(".fastqsanger")]
	}
	return b
}

// ParseGxElements legge l'elenco di una collezione: una riga per file
// (percorso, relativo a base, o URL) oppure "identificatore<TAB>file" e,
// per le coppie, "identificatore<TAB>forward<TAB>reverse". Senza
// identificatori le coppie si riconoscono dai suffissi _1/_2 o _R1/_R2.
// Restituisce nil se il testo non è un elenco di file o URL.
func ParseGxElements(text, base, collType string) ([]GxElem, error) {
	var rows [][]string
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		l = strings.TrimRight(l, "\r")
		if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		var f []string
		for _, x := range strings.Split(l, "\t") {
			f = append(f, strings.TrimSpace(x))
		}
		rows = append(rows, f)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	resolve := func(s string) (string, bool) {
		if s == "" {
			return "", false
		}
		if isRemote(s) {
			return s, true
		}
		if !filepath.IsAbs(s) {
			s = filepath.Join(base, s)
		}
		st, err := os.Stat(s)
		return s, err == nil && !st.IsDir()
	}
	paired := collType == "list:paired" || collType == "paired"
	var out []GxElem
	var loose, missing []string
	for _, r := range rows {
		switch {
		case len(r) == 1 && !isRemote(r[0]) && strings.ContainsAny(r[0], "*?["):
			pat := r[0]
			if !filepath.IsAbs(pat) {
				pat = filepath.Join(base, pat)
			}
			m, _ := filepath.Glob(pat)
			var files []string
			for _, f := range m {
				if st, err := os.Stat(f); err == nil && !st.IsDir() {
					files = append(files, f)
				}
			}
			if len(files) == 0 {
				missing = append(missing, r[0])
				continue
			}
			sort.Strings(files)
			loose = append(loose, files...)
		case len(r) == 1:
			p, ok := resolve(r[0])
			if !ok {
				missing = append(missing, r[0])
				continue
			}
			loose = append(loose, p)
		case len(r) == 2 && !paired:
			p, ok := resolve(r[1])
			if !ok {
				return nil, fmt.Errorf(i18n.T("eng.gx.elem_missing"), r[1])
			}
			out = append(out, GxElem{ID: r[0], Src: p})
		case len(r) >= 3 && paired:
			f, ok1 := resolve(r[1])
			v, ok2 := resolve(r[2])
			if !ok1 || !ok2 {
				return nil, fmt.Errorf(i18n.T("eng.gx.elem_missing"), strings.Join(r[1:3], ", "))
			}
			out = append(out, GxElem{ID: r[0], Src: f, Rev: v})
		default:
			return nil, fmt.Errorf(i18n.T("eng.gx.elem_bad_line"), strings.Join(r, "  "))
		}
	}
	if len(missing) > 0 {
		if len(loose) == 0 && len(out) == 0 {
			return nil, nil // non è un elenco di file
		}
		return nil, fmt.Errorf(i18n.T("eng.gx.elem_missing"), missing[0])
	}
	if len(loose) == 0 {
		return out, nil
	}
	if !paired {
		for _, p := range loose {
			out = append(out, GxElem{ID: gxIdent(p), Src: p})
		}
		return out, nil
	}
	pairs := map[string][2]string{}
	var order []string
	for _, f := range loose {
		name := filepath.Base(f)
		if isRemote(f) {
			name = gxIdent(f) + ".x"
		}
		m := gxPairRe.FindStringSubmatch(name)
		if m == nil {
			return nil, fmt.Errorf(i18n.T("eng.gx.not_paired"), name)
		}
		pr, seen := pairs[m[1]]
		if !seen {
			order = append(order, m[1])
		}
		if strings.HasSuffix(m[2], "1") {
			pr[0] = f
		} else {
			pr[1] = f
		}
		pairs[m[1]] = pr
	}
	for _, id := range order {
		pr := pairs[id]
		if pr[0] == "" || pr[1] == "" {
			return nil, fmt.Errorf(i18n.T("eng.gx.not_paired"), id)
		}
		out = append(out, GxElem{ID: id, Src: pr[0], Rev: pr[1]})
	}
	return out, nil
}

// GxElementsText scrive l'elenco di una collezione nel formato di
// ParseGxElements, con i percorsi relativi a base quando possibile.
func GxElementsText(els []GxElem, base string) string {
	rel := func(p string) string {
		if isRemote(p) {
			return p
		}
		return relTo(base, p)
	}
	var b strings.Builder
	for _, e := range els {
		if e.Rev != "" {
			fmt.Fprintf(&b, "%s\t%s\t%s\n", e.ID, rel(e.Src), rel(e.Rev))
		} else {
			fmt.Fprintf(&b, "%s\t%s\n", e.ID, rel(e.Src))
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- dati di test

// GxTest è un caso di test di un workflow (file -tests.yml).
type GxTest struct {
	Doc string         `yaml:"doc" json:"doc"`
	Job map[string]any `yaml:"job" json:"job"`
}

// FindGxTests cerca il file dei test accanto al workflow
// (<nome>-tests.yml, <nome>-test.yml, <nome>.tests.yml).
func FindGxTests(wfPath string) string {
	base := strings.TrimSuffix(strings.TrimSuffix(wfPath, ".ga"), ".gxwf.yml")
	for _, s := range []string{"-tests.yml", "-test.yml", ".tests.yml", "-tests.yaml"} {
		if _, err := os.Stat(base + s); err == nil {
			return base + s
		}
	}
	return ""
}

// LoadGxTests legge i casi di test.
func LoadGxTests(path string) ([]GxTest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tests []GxTest
	if err := yaml.Unmarshal(b, &tests); err != nil {
		return nil, fmt.Errorf(i18n.T("eng.gx.bad_tests"), err)
	}
	for i := range tests {
		if tests[i].Doc == "" {
			tests[i].Doc = fmt.Sprintf("test %d", i+1)
		}
	}
	return tests, nil
}

// GxTestInput è un ingresso dati di un caso di test, pronto per un nodo Input:
// Path per un file locale, altrimenti Text (URL o elenco della collezione).
type GxTestInput struct {
	Label  string `json:"label"`
	Path   string `json:"path,omitempty"`
	Text   string `json:"text,omitempty"`
	Format string `json:"format,omitempty"`
	Items  int    `json:"items"`
}

// GxTestPlan è un caso di test tradotto per la pipeline.
type GxTestPlan struct {
	Inputs   []GxTestInput     `json:"inputs"`
	Params   map[string]string `json:"params,omitempty"`
	Warnings []string          `json:"warnings,omitempty"`
}

// PlanGxTest traduce un caso di test: i file con location restano URL
// (Galaxy li scarica da sé), quelli con path diventano percorsi relativi al
// file dei test.
func PlanGxTest(t GxTest, w *GxWorkflow, testsDir, pipeDir string) *GxTestPlan {
	plan := &GxTestPlan{Params: map[string]string{}}
	src := func(m map[string]any) string {
		if l := str(m["location"]); l != "" {
			return l
		}
		p := str(m["path"])
		if p != "" && !filepath.IsAbs(p) {
			p = filepath.Join(testsDir, p)
		}
		return p
	}
	labels := make([]string, 0, len(t.Job))
	for k := range t.Job {
		labels = append(labels, k)
	}
	sort.Strings(labels)
	for _, label := range labels {
		v := t.Job[label]
		in := w.Input(label)
		if in == nil {
			plan.Warnings = append(plan.Warnings, i18n.T("eng.gx.test_unknown", label))
			continue
		}
		m, isMap := v.(map[string]any)
		switch {
		case in.Kind == GxInParameter:
			if v != nil && !isMap {
				plan.Params[label] = str(v)
			}
		case !isMap:
			if v != nil {
				plan.Warnings = append(plan.Warnings, i18n.T("eng.gx.test_unknown", label))
			}
		case str(m["class"]) == "File":
			s := src(m)
			ti := GxTestInput{Label: label, Format: str(m["filetype"]), Items: 1}
			if isRemote(s) {
				ti.Text = s + "\n"
			} else {
				ti.Path = relTo(pipeDir, s)
			}
			plan.Inputs = append(plan.Inputs, ti)
		case str(m["class"]) == "Collection":
			var els []GxElem
			for _, e := range anyList(m["elements"]) {
				em, _ := e.(map[string]any)
				if em == nil {
					continue
				}
				id := str(em["identifier"])
				if str(em["class"]) == "Collection" {
					var f, r string
					for _, x := range anyList(em["elements"]) {
						xm, _ := x.(map[string]any)
						switch str(xm["identifier"]) {
						case "forward":
							f = src(xm)
						case "reverse":
							r = src(xm)
						}
					}
					if f == "" || r == "" {
						plan.Warnings = append(plan.Warnings, i18n.T("eng.gx.test_nested", label))
						continue
					}
					els = append(els, GxElem{ID: id, Src: f, Rev: r})
				} else {
					if id == "" {
						id = gxIdent(src(em))
					}
					els = append(els, GxElem{ID: id, Src: src(em)})
				}
			}
			format := ""
			if l := anyList(m["elements"]); len(l) > 0 {
				if em, _ := l[0].(map[string]any); em != nil {
					format = str(em["filetype"])
					if format == "" {
						if sub := anyList(em["elements"]); len(sub) > 0 {
							if sm, _ := sub[0].(map[string]any); sm != nil {
								format = str(sm["filetype"])
							}
						}
					}
				}
			}
			plan.Inputs = append(plan.Inputs, GxTestInput{Label: label, Text: GxElementsText(els, pipeDir), Format: format, Items: len(els)})
		default:
			plan.Warnings = append(plan.Warnings, i18n.T("eng.gx.test_unknown", label))
		}
	}
	return plan
}

// relTo: percorso relativo a base quando vi è contenuto.
func relTo(base, p string) string {
	if base != "" {
		if r, err := filepath.Rel(base, p); err == nil && !strings.HasPrefix(r, "..") {
			return filepath.ToSlash(r)
		}
	}
	return p
}

// GxPort è la porta del nodo per l'ingresso i (in, in2…).
func GxPort(i int) string {
	if i == 0 {
		return "in"
	}
	return fmt.Sprintf("in%d", i+1)
}

// GxUpstream restituisce, per ogni ingresso dati del nodo, il nodo collegato
// alla sua porta (nil se scollegato).
func GxUpstream(p *Pipeline, n *Node) map[string]*Node {
	out := map[string]*Node{}
	for i, l := range n.GxInputs {
		to := n.ID + "." + GxPort(i)
		for _, e := range p.Edges {
			if e.To == to {
				id := e.From
				if k := strings.LastIndex(id, "."); k > 0 {
					id = id[:k]
				}
				out[l] = p.NodeByID(id)
			}
		}
	}
	return out
}

// GxSources: i file o URL noti prima del run per ciascun ingresso (dagli
// Input da file o da testo collegati); gli altri ingressi non compaiono.
func GxSources(p *Pipeline, n *Node, w *GxWorkflow) map[string][]string {
	out := map[string][]string{}
	for label, up := range GxUpstream(p, n) {
		if up == nil || up.Type != TypeInput {
			continue
		}
		in := w.Input(label)
		if in == nil {
			continue
		}
		switch up.Source {
		case SourceFile:
			path := up.Path
			if path != "" && !filepath.IsAbs(path) && !isRemote(path) {
				path = filepath.Join(p.Dir, path)
			}
			if in.Kind == GxInCollection {
				if b, err := os.ReadFile(path); err == nil && len(b) < 4<<20 {
					if els, err := ParseGxElements(string(b), p.Dir, in.CollectionType); err == nil {
						out[label] = gxElemSources(els)
					}
				}
				continue
			}
			out[label] = []string{path}
		case SourceText:
			if in.Kind == GxInCollection {
				if els, err := ParseGxElements(up.Text, p.Dir, in.CollectionType); err == nil {
					out[label] = gxElemSources(els)
				}
			} else if t := strings.TrimSpace(up.Text); isRemote(t) && !strings.ContainsAny(t, "\n\t ") {
				out[label] = []string{t}
			}
		}
	}
	return out
}

func gxElemSources(els []GxElem) []string {
	var out []string
	for _, e := range els {
		out = append(out, e.Src)
		if e.Rev != "" {
			out = append(out, e.Rev)
		}
	}
	return out
}

// GxInputState descrive un ingresso dati del nodo: che cosa si aspetta il
// workflow e che cosa gli arriva.
type GxInputState struct {
	Label    string   `json:"label"`
	Port     string   `json:"port"`
	Kind     string   `json:"kind"`
	CollType string   `json:"collection_type,omitempty"`
	Expected []string `json:"expected,omitempty"`
	Inferred bool     `json:"inferred,omitempty"`
	// ExpectedFrom: declared, described (dalla descrizione), inferred.
	ExpectedFrom string   `json:"expected_from,omitempty"`
	Exts         []string `json:"exts,omitempty"`
	Optional     bool     `json:"optional,omitempty"`
	From         string   `json:"from,omitempty"` // nodo collegato
	Sources      []string `json:"sources,omitempty"`
	// State: none (scollegato), content (testo caricato così com'è),
	// runtime (prodotto da un altro nodo), not_list, ok, convert, bad.
	State    string   `json:"state"`
	Detected string   `json:"detected,omitempty"`
	Types    []string `json:"types,omitempty"`
	Format   string   `json:"format,omitempty"` // tipo scelto dall'utente
	Error    string   `json:"error,omitempty"`  // elenco non valido
}

// GxDataStatus: lo stato di ciascun ingresso dati del nodo.
func GxDataStatus(p *Pipeline, n *Node, w *GxWorkflow) []GxInputState {
	up := GxUpstream(p, n)
	src := GxSources(p, n, w)
	var out []GxInputState
	for i, label := range n.GxInputs {
		in := w.Input(label)
		if in == nil {
			continue
		}
		st := GxInputState{Label: label, Port: GxPort(i), Kind: in.Kind, CollType: in.CollectionType,
			Expected: in.Expected(), Inferred: in.ExpectedFrom() == "inferred", ExpectedFrom: in.ExpectedFrom(),
			Exts: GalaxyExtsFor(in.Expected()), Optional: in.Optional, Format: n.GxFormats[label], Sources: src[label]}
		u := up[label]
		switch {
		case u == nil:
			st.State = "none"
		case len(st.Sources) == 0:
			st.From = u.ID
			switch {
			case u.Type == TypeInput && in.Kind == GxInCollection:
				st.State = "not_list"
				if u.Source == SourceText {
					if _, err := ParseGxElements(u.Text, p.Dir, in.CollectionType); err != nil {
						st.Error = err.Error()
					}
				}
			case u.Type == TypeInput && u.Source == SourceText:
				st.State = "content"
			default:
				st.State = "runtime"
			}
		default:
			st.From = u.ID
			st.State = "ok"
			types := map[string]bool{}
			for _, s := range st.Sources {
				c := CheckGalaxyFormat(s, in.Expected(), st.Format)
				if !c.OK && st.State != "bad" {
					st.State, st.Detected = "bad", c.Detected
					if st.Detected == "" {
						st.Detected = "?"
					}
				}
				if c.Convert != GxConvNone && st.State == "ok" {
					st.State = "convert"
				}
				if c.Upload != "" {
					types[c.Upload] = true
				}
			}
			for t := range types {
				st.Types = append(st.Types, t)
			}
			sort.Strings(st.Types)
		}
		out = append(out, st)
	}
	return out
}
