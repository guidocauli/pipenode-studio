// PipeNode Studio — Guido Cauli
//
// Riepilogo dei job di un'invocazione Galaxy (jobs.json con le metriche):
// per tool tempo reale, tempo CPU, picco di memoria, memoria e core
// assegnati; segnala la memoria assegnata molto superiore a quella usata.

package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// GxToolStat riassume i job di un tool (o, in Total, di tutto il run).
type GxToolStat struct {
	Tool    string  `json:"tool"`
	Jobs    int     `json:"jobs"`
	Failed  int     `json:"failed,omitempty"`
	WallS   float64 `json:"wall_s"`             // somma dei tempi reali
	CPUS    float64 `json:"cpu_s"`              // somma dei tempi CPU
	PeakMB  float64 `json:"peak_mb"`            // picco di memoria massimo
	AllocMB float64 `json:"alloc_mb,omitempty"` // memoria assegnata massima
	Cores   int     `json:"cores,omitempty"`    // core assegnati (massimo)
	Metrics bool    `json:"metrics,omitempty"`  // almeno un job con metriche
}

// GxJobsSummary è il riepilogo dei job di un'invocazione.
type GxJobsSummary struct {
	Tools []GxToolStat `json:"tools"`
	Total GxToolStat   `json:"total"`
}

func metricFloat(m map[string]any) (float64, bool) {
	s := str(m["raw_value"])
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// GxJobsSummaryFile legge jobs.json (scritto dal nodo Galaxy) e lo riassume.
func GxJobsSummaryFile(path string) (*GxJobsSummary, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var jobs []map[string]any
	if err := json.Unmarshal(b, &jobs); err != nil {
		return nil, err
	}
	return SummarizeGxJobs(jobs), nil
}

// SummarizeGxJobs riassume i job per tool (id breve), in ordine di tempo reale.
func SummarizeGxJobs(jobs []map[string]any) *GxJobsSummary {
	by := map[string]*GxToolStat{}
	s := &GxJobsSummary{Total: GxToolStat{Tool: "total"}}
	add := func(t *GxToolStat, wall, cpu, peak, alloc float64, cores int, failed, metrics bool) {
		t.Jobs++
		if failed {
			t.Failed++
		}
		t.WallS += wall
		t.CPUS += cpu
		if peak > t.PeakMB {
			t.PeakMB = peak
		}
		if alloc > t.AllocMB {
			t.AllocMB = alloc
		}
		if cores > t.Cores {
			t.Cores = cores
		}
		t.Metrics = t.Metrics || metrics
	}
	for _, j := range jobs {
		tool := shortToolID(str(j["tool_id"]))
		var wall, cpu, peak, alloc float64
		cores := 0
		metrics := false
		for _, mv := range anyList(j["metrics"]) {
			m, _ := mv.(map[string]any)
			if m == nil {
				continue
			}
			v, ok := metricFloat(m)
			if !ok {
				continue
			}
			switch str(m["name"]) {
			case "runtime_seconds":
				wall, metrics = v, true
			case "cpu.stat.usage_usec": // cgroup v2
				cpu = v / 1e6
			case "cpuacct.usage": // cgroup v1, nanosecondi
				if cpu == 0 {
					cpu = v / 1e9
				}
			case "memory.peak": // cgroup v2, byte
				peak = v / (1 << 20)
			case "memory.max_usage_in_bytes": // cgroup v1
				if peak == 0 {
					peak = v / (1 << 20)
				}
			case "galaxy_memory_mb":
				alloc = v
			case "galaxy_slots":
				cores = int(v)
			}
		}
		failed := str(j["state"]) == "error" || str(j["state"]) == "failed"
		t := by[tool]
		if t == nil {
			t = &GxToolStat{Tool: tool}
			by[tool] = t
		}
		add(t, wall, cpu, peak, alloc, cores, failed, metrics)
		add(&s.Total, wall, cpu, peak, alloc, cores, failed, metrics)
	}
	for _, t := range by {
		s.Tools = append(s.Tools, *t)
	}
	sort.Slice(s.Tools, func(i, j int) bool {
		if s.Tools[i].WallS != s.Tools[j].WallS {
			return s.Tools[i].WallS > s.Tools[j].WallS
		}
		return s.Tools[i].Tool < s.Tools[j].Tool
	})
	return s
}

// Oversized: la memoria assegnata supera di molto il picco usato (almeno 1 GB
// assegnato e almeno 4 volte il picco).
func (t GxToolStat) Oversized() bool {
	return t.PeakMB > 0 && t.AllocMB >= 1024 && t.AllocMB >= 4*t.PeakMB
}

func fmtSecs(s float64) string {
	switch {
	case s <= 0:
		return "-"
	case s < 120:
		return fmt.Sprintf("%.0f s", s)
	case s < 7200:
		return fmt.Sprintf("%.1f min", s/60)
	}
	return fmt.Sprintf("%.1f h", s/3600)
}

func fmtMB(mb float64) string {
	switch {
	case mb <= 0:
		return "-"
	case mb < 1024:
		return fmt.Sprintf("%.0f MB", mb)
	}
	return fmt.Sprintf("%.1f GB", mb/1024)
}

// Line è la riga riassuntiva dei totali.
func (s *GxJobsSummary) Line() string {
	t := s.Total
	return i18n.T("eng.gx.jobs_line", t.Jobs, fmtSecs(t.WallS), fmtSecs(t.CPUS), fmtMB(t.PeakMB))
}

// Text è la tabella per tool (testo a colonne) con le note sulla memoria.
func (s *GxJobsSummary) Text() string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, i18n.T("eng.gx.jobs_header"))
	row := func(t GxToolStat) {
		jobs := strconv.Itoa(t.Jobs)
		if t.Failed > 0 {
			jobs += fmt.Sprintf(" (%d ✗)", t.Failed)
		}
		cores := "-"
		if t.Cores > 0 {
			cores = strconv.Itoa(t.Cores)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", t.Tool, jobs, fmtSecs(t.WallS), fmtSecs(t.CPUS), fmtMB(t.PeakMB), fmtMB(t.AllocMB), cores)
	}
	for _, t := range s.Tools {
		row(t)
	}
	tot := s.Total
	tot.Tool = i18n.T("eng.gx.jobs_total")
	row(tot)
	tw.Flush()
	for _, t := range s.Tools {
		if t.Oversized() {
			b.WriteString(i18n.T("eng.gx.jobs_oversized", t.Tool, fmtMB(t.AllocMB), fmtMB(t.PeakMB)) + "\n")
		}
	}
	return b.String()
}

// Compact è il riepilogo per un pannello stretto: una riga per tool e una
// nota unica per i tool con memoria sovradimensionata.
func (s *GxJobsSummary) Compact() string {
	var b strings.Builder
	for _, t := range s.Tools {
		parts := []string{t.Tool, i18n.T("eng.gx.jobs_n", t.Jobs)}
		if t.Failed > 0 {
			parts = append(parts, i18n.T("eng.gx.jobs_failed", t.Failed))
		}
		if t.WallS > 0 {
			parts = append(parts, fmtSecs(t.WallS))
		}
		if t.CPUS > 0 {
			parts = append(parts, "CPU "+fmtSecs(t.CPUS))
		}
		if t.PeakMB > 0 || t.AllocMB > 0 {
			parts = append(parts, fmtMB(t.PeakMB)+" / "+fmtMB(t.AllocMB))
		}
		b.WriteString(strings.Join(parts, " · ") + "\n")
	}
	var over []string
	alloc, peak := 0.0, 0.0
	for _, t := range s.Tools {
		if t.Oversized() {
			over = append(over, t.Tool)
			if t.AllocMB > alloc {
				alloc = t.AllocMB
			}
			if t.PeakMB > peak {
				peak = t.PeakMB
			}
		}
	}
	if len(over) > 0 {
		b.WriteString("\n" + i18n.T("eng.gx.jobs_oversized_all", strings.Join(over, ", "), fmtMB(alloc), fmtMB(peak)) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
