// PipeNode Studio — Guido Cauli
//
// Dati del workflow Galaxy: per ogni ingresso dati il tipo atteso, la
// descrizione, la sorgente collegata e la sua compatibilità; scelta di file
// (anche più file per le collezioni), URL, tipo di dato al caricamento e dati
// di test del workflow (file -tests.yml dei repository IWC).

package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// gxExpected descrive i tipi attesi da un ingresso ("" se nessuno).
func gxExpected(in engine.GxInput) string {
	if in.Kind == engine.GxInCollection {
		s := in.CollectionType
		if f := in.Expected(); len(f) > 0 {
			s += " · " + strings.Join(f, ", ") + gxFromNote(in)
		}
		return s
	}
	f := in.Expected()
	if len(f) == 0 {
		return i18n.T("gui.gxd.any")
	}
	s := strings.Join(f, ", ")
	return s + gxFromNote(in)
}

// gxFromNote: " (dalla descrizione)" o " (dedotto)" se i tipi non sono
// dichiarati dal workflow.
func gxFromNote(in engine.GxInput) string {
	switch in.ExpectedFrom() {
	case "described":
		return " " + i18n.T("cli.gx.described")
	case "inferred":
		return " " + i18n.T("cli.gx.inferred")
	}
	return ""
}

// gxFilters: filtri del selettore per i tipi attesi, poi tutti i file.
func gxFilters(in engine.GxInput) []pickFilter {
	var fs []pickFilter
	if exts := engine.GalaxyExtsFor(in.Expected()); len(exts) > 0 {
		fs = append(fs, pickFilter{Label: strings.Join(in.Expected(), ", "), Exts: exts})
	}
	return append(fs, allFiles())
}

// gxDataSection: la sezione dei dati del workflow nell'ispettore.
func (a *App) gxDataSection(box *fyne.Container, n *engine.Node, w *engine.GxWorkflow) {
	var data []engine.GxInput
	for _, in := range w.Inputs {
		if in.Kind != engine.GxInParameter {
			data = append(data, in)
		}
	}
	tests := ""
	if path := a.gxWorkflowPath(n); path != "" {
		tests = engine.FindGxTests(path)
	}
	if len(data) == 0 && tests == "" {
		return
	}
	box.Add(sectionLabel(i18n.T("gui.gxd.sec")))
	if tests != "" {
		box.Add(container.NewHBox(tipButton(i18n.T("gui.gxd.tests"), i18n.T("gui.gxd.tests_tip"), func() { a.gxTestsDialog(n, w, tests) })))
	}
	states := map[string]engine.GxInputState{}
	for _, st := range engine.GxDataStatus(a.p, n, w) {
		states[st.Label] = st
	}
	for i, label := range n.GxInputs {
		in := w.Input(label)
		if in == nil {
			continue
		}
		in2 := *in
		port := engine.GxPort(i)
		title := widget.NewLabelWithStyle(port+" · "+label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		title.Truncation = fyne.TextTruncateEllipsis
		lines := []string{i18n.T("gui.gxd.expected", gxExpected(in2))}
		if in2.Kind == engine.GxInCollection {
			lines = append(lines, i18n.T(collKey(in2.CollectionType)))
		}
		if exts := engine.GalaxyExtsFor(in2.Expected()); len(exts) > 0 && len(exts) <= 12 {
			lines = append(lines, i18n.T("gui.gxd.exts", strings.Join(exts, " ")))
		}
		if in2.Annotation != "" {
			lines = append(lines, in2.Annotation)
		}
		lines = append(lines, a.gxStateLine(states[label]))
		desc := widget.NewLabel(strings.Join(lines, "\n"))
		desc.Wrapping = fyne.TextWrapWord

		files := tipButton(i18n.T("gui.gxd.files"), i18n.T("gui.gxd.files_tip"), func() { a.gxPickData(n, i, in2) })
		urlB := tipButton(i18n.T("gui.gxd.url"), i18n.T("gui.gxd.url_tip"), func() { a.gxURLDialog(n, i, in2) })
		opts := []string{i18n.T("common.automatic")}
		seen := map[string]bool{}
		for _, f := range append(append([]string{}, in2.Expected()...), gxCommonTypes()...) {
			if !seen[f] {
				seen[f] = true
				opts = append(opts, f)
			}
		}
		// menu dei tipi noti, ma si può scrivere qualsiasi tipo di Galaxy
		typ := widget.NewSelectEntry(opts)
		typ.SetPlaceHolder(opts[0])
		typ.SetText(n.GxFormats[label])
		typ.OnChanged = func(s string) {
			s = strings.TrimSpace(s)
			if s == opts[0] {
				s = ""
			}
			if s == n.GxFormats[label] {
				return
			}
			a.gxSetFormat(n, label, s)
			a.onEdit(false)
			if contains(opts, s) || s == "" {
				a.renderInspector() // scelta dal menu: aggiorna lo stato
			}
		}
		typ.OnSubmitted = func(string) { a.renderInspector() }
		typRow := field(i18n.T("gui.gxd.type"), typ, i18n.T("gui.gxd.type_help"))
		box.Add(container.NewVBox(title, desc, container.NewGridWithColumns(2, files, urlB), typRow))
	}
}

func collKey(t string) string {
	switch t {
	case "list:paired":
		return "gui.gxd.coll_list_paired"
	case "paired":
		return "gui.gxd.coll_paired"
	case "list":
		return "gui.gxd.coll_list"
	}
	return "gui.gxd.coll_other"
}

// gxCommonTypes: tipi proposti nel menu oltre a quelli attesi.
func gxCommonTypes() []string {
	var out []string
	for _, d := range engine.GxDatatypes {
		out = append(out, d.Name)
	}
	return out
}

func (a *App) gxSetFormat(n *engine.Node, label, v string) {
	if v == "" {
		delete(n.GxFormats, label)
		if len(n.GxFormats) == 0 {
			n.GxFormats = nil
		}
		return
	}
	if n.GxFormats == nil {
		n.GxFormats = map[string]string{}
	}
	n.GxFormats[label] = v
}

// gxWorkflowPath: percorso assoluto del file del workflow ("" se remoto).
func (a *App) gxWorkflowPath(n *engine.Node) string {
	p := n.GxWorkflow
	if p == "" || strings.Contains(p, "://") {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(a.p.Dir, p)
	}
	return p
}

// gxStateLine: da dove arrivano i dati e se il tipo va bene.
func (a *App) gxStateLine(st engine.GxInputState) string {
	what := ""
	if st.From != "" {
		title := st.From
		if u := a.p.NodeByID(st.From); u != nil {
			title = nodeTitle(u)
		}
		what = i18n.T("gui.gxd.from_node", title)
	}
	if len(st.Sources) > 0 {
		if st.Kind == engine.GxInCollection {
			what += " " + i18n.T("gui.gxd.n_files", len(st.Sources))
		} else {
			what += ": " + a.gxRel(st.Sources[0])
		}
	}
	switch st.State {
	case "none":
		if st.Optional {
			return "○ " + i18n.T("gui.gxd.unlinked_opt")
		}
		return "✗ " + i18n.T("gui.gxd.unlinked")
	case "content":
		return "● " + what + " " + i18n.T("gui.gxd.content")
	case "runtime":
		return "● " + what + " " + i18n.T("gui.gxd.runtime")
	case "not_list":
		if st.Error != "" {
			return "✗ " + what + "\n" + st.Error
		}
		return "✗ " + what + " " + i18n.T("gui.gxd.not_list")
	case "bad":
		return "⚠ " + what + "\n" + i18n.T("eng.gx.format_bad", st.Detected, strings.Join(st.Expected, ", ")) + " " + i18n.T("eng.gx.format_hint", st.Detected)
	case "convert":
		return "✓ " + what + "\n" + i18n.T("eng.gx.format_conv")
	}
	if len(st.Types) > 0 {
		return "✓ " + what + " · " + strings.Join(st.Types, ", ")
	}
	return "✓ " + what
}

// gxBindInput mette i dati in un nodo Input collegato alla porta: riusa
// quello già collegato se serve solo a questo ingresso, altrimenti ne crea
// uno a sinistra del nodo Galaxy.
func (a *App) gxBindInput(n *engine.Node, i int, label string, set func(in *engine.Node)) {
	port := n.ID + "." + engine.GxPort(i)
	up := engine.GxUpstream(a.p, n)[label]
	if up != nil && up.Type == engine.TypeInput && a.outDegree(up.ID) == 1 {
		set(up)
		a.afterGraphChange()
		return
	}
	in := &engine.Node{Type: engine.TypeInput, Label: label}
	in.ID = a.newID(engine.TypeInput)
	in.Pos = [2]float64{n.Pos[0] - nodeW - 70, n.Pos[1] + float64(i)*90}
	set(in)
	a.p.Nodes = append(a.p.Nodes, in)
	var keep []engine.Edge
	for _, e := range a.p.Edges {
		if e.To != port {
			keep = append(keep, e)
		}
	}
	a.p.Edges = append(keep, engine.Edge{From: in.ID + "." + in.OutPorts()[0], To: port})
	a.afterGraphChange()
}

func (a *App) outDegree(id string) int {
	k := 0
	for _, e := range a.p.Edges {
		if fn, _ := splitRef(e.From); fn == id {
			k++
		}
	}
	return k
}

// gxPickData sceglie i file di un ingresso: uno per un dataset, più file
// (con ricerca per glob) per una collezione.
func (a *App) gxPickData(n *engine.Node, i int, in engine.GxInput) {
	coll := in.Kind == engine.GxInCollection
	title := i18n.T("gui.gxd.pick_title", in.Label)
	a.pickFile(pickOpts{Title: title, Mode: pickOpen, Multi: coll, Dir: a.p.Dir, Filters: gxFilters(in), OnPick: func(paths []string) {
		if !coll {
			a.gxBindInput(n, i, in.Label, func(x *engine.Node) {
				x.Source, x.Path, x.Text = engine.SourceFile, a.gxRel(paths[0]), ""
			})
			a.renderInspector()
			return
		}
		a.gxSetList(n, i, in, strings.Join(paths, "\n"))
	}})
}

// gxSetList controlla un elenco di file o URL per una collezione e lo
// scrive in un Input di testo (identificatore e file, coppie su una riga).
func (a *App) gxSetList(n *engine.Node, i int, in engine.GxInput, text string) {
	els, err := engine.ParseGxElements(text, a.p.Dir, in.CollectionType)
	if err == nil && len(els) == 0 {
		err = fmt.Errorf("%s", i18n.T("eng.gx.need_files", in.CollectionType))
	}
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	a.gxBindInput(n, i, in.Label, func(x *engine.Node) {
		x.Source, x.Path, x.Text = engine.SourceText, "", engine.GxElementsText(els, a.p.Dir)
	})
	a.setStatus(i18n.T("gui.gxd.list_set", in.Label, len(els)))
	a.renderInspector()
}

// gxURLDialog: uno o più URL (http, https, ftp) che Galaxy scarica da sé.
func (a *App) gxURLDialog(n *engine.Node, i int, in engine.GxInput) {
	coll := in.Kind == engine.GxInCollection
	e := widget.NewMultiLineEntry()
	e.TextStyle.Monospace = true
	e.Wrapping = fyne.TextWrapOff
	if coll {
		e.SetPlaceHolder(i18n.T("gui.gxd.urls_ph"))
		e.SetMinRowsVisible(6)
	} else {
		e = widget.NewEntry()
		e.TextStyle.Monospace = true
		e.SetPlaceHolder("https://…")
	}
	hint := help(i18n.T("gui.gxd.url_help"))
	d := dialog.NewCustomConfirm(i18n.T("gui.gxd.url_title", in.Label), i18n.T("common.ok"), i18n.T("common.cancel"),
		container.NewBorder(nil, hint, nil, nil, e), func(ok bool) {
			t := strings.TrimSpace(e.Text)
			if !ok || t == "" {
				return
			}
			if coll {
				a.gxSetList(n, i, in, t)
				return
			}
			if !strings.Contains(t, "://") || strings.ContainsAny(t, " \n\t") {
				dialog.ShowError(fmt.Errorf("%s", i18n.T("gui.gxd.bad_url", t)), a.win)
				return
			}
			a.gxBindInput(n, i, in.Label, func(x *engine.Node) {
				x.Source, x.Path, x.Text = engine.SourceText, "", t+"\n"
			})
			a.renderInspector()
		}, a.win)
	d.Resize(fyne.NewSize(720, 320))
	d.Show()
}

// gxTestsDialog applica uno dei casi di test del workflow: ingressi (file
// o URL), parametri e tipi di dato.
func (a *App) gxTestsDialog(n *engine.Node, w *engine.GxWorkflow, path string) {
	tests, err := engine.LoadGxTests(path)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	if len(tests) == 0 {
		return
	}
	var names []string
	for k, t := range tests {
		s := fmt.Sprintf("%d. %s", k+1, t.Doc)
		if t.Doc == "" {
			s = fmt.Sprintf("%d", k+1)
		}
		names = append(names, s)
	}
	sel := widget.NewSelect(names, nil)
	preview := widget.NewLabel("")
	preview.Wrapping = fyne.TextWrapWord
	var plan *engine.GxTestPlan
	sel.OnChanged = func(string) {
		plan = engine.PlanGxTest(tests[sel.SelectedIndex()], w, filepath.Dir(path), a.p.Dir)
		var lines []string
		for _, in := range plan.Inputs {
			src := in.Path
			if src == "" {
				src = i18n.T("gui.gxd.n_items", in.Items)
				if in.Items == 1 {
					src = strings.TrimSpace(strings.SplitN(in.Text, "\n", 2)[0])
				}
			}
			if in.Format != "" {
				src += " (" + in.Format + ")"
			}
			lines = append(lines, "• "+in.Label+": "+src)
		}
		for k, v := range plan.Params {
			lines = append(lines, "• "+k+" = "+v)
		}
		for _, wn := range plan.Warnings {
			lines = append(lines, "⚠ "+wn)
		}
		preview.SetText(strings.Join(lines, "\n"))
	}
	sel.SetSelectedIndex(0)
	body := container.NewBorder(container.NewVBox(help(i18n.T("gui.gxd.tests_help", filepath.Base(path))), sel), nil, nil, nil,
		container.NewVScroll(preview))
	d := dialog.NewCustomConfirm(i18n.T("gui.gxd.tests"), i18n.T("gui.gxd.apply"), i18n.T("common.cancel"), body, func(ok bool) {
		if ok && plan != nil {
			a.gxApplyTest(n, plan)
		}
	}, a.win)
	d.Resize(fyne.NewSize(760, 460))
	d.Show()
}

func (a *App) gxApplyTest(n *engine.Node, plan *engine.GxTestPlan) {
	for _, in := range plan.Inputs {
		idx := -1
		for k, l := range n.GxInputs {
			if l == in.Label {
				idx = k
			}
		}
		if idx < 0 {
			continue
		}
		in := in
		a.gxBindInput(n, idx, in.Label, func(x *engine.Node) {
			if in.Path != "" {
				x.Source, x.Path, x.Text = engine.SourceFile, in.Path, ""
			} else {
				x.Source, x.Path, x.Text = engine.SourceText, "", in.Text
			}
		})
		if in.Format != "" {
			a.gxSetFormat(n, in.Label, in.Format)
		}
	}
	for k, v := range plan.Params {
		if n.GxParams == nil {
			n.GxParams = map[string]string{}
		}
		n.GxParams[k] = v
	}
	a.setStatus(i18n.T("gui.gxd.test_applied", len(plan.Inputs), len(plan.Params)))
	a.renderInspector()
	a.onEdit(true)
}
