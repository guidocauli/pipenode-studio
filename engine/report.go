// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Report HTML di un run registrato nello storico: riepilogo, variabili,
// diagramma temporale dei nodi, tabella con tempi e risorse, errori con lo
// stderr, output con dimensione e impronta. Un solo file senza risorse
// esterne, leggibile nel browser e stampabile, nella lingua dell'interfaccia.

package engine

import (
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// WriteRunReport scrive il report HTML del run in path.
func WriteRunReport(rec *RunRecord, path string) error {
	return os.WriteFile(path, []byte(RunReportHTML(rec)), 0o644)
}

// RunReportHTML è il report HTML del run.
func RunReportHTML(rec *RunRecord) string {
	T := i18n.T
	esc := html.EscapeString
	var b strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&b, f, a...) }

	dur := rec.End.Sub(rec.Start)
	counts := map[string]int{}
	cached, resumed, retried := 0, 0, 0
	for _, n := range rec.Nodes {
		counts[n.Status]++
		if n.Cached {
			cached++
		}
		if n.Resumed {
			resumed++
		}
		if n.Attempt > 1 {
			retried++
		}
	}
	title := rec.Pipeline
	if title == "" {
		title = T("report.untitled")
	}
	state, stateCls := T("report.ok"), "ok"
	if !rec.OK {
		state, stateCls = T("report.failed"), "err"
	}

	w("<!DOCTYPE html>\n<html lang=\"%s\"><head><meta charset=\"utf-8\">\n", esc(i18n.Lang()))
	w("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	w("<meta name=\"generator\" content=\"PipeNode Studio %s\">\n", esc(rec.PipeNode))
	w("<title>%s — %s</title>\n<style>%s</style></head><body>\n", esc(T("report.title")), esc(title), reportCSS)

	// intestazione
	w("<header><div class=\"kicker\">%s</div><h1>%s</h1>\n", esc(T("report.title")), esc(title))
	w("<div class=\"meta\"><span class=\"badge %s\">%s</span> <span>%s</span> <span>%s</span></div></header>\n",
		stateCls, esc(state), esc(T("report.run")+" "+rec.ID), esc(rec.Start.Format("2006-01-02 15:04:05")))
	if rec.Error != "" {
		w("<p class=\"error\">%s</p>\n", esc(rec.Error))
	}

	// riepilogo
	w("<section class=\"cards\">\n")
	card := func(label, value string) {
		w("<div class=\"card\"><div class=\"v\">%s</div><div class=\"l\">%s</div></div>\n", esc(value), esc(label))
	}
	card(T("report.duration"), FmtMillis(float64(dur.Milliseconds())))
	card(T("report.nodes_count"), fmt.Sprint(len(rec.Nodes)))
	card(T("report.nodes_ok"), fmt.Sprint(counts[StOK]))
	card(T("report.nodes_error"), fmt.Sprint(counts[StError]+counts[StBlocked]+counts[StCancelled]))
	if cached+resumed > 0 {
		card(T("report.reused"), fmt.Sprint(cached+resumed))
	}
	if retried > 0 {
		card(T("report.retried"), fmt.Sprint(retried))
	}
	w("</section>\n")

	// esecuzione e variabili
	w("<section><h2>%s</h2><table class=\"kv\">\n", esc(T("report.execution")))
	kv := func(k, v string) {
		if v != "" {
			w("<tr><th>%s</th><td>%s</td></tr>\n", esc(k), esc(v))
		}
	}
	kv(T("report.start"), rec.Start.Format(time.RFC3339))
	kv(T("report.end"), rec.End.Format(time.RFC3339))
	kv(T("report.mode"), rec.Mode)
	kv(T("report.host"), rec.Host)
	kv(T("report.user"), rec.User)
	kv(T("report.os"), rec.OS)
	kv(T("report.version"), "PipeNode Studio "+rec.PipeNode)
	kv(T("report.file"), rec.File)
	kv("SHA-256", rec.FileSHA256)
	w("</table>\n")
	if len(rec.Vars) > 0 {
		var names []string
		for k := range rec.Vars {
			names = append(names, k)
		}
		sort.Strings(names)
		w("<h3>%s</h3><table class=\"kv\">\n", esc(T("report.vars")))
		for _, k := range names {
			w("<tr><th><code>%s</code></th><td><code>%s</code></td></tr>\n", esc(k), esc(rec.Vars[k]))
		}
		w("</table>\n")
	}
	w("</section>\n")

	// diagramma temporale
	if rows := rec.Profile(); len(rows) > 0 {
		w("<section><h2>%s</h2>\n%s</section>\n", esc(T("report.timeline")), reportGantt(rows, float64(dur.Milliseconds())))
	}

	// nodi
	w("<section><h2>%s</h2><div class=\"scroll\"><table class=\"grid\">\n<thead><tr>", esc(T("report.nodes")))
	for _, h := range []string{T("report.col.node"), T("report.col.type"), T("report.col.status"), T("report.col.time"), T("report.col.cpu"),
		T("report.col.mem"), T("report.col.cores"), T("report.col.tool"), T("report.col.notes")} {
		w("<th>%s</th>", esc(h))
	}
	w("</tr></thead><tbody>\n")
	for _, n := range rec.Nodes {
		var notes []string
		if n.Cached {
			notes = append(notes, T("report.cached"))
		}
		if n.Resumed {
			notes = append(notes, T("report.resumed"))
		}
		if n.Attempt > 1 {
			notes = append(notes, fmt.Sprintf(T("report.attempt"), n.Attempt))
		}
		if n.Iterations > 0 {
			notes = append(notes, fmt.Sprintf(T("report.iterations"), n.Iterations))
		}
		if n.Job != "" {
			notes = append(notes, n.Job)
		}
		if n.Where != "" {
			notes = append(notes, n.Where)
		}
		if n.Message != "" {
			notes = append(notes, n.Message)
		}
		tool := n.Tool
		if n.Version != "" { // la prima riga di --version di solito nomina già il programma
			tool = n.Version
		}
		w("<tr><td><b>%s</b><div class=\"sub\"><code>%s</code></div></td><td>%s</td><td><span class=\"st %s\">%s</span></td>",
			esc(n.Name), esc(n.ID), esc(n.Type), esc(n.Status), esc(StatusWord(n.Status)))
		w("<td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td>",
			esc(msOrDash(n.Ms, n.Status)), esc(msOrDash(n.CPUMs, n.Status)), esc(bytesOrDash(n.MaxRSS)), esc(intOrDash(n.Cores)))
		w("<td class=\"tool\">%s</td><td>%s</td></tr>\n", esc(tool), esc(strings.Join(notes, " · ")))
	}
	w("</tbody></table></div></section>\n")

	// job dei nodi Galaxy
	for _, n := range rec.Nodes {
		f := n.Reports[ReportGxJobs]
		if f == "" || isURL(f) {
			continue
		}
		s, err := GxJobsSummaryFile(filepath.Join(rec.Dir, filepath.FromSlash(f)))
		if err != nil || s.Total.Jobs == 0 {
			continue
		}
		w("<section><h2>%s</h2><p>%s</p><div class=\"scroll\"><table class=\"grid\">\n<thead><tr>",
			esc(fmt.Sprintf(T("report.gx_jobs"), n.Name)), esc(s.Line()))
		for _, h := range strings.Split(T("eng.gx.jobs_header"), "\t") {
			w("<th>%s</th>", esc(h))
		}
		w("</tr></thead><tbody>\n")
		for i, t := range append(s.Tools, GxToolStat{}) {
			total := i == len(s.Tools)
			if total {
				t = s.Total
				t.Tool = T("eng.gx.jobs_total")
			}
			jobs := strconv.Itoa(t.Jobs)
			if t.Failed > 0 {
				jobs += fmt.Sprintf(" (%d ✗)", t.Failed)
			}
			cores := "-"
			if t.Cores > 0 {
				cores = strconv.Itoa(t.Cores)
			}
			cls := ""
			if t.Oversized() && !total {
				cls = ` class="warn"`
			} else if total {
				cls = ` class="total"`
			}
			w("<tr%s><td class=\"tool\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td></tr>\n",
				cls, esc(t.Tool), esc(jobs), esc(fmtSecs(t.WallS)), esc(fmtSecs(t.CPUS)), esc(fmtMB(t.PeakMB)), esc(fmtMB(t.AllocMB)), esc(cores))
		}
		w("</tbody></table></div>")
		for _, t := range s.Tools {
			if t.Oversized() {
				w("<p class=\"sub\">%s</p>", esc(T("eng.gx.jobs_oversized", t.Tool, fmtMB(t.AllocMB), fmtMB(t.PeakMB))))
			}
		}
		w("</section>\n")
	}

	// errori
	var errs []NodeRecord
	for _, n := range rec.Nodes {
		if n.Status == StError {
			errs = append(errs, n)
		}
	}
	if len(errs) > 0 {
		w("<section><h2>%s</h2>\n", esc(T("report.errors")))
		for _, n := range errs {
			w("<div class=\"errbox\"><h3>%s <span class=\"sub\">%s</span></h3><p>%s</p>", esc(n.Name), esc(fmt.Sprintf(T("report.exit_code"), n.ExitCode)), esc(n.Message))
			if n.Command != "" {
				w("<p><code>%s</code></p>", esc(n.Command))
			}
			if n.Stderr != "" {
				w("<pre>%s</pre>", esc(n.Stderr))
			}
			w("</div>\n")
		}
		w("</section>\n")
	}

	// output
	w("<section><h2>%s</h2><div class=\"scroll\"><table class=\"grid\">\n<thead><tr><th>%s</th><th>%s</th><th>%s</th><th>SHA-256</th></tr></thead><tbody>\n",
		esc(T("report.outputs")), esc(T("report.col.node")), esc(T("report.col.port")), esc(T("report.col.size")))
	for _, n := range rec.Nodes {
		var ports []string
		for p := range n.Outputs {
			ports = append(ports, p)
		}
		sort.Strings(ports)
		for _, p := range ports {
			d := n.Outputs[p]
			if p == "err" && d.Size == 0 {
				continue
			}
			w("<tr><td>%s</td><td><code>%s</code></td><td class=\"num\">%s</td><td><code class=\"hash\">%s</code></td></tr>\n",
				esc(n.Name), esc(p), esc(fmtBytes(int64(d.Size))), esc(d.SHA256))
		}
	}
	w("</tbody></table></div></section>\n")

	w("<footer>%s</footer>\n</body></html>\n", esc(fmt.Sprintf(T("report.footer"), rec.PipeNode, time.Now().Format("2006-01-02 15:04"))))
	return b.String()
}

func msOrDash(ms float64, status string) string {
	if ms <= 0 && !profiled(status) {
		return "—"
	}
	return FmtMillis(ms)
}

func bytesOrDash(b int64) string {
	if b <= 0 {
		return "—"
	}
	return fmtBytes(b)
}

func intOrDash(n int) string {
	if n <= 0 {
		return "—"
	}
	return fmt.Sprint(n)
}

// reportGantt disegna il diagramma temporale dei nodi in SVG.
func reportGantt(rows []ProfileRow, totalMs float64) string {
	end := totalMs
	for _, r := range rows {
		end = math.Max(end, r.Start+r.Dur)
	}
	if end <= 0 {
		end = 1
	}
	const labelW, barW, rowH = 220.0, 640.0, 22.0
	h := float64(len(rows))*rowH + 30
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="gantt" viewBox="0 0 %.0f %.0f" role="img" xmlns="http://www.w3.org/2000/svg">`, labelW+barW+70, h)
	// griglia: quattro tacche
	for i := 0; i <= 4; i++ {
		x := labelW + barW*float64(i)/4
		fmt.Fprintf(&b, `<line x1="%.1f" y1="0" x2="%.1f" y2="%.0f" class="grid"/>`, x, x, h-18)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.0f" class="tick" text-anchor="middle">%s</text>`, x, h-4, html.EscapeString(FmtMillis(end*float64(i)/4)))
	}
	for i, r := range rows {
		y := float64(i) * rowH
		label := r.Label
		if label == "" {
			label = r.Node
		}
		if len([]rune(label)) > 30 {
			label = string([]rune(label)[:29]) + "…"
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.1f" class="lbl" text-anchor="end">%s</text>`, labelW-8, y+15, html.EscapeString(label))
		x := labelW + barW*r.Start/end
		wd := math.Max(barW*r.Dur/end, 2)
		cls := "bar " + r.Status
		if r.Cached || r.Resumd {
			cls += " reused"
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" rx="3" class="%s"><title>%s — %s</title></rect>`,
			x, y+4, wd, rowH-8, cls, html.EscapeString(label), html.EscapeString(FmtMillis(r.Dur)))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="dur">%s</text>`, x+wd+5, y+15, html.EscapeString(FmtMillis(r.Dur)))
	}
	b.WriteString("</svg>")
	return b.String()
}

const reportCSS = `
:root { --fg:#1d232b; --muted:#5b6672; --line:#dfe3e8; --bg:#ffffff; --panel:#f5f7f9; --ok:#1f8a5b; --err:#c2413b; --warn:#b7791f; --accent:#1c7c8c; }
* { box-sizing: border-box; }
body { font: 15px/1.5 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; color: var(--fg); background: var(--bg); max-width: 1100px; margin: 0 auto; padding: 32px 28px 48px; }
header { border-bottom: 2px solid var(--fg); padding-bottom: 14px; margin-bottom: 22px; }
.kicker { text-transform: uppercase; letter-spacing: .08em; font-size: 12px; color: var(--muted); }
h1 { font-size: 30px; margin: 4px 0 8px; }
h2 { font-size: 19px; margin: 30px 0 10px; padding-bottom: 4px; border-bottom: 1px solid var(--line); }
h3 { font-size: 15px; margin: 18px 0 6px; }
.meta { display: flex; gap: 14px; flex-wrap: wrap; align-items: center; color: var(--muted); }
.badge { display: inline-block; padding: 2px 10px; border-radius: 999px; font-weight: 600; color: #fff; }
.badge.ok { background: var(--ok); } .badge.err { background: var(--err); }
.error { color: var(--err); font-weight: 600; }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 12px; }
.card { background: var(--panel); border: 1px solid var(--line); border-radius: 8px; padding: 12px 14px; }
.card .v { font-size: 24px; font-weight: 650; font-variant-numeric: tabular-nums; }
.card .l { color: var(--muted); font-size: 13px; }
table { border-collapse: collapse; width: 100%; }
.kv th { text-align: left; font-weight: 500; color: var(--muted); width: 190px; padding: 3px 12px 3px 0; vertical-align: top; }
.kv td { padding: 3px 0; word-break: break-all; }
.grid th, .grid td { border-bottom: 1px solid var(--line); padding: 7px 8px; text-align: left; vertical-align: top; }
.grid th { font-size: 12px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); background: var(--panel); }
.num { text-align: right !important; font-variant-numeric: tabular-nums; white-space: nowrap; }
.sub { color: var(--muted); font-size: 12px; font-weight: 400; }
.tool { font-size: 13px; color: var(--muted); word-break: break-all; }
.scroll { overflow-x: auto; }
code { font: 13px/1.4 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
code.hash { font-size: 11px; color: var(--muted); word-break: break-all; }
.st { display: inline-block; padding: 1px 8px; border-radius: 4px; font-size: 12px; font-weight: 600; background: var(--panel); border: 1px solid var(--line); }
.st.ok { color: var(--ok); } .st.error, .st.blocked, .st.cancelled { color: var(--err); } .st.skipped, .st.waiting { color: var(--muted); }
.errbox { border-left: 4px solid var(--err); background: #fdf3f2; padding: 8px 14px; margin: 12px 0; border-radius: 0 6px 6px 0; }
.errbox h3 { margin: 4px 0; }
tr.warn td { background: #fff7e0; }
tr.total td { font-weight: 600; }
pre { background: #1d232b; color: #e9edf1; padding: 10px 12px; border-radius: 6px; overflow-x: auto; font: 12.5px/1.45 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; white-space: pre-wrap; }
svg.gantt { width: 100%; height: auto; font-family: inherit; }
svg .grid { stroke: var(--line); stroke-width: 1; }
svg .tick { font-size: 11px; fill: var(--muted); }
svg .lbl { font-size: 12px; fill: var(--fg); }
svg .dur { font-size: 11px; fill: var(--muted); }
svg .bar { fill: var(--accent); } svg .bar.error, svg .bar.cancelled { fill: var(--err); } svg .bar.reused { fill: #9aa5b1; }
footer { margin-top: 36px; padding-top: 10px; border-top: 1px solid var(--line); color: var(--muted); font-size: 12.5px; }
@media print { body { padding: 0; } .scroll { overflow: visible; } h2 { break-after: avoid; } .errbox, tr { break-inside: avoid; } }
`
