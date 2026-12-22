//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Blocco 4: esecuzione via SSH o in container, export a passi, pianificazione.
package gui

import (
	"fmt"
	"github.com/guidocauli/pipenode-studio/i18n"

	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

func execOf(n *engine.Node) string {
	switch {
	case n.Host != "":
		return "ssh"
	case n.Container != "":
		return "container"
	}
	return "local"
}

// execFields: dove gira il nodo (locale, host remoto, container).
func (a *App) execFields(box *fyne.Container, n *engine.Node) {
	box.Add(field(i18n.T("gui.exec.where"), choice([]opt{{"local", i18n.T("gui.exec.local")}, {"ssh", i18n.T("gui.exec.ssh")}, {"container", i18n.T("gui.exec.container")}}, execOf(n),
		func(v string) {
			switch v {
			case "local":
				n.Host, n.Container = "", ""
			case "ssh":
				n.Container = ""
				if n.Host == "" {
					n.Host = i18n.T("gui.exec.host_ph")
				}
			case "container":
				n.Host = ""
				if n.Container == "" {
					n.Container = "docker.io/library/alpine:3.20"
				}
			}
			a.renderInspector()
			a.onEdit(true)
		}), ""))
	// con un cluster configurato: il nodo può restare su questa macchina
	if a.p.Settings != nil && a.p.Settings.Cluster != "" && execOf(n) != "ssh" && (n.Type == engine.TypeCommand || n.Type == engine.TypeScript || n.HasBody()) {
		loc := tipCheck(i18n.T("gui.cluster.node_local"), fmt.Sprintf(i18n.T("gui.cluster.node_local_help"), a.p.Settings.Cluster), nil)
		loc.SetChecked(n.Local)
		loc.OnChanged = func(on bool) { n.Local = on; a.onEdit(false) }
		box.Add(loc)
	}
	if execOf(n) == "local" && !(n.Type == engine.TypeForEach && n.Body == "pipeline") && n.Type != engine.TypeInput {
		a.condaFields(box, n)
	}
	switch execOf(n) {
	case "ssh":
		box.Add(row(
			field(i18n.T("gui.exec.host"), entry(n.Host, i18n.T("gui.exec.host_ph"), true, func(s string) { n.Host = s; a.onEdit(true) }), i18n.T("gui.exec.ssh_help")+i18n.T("gui.exec.ssh_help2")),
			field(i18n.T("gui.exec.ssh_command"), entry(n.SSHCommand, "ssh", true, func(s string) { n.SSHCommand = s; a.onEdit(true) }), "")))
	case "container":
		box.Add(field(i18n.T("gui.exec.image"), entry(n.Container, "docker.io/library/python:3.12-slim", true, func(s string) { n.Container = s; a.onEdit(true) }), i18n.T("gui.exec.container_help")))
		netw := tipCheck(i18n.T("gui.exec.network"), i18n.T("gui.tip.network"), nil)
		netw.SetChecked(n.ContainerNet)
		netw.OnChanged = func(on bool) { n.ContainerNet = on; a.onEdit(true) }
		box.Add(row(
			field(i18n.T("gui.exec.runtime"), choice([]opt{{"", i18n.T("common.automatic")}, {"podman", "podman"}, {"docker", "docker"}}, n.Runtime, func(v string) { n.Runtime = v; a.onEdit(true) }), ""),
			container.NewVBox(fieldLabel(" "), netw)))
		a.imagePinFields(box, n)
	}
}

// ------------------------------------------------------------------ export a passi

func stepsFormat(key, label string) exportFormat {
	return exportFormat{key: key, label: label, dir: true, gen: func(p *engine.Pipeline, v string) (string, error) {
		files, err := engine.ExportFiles(p, v, key)
		if err != nil {
			return "", err
		}
		main := map[string]string{engine.FormatMake: "Makefile", engine.FormatSnakemake: "Snakefile", engine.FormatDAGMan: "pipeline.dag",
			engine.FormatNextflow: "main.nf", engine.FormatCWL: "workflow.cwl"}[key]
		var names []string
		for k := range files {
			names = append(names, k)
		}
		sort.Strings(names)
		head := i18n.T("gui.export.files_generated") + strings.Join(names, ", ")
		if key == engine.FormatCWL {
			// prima il README, con le note sui nodi non tradotti
			head += "\n\n" + files["README.txt"]
		}
		return head + i18n.T("gui.export.preview_of") + main + ":\n\n" + files[main], nil
	}}
}

func (a *App) saveStepsTo(f exportFormat) {
	a.pickFile(pickOpts{Title: i18n.T("gui.pick.choose_dir"), Mode: pickDir, Dir: a.dialogDir(), OnPick: func(paths []string) {
		files, err := engine.ExportFiles(clone(a.p), a.Version, f.key)
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		name := "pipeline"
		if a.p.Name != "" {
			name = slug(a.p.Name)
		}
		dir := filepath.Join(paths[0], name+"-"+f.key)
		if err := engine.WriteSteps(files, dir); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.setStatus(i18n.T("gui.status.export_prefix") + f.label + i18n.T("gui.status.written_in") + dir)
		dialog.ShowInformation(i18n.T("gui.toolbar.export"), i18n.T("gui.export.written")+strconv.Itoa(len(files))+i18n.T("gui.export.files_in")+dir+i18n.T("gui.export.see_readme"), a.win)
	}})
}

// ------------------------------------------------------------------ pianificazione

func (a *App) scheduleDialog() {
	if a.path == "" || a.dirty {
		dialog.ShowInformation(i18n.T("gui.toolbar.schedule"), i18n.T("gui.schedule.save_first"), a.win)
		return
	}
	exe, _ := os.Executable()
	freq := widget.NewSelect([]string{i18n.T("gui.schedule.hourly"), i18n.T("gui.schedule.daily"), i18n.T("gui.schedule.weekly"), i18n.T("gui.schedule.oncalendar")}, nil)
	custom := widget.NewEntry()
	custom.SetPlaceHolder("*-*-* 06:30:00")
	mailTo := widget.NewEntry()
	mailTo.SetPlaceHolder("guido.cauli@gmail.com")
	onlyErr := widget.NewCheck(i18n.T("gui.schedule.only_errors"), nil)
	watchDir := widget.NewEntry()
	watchDir.SetPlaceHolder("/srv/incoming")
	watchPat := widget.NewEntry()
	watchPat.SetText("*")
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapOff
	var svc, tmr string
	unit := "pipenode-" + strings.TrimSuffix(strings.TrimSuffix(filepath.Base(a.path), ".yaml"), ".pipe")
	gen := func() {
		every := map[string]string{i18n.T("gui.schedule.hourly"): "hourly", i18n.T("gui.schedule.daily"): "daily", i18n.T("gui.schedule.weekly"): "weekly"}[freq.Selected]
		if freq.Selected == "espressione OnCalendar" {
			every = custom.Text
		}
		var extra []string
		if strings.TrimSpace(mailTo.Text) != "" {
			extra = append(extra, "--mail-to", strings.TrimSpace(mailTo.Text))
			if onlyErr.Checked {
				extra = append(extra, "--mail-on", "error")
			}
		}
		s, t, cron, err := engine.ScheduleUnits(exe, a.path, nodeTitlePipeline(a), every, extra)
		if err != nil {
			out.SetText("# " + err.Error())
			return
		}
		svc, tmr = s, t
		watch := ""
		if strings.TrimSpace(watchDir.Text) != "" {
			watch = i18n.T("gui.schedule.watch_comment") +
				shellJoin(append([]string{exe, "watch", a.path, "--dir", watchDir.Text, "--pattern", watchPat.Text, "--input-new"}, extra...)) + "\n"
		}
		out.SetText("# ---- " + unit + ".service\n" + s + "\n# ---- " + unit + ".timer\n" + t + i18n.T("gui.schedule.cron_comment") + cron + "\n" + watch)
	}
	freq.OnChanged = func(string) { gen() }
	for _, e := range []*widget.Entry{custom, mailTo, watchDir, watchPat} {
		e.OnChanged = func(string) { gen() }
	}
	onlyErr.OnChanged = func(bool) { gen() }
	freq.SetSelected(i18n.T("gui.schedule.daily"))
	copyBtn := tipButton(i18n.T("common.copy"), i18n.T("gui.tip.copy_clip"), func() { a.app.Clipboard().SetContent(out.Text); a.setStatus(i18n.T("gui.status.schedule_copied")) })
	install := tipButton(i18n.T("gui.schedule.install_short"), i18n.T("gui.schedule.install"), func() {
		cfg, err := os.UserConfigDir()
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		dir := filepath.Join(cfg, "systemd", "user")
		os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, unit+".service"), []byte(svc), 0o644); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		if err := os.WriteFile(filepath.Join(dir, unit+".timer"), []byte(tmr), 0o644); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		cmd := "systemctl --user daemon-reload && systemctl --user enable --now " + unit + ".timer"
		a.app.Clipboard().SetContent(cmd)
		dialog.ShowInformation(i18n.T("gui.schedule.installed"), i18n.T("gui.schedule.units_in")+dir+i18n.T("gui.schedule.enable_hint")+cmd, a.win)
	})
	install.Importance = widget.HighImportance
	if runtime.GOOS != "linux" {
		install.Disable()
	}
	form := widget.NewForm(
		widget.NewFormItem(i18n.T("gui.schedule.frequency"), freq),
		widget.NewFormItem("OnCalendar", custom),
		widget.NewFormItem(i18n.T("gui.schedule.notify"), mailTo),
		widget.NewFormItem("", onlyErr),
		widget.NewFormItem(i18n.T("gui.schedule.watch"), container.NewBorder(nil, nil, nil, watchPat, watchDir)),
	)
	content := container.NewBorder(form, container.NewHBox(copyBtn, install), nil, nil, out)
	d := dialog.NewCustom(i18n.T("gui.schedule.title_prefix")+filepath.Base(a.path), i18n.T("common.close"), content, a.win)
	d.Resize(fyne.NewSize(900, 640))
	d.Show()
}

func nodeTitlePipeline(a *App) string {
	if a.p.Name != "" {
		return a.p.Name
	}
	return filepath.Base(a.path)
}

func shellJoin(args []string) string {
	q := make([]string, len(args))
	for i, s := range args {
		q[i] = engine.JoinArgs([]string{s})
	}
	return strings.Join(q, " ")
}
