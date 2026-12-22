// PipeNode Studio — Guido Cauli
//
// Selettore di file e cartelle: percorso modificabile, briciole di pane,
// posizioni rapide (home, cartella della pipeline, recenti), filtri per
// estensione, ricerca per glob nella cartella o nel sottoalbero, selezione
// multipla, file nascosti e conferma di sovrascrittura.

package gui

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type pickMode int

const (
	pickOpen pickMode = iota
	pickSave
	pickDir
)

// pickFilter è un filtro per estensione ("" o nessuna estensione: tutti).
type pickFilter struct {
	Label string
	Exts  []string
}

type pickOpts struct {
	Title   string
	Mode    pickMode
	Dir     string
	Name    string // nome proposto (salvataggio)
	Filters []pickFilter
	Multi   bool
	OnPick  func(paths []string)
	OnClose func() // sempre, anche all'annullamento
}

const (
	prefPickRecent  = "picker.recent"
	prefPickHidden  = "picker.hidden"
	pickMaxResults  = 5000
	pickMaxVisited  = 200000
	pickMaxRecent   = 8
	pickDoubleTapMs = 450
)

type pickEntry struct {
	path  string
	rel   string // relativo alla cartella (ricerca)
	dir   bool
	size  int64
	mtime time.Time
}

type filePicker struct {
	a    *App
	o    pickOpts
	dir  string
	all  []pickEntry // contenuto della cartella o risultati della ricerca
	view []pickEntry // dopo filtri
	sel  map[string]bool

	filter  int
	hidden  bool
	pattern string
	subtree bool
	gen     atomic.Int64 // annulla le ricerche superate

	pathE   *widget.Entry
	nameE   *widget.Entry
	searchE *widget.Entry
	crumbs  *fyne.Container
	places  *fyne.Container
	list    *widget.List
	status  *widget.Label
	okBtn   *widget.Button
	subC    *ttwidget.Check

	lastTap   string
	lastTapAt time.Time
	dlg       dialog.Dialog
	done      bool
	content   fyne.CanvasObject
}

// pickFile mostra il selettore.
func (a *App) pickFile(o pickOpts) *filePicker {
	fp := newFilePicker(a, o)
	fp.dlg = dialog.NewCustomWithoutButtons(o.Title, fp.content, a.win)
	fp.dlg.SetOnClosed(func() { fp.finish(nil) })
	fp.dlg.Resize(fyne.NewSize(920, 600))
	fp.dlg.Show()
	a.win.Canvas().Focus(fp.pathE)
	return fp
}

func newFilePicker(a *App, o pickOpts) *filePicker {
	fp := &filePicker{a: a, o: o, sel: map[string]bool{}}
	fp.hidden = a.app.Preferences().Bool(prefPickHidden)
	dir := o.Dir
	if dir == "" {
		dir = a.dialogDir()
	}
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	fp.build()
	if o.Mode == pickSave && o.Name != "" {
		fp.nameE.SetText(o.Name)
	}
	fp.navigate(dir)
	return fp
}

func (fp *filePicker) build() {
	fp.pathE = widget.NewEntry()
	fp.pathE.TextStyle.Monospace = true
	fp.pathE.SetPlaceHolder(i18n.T("gui.pick.path_ph"))
	fp.pathE.OnSubmitted = fp.submitPath

	up := tipButton("", i18n.T("gui.pick.up"), func() { fp.navigate(filepath.Dir(fp.dir)) })
	up.SetIcon(theme.MoveUpIcon())
	hid := tipCheck(i18n.T("gui.pick.hidden"), i18n.T("gui.pick.hidden_tip"), nil)
	hid.SetChecked(fp.hidden)
	hid.OnChanged = func(on bool) {
		fp.hidden = on
		fp.a.app.Preferences().SetBool(prefPickHidden, on)
		fp.reload()
	}
	var tools []fyne.CanvasObject
	tools = append(tools, up)
	if fp.o.Mode != pickOpen {
		nd := tipButton("", i18n.T("gui.pick.new_dir"), fp.newDir)
		nd.SetIcon(theme.FolderNewIcon())
		tools = append(tools, nd)
	}
	tools = append(tools, hid)
	top := container.NewBorder(nil, nil, nil, container.NewHBox(tools...), fp.pathE)

	fp.crumbs = container.NewHBox()
	crumbScroll := container.NewHScroll(fp.crumbs)

	// ricerca e filtro
	fp.searchE = widget.NewEntry()
	fp.searchE.SetPlaceHolder(i18n.T("gui.pick.search_ph"))
	fp.searchE.OnSubmitted = func(s string) { fp.setPattern(s) }
	fp.searchE.OnChanged = func(s string) {
		if strings.TrimSpace(s) == "" && fp.pattern != "" {
			fp.setPattern("")
		}
	}
	fp.subC = tipCheck(i18n.T("gui.pick.subtree"), i18n.T("gui.pick.subtree_tip"), func(on bool) {
		fp.subtree = on
		if fp.pattern != "" {
			fp.reload()
		}
	})
	findBtn := tipButton("", i18n.T("gui.pick.search_tip"), func() { fp.setPattern(fp.searchE.Text) })
	findBtn.SetIcon(theme.SearchIcon())
	var filterSel fyne.CanvasObject = widget.NewLabel("")
	if len(fp.o.Filters) > 0 && fp.o.Mode != pickDir {
		var labels []string
		for _, f := range fp.o.Filters {
			labels = append(labels, f.label())
		}
		s := widget.NewSelect(labels, nil)
		s.SetSelectedIndex(0)
		s.OnChanged = func(string) { fp.filter = s.SelectedIndex(); fp.apply() }
		filterSel = container.NewGridWrap(fyne.NewSize(340, s.MinSize().Height), s)
	}
	searchRow := container.NewBorder(nil, nil, nil, container.NewHBox(findBtn, fp.subC), fp.searchE)

	fp.list = widget.NewList(func() int { return len(fp.view) }, func() fyne.CanvasObject {
		name := widget.NewLabel("")
		name.Truncation = fyne.TextTruncateEllipsis
		info := widget.NewLabel("")
		info.Alignment = fyne.TextAlignTrailing
		return container.NewBorder(nil, nil, widget.NewIcon(theme.FileIcon()), info, name)
	}, func(id widget.ListItemID, o fyne.CanvasObject) {
		if id >= len(fp.view) {
			return
		}
		e := fp.view[id]
		c := o.(*fyne.Container)
		name := c.Objects[0].(*widget.Label)
		icon := c.Objects[1].(*widget.Icon)
		info := c.Objects[2].(*widget.Label)
		label := filepath.Base(e.path)
		if e.rel != "" {
			label = e.rel
		}
		if e.dir {
			icon.SetResource(theme.FolderIcon())
			name.SetText(label + string(filepath.Separator))
			info.SetText(e.mtime.Format("2006-01-02 15:04"))
		} else {
			icon.SetResource(theme.FileIcon())
			name.SetText(label)
			info.SetText(fmtSize(int(e.size)) + "   " + e.mtime.Format("2006-01-02 15:04"))
		}
		if fp.sel[e.path] {
			name.TextStyle.Bold = true
			icon.SetResource(theme.ConfirmIcon())
		} else {
			name.TextStyle.Bold = false
		}
		name.Refresh()
	})
	fp.list.OnSelected = func(id widget.ListItemID) {
		fp.list.Unselect(id)
		if id < len(fp.view) {
			fp.tap(fp.view[id])
		}
	}

	fp.places = container.NewVBox()
	fp.fillPlaces()
	side := container.NewVScroll(fp.places)

	fp.nameE = widget.NewEntry()
	fp.nameE.TextStyle.Monospace = true
	switch fp.o.Mode {
	case pickSave:
		fp.nameE.SetPlaceHolder(i18n.T("gui.pick.name_ph"))
	case pickDir:
		fp.nameE.SetPlaceHolder(i18n.T("gui.pick.dir_ph"))
	default:
		fp.nameE.SetPlaceHolder(i18n.T("gui.pick.open_ph"))
	}
	fp.nameE.OnSubmitted = func(string) { fp.accept() }
	fp.status = widget.NewLabel("")
	okLabel := i18n.T("common.open")
	switch fp.o.Mode {
	case pickSave:
		okLabel = i18n.T("common.save")
	case pickDir:
		okLabel = i18n.T("gui.pick.choose_dir")
	}
	fp.okBtn = widget.NewButtonWithIcon(okLabel, theme.ConfirmIcon(), fp.accept)
	fp.okBtn.Importance = widget.HighImportance
	cancel := widget.NewButtonWithIcon(i18n.T("common.cancel"), theme.CancelIcon(), func() { fp.close() })
	buttons := []fyne.CanvasObject{fp.status, layout.NewSpacer()}
	if fp.o.Multi {
		buttons = append(buttons, widget.NewButton(i18n.T("gui.pick.all"), fp.selectAll), widget.NewButton(i18n.T("gui.pick.none"), func() {
			fp.sel = map[string]bool{}
			fp.syncName()
		}))
	}
	buttons = append(buttons, cancel, fp.okBtn)
	bottom := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(i18n.T("gui.pick.name")), filterSel, fp.nameE),
		container.NewHBox(buttons...))

	center := container.NewBorder(searchRow, nil, nil, nil, fp.list)
	split := container.NewHSplit(side, center)
	split.Offset = 0.22
	fp.content = container.NewBorder(container.NewVBox(top, crumbScroll), bottom, nil, nil, split)
}

func (f pickFilter) label() string {
	if len(f.Exts) == 0 {
		return f.Label
	}
	var g []string
	for _, e := range f.Exts {
		g = append(g, "*"+e)
	}
	s := strings.Join(g, " ")
	if len(s) > 48 {
		s = s[:45] + "…"
	}
	return f.Label + " (" + s + ")"
}

// match: il nome ha una delle estensioni del filtro.
func (f pickFilter) match(name string) bool {
	if len(f.Exts) == 0 {
		return true
	}
	low := strings.ToLower(name)
	for _, e := range f.Exts {
		if e == "" || e == "*" || strings.HasSuffix(low, strings.ToLower(e)) {
			return true
		}
	}
	return false
}

func (fp *filePicker) curFilter() pickFilter {
	if fp.o.Mode == pickDir || fp.filter >= len(fp.o.Filters) {
		return pickFilter{}
	}
	return fp.o.Filters[fp.filter]
}

// fillPlaces: home, cartella della pipeline, radice/unità, recenti.
func (fp *filePicker) fillPlaces() {
	fp.places.RemoveAll()
	add := func(label, dir string, icon fyne.Resource) {
		if dir == "" {
			return
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return
		}
		b := widget.NewButtonWithIcon(label, icon, func() { fp.navigate(dir) })
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		fp.places.Add(b)
	}
	home, _ := os.UserHomeDir()
	add(i18n.T("gui.pick.home"), home, theme.HomeIcon())
	if fp.a.p != nil && fp.a.p.Dir != "" {
		add(i18n.T("gui.pick.pipeline"), fp.a.p.Dir, theme.DocumentIcon())
	}
	for _, d := range []string{"Desktop", "Documents", "Downloads"} {
		add(d, filepath.Join(home, d), theme.FolderIcon())
	}
	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			add(string(c)+":", string(c)+`:\`, theme.StorageIcon())
		}
	} else {
		add("/", "/", theme.StorageIcon())
	}
	if rec := fp.recent(); len(rec) > 0 {
		fp.places.Add(widget.NewLabelWithStyle(i18n.T("gui.pick.recent"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		for _, d := range rec {
			add(filepath.Base(d), d, theme.HistoryIcon())
		}
	}
}

func (fp *filePicker) recent() []string {
	var out []string
	for _, d := range strings.Split(fp.a.app.Preferences().String(prefPickRecent), "\n") {
		if d != "" {
			out = append(out, d)
		}
	}
	return out
}

func (fp *filePicker) remember(dir string) {
	rec := []string{dir}
	for _, d := range fp.recent() {
		if d != dir && len(rec) < pickMaxRecent {
			rec = append(rec, d)
		}
	}
	fp.a.app.Preferences().SetString(prefPickRecent, strings.Join(rec, "\n"))
}

// navigate apre una cartella (o quella che contiene un file).
func (fp *filePicker) navigate(dir string) {
	dir = expandHome(dir)
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		fp.status.SetText(i18n.T("gui.pick.no_dir", dir))
		return
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fp.dir = dir
	fp.pathE.SetText(dir)
	if fp.o.Mode == pickDir {
		fp.nameE.SetText(dir)
	}
	fp.sel = map[string]bool{}
	if fp.o.Mode == pickOpen {
		fp.nameE.SetText("")
	}
	fp.setCrumbs()
	fp.reload()
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

func (fp *filePicker) setCrumbs() {
	fp.crumbs.RemoveAll()
	vol := filepath.VolumeName(fp.dir)
	rest := strings.TrimPrefix(fp.dir, vol)
	cur := vol + string(filepath.Separator)
	parts := []string{cur}
	labels := []string{vol + string(filepath.Separator)}
	for _, p := range strings.Split(strings.Trim(rest, string(filepath.Separator)), string(filepath.Separator)) {
		if p == "" {
			continue
		}
		cur = filepath.Join(cur, p)
		parts = append(parts, cur)
		labels = append(labels, p)
	}
	for i := range parts {
		dir := parts[i]
		b := widget.NewButton(labels[i], func() { fp.navigate(dir) })
		if i == len(parts)-1 {
			b.Importance = widget.HighImportance
		} else {
			b.Importance = widget.LowImportance
		}
		fp.crumbs.Add(b)
		if i < len(parts)-1 {
			fp.crumbs.Add(widget.NewLabel("›"))
		}
	}
}

// submitPath: Invio nel percorso. Cartella → la apre; file → lo sceglie
// (apertura) o ne prende il nome (salvataggio); un glob → ricerca.
func (fp *filePicker) submitPath(s string) {
	s = strings.TrimSpace(expandHome(s))
	if s == "" {
		return
	}
	if !filepath.IsAbs(s) {
		s = filepath.Join(fp.dir, s)
	}
	if hasGlob(filepath.Base(s)) {
		fp.navigate(filepath.Dir(s))
		fp.searchE.SetText(filepath.Base(s))
		fp.setPattern(filepath.Base(s))
		return
	}
	st, err := os.Stat(s)
	switch {
	case err == nil && st.IsDir():
		fp.navigate(s)
	case err == nil && fp.o.Mode == pickOpen:
		fp.pick([]string{s})
	case fp.o.Mode == pickSave:
		if d := filepath.Dir(s); d != fp.dir {
			fp.navigate(d)
		}
		fp.nameE.SetText(filepath.Base(s))
		fp.accept()
	default:
		fp.status.SetText(i18n.T("gui.pick.no_dir", s))
	}
}

func hasGlob(s string) bool { return strings.ContainsAny(s, "*?[") }

func (fp *filePicker) setPattern(s string) {
	fp.pattern = strings.TrimSpace(s)
	fp.reload()
}

// reload rilegge la cartella o rifà la ricerca, in background.
func (fp *filePicker) reload() {
	g := fp.gen.Add(1)
	dir, pattern, subtree, hidden, dirsOnly := fp.dir, fp.pattern, fp.subtree, fp.hidden, fp.o.Mode == pickDir
	var res []pickEntry
	var truncated bool
	if pattern != "" {
		fp.status.SetText(i18n.T("gui.pick.searching"))
	}
	fp.a.background(func() {
		if pattern == "" {
			res = listDir(dir, hidden)
			return
		}
		res, truncated = searchDir(dir, pattern, subtree, hidden, dirsOnly, func() bool { return fp.gen.Load() != g })
	}, func() {
		if fp.gen.Load() != g {
			return
		}
		fp.all = res
		fp.apply()
		if truncated {
			fp.status.SetText(i18n.T("gui.pick.truncated", len(fp.view)))
		}
	})
}

// apply: filtro per estensione e (salvataggio/cartella) solo ciò che serve.
func (fp *filePicker) apply() {
	f := fp.curFilter()
	fp.view = fp.view[:0]
	for _, e := range fp.all {
		if e.dir {
			if fp.pattern == "" || fp.o.Mode == pickDir {
				fp.view = append(fp.view, e)
			}
			continue
		}
		if fp.o.Mode == pickDir || !f.match(e.path) {
			continue
		}
		fp.view = append(fp.view, e)
	}
	fp.list.Refresh()
	fp.list.ScrollToTop()
	fp.syncName()
}

func listDir(dir string, hidden bool) []pickEntry {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []pickEntry
	for _, d := range ents {
		if !hidden && isHidden(d.Name()) {
			continue
		}
		p := filepath.Join(dir, d.Name())
		e := pickEntry{path: p, dir: d.IsDir()}
		if info, err := os.Stat(p); err == nil { // segue i collegamenti
			e.dir, e.size, e.mtime = info.IsDir(), info.Size(), info.ModTime()
		}
		out = append(out, e)
	}
	sortEntries(out)
	return out
}

func isHidden(name string) bool { return strings.HasPrefix(name, ".") }

func sortEntries(es []pickEntry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].dir != es[j].dir {
			return es[i].dir
		}
		a, b := es[i].rel, es[j].rel
		if a == "" {
			a, b = filepath.Base(es[i].path), filepath.Base(es[j].path)
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
}

// searchDir cerca per glob nella cartella o nel sottoalbero. Un modello
// senza "/" si confronta con il nome, uno con "/" con il percorso relativo
// ("**" vale per più livelli). Si ferma a pickMaxResults risultati o
// pickMaxVisited elementi visitati.
func searchDir(dir, pattern string, subtree, hidden, dirsOnly bool, stop func() bool) ([]pickEntry, bool) {
	pattern = filepath.ToSlash(pattern)
	onPath := strings.Contains(pattern, "/")
	if onPath || strings.Contains(pattern, "**") {
		subtree = true
	}
	var out []pickEntry
	visited, truncated := 0, false
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		visited++
		if visited%512 == 0 && stop() {
			return filepath.SkipAll
		}
		if visited > pickMaxVisited || len(out) >= pickMaxResults {
			truncated = true
			return filepath.SkipAll
		}
		if !hidden && isHidden(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		var ok bool
		if onPath {
			ok = globMatch(pattern, filepath.ToSlash(rel))
		} else {
			ok, _ = filepath.Match(pattern, d.Name())
			if !ok {
				ok, _ = filepath.Match(strings.ToLower(pattern), strings.ToLower(d.Name()))
			}
		}
		if ok && (!dirsOnly || d.IsDir()) {
			e := pickEntry{path: p, rel: rel, dir: d.IsDir()}
			if info, err := d.Info(); err == nil {
				e.size, e.mtime = info.Size(), info.ModTime()
			}
			out = append(out, e)
		}
		if d.IsDir() && !subtree {
			return filepath.SkipDir
		}
		return nil
	})
	sortEntries(out)
	return out, truncated
}

// globMatch confronta un percorso relativo (con "/") con un modello in cui
// "**" vale per zero o più livelli.
func globMatch(pattern, rel string) bool {
	pp := strings.Split(pattern, "/")
	rp := strings.Split(rel, "/")
	var m func(i, j int) bool
	m = func(i, j int) bool {
		for i < len(pp) {
			if pp[i] == "**" {
				for k := j; k <= len(rp); k++ {
					if m(i+1, k) {
						return true
					}
				}
				return false
			}
			if j >= len(rp) {
				return false
			}
			if ok, _ := filepath.Match(pp[i], rp[j]); !ok {
				return false
			}
			i, j = i+1, j+1
		}
		return j == len(rp)
	}
	return m(0, 0)
}

// tap: una cartella si apre; un file si seleziona (doppio tocco: conferma).
func (fp *filePicker) tap(e pickEntry) {
	now := time.Now()
	double := fp.lastTap == e.path && now.Sub(fp.lastTapAt) < pickDoubleTapMs*time.Millisecond
	fp.lastTap, fp.lastTapAt = e.path, now
	if e.dir {
		if fp.o.Mode == pickDir && fp.pattern != "" && !double {
			fp.sel = map[string]bool{e.path: true}
			fp.nameE.SetText(e.path)
			fp.list.Refresh()
			return
		}
		fp.searchE.SetText("")
		fp.pattern = ""
		fp.navigate(e.path)
		return
	}
	switch {
	case fp.o.Mode == pickSave:
		fp.nameE.SetText(filepath.Base(e.path))
		if double {
			fp.accept()
		}
		return
	case fp.o.Multi && !double:
		if fp.sel[e.path] {
			delete(fp.sel, e.path)
		} else {
			fp.sel[e.path] = true
		}
	default:
		fp.sel = map[string]bool{e.path: true}
	}
	fp.syncName()
	if double {
		fp.sel[e.path] = true
		fp.accept()
	}
}

func (fp *filePicker) selectAll() {
	for _, e := range fp.view {
		if !e.dir {
			fp.sel[e.path] = true
		}
	}
	fp.syncName()
}

// selected: i percorsi scelti, nell'ordine dell'elenco.
func (fp *filePicker) selected() []string {
	var out []string
	for _, e := range fp.view {
		if fp.sel[e.path] {
			out = append(out, e.path)
		}
	}
	// selezioni non più visibili (filtro cambiato) restano valide
	seen := map[string]bool{}
	for _, p := range out {
		seen[p] = true
	}
	var rest []string
	for p := range fp.sel {
		if !seen[p] {
			rest = append(rest, p)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

func (fp *filePicker) syncName() {
	if fp.o.Mode == pickOpen {
		sel := fp.selected()
		var names []string
		for _, p := range sel {
			r, err := filepath.Rel(fp.dir, p)
			if err != nil {
				r = p
			}
			names = append(names, quoteName(r))
		}
		fp.nameE.SetText(strings.Join(names, " "))
		if len(sel) > 1 {
			fp.status.SetText(i18n.T("gui.pick.n_selected", len(sel)))
			fp.list.Refresh()
			return
		}
	}
	if fp.pattern != "" {
		fp.status.SetText(i18n.T("gui.pick.n_found", len(fp.view)))
	} else {
		fp.status.SetText(i18n.T("gui.pick.n_items", len(fp.view)))
	}
	fp.list.Refresh()
}

func quoteName(s string) string {
	if strings.ContainsAny(s, " \"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// splitNames separa i nomi scritti nel campo (spazi, virgolette).
func splitNames(s string) []string {
	var out []string
	var cur strings.Builder
	inQ, esc, has := false, false, false
	for _, r := range s {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\' && inQ:
			esc = true
		case r == '"':
			inQ = !inQ
			has = true
		case r == ' ' && !inQ:
			if cur.Len() > 0 || has {
				out = append(out, cur.String())
			}
			cur.Reset()
			has = false
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 || has {
		out = append(out, cur.String())
	}
	return out
}

// accept conferma la scelta.
func (fp *filePicker) accept() {
	switch fp.o.Mode {
	case pickDir:
		d := strings.TrimSpace(expandHome(fp.nameE.Text))
		if d == "" {
			d = fp.dir
		}
		if !filepath.IsAbs(d) {
			d = filepath.Join(fp.dir, d)
		}
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			fp.status.SetText(i18n.T("gui.pick.no_dir", d))
			return
		}
		fp.pick([]string{d})
	case pickSave:
		name := strings.TrimSpace(expandHome(fp.nameE.Text))
		if name == "" {
			fp.status.SetText(i18n.T("gui.pick.need_name"))
			return
		}
		p := name
		if !filepath.IsAbs(p) {
			p = filepath.Join(fp.dir, p)
		}
		if st, err := os.Stat(p); err == nil {
			if st.IsDir() {
				fp.navigate(p)
				fp.nameE.SetText("")
				return
			}
			if fp.dlg != nil {
				dialog.ShowConfirm(i18n.T("gui.pick.overwrite_t"), i18n.T("gui.pick.overwrite", filepath.Base(p)), func(ok bool) {
					if ok {
						fp.pick([]string{p})
					}
				}, fp.a.win)
				return
			}
		}
		if _, err := os.Stat(filepath.Dir(p)); err != nil {
			fp.status.SetText(i18n.T("gui.pick.no_dir", filepath.Dir(p)))
			return
		}
		fp.pick([]string{p})
	default:
		var paths []string
		for _, n := range splitNames(fp.nameE.Text) {
			n = expandHome(n)
			if !filepath.IsAbs(n) {
				n = filepath.Join(fp.dir, n)
			}
			paths = append(paths, n)
		}
		if len(paths) == 0 {
			paths = fp.selected()
		}
		if len(paths) == 0 {
			fp.status.SetText(i18n.T("gui.pick.need_file"))
			return
		}
		if len(paths) == 1 {
			if st, err := os.Stat(paths[0]); err == nil && st.IsDir() {
				fp.navigate(paths[0])
				return
			}
			if hasGlob(filepath.Base(paths[0])) {
				fp.submitPath(paths[0])
				return
			}
		}
		for _, p := range paths {
			if st, err := os.Stat(p); err != nil || st.IsDir() {
				fp.status.SetText(i18n.T("gui.pick.no_file", p))
				return
			}
		}
		if !fp.o.Multi {
			paths = paths[:1]
		}
		fp.pick(paths)
	}
}

func (fp *filePicker) pick(paths []string) {
	if len(paths) > 0 {
		fp.remember(filepath.Dir(paths[0]))
		if fp.o.Mode == pickDir {
			fp.remember(paths[0])
		}
	}
	fp.finish(paths)
}

// finish chiama una sola volta OnPick (se c'è una scelta) e OnClose.
func (fp *filePicker) finish(paths []string) {
	if fp.done && paths == nil {
		return
	}
	fp.done = true
	fp.gen.Add(1)
	if fp.dlg != nil {
		d := fp.dlg
		fp.dlg = nil
		d.Hide()
	}
	if paths != nil && fp.o.OnPick != nil {
		fp.o.OnPick(paths)
	}
	if fp.o.OnClose != nil {
		fp.o.OnClose()
		fp.o.OnClose = nil
	}
}

func (fp *filePicker) close() { fp.finish(nil) }

func (fp *filePicker) newDir() {
	e := widget.NewEntry()
	dialog.ShowForm(i18n.T("gui.pick.new_dir"), i18n.T("common.ok"), i18n.T("common.cancel"),
		[]*widget.FormItem{widget.NewFormItem(i18n.T("gui.pick.name"), e)}, func(ok bool) {
			name := strings.TrimSpace(e.Text)
			if !ok || name == "" {
				return
			}
			p := filepath.Join(fp.dir, name)
			if err := os.MkdirAll(p, 0o755); err != nil {
				fp.status.SetText(err.Error())
				return
			}
			fp.navigate(p)
		}, fp.a.win)
}
