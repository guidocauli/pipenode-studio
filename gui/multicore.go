//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Core multipli: opzioni di esecuzione, campi dell'ispettore, indicatore dei core.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"
	"strings"

	"fmt"
	"runtime"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// runOptions: con un limite di core nella pipeline si usa un pool dedicato,
// altrimenti quello dell'applicazione, condiviso tra anteprima, run e sweep.
func (a *App) runOptions(mode string) engine.Options {
	opt := engine.Options{Mode: mode, RunEffects: mode == engine.ModeFull, Cache: a.cache}
	// checkpoint per la ripresa: solo nel run completo di una pipeline salvata
	if mode == engine.ModeFull && a.path != "" && (a.p.Settings == nil || !a.p.Settings.NoCheckpoint) {
		if c, err := engine.OpenCheckpoint(a.path); err == nil {
			opt.Checkpoint = c
			opt.Resume = a.resume
		}
	}
	a.resume = false
	if a.p.Settings != nil && a.p.Settings.MaxCPUs > 0 {
		opt.Parallel = a.p.Settings.MaxCPUs
	} else {
		a.pool.SetMemory(engine.PoolMemory(a.p))
		opt.Pool = a.pool
	}
	return opt
}

func parallelOpts() []opt {
	o := []opt{{"0", "no"}, {"-1", i18n.T("gui.cpu.auto")}}
	for _, k := range []int{2, 4, 8, 16, 32} {
		if k <= 2*runtime.NumCPU() || k == 2 {
			o = append(o, opt{strconv.Itoa(k), strconv.Itoa(k) + i18n.T("gui.cpu.parts")})
		}
	}
	return o
}

// coreFields: core usati dal programma, divisione dell'input, riduzione.
func (a *App) coreFields(box *fyne.Container, n *engine.Node, dataParallel bool) {
	box.Add(sectionLabel(i18n.T("gui.cpu.section")))
	cpus := field(i18n.T("gui.cpu.program_cores"), numEntry(float64(n.CPUs), "1", func(v float64, _ bool) {
		n.CPUs = int(v)
		a.onEdit(true)
	}), i18n.T("gui.cpu.program_cores_help"))
	mem := field(i18n.T("gui.mem.limit"), numEntry(float64(n.MemLimit), "0", func(v float64, _ bool) {
		n.MemLimit = int(v)
		a.onEdit(false)
	}), i18n.T("gui.mem.limit_help"))
	if !dataParallel {
		box.Add(row(cpus, mem))
		return
	}
	defer box.Add(mem)
	par := field(i18n.T("gui.cpu.split"), choice(parallelOpts(), strconv.Itoa(n.Parallel), func(v string) {
		n.Parallel, _ = strconv.Atoi(v)
		a.renderInspector()
		a.onEdit(true)
	}), i18n.T("gui.cpu.split_help"))
	box.Add(row(cpus, par))
	if n.Parallel != 0 && n.Parallel != 1 {
		box.Add(field(i18n.T("gui.cpu.reduce"), entry(n.Reduce, i18n.T("gui.cpu.reduce_ph"), true, func(s string) { n.Reduce = s; a.onEdit(true) }),
			i18n.T("gui.cpu.reduce_help")))
		if n.HasFlag(engine.FlagFullInput) && n.Reduce == "" {
			box.Add(help(i18n.T("gui.cpu.full_input_note")))
		}
	}
}

func (a *App) maxCPUSetting(box *fyne.Container) {
	set := a.p.Settings
	box.Add(field(i18n.T("gui.cpu.max"), numEntry(float64(set.MaxCPUs), strconv.Itoa(runtime.NumCPU()), func(v float64, _ bool) {
		set.MaxCPUs = int(v)
		a.onEdit(false)
	}), fmt.Sprintf(i18n.T("gui.cpu.max_help"), runtime.NumCPU())))
	def := engine.PoolMemory(&engine.Pipeline{})
	box.Add(field(i18n.T("gui.cpu.max_mem"), numEntry(float64(set.MaxMemory), strconv.Itoa(def), func(v float64, _ bool) {
		set.MaxMemory = int(v)
		a.onEdit(false)
	}), fmt.Sprintf(i18n.T("gui.cpu.max_mem_help"), def)))
}

// startCoreMeter aggiorna l'indicatore dei core in uso mentre qualcosa gira.
func (a *App) startCoreMeter(lbl *widget.Label) {
	go func() {
		t := time.NewTicker(400 * time.Millisecond)
		defer t.Stop()
		last := ""
		for range t.C {
			used, total := a.pool.InUse(), a.pool.Total()
			txt := ""
			if used > 0 {
				txt = fmt.Sprintf(i18n.T("gui.cpu.meter"), used, total)
			}
			if txt != last {
				last = txt
				fyne.Do(func() {
					lbl.SetText(txt)
					if a.toolbar != nil {
						a.toolbar.Refresh() // la larghezza cambia: si ridispone la barra
					}
				})
			}
		}
	}()
}

// clusterSetting: gestore di code per il run completo, opzioni e cartella dei job.
func (a *App) clusterSetting(box *fyne.Container) {
	set := a.p.Settings
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.cluster.section")))
	box.Add(field(i18n.T("gui.cluster.kind"), choice([]opt{{"", i18n.T("gui.cluster.none")}, {engine.ClusterSlurm, "Slurm"}, {engine.ClusterHTCondor, "HTCondor"}}, set.Cluster,
		func(v string) { set.Cluster = v; a.renderInspector(); a.onEdit(false) }), i18n.T("gui.cluster.kind_help")))
	if set.Cluster == "" {
		return
	}
	ph, help := "--partition=short\n--account=progetto", i18n.T("gui.cluster.args_help_slurm")
	if set.Cluster == engine.ClusterHTCondor {
		ph, help = "+AccountingGroup = \"gruppo\"\nrequirements = (OpSys == \"LINUX\")", i18n.T("gui.cluster.args_help_condor")
	}
	args := codeEntry(strings.Join(set.ClusterArgs, "\n"), 3, func(s string) {
		set.ClusterArgs = nil
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				set.ClusterArgs = append(set.ClusterArgs, l)
			}
		}
		a.markDirty()
	})
	args.SetPlaceHolder(ph)
	box.Add(field(i18n.T("gui.cluster.args"), args, help))
	box.Add(field(i18n.T("gui.cluster.dir"), entry(set.ClusterDir, "{dir}/.pipenode/cluster", true, func(s string) { set.ClusterDir = s; a.markDirty() }),
		i18n.T("gui.cluster.dir_help")))
	box.Add(row(
		field(i18n.T("gui.cluster.max_queued"), numEntry(float64(set.MaxQueued), strconv.Itoa(engine.DefaultMaxQueued), func(v float64, _ bool) {
			set.MaxQueued = clampInt(int(v), 0, 1000000)
			a.markDirty()
		}), i18n.T("gui.cluster.max_queued_help")),
		field(i18n.T("gui.cluster.submit_rate"), numEntry(set.SubmitRate, strconv.FormatFloat(engine.DefaultSubmitRate, 'g', -1, 64), func(v float64, _ bool) {
			if v < 0 {
				v = 0
			}
			set.SubmitRate = v
			a.markDirty()
		}), i18n.T("gui.cluster.submit_rate_help"))))
}

// executorSetting: motore del run completo (PipeNode Studio o Nextflow) e
// opzioni aggiuntive di nextflow run.
func (a *App) executorSetting(box *fyne.Container) {
	set := a.p.Settings
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.executor.section")))
	box.Add(field(i18n.T("gui.executor.kind"), choice([]opt{{"", "PipeNode Studio"}, {engine.ExecNextflow, "Nextflow"}}, set.Executor,
		func(v string) { set.Executor = v; a.renderInspector(); a.onEdit(false) }), i18n.T("gui.executor.kind_help")))
	if set.Executor != engine.ExecNextflow {
		return
	}
	args := codeEntry(strings.Join(set.NextflowArgs, "\n"), 3, func(s string) {
		set.NextflowArgs = nil
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				set.NextflowArgs = append(set.NextflowArgs, strings.Fields(l)...)
			}
		}
		a.markDirty()
	})
	args.SetPlaceHolder("-with-report report.html\n-c risorse.config")
	box.Add(field(i18n.T("gui.executor.args"), args, i18n.T("gui.executor.args_help")))
}
