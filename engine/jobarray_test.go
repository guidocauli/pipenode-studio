// PipeNode Studio — Guido Cauli

//go:build !windows

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Un Per ogni con array: un job array per tutti i lotti, diviso secondo il
// massimo di job in coda; elementi in ordine, errori per elemento, ripresa.
func TestForEachJobArray(t *testing.T) {
	for _, kind := range []string{ClusterSlurm, ClusterHTCondor} {
		t.Run(kind, func(t *testing.T) {
			fake := fakeCluster(t)
			p := sheetPipe(SplitSamplesheet, &Node{Program: "sh", Args: []string{"-c", `echo "$0/$1:$(cat)"; [ "$0" != C ] || [ -e ok ] || exit 4`, "{item}", "{col:n}"},
				Batch: 2, Workers: 2, Array: true},
				"id,n\nA,1\nB,2\nC,3\nD,4\nE,5\nF,6\nG,7\n")
			p.Dir = t.TempDir()
			// 4 lotti, al massimo 3 in coda: due job array (3 + 1 compiti)
			p.Settings = &Settings{Cluster: kind, MaxQueued: 3, SubmitRate: 100}
			p.Nodes[0].Local = true
			ck, err := OpenCheckpointDir(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			outs, err := Run(context.Background(), p, Options{Mode: ModeFull, Checkpoint: ck}, nil)
			if err != nil {
				t.Fatal(err)
			}
			oc := outs["each"]
			if oc.Result.Status != StError || !strings.Contains(oc.Result.Message, "C") {
				t.Errorf("elemento C non riuscito non segnalato: %s %q", oc.Result.Status, oc.Result.Message)
			}
			subs := 0
			if kind == ClusterSlurm {
				args, _ := filepath.Glob(filepath.Join(fake, "*.args"))
				for _, a := range args {
					b, _ := os.ReadFile(a)
					if !strings.Contains(string(b), "--array=0-") || !strings.Contains(string(b), "%2") {
						t.Errorf("sbatch senza --array e limite:\n%s", b)
					}
					subs++
				}
			} else {
				ss, _ := filepath.Glob(filepath.Join(fake, "*.sub"))
				for _, s := range ss {
					b, _ := os.ReadFile(s)
					if !strings.Contains(string(b), "max_materialize = 2") || !strings.Contains(string(b), "arguments = $(Process)") {
						t.Errorf("file di submit senza array:\n%s", b)
					}
					subs++
				}
			}
			if subs != 2 {
				t.Errorf("job array sottomessi: %d, attesi 2", subs)
			}
			// ripresa: solo il lotto con l'elemento non riuscito si riesegue
			os.WriteFile(filepath.Join(p.Dir, "ok"), nil, 0o644)
			before := subs
			outs, err = Run(context.Background(), p, Options{Mode: ModeFull, Checkpoint: ck, Resume: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := "A/1:A,1\nB/2:B,2\nC/3:C,3\nD/4:D,4\nE/5:E,5\nF/6:F,6\nG/7:G,7\n"
			if got := data(outs["each"], "out"); got != want {
				t.Errorf("%q, atteso %q (%s)", got, want, outs["each"].Result.Message)
			}
			n := 0
			if kind == ClusterSlurm {
				a, _ := filepath.Glob(filepath.Join(fake, "*.args"))
				n = len(a)
			} else {
				a, _ := filepath.Glob(filepath.Join(fake, "*.sub"))
				n = len(a)
			}
			if n != before+1 {
				t.Errorf("ripresa: %d job array, atteso 1", n-before)
			}
		})
	}
}

// Controllo della coda: mai più di max_queued job insieme e un solo squeue
// per ciclo di controllo per tutti i job.
func TestClusterQueueControl(t *testing.T) {
	fake := fakeCluster(t)
	var sheet strings.Builder
	sheet.WriteString("id,n\n")
	for i := 0; i < 12; i++ {
		sheet.WriteString(string(rune('a'+i)) + ",1\n")
	}
	p := sheetPipe(SplitSamplesheet, &Node{Program: "sh", Args: []string{"-c", `sleep 0.2; echo "$0"`, "{item}"}, Workers: 12}, sheet.String())
	p.Dir = t.TempDir()
	p.Settings = &Settings{Cluster: ClusterSlurm, MaxQueued: 4, SubmitRate: 50}
	p.Nodes[0].Local = true
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if outs["each"].Result.Status != StOK || strings.Count(data(outs["each"], "out"), "\n") != 12 {
		t.Fatalf("Per ogni: %s %q", outs["each"].Result.Message, data(outs["each"], "out"))
	}
	b, _ := os.ReadFile(filepath.Join(fake, "queued.log"))
	for _, l := range strings.Fields(string(b)) {
		if k, _ := strconv.Atoi(l); k > 3 {
			t.Errorf("job in coda alla sottomissione: %s (massimo 4, compreso il nuovo)", l)
		}
	}
	t.Logf("in coda: %s", strings.Fields(string(b)))
	calls, _ := os.ReadFile(filepath.Join(fake, "squeue.calls"))
	t.Logf("squeue: %d", strings.Count(string(calls), "\n"))
	if n := strings.Count(string(calls), "\n"); n == 0 || n > 60 {
		t.Errorf("comandi squeue: %d", n)
	}
}
