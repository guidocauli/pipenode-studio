// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export Nextflow sul template nf-core (vedi nfcore.go): un modulo locale per
// nodo in modules/local/<nodo>/, gli script dei passi in bin/ (Nextflow li
// mette nel PATH dei task e li carica anche per gli esecutori cloud). I dati
// passano tra i processi come file: ogni processo riceve i file dei nodi a
// monte, che Nextflow copia o collega nella cartella del task, e produce i
// propri (<nodo>.*), quindi il resume di Nextflow (-resume) vale per ogni
// nodo. Serve Nextflow 25.10.4 o successivo, come per il template nf-core.

package engine

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// NextflowMinVersion è la versione minima di Nextflow richiesta dall'export.
const NextflowMinVersion = "25.10.4"

var nfParamRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// nfReserved sono i parametri dell'export, che le variabili non possono
// ridefinire.
var nfReserved = map[string]bool{"dir": true, "outdir": true, "publish_all": true}

func stepPath(format, id string) string {
	if format == FormatNextflow {
		return "bin/" + nfScript(id)
	}
	return "steps/" + id + ".sh"
}

func nfScript(id string) string { return "pns_" + sanitize(id) + ".sh" }
func nfModule(id string) string { return "modules/local/" + strings.ToLower(sanitize(id)) + "/main.nf" }

// nfVars sono le variabili della pipeline esportate come parametri: non
// segrete, con un nome valido per Nextflow e per bash.
func nfVars(p *Pipeline) []Var {
	var vs []Var
	for _, v := range p.Vars {
		if v.Secret || !nfParamRe.MatchString(v.Name) || nfReserved[v.Name] {
			continue
		}
		vs = append(vs, v)
	}
	return vs
}

func nextflowFiles(files map[string]string, version, header, name string, ids []string, parents map[string][]string, p *Pipeline) error {
	seen := map[string]string{}
	for _, id := range ids {
		if other, ok := seen[nfName(id)]; ok {
			return fmt.Errorf(i18n.T("eng.err.nf_name_clash"), other, id)
		}
		seen[nfName(id)] = id
	}
	nfcoreFiles(files, version, header, name, ids, parents, p)
	return nil
}

// nfInputs sono i nodi di cui il passo id legge i file: i nodi a monte e
// quelli più indietro i cui dati arrivano attraverso una Condizione, che
// instrada i dati senza copiarli.
func nfInputs(step, id string, ids, parents []string) []string {
	var out []string
	for _, x := range ids {
		if x == id {
			continue
		}
		if contains(parents, x) || strings.Contains(step, "$T/"+x+".") {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// nfValue è il valore di default di un parametro nel file di configurazione.
func nfValue(v Var) string {
	switch v.Type {
	case "int":
		if _, err := strconv.ParseInt(v.Value, 10, 64); err == nil {
			return v.Value
		}
	case "float":
		if f, err := strconv.ParseFloat(v.Value, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return v.Value
		}
	case "bool":
		if b, err := strconv.ParseBool(v.Value); err == nil {
			return strconv.FormatBool(b)
		}
	}
	return groovyStr(v.Value)
}
