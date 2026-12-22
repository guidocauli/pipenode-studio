//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Export verso Galaxy nella finestra di export: scelta del server
// (usegalaxy.it o personalizzato), wrapper, salvataggio e invio del workflow.
package gui

import (
	"context"
	"net/url"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	prefGalaxyServer   = "galaxy.server"
	prefGalaxyWrappers = "galaxy.wrappers"
)

// galaxyPanel gestisce le opzioni Galaxy della finestra di export.
type galaxyPanel struct {
	a        *App
	box      *fyne.Container
	server   *widget.Select
	servers  []engine.GalaxyServer
	wrappers *ttwidget.Check
	sendBtn  *ttwidget.Button
	onChange func()

	mu      sync.Mutex
	tools   map[string]*engine.GalaxyToolIndex
	errs    map[string]error
	loading map[string]bool
	last    *engine.GalaxyExport
	lastURL string
}

func (a *App) newGalaxyPanel(onChange func()) *galaxyPanel {
	g := &galaxyPanel{a: a, onChange: onChange, tools: map[string]*engine.GalaxyToolIndex{},
		errs: map[string]error{}, loading: map[string]bool{}}
	g.server = widget.NewSelect(nil, func(string) {
		if u := g.url(); u != "" {
			a.app.Preferences().SetString(prefGalaxyServer, u)
		}
		g.onChange()
	})
	g.wrappers = tipCheck(i18n.T("gui.galaxy.wrappers"), i18n.T("gui.galaxy.wrappers_tip"), func(on bool) {
		a.app.Preferences().SetBool(prefGalaxyWrappers, on)
		g.onChange()
	})
	g.wrappers.SetChecked(a.app.Preferences().Bool(prefGalaxyWrappers))
	serversBtn := tipButton(i18n.T("gui.galaxy.servers"), i18n.T("gui.galaxy.servers_tip"), g.serversDialog)
	refresh := tipButton(i18n.T("gui.galaxy.refresh"), i18n.T("gui.galaxy.refresh_tip"), func() {
		u := g.url()
		g.mu.Lock()
		delete(g.tools, u)
		delete(g.errs, u)
		g.mu.Unlock()
		g.fetch(u, true)
		g.onChange()
	})
	g.sendBtn = tipButton(i18n.T("gui.galaxy.send"), i18n.T("gui.galaxy.send_tip"), g.send)
	g.reloadServers()
	g.box = container.NewBorder(nil, nil, widget.NewLabel(i18n.T("gui.galaxy.server")),
		container.NewHBox(serversBtn, refresh, g.wrappers, g.sendBtn), g.server)
	return g
}

func (g *galaxyPanel) reloadServers() {
	g.servers = engine.GalaxyServers()
	var names []string
	for _, s := range g.servers {
		names = append(names, s.Name)
	}
	want := g.a.app.Preferences().StringWithFallback(prefGalaxyServer, engine.DefaultGalaxyURL)
	g.server.Options = names
	sel := names[0]
	for _, s := range g.servers {
		if s.URL == want {
			sel = s.Name
		}
	}
	g.server.Selected = sel
	g.server.Refresh()
}

func (g *galaxyPanel) url() string {
	for _, s := range g.servers {
		if s.Name == g.server.Selected {
			return s.URL
		}
	}
	return engine.DefaultGalaxyURL
}

// fetch legge in background i tool del server.
func (g *galaxyPanel) fetch(u string, refresh bool) {
	g.mu.Lock()
	if engine.GalaxyOffline() {
		_, err := engine.FetchGalaxyTools(context.Background(), u, refresh)
		g.errs[u] = err
		g.mu.Unlock()
		return
	}
	if g.loading[u] {
		g.mu.Unlock()
		return
	}
	g.loading[u] = true
	g.mu.Unlock()
	g.a.bg.Add(1)
	go func() {
		defer g.a.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		idx, err := engine.FetchGalaxyTools(ctx, u, refresh)
		g.mu.Lock()
		g.loading[u] = false
		if err != nil {
			g.errs[u] = err
		} else {
			g.tools[u] = idx
		}
		g.mu.Unlock()
		fyne.Do(g.onChange)
	}()
}

// index restituisce i tool del server; per usegalaxy.it, finché non arriva
// l'elenco, quello predefinito.
func (g *galaxyPanel) index(u string) (*engine.GalaxyToolIndex, string) {
	g.mu.Lock()
	idx, err, loading := g.tools[u], g.errs[u], g.loading[u]
	g.mu.Unlock()
	if idx != nil {
		return idx, ""
	}
	if err == nil && !loading {
		g.fetch(u, false)
	}
	if u == engine.DefaultGalaxyURL {
		note := ""
		if err != nil {
			note = i18n.T("gui.galaxy.default_list", err)
		}
		return engine.DefaultGalaxyTools(), note
	}
	if err != nil {
		return nil, i18n.T("gui.galaxy.fetch_error", err)
	}
	return nil, i18n.T("gui.galaxy.loading", u)
}

// preview genera l'export e il testo dell'anteprima (rapporto + workflow).
func (g *galaxyPanel) preview() string {
	u := g.url()
	idx, note := g.index(u)
	g.last, g.lastURL = nil, u
	if idx == nil {
		g.sendBtn.Disable()
		return note
	}
	ex, err := engine.ExportGalaxy(clone(g.a.p), engine.GalaxyOptions{Tools: idx, Wrappers: g.wrappers.Checked})
	if err != nil {
		g.sendBtn.Disable()
		return i18n.T("gui.export.error_prefix") + err.Error()
	}
	g.last = ex
	if ex.OK {
		g.sendBtn.Enable()
	} else {
		g.sendBtn.Disable()
	}
	s := ex.Report() + "\n" + string(ex.Workflow)
	if note != "" {
		s = note + "\n\n" + s
	}
	return s
}

// save scrive workflow, wrapper, dati e rapporto in una cartella.
func (g *galaxyPanel) save() {
	if g.last == nil {
		return
	}
	ex := g.last
	g.a.pickFile(pickOpts{Title: i18n.T("gui.pick.choose_dir"), Mode: pickDir, Dir: g.a.dialogDir(), OnPick: func(paths []string) {
		name := "pipeline"
		if g.a.p.Name != "" {
			name = slug(g.a.p.Name)
		}
		dir := filepath.Join(paths[0], name+"-galaxy")
		files, err := engine.WriteGalaxy(ex, dir)
		if err != nil {
			dialog.ShowError(err, g.a.win)
			return
		}
		g.a.setStatus(i18n.T("gui.status.export_prefix") + "Galaxy" + i18n.T("gui.status.written_in") + dir)
		dialog.ShowInformation(i18n.T("gui.toolbar.export"), i18n.T("gui.export.written")+strconv.Itoa(len(files))+i18n.T("gui.export.files_in")+dir+i18n.T("gui.galaxy.see_report"), g.a.win)
	}})
}

// send importa il workflow nel server (chiede la chiave API se manca).
func (g *galaxyPanel) send() {
	ex, u := g.last, g.lastURL
	if ex == nil || !ex.OK {
		return
	}
	key := engine.GalaxyKey(u)
	if key == "" {
		g.keyDialog(u, func() {
			if engine.GalaxyKey(u) != "" {
				g.send()
			}
		})
		return
	}
	g.sendBtn.Disable()
	g.a.setStatus(i18n.T("gui.galaxy.sending", u))
	g.a.bg.Add(1)
	go func() {
		defer g.a.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res, err := engine.PushGalaxy(ctx, u, key, ex.Workflow)
		fyne.Do(func() {
			g.sendBtn.Enable()
			if err != nil {
				g.a.setStatus(err.Error())
				dialog.ShowError(err, g.a.win)
				return
			}
			g.a.setStatus(i18n.T("cli.galaxy.pushed", res.URL))
			msg := widget.NewLabel(i18n.T("gui.galaxy.sent"))
			msg.Wrapping = fyne.TextWrapWord
			items := []fyne.CanvasObject{msg}
			if pu, err := url.Parse(res.URL); err == nil {
				items = append(items, widget.NewHyperlink(i18n.T("gui.galaxy.open_editor"), pu))
			}
			if len(ex.Wrappers) > 0 {
				w := widget.NewLabel(i18n.T("cli.galaxy.wrappers_first"))
				w.Wrapping = fyne.TextWrapWord
				items = append(items, w)
			}
			d := dialog.NewCustom(i18n.T("gui.galaxy.send"), i18n.T("common.close"), container.NewVBox(items...), g.a.win)
			d.Resize(fyne.NewSize(520, 200))
			d.Show()
		})
	}()
}

// keyDialog chiede (o cancella, se vuota) la chiave API di un server.
func (g *galaxyPanel) keyDialog(u string, then func()) {
	e := widget.NewPasswordEntry()
	e.SetPlaceHolder(i18n.T("gui.galaxy.key_ph"))
	help := widget.NewLabel(i18n.T("gui.galaxy.key_help", u))
	help.Wrapping = fyne.TextWrapWord
	dialog.ShowCustomConfirm(i18n.T("gui.galaxy.key_title"), i18n.T("common.save"), i18n.T("common.cancel"),
		container.NewVBox(help, e), func(ok bool) {
			if !ok {
				return
			}
			if err := engine.SetGalaxyKey(u, e.Text); err != nil {
				dialog.ShowError(err, g.a.win)
				return
			}
			if then != nil {
				then()
			}
		}, g.a.win)
}

// serversDialog gestisce l'elenco dei server e le chiavi API.
func (g *galaxyPanel) serversDialog() {
	list := container.NewVBox()
	var rebuild func()
	rebuild = func() {
		list.RemoveAll()
		for i, s := range engine.GalaxyServers() {
			s := s
			state := i18n.T("cli.galaxy.key_none")
			if engine.GalaxyKey(s.URL) != "" {
				state = i18n.T("cli.galaxy.key_set")
			}
			title := widget.NewLabel(s.Name + " — " + s.URL)
			title.Truncation = fyne.TextTruncateEllipsis
			keyBtn := tipButton(i18n.T("gui.galaxy.key"), i18n.T("gui.galaxy.key_tip"), func() {
				g.keyDialog(s.URL, rebuild)
			})
			right := container.NewHBox(widget.NewLabel(state), keyBtn)
			if i > 0 {
				right.Add(tipButton(i18n.T("common.remove"), i18n.T("gui.galaxy.remove_tip"), func() {
					var keep []engine.GalaxyServer
					for _, x := range engine.GalaxyServers() {
						if x.URL != s.URL {
							keep = append(keep, x)
						}
					}
					if err := engine.SaveGalaxyServers(keep); err != nil {
						dialog.ShowError(err, g.a.win)
					}
					rebuild()
				}))
			}
			list.Add(container.NewBorder(nil, nil, nil, right, title))
		}
		list.Refresh()
	}
	rebuild()
	name := widget.NewEntry()
	name.SetPlaceHolder(i18n.T("gui.galaxy.name_ph"))
	addr := widget.NewEntry()
	addr.SetPlaceHolder("https://galaxy.example.org")
	add := tipButton(i18n.T("common.add"), i18n.T("gui.galaxy.add_tip"), func() {
		if _, err := engine.NormalizeGalaxyURL(addr.Text); err != nil || addr.Text == "" {
			dialog.ShowError(err, g.a.win)
			return
		}
		if err := engine.SaveGalaxyServers(append(engine.GalaxyServers(), engine.GalaxyServer{Name: name.Text, URL: addr.Text})); err != nil {
			dialog.ShowError(err, g.a.win)
			return
		}
		name.SetText("")
		addr.SetText("")
		rebuild()
	})
	form := container.NewBorder(nil, nil, nil, add, container.NewGridWithColumns(2, name, addr))
	content := container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), widget.NewLabel(i18n.T("gui.galaxy.add_server")), form), nil, nil,
		container.NewVScroll(list))
	d := dialog.NewCustom(i18n.T("gui.galaxy.servers_title"), i18n.T("common.close"), content, g.a.win)
	d.SetOnClosed(func() {
		g.reloadServers()
		g.onChange()
	})
	d.Resize(fyne.NewSize(760, 420))
	d.Show()
}

// galaxyServersDialog apre la gestione dei server Galaxy.
func (a *App) galaxyServersDialog() { a.newGalaxyPanel(func() {}).serversDialog() }

// galaxyDefaultPreview è l'anteprima con i tool di usegalaxy.it (senza rete).
func galaxyDefaultPreview(p *engine.Pipeline, _ string) (string, error) {
	ex, err := engine.ExportGalaxy(p, engine.GalaxyOptions{})
	if err != nil {
		return "", err
	}
	return ex.Report() + "\n" + string(ex.Workflow), nil
}
