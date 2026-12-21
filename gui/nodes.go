//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Descrizioni, valori predefiniti e piccoli widget comuni.
package gui

import (
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/guidocauli/pipenode-studio/i18n"
	"net/url"
	"path/filepath"

	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"github.com/guidocauli/pipenode-studio/engine"
)

type paletteType struct{ typ, name, desc, icon string }

// paletteTypes è una funzione: i nomi seguono la lingua attiva.
func paletteTypes() []paletteType {
	return []paletteType{
		{"input", i18n.T("node.type.input"), i18n.T("node.type.input_desc"), "IN"},
		{"command", i18n.T("node.type.command"), i18n.T("node.type.command_desc"), "$"},
		{"script", i18n.T("node.type.script"), i18n.T("node.type.script_desc"), "λ"},
		{"condition", i18n.T("node.type.condition"), i18n.T("node.type.condition_desc"), "?"},
		{"merge", i18n.T("node.type.merge"), i18n.T("node.type.merge_desc"), "⋈"},
		{"logic", i18n.T("node.type.logic"), i18n.T("node.type.logic_desc"), "∩"},
		{"output", i18n.T("node.type.output"), i18n.T("node.type.output_desc"), "↧"},
		{"foreach", i18n.T("node.type.foreach"), i18n.T("node.type.foreach_desc"), "∀"},
		{"repeat", i18n.T("node.type.repeat"), i18n.T("node.type.repeat_desc"), "↻"},
		{"subpipeline", i18n.T("node.type.sub"), i18n.T("node.type.sub_desc"), "▣"},
		{"nfcore", i18n.T("node.type.nfcore"), i18n.T("node.type.nfcore_desc"), "nf"},
		{"galaxy", i18n.T("node.type.galaxy"), i18n.T("node.type.galaxy_desc"), "gx"},
	}
}

func typeIcon(t string) string {
	for _, p := range paletteTypes() {
		if p.typ == t {
			return p.icon
		}
	}
	switch t {
	case "foreach":
		return "∀"
	case "subpipeline":
		return "▣"
	}
	return "·"
}

func typeName(t string) string {
	for _, p := range paletteTypes() {
		if p.typ == t {
			return p.name
		}
	}
	switch t {
	case "foreach":
		return i18n.T("node.type.foreach")
	case "subpipeline":
		return i18n.T("node.type.sub")
	}
	return t
}

func nodeTitle(n *engine.Node) string {
	if n.Label != "" {
		return n.Label
	}
	return typeName(n.Type)
}

func defaultNode(typ string) *engine.Node {
	n := &engine.Node{Type: typ, Label: typeName(typ)}
	switch typ {
	case "input":
		n.Source, n.Text = "text", i18n.T("gui.sample.text")
	case "command":
		n.Program, n.Input, n.Output = "cat", "stdin", "stdout"
	case "script":
		n.Lang, n.Code, n.Input, n.Output = "bash", i18n.T("gui.script.default_code"), "stdin", "stdout"
	case "condition":
		n.Test, n.Pattern = "regex", "ERROR"
	case "merge":
		n.Mode, n.Inputs = "first", 2
	case "logic":
		n.LogicOp, n.Key, n.Inputs = engine.LogicIntersect, "line", 2
	case "output":
		n.Path = "output.txt"
	case "foreach":
		n.Split, n.Body, n.Program, n.Args = "lines", "command", "echo", []string{"{index}: {item}"}
		n.Input, n.Output, n.Workers = "none", "stdout", 4
	case "repeat":
		n.Body, n.Program, n.Args = "command", "sed", []string{"s/  */ /g"}
		n.Input, n.Output, n.Test = "stdin", "stdout", engine.TestConverged
	case "subpipeline":
		n.Pipeline = ""
	case "nfcore":
		n.NfPipeline = ""
	case "galaxy":
		n.GxWorkflow = ""
	}
	return n
}

func summary(n *engine.Node) string {
	s := baseSummary(n)
	if n.Parallel != 0 && n.Parallel != 1 && (n.Type == engine.TypeCommand || n.Type == engine.TypeScript) {
		s = "∥ " + s
	}

	switch {
	case n.Host != "":
		return "@" + n.Host + ": " + s
	case n.Container != "":
		img := n.Container
		if i := strings.LastIndex(img, "/"); i >= 0 {
			img = img[i+1:]
		}
		return "[" + img + "] " + s
	}
	return s
}

func baseSummary(n *engine.Node) string {
	switch n.Type {
	case "input":
		switch n.Source {
		case engine.SourceText:
			return i18n.T("gui.input.pasted")
		case engine.SourceCommand:
			return "$ " + strings.TrimSpace(n.Program+" "+engine.JoinArgs(n.Args))
		case engine.SourceStream:
			return "⇶ " + n.Path
		}
		if n.Path == "" {
			return i18n.T("gui.input.no_file")
		}
		return n.Path
	case "command":
		return strings.TrimSpace(n.Program + " " + engine.JoinArgs(n.Args))
	case "script":
		first := ""
		for _, l := range strings.Split(n.Code, "\n") {
			if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
				first = t
				break
			}
		}
		lang := n.Lang
		if lang == "custom" {
			lang = n.Interpreter
		}
		return lang + ": " + first
	case "condition":
		op := n.Op
		if op == "" {
			op = "="
		}
		switch n.Test {
		case "regex", "":
			return "/" + n.Pattern + "/"
		case "exitcode":
			return i18n.T("gui.node.exitcode") + op + " " + n.Value
		case "lines":
			return i18n.T("gui.node.lines") + op + " " + n.Value
		case "empty":
			return i18n.T("gui.cond.empty")
		case "command":
			return i18n.T("gui.node.test") + strings.TrimSpace(n.Program+" "+engine.JoinArgs(n.Args))
		}
	case "merge":
		if n.Mode == engine.MergeLines {
			return fmt.Sprintf(i18n.T("gui.merge.lines_sum"), strconv.Quote(engine.MergeSep(n.JoinSep)))
		}
		if n.Mode == "concat" {
			return i18n.T("gui.merge.concat")
		}
		return i18n.T("gui.node.first_branch")
	case "logic":
		return engine.LogicSummary(n)
	case "output":
		return "→ " + n.Path
	case "foreach":
		what := map[string]string{"lines": i18n.T("gui.node.each_line"), "blocks": i18n.T("gui.node.each_block"), "files": i18n.T("gui.node.each_file") + n.Glob,
			engine.SplitSamplesheet: i18n.T("gui.node.each_sample"), engine.SplitGroups: i18n.T("gui.node.each_group")}[n.Split]
		if what == "" {
			what = i18n.T("gui.node.each_line")
		}
		body := strings.TrimSpace(n.Program + " " + engine.JoinArgs(n.Args))
		switch n.Body {
		case "script":
			body = n.Lang + i18n.T("gui.node.script_suffix")
		case "pipeline":
			body = n.Pipeline
		}
		return what + ": " + body
	case "repeat":
		return repeatSummaryShort(n)
	case "subpipeline":
		if n.Pipeline == "" {
			return i18n.T("gui.node.no_pipeline")
		}
		return "▣ " + n.Pipeline
	case "galaxy":
		if n.GxWorkflow == "" {
			return i18n.T("eng.gx.no_workflow")
		}
		s := filepath.Base(n.GxWorkflow)
		if n.GxEngine == "planemo" {
			s += " · planemo"
		} else if n.GxServer != "" {
			if u, err := url.Parse(n.GxServer); err == nil && u.Host != "" {
				s += " · " + u.Host
			}
		} else {
			s += " · usegalaxy.it"
		}
		return s
	case "nfcore":
		if n.NfPipeline == "" {
			return i18n.T("gui.node.no_pipeline")
		}
		s := n.NfPipeline
		if n.NfRevision != "" {
			s += " " + n.NfRevision
		}
		if n.NfProfile != "" {
			s += " · " + n.NfProfile
		}
		if n.NfOffline {
			s += " · offline"
		}
		return s
	}
	return ""
}

func (a *App) snippet(n *engine.Node) string {
	r, ok := a.results[n.ID]
	if !ok {
		return ""
	}
	switch r.Status {
	case engine.StRunning:
		if t, ok := a.nodeStart[n.ID]; ok {
			if d := time.Since(t); d >= 2*time.Second {
				return i18n.T("gui.node.running_since") + d.Round(time.Second).String()
			}
		}
		return "…"
	case engine.StError, engine.StBlocked, engine.StSkipped, engine.StWaiting, engine.StCancelled:
		if r.Message != "" {
			return r.Message
		}
		return engine.StatusText(r.Status)
	}
	if n.Type == "condition" {
		b := i18n.T("common.false")
		if r.Branch == "true" {
			b = i18n.T("common.true")
		}
		s := i18n.T("gui.node.branch") + b
		if r.Message != "" {
			s += " · " + r.Message
		}
		return s
	}
	if n.Type == "output" {
		return r.Message
	}
	if r.Out == nil {
		return r.Message
	}
	if r.Out.Binary {
		return i18n.T("gui.node.binary") + fmtSize(r.Out.Size)
	}
	for _, l := range strings.Split(r.Out.Text, "\n") {
		if strings.TrimSpace(l) != "" {
			return l
		}
	}
	return "(vuoto)"
}

func fmtSize(b int) string {
	switch {
	case b < 1024:
		return fmt.Sprintf("%d B", b)
	case b < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
}

// ------------------------------------------------------------------ widget comuni

func styledText(s string, size float32, col color.Color, st fyne.TextStyle) *canvas.Text {
	t := canvas.NewText(s, col)
	t.TextSize = size * uiScale
	t.TextStyle = st
	return t
}

func title(s string) fyne.CanvasObject {
	logo := canvas.NewImageFromResource(appIconSmall)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSize(22, 22))
	return container.NewHBox(container.NewCenter(logo), styledText(s, 15, colText, fyne.TextStyle{Bold: true}))
}

func sectionTitle(s string) fyne.CanvasObject {
	return container.NewPadded(styledText(s, 11, colMuted, fyne.TextStyle{Bold: true}))
}

func credits(v string) fyne.CanvasObject {
	l := widget.NewLabel("PipeNode Studio " + v + " — Guido Cauli <guido.cauli@gmail.com>")
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	l.SizeName = theme.SizeNameCaptionText
	return l
}

func yamlFilter() storage.FileFilter {
	return storage.NewExtensionFileFilter([]string{".yaml", ".yml"})
}

type locSetter interface{ SetLocation(fyne.ListableURI) }

func setDialogDir(d locSetter, dir string) {
	if dir == "" {
		return
	}
	if l, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
		d.SetLocation(l)
	}
}

var _ locSetter = (*dialog.FileDialog)(nil)

// mergeModes sono le modalità dell'Unione.
func mergeModes() []opt {
	return []opt{{"first", i18n.T("gui.merge.first")}, {"concat", i18n.T("gui.merge.concat")}, {engine.MergeLines, i18n.T("gui.merge.lines")}}
}
