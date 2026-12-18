// PipeNode Studio — Guido Cauli
//
// Nodo nf-core nell'interfaccia: importazione dal catalogo di nf-co.re o da
// un repository/cartella, ispettore, modulo dei parametri da
// nextflow_schema.json, copia offline, report e cronologia dei run.

package gui

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// nfImportDialog sceglie la pipeline di un nodo nf-core: dal catalogo di
// nf-co.re o da un repository qualsiasi / una cartella locale. cur: nodo di
// partenza (o nil); pick riceve la scelta (nil: crea un nodo nuovo).
func (a *App) nfImportDialog(cur *engine.Node, pick func(pipe, rev string)) {
	target := cur
	var catalog []engine.NfCatalogEntry
	var shown []engine.NfCatalogEntry
	selected := -1
	status := widget.NewLabel(i18n.T("gui.nf.loading"))
	status.Wrapping = fyne.TextWrapWord
	revSel := widget.NewSelect(nil, nil)
	desc := widget.NewLabel("")
	desc.Wrapping = fyne.TextWrapWord
	list := widget.NewList(func() int { return len(shown) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			e := shown[i]
			rel := e.Latest()
			if rel == "" {
				rel = i18n.T("gui.nf.no_release")
			}
			o.(*widget.Label).SetText(fmt.Sprintf("%s  ·  %s  ·  %s", e.Name, rel, e.Description))
		})
	list.OnSelected = func(i widget.ListItemID) {
		selected = i
		e := shown[i]
		opts := append([]string{}, e.Releases...)
		opts = append(opts, "dev")
		revSel.Options = opts
		revSel.SetSelected(opts[0])
		topics := ""
		if len(e.Topics) > 0 {
			topics = "\n" + strings.Join(e.Topics, ", ")
		}
		desc.SetText("nf-core/" + e.Name + "\n" + e.Description + topics)
	}
	search := widget.NewEntry()
	search.SetPlaceHolder(i18n.T("gui.nf.search_ph"))
	filter := func() {
		shown = engine.SearchNfCatalog(catalog, search.Text, false)
		selected = -1
		list.UnselectAll()
		list.Refresh()
		if catalog != nil {
			status.SetText(fmt.Sprintf(i18n.T("gui.nf.count"), len(shown), len(catalog)))
		}
	}
	search.OnChanged = func(string) { filter() }
	load := func(refresh bool) {
		status.SetText(i18n.T("gui.nf.loading"))
		var c []engine.NfCatalogEntry
		var err error
		a.background(func() { c, err = engine.NfCatalog(context.Background(), refresh) }, func() {
			if err != nil {
				status.SetText(err.Error())
				return
			}
			catalog = c
			filter()
		})
	}
	refresh := tipButton(i18n.T("gui.nf.refresh"), i18n.T("gui.nf.refresh_tip"), func() { load(true) })
	catTab := container.NewBorder(container.NewBorder(nil, nil, nil, refresh, search), container.NewVBox(status,
		field(i18n.T("gui.nf.revision"), revSel, ""), desc), nil, nil, list)

	repo := entry("", i18n.T("gui.nf.repo_ph"), true, nil)
	repoRev := entry("", i18n.T("gui.nf.rev_ph"), true, nil)
	browse := tipButton(i18n.T("common.browse"), i18n.T("gui.nf.browse_tip"), func() {
		d := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
			if err == nil && u != nil {
				repo.SetText(u.Path())
			}
		}, a.win)
		d.Show()
	})
	repoTab := container.NewVBox(
		field(i18n.T("gui.nf.repo"), container.NewBorder(nil, nil, nil, browse, repo), i18n.T("gui.nf.repo_help")),
		field(i18n.T("gui.nf.revision"), repoRev, i18n.T("gui.nf.rev_help")))
	tabs := container.NewAppTabs(container.NewTabItem(i18n.T("gui.nf.tab_catalog"), catTab),
		container.NewTabItem(i18n.T("gui.nf.tab_repo"), repoTab))
	if target != nil && target.NfPipeline != "" && !strings.HasPrefix(target.NfPipeline, "nf-core/") && strings.Contains(target.NfPipeline, "/") {
		repo.SetText(target.NfPipeline)
		repoRev.SetText(target.NfRevision)
		tabs.SelectIndex(1)
	}
	confirm := i18n.T("common.add")
	if pick != nil {
		confirm = i18n.T("common.ok")
	}
	d := dialog.NewCustomConfirm(i18n.T("gui.nf.import_title"), confirm, i18n.T("common.cancel"), tabs, func(ok bool) {
		if !ok {
			return
		}
		var pipe, rev string
		if tabs.SelectedIndex() == 0 {
			if selected < 0 || selected >= len(shown) {
				return
			}
			pipe, rev = "nf-core/"+shown[selected].Name, revSel.Selected
		} else {
			pipe, rev = strings.TrimSpace(repo.Text), strings.TrimSpace(repoRev.Text)
			if pipe == "" {
				return
			}
			if _, err := engine.ParseNfRef(pipe, a.p.Dir); err != nil {
				dialog.ShowError(err, a.win)
				return
			}
		}
		if pick != nil {
			pick(pipe, rev)
			return
		}
		n := defaultNode(engine.TypeNfCore)
		n.NfPipeline, n.NfRevision, n.Label = pipe, rev, pipe
		a.placeNode(n)
	}, a.win)
	d.Resize(fyne.NewSize(780, 560))
	d.Show()
	load(false)
}

// nfcoreInspector: pipeline, revisione, profili, parametri, copia offline,
// report e cronologia dei run del nodo.
func (a *App) nfcoreInspector(box *fyne.Container, n *engine.Node) {
	pipe := entry(n.NfPipeline, "nf-core/rnaseq", true, func(s string) { n.NfPipeline = s; a.onEdit(true) })
	cat := tipButton(i18n.T("gui.nf.catalog"), i18n.T("gui.nf.catalog_tip"), func() {
		a.nfImportDialog(n, func(pipe, rev string) {
			n.NfPipeline, n.NfRevision = pipe, rev
			a.renderInspector()
			a.onEdit(true)
		})
	})
	box.Add(field(i18n.T("gui.nf.pipeline"), container.NewBorder(nil, nil, nil, cat, pipe), i18n.T("gui.nf.pipeline_help")))
	box.Add(row(
		field(i18n.T("gui.nf.revision"), entry(n.NfRevision, i18n.T("gui.nf.rev_ph"), true, func(s string) { n.NfRevision = s; a.onEdit(true) }), i18n.T("gui.nf.rev_help")),
		field(i18n.T("gui.nf.profile"), entry(n.NfProfile, "docker", true, func(s string) { n.NfProfile = s; a.onEdit(true) }), i18n.T("gui.nf.profile_help"))))

	if a.p.Settings != nil && a.p.Settings.Cluster != "" {
		loc := tipCheck(i18n.T("gui.cluster.node_local"), fmt.Sprintf(i18n.T("gui.cluster.node_local_help"), a.p.Settings.Cluster), nil)
		loc.SetChecked(n.Local)
		loc.OnChanged = func(on bool) { n.Local = on; a.onEdit(false) }
		box.Add(loc)
	}
	box.Add(sectionLabel(i18n.T("gui.nf.sec_params")))
	params := codeEntry(nfParamsText(n.NfParams), 5, nil)
	params.SetPlaceHolder("genome=GRCh38\naligner=star_salmon")
	params.OnChanged = func(s string) { n.NfParams = parseNfParams(s); a.onEdit(true) }
	form := tipButton(i18n.T("gui.nf.params_form"), i18n.T("gui.nf.params_form_tip"), func() { a.nfParamsDialog(n) })
	box.Add(field(i18n.T("gui.nf.params"), params, i18n.T("gui.nf.params_help")))
	box.Add(form)
	args := a.argsEntry(n)
	args.SetPlaceHolder("-stub")
	box.Add(field(i18n.T("gui.nf.args"), args, i18n.T("gui.nf.args_help")))

	box.Add(sectionLabel(i18n.T("gui.nf.sec_offline")))
	offline := tipCheck(i18n.T("gui.nf.offline"), i18n.T("gui.nf.offline_tip"), nil)
	offline.SetChecked(n.NfOffline)
	offline.OnChanged = func(b bool) { n.NfOffline = b; a.renderInspector(); a.onEdit(true) }
	box.Add(offline)
	state := widget.NewLabel("")
	state.Wrapping = fyne.TextWrapWord
	if ref, err := engine.ParseNfRef(n.NfPipeline, a.p.Dir); err == nil {
		switch {
		case ref.Local != "":
			state.SetText(i18n.T("gui.nf.local"))
		default:
			if main, _, err := ref.OfflineMain(n.NfRevision); err == nil {
				state.SetText(fmt.Sprintf(i18n.T("gui.nf.offline_ok"), filepath.Dir(main)))
			} else {
				state.SetText(i18n.T("gui.nf.offline_missing"))
			}
			cont := widget.NewSelect([]string{"none", "singularity", "docker"}, nil)
			cont.SetSelected("none")
			dl := tipButton(i18n.T("gui.nf.download"), i18n.T("gui.nf.download_tip"), func() {
				rev := n.NfRevision
				a.runLock(func(ctx context.Context) (string, error) {
					dir, err := engine.DownloadNfPipeline(ctx, ref, rev, cont.Selected, io.Discard)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf(i18n.T("gui.nf.offline_ok"), dir), nil
				}, func() { a.renderInspector() })
			})
			box.Add(field(i18n.T("gui.nf.containers"), container.NewBorder(nil, nil, nil, dl, cont), i18n.T("gui.nf.containers_help")))
		}
	}
	box.Add(state)

	if res, ok := a.results[n.ID]; ok && len(res.Reports) > 0 {
		box.Add(sectionLabel(i18n.T("gui.nf.sec_reports")))
		var btns []fyne.CanvasObject
		for _, k := range []struct{ key, label string }{{engine.ReportMultiQC, i18n.T("gui.nf.rep_multiqc")},
			{engine.ReportExec, i18n.T("gui.nf.rep_report")}, {engine.ReportTimeline, i18n.T("gui.nf.rep_timeline")},
			{engine.ReportDAG, i18n.T("gui.nf.rep_dag")}, {engine.ReportOutdir, i18n.T("gui.nf.rep_outdir")}} {
			path := res.Reports[k.key]
			if path == "" {
				continue
			}
			btns = append(btns, tipButton(k.label, path, func() {
				a.openURL((&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String())
			}))
		}
		box.Add(container.NewVBox(btns...))
	}
	if h := engine.NfHistory(a.p, n.ID); len(h) > 0 {
		box.Add(sectionLabel(i18n.T("gui.nf.sec_history")))
		var lines []string
		for i, e := range h {
			if i == 8 {
				break
			}
			st := "✓"
			if !e.OK {
				st = "✗"
			}
			rev := e.Revision
			if rev == "" {
				rev = "-"
			}
			lines = append(lines, fmt.Sprintf("%s %s · %s", st, e.Start.Format("2006-01-02 15:04"), rev),
				"    "+fmt.Sprintf(i18n.T("gui.nf.hist_counts"), e.Processes, e.Cached, e.Failed))
		}
		l := widget.NewLabel(strings.Join(lines, "\n"))
		l.Truncation = fyne.TextTruncateEllipsis
		box.Add(l)
	}
}

func nfParamsText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k + "=" + m[k] + "\n")
	}
	return b.String()
}

// parseNfParams legge le righe nome=valore (righe vuote e # ignorate).
func parseNfParams(s string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		k, v, _ := strings.Cut(l, "=")
		k = strings.TrimPrefix(strings.TrimSpace(k), "--")
		if k != "" {
			out[k] = strings.TrimSpace(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// nfParamsDialog: modulo dei parametri dallo schema della pipeline (tipi,
// valori ammessi, predefiniti), con i valori del nodo.
func (a *App) nfParamsDialog(n *engine.Node) {
	ref, err := engine.ParseNfRef(n.NfPipeline, a.p.Dir)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	wait := dialog.NewCustomWithoutButtons(i18n.T("gui.nf.loading_schema"), widget.NewProgressBarInfinite(), a.win)
	wait.Show()
	var s *engine.NfSchema
	rev := n.NfRevision
	a.background(func() { s, err = engine.NfSchemaFor(context.Background(), ref, rev, true) }, func() {
		wait.Hide()
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.nfParamsForm(n, s)
	})
}

func (a *App) nfParamsForm(n *engine.Node, s *engine.NfSchema) {
	type ctl struct {
		p   engine.NfParam
		get func() string
	}
	var ctls []ctl
	showHidden := false
	body := container.NewVBox()
	var build func()
	hidden := widget.NewCheck(i18n.T("gui.nf.show_hidden"), func(b bool) { showHidden = b; build() })
	build = func() {
		// conserva i valori già scritti nel modulo
		cur := map[string]string{}
		for k, v := range n.NfParams {
			cur[k] = v
		}
		for _, c := range ctls {
			if v := c.get(); v != "" {
				cur[c.p.Name] = v
			} else {
				delete(cur, c.p.Name)
			}
		}
		ctls = nil
		body.RemoveAll()
		group := "\x00"
		for _, p := range s.Params {
			if p.Hidden && !showHidden && cur[p.Name] == "" {
				continue
			}
			if p.Group != group {
				group = p.Group
				body.Add(sectionLabel(group))
			}
			p := p
			val := cur[p.Name]
			label := p.Name
			if p.Required {
				label += " *"
			}
			help := p.Description
			switch p.Name {
			case "input":
				help += "\n" + i18n.T("gui.nf.input_help")
			case "outdir":
				help += "\n" + i18n.T("gui.nf.outdir_help")
			}
			if p.Default != "" {
				help += "\n" + fmt.Sprintf(i18n.T("gui.nf.default"), p.Default)
			}
			var obj fyne.CanvasObject
			var get func() string
			switch {
			case len(p.Enum) > 0 || p.Type == "boolean":
				opts := p.Enum
				if p.Type == "boolean" {
					opts = []string{"true", "false"}
				}
				opts = append([]string{""}, opts...)
				sel := widget.NewSelect(opts, nil)
				sel.PlaceHolder = p.Default
				sel.SetSelected(val)
				obj, get = sel, func() string { return sel.Selected }
			default:
				e := entry(val, p.Default, true, nil)
				obj, get = e, func() string { return strings.TrimSpace(e.Text) }
			}
			typ := p.Type
			if p.Format != "" {
				typ = p.Format
			}
			body.Add(field(label+"  ("+typ+")", obj, strings.TrimSpace(help)))
			ctls = append(ctls, ctl{p, get})
		}
		body.Refresh()
	}
	build()
	title := i18n.T("gui.nf.params_title")
	if s.Title != "" {
		title += " — " + s.Title
	}
	d := dialog.NewCustomConfirm(title, i18n.T("common.ok"), i18n.T("common.cancel"),
		container.NewBorder(hidden, nil, nil, nil, container.NewVScroll(body)), func(ok bool) {
			if !ok {
				return
			}
			out := map[string]string{}
			for k, v := range n.NfParams {
				if s.Param(k) == nil { // parametri fuori dallo schema: restano
					out[k] = v
				}
			}
			for _, c := range ctls {
				if v := c.get(); v != "" {
					out[c.p.Name] = v
				}
			}
			if _, err := engine.NfParamsJSON(out, s); err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			if len(out) == 0 {
				out = nil
			}
			n.NfParams = out
			a.renderInspector()
			a.onEdit(true)
		}, a.win)
	d.Resize(fyne.NewSize(720, 600))
	d.Show()
}

// wizNfCore: pipeline (con il catalogo), revisione e profili.
func (a *App) wizNfCore(n *engine.Node) []wizStep {
	return []wizStep{{title: i18n.T("gui.nf.pipeline"), build: func(rebuild func()) []fyne.CanvasObject {
		pipe := entry(n.NfPipeline, "nf-core/rnaseq", true, func(s string) { n.NfPipeline = s })
		cat := tipButton(i18n.T("gui.nf.catalog"), i18n.T("gui.nf.catalog_tip"), func() {
			a.nfImportDialog(n, func(p, rev string) {
				n.NfPipeline, n.NfRevision, n.Label = p, rev, p
				rebuild()
			})
		})
		return []fyne.CanvasObject{
			field(i18n.T("gui.nf.pipeline"), container.NewBorder(nil, nil, nil, cat, pipe), i18n.T("gui.nf.pipeline_help")),
			field(i18n.T("gui.nf.revision"), entry(n.NfRevision, i18n.T("gui.nf.rev_ph"), true, func(s string) { n.NfRevision = s }), i18n.T("gui.nf.rev_help")),
			field(i18n.T("gui.nf.profile"), entry(n.NfProfile, "docker", true, func(s string) { n.NfProfile = s }), i18n.T("gui.nf.profile_help")),
		}
	}, check: func() string {
		if strings.TrimSpace(n.NfPipeline) == "" {
			return i18n.T("gui.wizard.need_pipeline")
		}
		if _, err := engine.ParseNfRef(n.NfPipeline, a.p.Dir); err != nil {
			return err.Error()
		}
		return ""
	}}}
}
