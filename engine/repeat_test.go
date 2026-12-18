// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func rep(body ...string) *Node {
	return &Node{ID: "r", Type: TypeRepeat, Body: "command", Program: body[0], Args: body[1:]}
}

func repPipe(in string, n *Node) *Pipeline {
	return &Pipeline{Nodes: []*Node{textIn("a", in), n}, Edges: []Edge{{"a.out", "r.in"}}}
}

func TestRepeatConverged(t *testing.T) {
	n := rep("sed", "s/aa/a/g")
	n.Test = TestConverged
	outs := run(t, repPipe("aaaaaaaa\n", n), Options{Mode: ModeFull})
	oc := outs["r"]
	// 8 → 4 → 2 → 1 → 1: il quarto giro lascia i dati invariati
	if data(oc, "out") != "a\n" || oc.Result.Iterations != 4 || oc.Result.Status != StOK {
		t.Fatalf("%q, %d giri, %s", data(oc, "out"), oc.Result.Iterations, oc.Result.Message)
	}
}

func TestRepeatUntilLines(t *testing.T) {
	n := rep("sed", "1d")
	n.Test, n.Op, n.Value = "lines", "<=", "2"
	outs := run(t, repPipe("1\n2\n3\n4\n5\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; data(oc, "out") != "4\n5\n" || oc.Result.Iterations != 3 {
		t.Fatalf("%q, %d giri", data(oc, "out"), oc.Result.Iterations)
	}
}

func TestRepeatWhileNotEmpty(t *testing.T) {
	n := rep("sed", "1d")
	n.Check, n.Test, n.Negate = CheckBefore, "empty", true
	outs := run(t, repPipe("1\n2\n3\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; data(oc, "out") != "" || oc.Result.Iterations != 3 {
		t.Fatalf("%q, %d giri", data(oc, "out"), oc.Result.Iterations)
	}
	// dati già vuoti: nessun giro, l'output è l'input
	outs = run(t, repPipe("", n), Options{Mode: ModeFull})
	if oc := outs["r"]; oc.Result.Iterations != 0 || oc.Result.Status != StOK || oc.Outputs["out"] == nil {
		t.Fatalf("%d giri, %s", oc.Result.Iterations, oc.Result.Message)
	}
}

func TestRepeatLimit(t *testing.T) {
	n := rep("cat")
	n.Test, n.Pattern, n.MaxIter = "regex", "never", 4
	outs := run(t, repPipe("x\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; oc.Result.Status != StOK || oc.Result.Iterations != 4 || !strings.Contains(oc.Result.Message, "4") {
		t.Fatalf("%s %d %s", oc.Result.Status, oc.Result.Iterations, oc.Result.Message)
	}
	n.MaxFail = true
	outs = run(t, repPipe("x\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; oc.Result.Status != StError {
		t.Fatalf("limite raggiunto senza errore: %s", oc.Result.Message)
	}
}

func TestRepeatPreviewCap(t *testing.T) {
	n := rep("cat")
	n.Test, n.Pattern, n.MaxIter, n.MaxFail = "regex", "never", 50, true
	outs := run(t, repPipe("x\n", n), Options{Mode: ModeSample})
	oc := outs["r"]
	// nell'anteprima i giri si fermano a PreviewIters, senza errore
	if oc.Result.Status != StOK || oc.Result.Iterations != PreviewIters || !oc.Result.Partial {
		t.Fatalf("%s %d partial=%v %s", oc.Result.Status, oc.Result.Iterations, oc.Result.Partial, oc.Result.Message)
	}
}

func TestRepeatConstInputsAndIter(t *testing.T) {
	// ad ogni giro si aggiunge una riga di in2 e il numero del giro
	n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", Inputs: 2,
		Code: "cat; head -n 1 \"$1\"; echo \"giro $2\"\n", Args: []string{"{in2}", "{iter}"}}
	n.Test, n.Op, n.Value = "lines", ">=", "5"
	p := &Pipeline{Nodes: []*Node{textIn("a", "inizio\n"), textIn("b", "costante\n"), n},
		Edges: []Edge{{"a.out", "r.in"}, {"b.out", "r.in2"}}}
	outs := run(t, p, Options{Mode: ModeFull})
	want := "inizio\ncostante\ngiro 1\ncostante\ngiro 2\n"
	if oc := outs["r"]; data(oc, "out") != want || oc.Result.Iterations != 2 {
		t.Fatalf("%q, %d giri (%s)", data(oc, "out"), oc.Result.Iterations, oc.Result.Message)
	}
}

func TestRepeatCommandTestAndFiles(t *testing.T) {
	// corpo con file: {in} → {out}; arresto quando grep trova "zzz"
	n := &Node{ID: "r", Type: TypeRepeat, Body: "command", Program: "sh",
		Args: []string{"-c", `cat "$0"; echo z`, "{in}"}, Input: "file", Output: "stdout"}
	n.Test, n.TestProgram, n.TestArgs = "command", "grep", []string{"-q", "^z$"}
	n.Negate = false
	outs := run(t, repPipe("a\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; data(oc, "out") != "a\nz\n" || oc.Result.Iterations != 1 {
		t.Fatalf("%q %d %s", data(oc, "out"), oc.Result.Iterations, oc.Result.Message)
	}
}

func TestRepeatExitCodeAndFailure(t *testing.T) {
	// il corpo esce con 3 dopo il secondo giro: condizione sul codice di uscita
	n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", OkCodes: []int{0, 3},
		Code: "cat; echo x; [ \"$(wc -l)\" ] ; n=$(cat | wc -l); exit 0\n"}
	n.Code = "c=$(cat); printf '%s\\nx\\n' \"$c\"; [ \"$(printf '%s\\n' \"$c\" | wc -l)\" -ge 2 ] && exit 3; exit 0\n"
	n.Test, n.Op, n.Value = "exitcode", "==", "3"
	outs := run(t, repPipe("a\n", n), Options{Mode: ModeFull})
	if oc := outs["r"]; oc.Result.Iterations != 2 || oc.Result.ExitCode != 3 {
		t.Fatalf("%q %d rc=%d %s", data(oc, "out"), oc.Result.Iterations, oc.Result.ExitCode, oc.Result.Message)
	}
	// un giro che fallisce ferma il nodo con il numero del giro
	m := rep("sh", "-c", "exit 7")
	m.Test = TestConverged
	outs = run(t, repPipe("a\n", m), Options{Mode: ModeFull})
	if oc := outs["r"]; oc.Result.Status != StError || oc.Result.ExitCode != 7 || !strings.Contains(oc.Result.Message, "1") {
		t.Fatalf("%s rc=%d %s", oc.Result.Status, oc.Result.ExitCode, oc.Result.Message)
	}
}

func TestRepeatPipelineBody(t *testing.T) {
	dir := t.TempDir()
	sub := &Pipeline{Name: "dimezza", Nodes: []*Node{textIn("i", ""), cmd("s", "sed", "s/aa/a/g")},
		Edges: []Edge{{"i.out", "s.in"}}}
	if err := sub.Save(filepath.Join(dir, "sub.pipe.yaml")); err != nil {
		t.Fatal(err)
	}
	n := &Node{ID: "r", Type: TypeRepeat, Body: "pipeline", Pipeline: "sub.pipe.yaml", Test: TestConverged}
	p := repPipe("aaaa\n", n)
	p.Dir = dir
	outs := run(t, p, Options{Mode: ModeFull})
	if oc := outs["r"]; data(oc, "out") != "a\n" || oc.Result.Iterations != 3 {
		t.Fatalf("%q %d %s", data(oc, "out"), oc.Result.Iterations, oc.Result.Message)
	}
}

func TestRepeatValidate(t *testing.T) {
	for _, n := range []*Node{
		{ID: "r", Type: TypeRepeat, Check: "sometimes"},
		{ID: "r", Type: TypeRepeat, Test: "bogus"},
		{ID: "r", Type: TypeRepeat, MaxIter: -1},
		{ID: "r", Type: TypeRepeat, Test: "command"},
		{ID: "c", Type: TypeCommand, Program: "cat", Retries: -1},
		{ID: "c", Type: TypeCommand, Program: "cat", Retries: MaxRetries + 1},
	} {
		if _, err := (&Pipeline{Nodes: []*Node{n}}).Validate(); err == nil {
			t.Fatalf("%+v accettato", n)
		}
	}
}

func TestFormat3(t *testing.T) {
	p := &Pipeline{Nodes: []*Node{textIn("a", "x"), cmd("c", "cat")}, Edges: []Edge{{"a.out", "c.in"}}}
	if v := RequiredFormat(p); v != 1 {
		t.Fatalf("formato %d", v)
	}
	p.Nodes[1].Retries, p.Nodes[1].RetryFactor = 2, 1.5
	if v := RequiredFormat(p); v != 3 {
		t.Fatalf("formato %d", v)
	}
	p.Nodes[1].Retries, p.Nodes[1].RetryFactor = 0, 0
	p.Nodes = append(p.Nodes, &Node{ID: "r", Type: TypeRepeat, Program: "cat", Test: TestConverged, MaxIter: 3,
		TestArgs: []string{"-q"}})
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "pipenode: 3\n") {
		t.Fatalf("%s", b)
	}
	q, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if r := q.NodeByID("r"); r == nil || r.MaxIter != 3 || r.Test != TestConverged || len(r.TestArgs) != 1 {
		t.Fatalf("%+v", r)
	}
	if u := UnknownFields(b); len(u) != 0 {
		t.Fatalf("campi sconosciuti: %v", u)
	}
}

func TestRetries(t *testing.T) {
	dir := t.TempDir()
	// fallisce (codice 75) finché il contatore non arriva a 3
	code := "n=$(cat count 2>/dev/null || echo 0); n=$((n+1)); echo $n > count; [ $n -ge 3 ] || exit 75; echo ok\n"
	mk := func() *Pipeline {
		os.Remove(filepath.Join(dir, "count"))
		c := &Node{ID: "c", Type: TypeScript, Lang: "sh", Code: code, Input: "none"}
		return &Pipeline{Dir: dir, Nodes: []*Node{c}}
	}
	p := mk()
	p.Nodes[0].Retries = 3
	outs := run(t, p, Options{Mode: ModeFull})
	oc := outs["c"]
	if oc.Result.Status != StOK || oc.Result.Attempt != 3 || data(oc, "out") != "ok\n" {
		t.Fatalf("%s tentativo %d: %s", oc.Result.Status, oc.Result.Attempt, oc.Result.Message)
	}
	// codice non tra quelli indicati: nessun nuovo tentativo
	p = mk()
	p.Nodes[0].Retries, p.Nodes[0].RetryCodes = 3, []int{137}
	outs = run(t, p, Options{Mode: ModeFull})
	if oc := outs["c"]; oc.Result.Status != StError || oc.Result.Attempt != 0 {
		t.Fatalf("%s tentativo %d", oc.Result.Status, oc.Result.Attempt)
	}
	// codice indicato: si ripete
	p = mk()
	p.Nodes[0].Retries, p.Nodes[0].RetryCodes = 3, []int{75}
	outs = run(t, p, Options{Mode: ModeFull})
	if oc := outs["c"]; oc.Result.Status != StOK {
		t.Fatalf("%s: %s", oc.Result.Status, oc.Result.Message)
	}
	// troppo pochi tentativi
	p = mk()
	p.Nodes[0].Retries = 1
	outs = run(t, p, Options{Mode: ModeFull})
	if oc := outs["c"]; oc.Result.Status != StError || oc.Result.Attempt != 2 {
		t.Fatalf("%s tentativo %d", oc.Result.Status, oc.Result.Attempt)
	}
	// anteprima: nessun nuovo tentativo
	p = mk()
	p.Nodes[0].Retries = 3
	outs = run(t, p, Options{Mode: ModeSample})
	if oc := outs["c"]; oc.Result.Status != StError {
		t.Fatalf("anteprima: %s", oc.Result.Status)
	}
}

func TestRetryScalesTimeout(t *testing.T) {
	c := &Node{ID: "c", Type: TypeCommand, Program: "sleep", Args: []string{"0.4"}, Input: "none",
		Timeout: 0.15, Retries: 2, RetryFactor: 4, RetryCodes: []int{99}}
	outs := run(t, &Pipeline{Nodes: []*Node{c}}, Options{Mode: ModeFull})
	// 0,15 s → 0,6 s: il secondo tentativo basta (il timeout fa sempre ripetere)
	if oc := outs["c"]; oc.Result.Status != StOK || oc.Result.Attempt != 2 {
		t.Fatalf("%s tentativo %d: %s", oc.Result.Status, oc.Result.Attempt, oc.Result.Message)
	}
	if ScaledMem(&Node{MemLimit: 1000, RetryFactor: 1.5}, 3) != 2250 || ScaledTimeout(c, 1) != 0.15 {
		t.Fatal("scala delle risorse")
	}
}

func TestRetryForEachAndRepeat(t *testing.T) {
	dir := t.TempDir()
	os.Remove(filepath.Join(dir, "count"))
	fe := &Node{ID: "f", Type: TypeForEach, Split: "lines", Body: "script", Lang: "sh", Retries: 1, RetryCodes: []int{75},
		Code: "n=$(cat count 2>/dev/null || echo 0); echo $((n+1)) > count; [ $n -ge 1 ] || exit 75; cat\n"}
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "x\n"), fe}, Edges: []Edge{{"a.out", "f.in"}}}
	outs := run(t, p, Options{Mode: ModeFull})
	if oc := outs["f"]; oc.Result.Status != StOK || oc.Result.Attempt != 2 {
		t.Fatalf("%s %d %s", oc.Result.Status, oc.Result.Attempt, oc.Result.Message)
	}
}

// exportRun esegue lo script bash esportato e ne restituisce lo stdout.
func exportRun(t *testing.T, p *Pipeline) (string, error) {
	t.Helper()
	sh, err := ExportBash(p, "test")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	out, err := exec.Command("bash", f).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			err = fmt.Errorf("%w: %s\n%s", err, ee.Stderr, sh)
		}
	}
	return string(out), err
}

func TestRepeatExportMatchesRun(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash assente")
	}
	type tc struct {
		name string
		in   string
		node func() *Node
	}
	cases := []tc{
		{"converged", "aaaaaaaa\n", func() *Node { n := rep("sed", "s/aa/a/g"); n.Test = TestConverged; return n }},
		{"lines", "1\n2\n3\n4\n5\n", func() *Node { n := rep("sed", "1d"); n.Test, n.Op, n.Value = "lines", "<=", "2"; return n }},
		{"while", "1\n2\n3\n", func() *Node {
			n := rep("sed", "1d")
			n.Check, n.Test, n.Negate = CheckBefore, "empty", true
			return n
		}},
		{"while-none", "", func() *Node {
			n := rep("sed", "1d")
			n.Check, n.Test, n.Negate = CheckBefore, "empty", true
			return n
		}},
		{"limit", "x\n", func() *Node { n := rep("sed", "s/$/x/"); n.Test, n.Pattern, n.MaxIter = "regex", "never", 4; return n }},
		{"command", "a\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "command", Program: "sh",
				Args: []string{"-c", `cat "$0"; echo z`, "{in}"}, Input: "file"}
			n.Test, n.TestProgram, n.TestArgs = "command", "grep", []string{"-q", "^z$"}
			return n
		}},
		{"script-iter", "inizio\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", Code: "cat; echo \"giro $1\"\n", Args: []string{"{iter}"}}
			n.Test, n.Op, n.Value = "lines", ">=", "4"
			return n
		}},
		{"exitcode", "a\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", OkCodes: []int{0, 3},
				Code: "c=$(cat); printf '%s\\nx\\n' \"$c\"; [ \"$(printf '%s\\n' \"$c\" | wc -l)\" -ge 2 ] && exit 3; exit 0\n"}
			n.Test, n.Op, n.Value = "exitcode", "==", "3"
			return n
		}},
		{"outfile", "abcabc\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "command", Program: "sh",
				Args: []string{"-c", `sed 's/c//' "$0" > "$1"`, "{in}", "{out}"}, Input: "file", Output: "file", Test: TestConverged}
			return n
		}},
	}
	for _, c := range cases {
		p := repPipe(c.in, c.node())
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["r"], "out")
		got, err := exportRun(t, p)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != want {
			t.Fatalf("%s: script %q, motore %q", c.name, got, want)
		}
	}
	// limite raggiunto con max_fail: anche lo script termina con un errore
	n := rep("cat")
	n.Test, n.Pattern, n.MaxIter, n.MaxFail = "regex", "never", 3, true
	if _, err := exportRun(t, repPipe("x\n", n)); err == nil {
		t.Fatal("max_fail ignorato dallo script")
	}
	// un giro non riuscito termina lo script con il codice del corpo
	m := rep("sh", "-c", "exit 7")
	m.Test = TestConverged
	_, err := exportRun(t, repPipe("a\n", m))
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 7 {
		t.Fatalf("codice dello script: %v", err)
	}
}

func TestRetryExport(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash assente")
	}
	dir := t.TempDir()
	code := "n=$(cat count 2>/dev/null || echo 0); n=$((n+1)); echo $n > count; [ $n -ge 3 ] || exit 75; echo ok\n"
	mk := func(retries int, codes []int) *Pipeline {
		os.Remove(filepath.Join(dir, "count"))
		c := &Node{ID: "c", Type: TypeScript, Lang: "sh", Code: code, Input: "none", Retries: retries, RetryCodes: codes}
		return &Pipeline{Dir: dir, Nodes: []*Node{c}}
	}
	if out, err := exportRun(t, mk(3, nil)); err != nil || out != "ok\n" {
		t.Fatalf("%q %v", out, err)
	}
	if out, err := exportRun(t, mk(3, []int{75})); err != nil || out != "ok\n" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := exportRun(t, mk(3, []int{9})); err == nil {
		t.Fatal("codice non previsto: nessun errore")
	}
	if _, err := exportRun(t, mk(1, nil)); err == nil {
		t.Fatal("tentativi insufficienti: nessun errore")
	}
	// timeout con fattore: 0,15 s e poi 0,6 s
	if _, err := exec.LookPath("timeout"); err == nil {
		s := &Node{ID: "s", Type: TypeCommand, Program: "sh", Args: []string{"-c", "sleep 0.4; echo fatto"}, Input: "none",
			Timeout: 0.15, Retries: 2, RetryFactor: 4, RetryCodes: []int{99}}
		if out, err := exportRun(t, &Pipeline{Dir: dir, Nodes: []*Node{s}}); err != nil || out != "fatto\n" {
			t.Fatalf("%q %v", out, err)
		}
		s.Retries = 0
		if _, err := exportRun(t, &Pipeline{Dir: dir, Nodes: []*Node{s}}); err == nil {
			t.Fatal("timeout ignorato dallo script")
		}
	}
	// Per ogni: il tentativo ripete tutti gli elementi
	os.Remove(filepath.Join(dir, "count"))
	fe := &Node{ID: "f", Type: TypeForEach, Split: "lines", Body: "script", Lang: "sh", Retries: 1,
		Code: "n=$(cat count 2>/dev/null || echo 0); echo $((n+1)) > count; [ $n -ge 1 ] || exit 75; cat\n"}
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "x\ny\n"), fe}, Edges: []Edge{{"a.out", "f.in"}}}
	if out, err := exportRun(t, p); err != nil || out != "x\ny\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// loopPipeline: un nodo Ripeti e un nodo con tentativi, per gli export a passi.
func loopPipeline(dir string) *Pipeline {
	os.Remove(filepath.Join(dir, "count"))
	r := rep("sed", "s/aa/a/g")
	r.Test = TestConverged
	c := &Node{ID: "c", Type: TypeScript, Lang: "sh", Retries: 2, RetryFactor: 2, MemLimit: 100, RetryCodes: []int{75},
		Code: "n=$(cat count 2>/dev/null || echo 0); n=$((n+1)); echo $n > count; [ $n -ge 2 ] || exit 75; cat; echo \"tentativo $PNS_ATTEMPT$PNS_RETRY\" >&2\n"}
	return &Pipeline{Name: "cicli", Dir: dir, Nodes: []*Node{textIn("a", "aaaaaaaa\n"), r, c},
		Edges: []Edge{{"a.out", "r.in"}, {"r.out", "c.in"}}}
}

func TestLoopStepExports(t *testing.T) {
	dir := t.TempDir()
	p := loopPipeline(dir)
	outs := run(t, p, Options{Mode: ModeFull})
	if data(outs["c"], "out") != "a\n" {
		t.Fatalf("motore: %q %s", data(outs["c"], "out"), outs["c"].Result.Message)
	}
	for _, f := range []string{FormatMake, FormatSnakemake, FormatNextflow, FormatDAGMan} {
		files, err := ExportFiles(p, "t", f)
		if err != nil {
			t.Fatal(err)
		}
		step := files[stepPath(f, "c")]
		switch f {
		case FormatMake:
			// make non ripete: il ciclo dei tentativi è nel passo
			if !strings.Contains(step, "while :; do") {
				t.Errorf("make: ciclo dei tentativi assente\n%s", step)
			}
		case FormatSnakemake:
			sf := files["Snakefile"]
			for _, want := range []string{"retries: 2", "mem_mb=lambda wildcards, attempt: int(round(100 * 2 ** (attempt - 1)))", "PNS_ATTEMPT={resources.attempt}"} {
				if !strings.Contains(sf, want) {
					t.Errorf("Snakefile: %q assente\n%s", want, sf)
				}
			}
		case FormatNextflow:
			nf := nfSources(files) + files["conf/modules.config"]
			for _, want := range []string{"maxRetries = 2", "task.exitStatus in [75]", "Math.pow(2, task.attempt - 1)", "PNS_ATTEMPT=${task.attempt}"} {
				if !strings.Contains(nf, want) {
					t.Errorf("main.nf: %q assente\n%s", want, nf)
				}
			}
		case FormatDAGMan:
			dag := files["pipeline.dag"]
			for _, want := range []string{"RETRY c 2 UNLESS-EXIT 2", "SCRIPT POST c jobs/c.post.sh $RETURN", `VARS c retry="$(RETRY)"`} {
				if !strings.Contains(dag, want) {
					t.Errorf("pipeline.dag: %q assente\n%s", want, dag)
				}
			}
			if sub := files["jobs/c.sub"]; !strings.Contains(sub, "int(100 * pow(2, $(retry)))") || !strings.Contains(sub, "PNS_RETRY=$(retry)") {
				t.Errorf("jobs/c.sub\n%s", sub)
			}
			post := filepath.Join(t.TempDir(), "post.sh")
			os.WriteFile(post, []byte(files["jobs/c.post.sh"]), 0o755)
			for code, want := range map[string]int{"0": 0, "75": 1, "3": 2} {
				err := exec.Command("sh", post, code).Run()
				got := 0
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					got = ee.ExitCode()
				}
				if got != want {
					t.Errorf("post %s: %d, atteso %d", code, got, want)
				}
			}
		}
		if strings.Contains(step, "while :; do") != (f == FormatMake) {
			t.Errorf("%s: ciclo dei tentativi nel passo: %v", f, f != FormatMake)
		}
		// esecuzione reale
		var cmd *exec.Cmd
		switch f {
		case FormatMake:
			if _, err := exec.LookPath("make"); err != nil {
				continue
			}
			cmd = exec.Command("make", "-s")
		case FormatSnakemake:
			if os.Getenv("PNS_TEST_SNAKEMAKE") == "" {
				continue
			}
			cmd = exec.Command("snakemake", "--cores", "1", "-q")
		case FormatNextflow:
			if os.Getenv("PNS_TEST_NEXTFLOW") == "" {
				continue
			}
			cmd = exec.Command("nextflow", "-q", "run", "main.nf", "--publish_all", "true")
		default:
			continue
		}
		out := t.TempDir()
		if err := WriteSteps(files, out); err != nil {
			t.Fatal(err)
		}
		os.Remove(filepath.Join(dir, "count"))
		cmd.Dir = out
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", f, err, b)
		}
		work := filepath.Join(out, "work")
		if f == FormatNextflow {
			work = filepath.Join(out, "results")
		}
		compareWork(t, f, p, outs, work)
		if b, _ := os.ReadFile(filepath.Join(dir, "count")); strings.TrimSpace(string(b)) != "2" {
			t.Errorf("%s: tentativi %q", f, b)
		}
	}
}

func TestRepeatCWL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		node func() *Node
	}{
		{"converged", "aaaaaaaa\n", func() *Node { n := rep("sed", "s/aa/a/g"); n.Test, n.MaxIter = TestConverged, 6; return n }},
		{"lines", "1\n2\n3\n4\n5\n", func() *Node {
			n := rep("sed", "1d")
			n.Test, n.Op, n.Value, n.MaxIter = "lines", "<=", "2", 6
			return n
		}},
		{"while", "1\n2\n3\n", func() *Node {
			n := rep("sed", "1d")
			n.Check, n.Test, n.Negate, n.MaxIter = CheckBefore, "empty", true, 5
			return n
		}},
		{"limit", "x\n", func() *Node { n := rep("sed", "s/$/x/"); n.Test, n.Pattern, n.MaxIter = "regex", "never", 3; return n }},
		{"iter", "inizio\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", Code: "cat; echo \"giro $1\"\n", Args: []string{"{iter}"}}
			n.Test, n.Op, n.Value, n.MaxIter = "lines", ">=", "4", 5
			return n
		}},
		{"exitcode", "a\n", func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", OkCodes: []int{0, 3}, MaxIter: 4,
				Code: "c=$(cat); printf '%s\\nx\\n' \"$c\"; [ \"$(printf '%s\\n' \"$c\" | wc -l)\" -ge 2 ] && exit 3; exit 0\n"}
			n.Test, n.Op, n.Value = "exitcode", "==", "3"
			return n
		}},
	}
	for _, c := range cases {
		p := repPipe(c.in, c.node())
		p.Dir = t.TempDir()
		ex, err := ExportCWL(p, "t")
		if err != nil {
			t.Fatal(err)
		}
		wf := ex.Files["workflow.cwl"]
		if !strings.Contains(wf, "r_it2") || !strings.Contains(strings.Join(ex.Notes, "\n"), "r:") {
			t.Fatalf("%s: giri non srotolati\n%v", c.name, ex.Notes)
		}
		if os.Getenv("PNS_TEST_CWL") == "" {
			continue
		}
		if _, err := exec.LookPath("cwltool"); err != nil {
			t.Skip("cwltool non disponibile")
		}
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["r"], "out")
		dir := t.TempDir()
		for name, content := range ex.Files {
			os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
		}
		cmd := exec.Command("cwltool", "--quiet", "--outdir", filepath.Join(dir, "out"), "workflow.cwl", "inputs.yml")
		cmd.Dir = dir
		b, err := cmd.Output()
		if err != nil {
			var ee *exec.ExitError
			errors.As(err, &ee)
			t.Fatalf("%s: cwltool: %v\n%s\n%s", c.name, err, ee.Stderr, wf)
		}
		var res map[string]struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, b)
		}
		got, _ := os.ReadFile(res["r"].Path)
		if string(got) != want {
			t.Fatalf("%s: cwltool %q, motore %q", c.name, got, want)
		}
	}
}

func TestRepeatGalaxy(t *testing.T) {
	if _, err := exec.LookPath("gawk"); err != nil {
		t.Skip("gawk assente")
	}
	cases := []struct {
		name     string
		in       string
		wrappers bool
		node     func() *Node
	}{
		{"lines", "1\n2\n3\n4\n5\n", false, func() *Node {
			n := rep("sed", "1d")
			n.Test, n.Op, n.Value, n.MaxIter = "lines", "<=", "2", 6
			return n
		}},
		{"while", "1\n2\n3\n", false, func() *Node {
			n := rep("sed", "1d")
			n.Check, n.Test, n.Negate, n.MaxIter = CheckBefore, "empty", true, 5
			return n
		}},
		{"regex", "a\n", false, func() *Node {
			n := rep("sed", "s/$/a/")
			n.Test, n.Pattern, n.MaxIter = "regex", "aaaa", 8
			return n
		}},
		{"converged", "aaaaaaaa\n", true, func() *Node { n := rep("sed", "s/aa/a/g"); n.Test, n.MaxIter = TestConverged, 6; return n }},
		{"script", "1\n2\n3\n4\n", true, func() *Node {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", Code: "tail -n +2\n", MaxIter: 6}
			n.Test, n.Op, n.Value = "lines", "<", "2"
			return n
		}},
	}
	for _, c := range cases {
		p := repPipe(c.in, c.node())
		p.Dir = t.TempDir()
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["r"], "out")
		res, ex := emulateGalaxy(t, p, GalaxyOptions{Wrappers: c.wrappers})
		if !ex.OK {
			t.Fatalf("%s: non tradotto: %+v", c.name, ex.Notes)
		}
		got := ""
		for _, v := range res {
			got = v
		}
		if got != want {
			t.Fatalf("%s: Galaxy %q, motore %q\n%s", c.name, got, want, ex.Workflow)
		}
	}
	// senza wrapper la condizione "dati invariati" non si traduce
	n := rep("sed", "s/aa/a/g")
	n.Test = TestConverged
	ex, err := ExportGalaxy(repPipe("a\n", n), GalaxyOptions{})
	if err != nil || ex.OK {
		t.Fatalf("converged senza wrapper accettato: %v", err)
	}
}

func TestRetryNotStreamed(t *testing.T) {
	dir := t.TempDir()
	c := &Node{ID: "c", Type: TypeScript, Lang: "sh", Retries: 2,
		Code: "n=$(cat count 2>/dev/null || echo 0); echo $((n+1)) > count; [ $n -ge 1 ] || exit 3; cat\n"}
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "x\n"), cmd("b", "cat"), c, cmd("d", "cat")},
		Edges: []Edge{{"a.out", "b.in"}, {"b.out", "c.in"}, {"c.out", "d.in"}}}
	outs := run(t, p, Options{Mode: ModeFull, Stream: true})
	if oc := outs["d"]; data(oc, "out") != "x\n" || outs["c"].Result.Attempt != 2 {
		t.Fatalf("%q, tentativo %d: %s", data(oc, "out"), outs["c"].Result.Attempt, outs["c"].Result.Message)
	}
}
