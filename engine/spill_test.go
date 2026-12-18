// PipeNode Studio — Guido Cauli

//go:build !windows

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Output grandi degli elementi su disco, ripresa dopo un'interruzione a metà
// e file temporanei cancellati a fine run.
func TestForEachSpillAndResume(t *testing.T) {
	old := SpoolThreshold
	SpoolThreshold = 64
	defer func() { SpoolThreshold = old }()
	var sheet strings.Builder
	sheet.WriteString("id,n\n")
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&sheet, "s%02d,%d\n", i, i)
	}
	p := sheetPipe(SplitSamplesheet, &Node{Program: "sh", Args: []string{"-c",
		`[ "$1" -lt 8 ] || [ -e go ] || sleep 30; i=0; while [ $i -lt 20 ]; do echo "$0 riga $i"; i=$((i+1)); done`, "{item}", "{col:n}"}, Workers: 4}, sheet.String())
	p.Dir = t.TempDir()
	ck, err := OpenCheckpointDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		// interruzione quando i primi elementi sono salvati
		for i := 0; i < 200; i++ {
			time.Sleep(50 * time.Millisecond)
			if n, _ := ck.Info(); n >= 8 {
				break
			}
		}
		cancel()
	}()
	first, _ := Run(ctx, p, Options{Mode: ModeFull, Checkpoint: ck}, nil)
	saved, _ := ck.Info()
	t.Logf("primo run: %s (%d salvati)", first["each"].Result.Message, saved)
	if saved < 8 {
		t.Fatalf("elementi salvati prima dell'interruzione: %d", saved)
	}
	os.WriteFile(filepath.Join(p.Dir, "go"), nil, 0o644)
	var results []Result
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, Checkpoint: ck, Resume: true}, func(r Result) { results = append(results, r) })
	if err != nil {
		t.Fatal(err)
	}
	oc := outs["each"]
	if oc.Result.Status != StOK || !strings.Contains(oc.Result.Message, "8") {
		t.Fatalf("ripresa: %s %q", oc.Result.Status, oc.Result.Message)
	}
	b, err := oc.Outputs["out"].Bytes()
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	var want strings.Builder
	for i := 0; i < 20; i++ {
		for j := 0; j < 20; j++ {
			fmt.Fprintf(&want, "s%02d riga %d\n", i, j)
		}
	}
	if got != want.String() {
		t.Fatalf("output dopo la ripresa: %d byte, attesi %d: %s %q", len(got), want.Len(), oc.Result.Message, oc.Result.Err.Text)
	}
	sp, _ := SpoolDir()
	if left, _ := filepath.Glob(filepath.Join(sp, "item-*")); len(left) > 0 {
		t.Errorf("output temporanei rimasti: %d", len(left))
	}
}
