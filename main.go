// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Editor grafico di pipeline a nodi con anteprima live.
package main

import (
	"errors"
	"github.com/guidocauli/pipenode-studio/docs"
	"github.com/guidocauli/pipenode-studio/i18n"

	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/engine"
)

const version = "2026.12.15"

const credits = "PipeNode Studio " + version + " — Guido Cauli <guido.cauli@gmail.com>"

func usage() {
	fmt.Fprintf(os.Stderr, i18n.T("cli.usage"), credits)
}

type setFlags []string

func (s *setFlags) String() string     { return strings.Join(*s, ",") }
func (s *setFlags) Set(v string) error { *s = append(*s, v); return nil }

func main() {
	engine.LegacyEnv() // variabili DATAPIPE_* del nome precedente
	fixPath()
	engine.GalaxyUserAgent = "PipeNodeStudio/" + version
	engine.Version = version
	var args []string
	for _, a := range os.Args[1:] {
		if !strings.HasPrefix(a, "-psn_") { // argomento aggiunto dal Finder sulle vecchie versioni di macOS
			args = append(args, a)
		}
	}
	cmd := "gui"
	if !hasGUI {
		cmd = "serve"
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && !strings.HasSuffix(args[0], ".yaml") && !strings.HasSuffix(args[0], ".yml") {
		cmd, args = args[0], args[1:]
	}
	var err error
	code := 0
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "gui":
		initial := ""
		if len(args) > 0 {
			initial = args[0]
		}
		err = runGUI(initial)
	case "run":
		code, err = cmdRun(args)
	case "check":
		code, err = cmdCheck(args)
	case "export":
		err = cmdExport(args)
	case "import":
		err = cmdImport(args)
	case "sweep":
		code, err = cmdSweep(args)
	case "watch":
		err = cmdWatch(args)
	case "history":
		code, err = cmdHistory(args)
	case "schedule":
		err = cmdSchedule(args)
	case "cache":
		err = cmdCache(args)
	case "checkpoint":
		err = cmdCheckpoint(args)
	case "lock":
		code, err = cmdLock(args)
	case "diff":
		code, err = cmdDiff(args)
	case "module":
		code, err = cmdModule(args)
	case "git":
		code, err = cmdGit(args)
	case "examples":
		code, err = cmdExamples(args)
	case "manual":
		err = cmdManual(args)
	case "galaxy":
		err = cmdGalaxy(args)
	case "nfcore":
		code, err = cmdNfCore(args)
	case "version", "--version", "-v":
		fmt.Println(credits)
		fmt.Println(i18n.T("cli.disclaimer"))
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		code = 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pipenode:", err)
		if code == 0 {
			code = 1
		}
	}
	engine.CleanupSpool()
	os.Exit(code)
}

// splitArgs separa i flag dagli argomenti posizionali (in qualunque ordine).
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 0, i18n.T("cli.flag.port"))
	noBrowser := fs.Bool("no-browser", false, i18n.T("cli.flag.no_browser"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	initial := ""
	if len(pos) > 0 {
		initial = pos[0]
	}
	return serve(*port, initial, !*noBrowser)
}

func loadArg(pos []string) (*engine.Pipeline, error) {
	if len(pos) != 1 {
		return nil, errors.New(i18n.T("cli.err.need_file"))
	}
	// "module:nome[@vincolo]" o "file.pipe.yaml@vincolo": risolti come nei nodi
	if r := engine.ParseSubRef(pos[0]); r.Module || r.Constraint != "" {
		cwd, _ := os.Getwd()
		path, err := engine.ResolveSub(pos[0], cwd)
		if err != nil {
			return nil, err
		}
		return engine.Load(path)
	}
	return engine.Load(pos[0])
}

type mailFlags struct {
	to, from, smtp, user, on string
}

func (m *mailFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&m.to, "mail-to", "", i18n.T("cli.flag.mail_to"))
	fs.StringVar(&m.from, "mail-from", "", i18n.T("cli.flag.mail_from"))
	fs.StringVar(&m.smtp, "smtp", "", i18n.T("cli.flag.smtp"))
	fs.StringVar(&m.user, "smtp-user", "", i18n.T("cli.flag.smtp_user"))
	fs.StringVar(&m.on, "mail-on", "always", i18n.T("cli.flag.mail_on"))
}

func (m *mailFlags) config() engine.MailConfig {
	var to []string
	for _, a := range strings.Split(m.to, ",") {
		if a = strings.TrimSpace(a); a != "" {
			to = append(to, a)
		}
	}
	return engine.MailConfig{To: to, From: m.from, SMTP: m.smtp, User: m.user, OnlyErr: m.on == "error", Version: version}
}

func (m *mailFlags) args() []string {
	var a []string
	add := func(k, v string) {
		if v != "" {
			a = append(a, "--"+k, v)
		}
	}
	add("mail-to", m.to)
	add("mail-from", m.from)
	add("smtp", m.smtp)
	add("smtp-user", m.user)
	if m.to != "" && m.on != "always" {
		add("mail-on", m.on)
	}
	return a
}

func cmdRun(args []string) (int, error) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	var mail mailFlags
	mail.register(fs)
	input := fs.String("i", "", i18n.T("cli.flag.input"))
	sample := fs.Bool("sample", false, i18n.T("cli.flag.sample"))
	quiet := fs.Bool("q", false, i18n.T("cli.flag.quiet"))
	stream := fs.Bool("stream", false, i18n.T("cli.flag.stream"))
	jobs := fs.Int("jobs", 0, i18n.T("cli.flag.jobs"))
	useCache := fs.Bool("cache", false, i18n.T("cli.flag.cache"))
	result := fs.Bool("result", false, i18n.T("cli.flag.result"))
	resultNode := fs.String("result-node", "", i18n.T("cli.flag.result_node"))
	until := fs.String("until", "", i18n.T("cli.flag.until"))
	resume := fs.Bool("resume", false, i18n.T("cli.flag.resume"))
	noCkpt := fs.Bool("no-checkpoint", false, i18n.T("cli.flag.no_checkpoint"))
	profile := fs.Bool("profile", false, i18n.T("cli.flag.profile"))
	clusterKind := fs.String("cluster", "", i18n.T("cli.flag.cluster"))
	executor := fs.String("executor", "", i18n.T("cli.flag.executor"))
	report := fs.String("report", "", i18n.T("cli.flag.report"))
	var sets setFlags
	fs.Var(&sets, "set", i18n.T("cli.flag.set"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	p, err := loadArg(pos)
	if err != nil {
		return 2, err
	}
	if *resume && *noCkpt {
		return 2, errors.New(i18n.T("cli.err.resume_no_ckpt"))
	}
	for _, s := range sets {
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			return 2, fmt.Errorf(i18n.T("cli.err.set"), s)
		}
		if err := p.SetVar(k, v); err != nil {
			return 2, err
		}
	}
	order, err := p.Validate()
	if err != nil {
		return 2, err
	}
	if *input != "" {
		abs, _ := filepath.Abs(*input)
		set := false
		for _, n := range order {
			if n.Type == engine.TypeInput {
				n.Source, n.Path, set = "file", abs, true
				break
			}
		}
		if !set {
			return 2, errors.New(i18n.T("cli.err.no_input"))
		}
	}
	mode := engine.ModeFull
	if *sample {
		mode = engine.ModeSample
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	start := time.Now()
	opt := engine.Options{Mode: mode, RunEffects: !*sample, Stream: *stream, Parallel: *jobs, Until: *until, Cluster: *clusterKind, Executor: *executor}
	switch *clusterKind {
	case "", "none", "local", engine.ClusterSlurm, engine.ClusterHTCondor:
	default:
		return 2, fmt.Errorf(i18n.T("eng.cluster.unknown"), *clusterKind)
	}
	switch *executor {
	case "", "none", "local", engine.ExecNextflow:
	default:
		return 2, fmt.Errorf(i18n.T("eng.nf.unknown"), *executor)
	}
	if *useCache {
		if opt.Cache, err = diskBackedCache(); err != nil {
			return 1, err
		}
	}
	// Checkpoint: nel run completo i nodi riusciti si salvano per la ripresa.
	if mode == engine.ModeFull && !*noCkpt && (p.Settings == nil || !p.Settings.NoCheckpoint) {
		if opt.Checkpoint, err = engine.OpenCheckpoint(pos[0]); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("cli.run.ckpt_failed"), err)
			opt.Checkpoint = nil
		}
	}
	if *resume {
		if opt.Checkpoint == nil {
			return 2, errors.New(i18n.T("cli.err.resume_no_ckpt"))
		}
		if nodes, _ := opt.Checkpoint.Info(); nodes == 0 {
			fmt.Fprintln(os.Stderr, i18n.T("cli.run.nothing_to_resume"))
		}
		opt.Resume = true
	}
	outs, err := engine.Run(ctx, p, opt, func(r engine.Result) {
		if r.Status == engine.StRunning || *quiet && r.Status != engine.StError {
			return
		}
		n := p.NodeByID(r.Node)
		line := fmt.Sprintf("%-10s %-24s %8.1f ms", engine.StatusWord(r.Status), n.Name(), r.Duration)
		if r.Cached {
			line += i18n.T("cli.run.cached")
		}
		if r.Resumed {
			line += i18n.T("cli.run.resumed")
		}
		if r.Branch != "" {
			b := map[string]string{"true": i18n.T("common.true"), "false": i18n.T("common.false")}[r.Branch]
			line += i18n.T("cli.run.branch") + b
		}
		if r.Message != "" {
			line += "  " + r.Message
		}
		fmt.Fprintln(os.Stderr, line)
		stderr := ""
		if r.Status == engine.StError && r.Err != nil && r.Err.Text != "" {
			stderr = r.Err.Text
			fmt.Fprintln(os.Stderr, indent(r.Err.Text))
		}
		if r.Status == engine.StError {
			// spiegazione dell'errore e correzione possibile
			timeout := 10.0
			if p.Settings != nil && p.Settings.Timeout > 0 {
				timeout = p.Settings.Timeout
			}
			for _, h := range engine.Explain(n, r, stderr, timeout) {
				fmt.Fprintln(os.Stderr, "  → "+h.Text)
			}
		}
	})
	if mode == engine.ModeFull && outs != nil && *until == "" {
		abs, _ := filepath.Abs(pos[0])
		rec, rerr := engine.Record(p, abs, mode, version, start, outs, err)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, i18n.T("cli.run.history_failed"), rerr)
		} else if rec != nil && !*quiet {
			fmt.Fprintln(os.Stderr, i18n.T("cli.run.history"), rec.ID)
		}
		if *report != "" {
			switch {
			case rec == nil:
				fmt.Fprintln(os.Stderr, i18n.T("cli.run.report_no_history"))
			default:
				if werr := engine.WriteRunReport(rec, *report); werr != nil {
					fmt.Fprintln(os.Stderr, i18n.T("cli.run.report_failed"), werr)
				} else if !*quiet {
					fmt.Fprintln(os.Stderr, i18n.T("cli.history.report_written"), *report)
				}
			}
		}
	}
	if *profile && outs != nil {
		fmt.Fprint(os.Stderr, "\n"+engine.FormatProfile(engine.Profile(p, outs), 40))
	}
	if opt.Checkpoint != nil && engine.HasCheckpoint(pos[0]) && !*quiet {
		fmt.Fprintln(os.Stderr, i18n.T("cli.run.can_resume"))
	}
	if cfg := mail.config(); len(cfg.To) > 0 {
		sum := engine.Summarize(p, pos[0], mode, start, outs, err)
		if merr := engine.SendMail(cfg, sum); merr != nil {
			fmt.Fprintln(os.Stderr, i18n.T("cli.run.notify_failed"), merr)
		}
	}
	if err != nil {
		return 1, err
	}
	failed := 0
	for _, oc := range outs {
		if oc.Result.Status == engine.StError || oc.Result.Status == engine.StBlocked {
			failed++
		}
	}
	// --until: su stdout i dati del nodo raggiunto.
	if *until != "" && !*result && *resultNode == "" {
		*resultNode = *until
	}
	// --result: su stdout il risultato come per un nodo Sotto-pipeline.
	if *result || *resultNode != "" {
		ids := engine.ResultNodes(p)
		if *resultNode != "" {
			ids = []string{*resultNode}
		}
		for _, id := range ids {
			if pk := engine.ResultPacket(p, outs, id); pk != nil {
				if rc, err := pk.Open(); err == nil {
					io.Copy(os.Stdout, rc)
					rc.Close()
				}
			}
		}
	}
	// Senza nodi Output, l'output dei nodi finali va su stdout.
	hasOutput := *result || *resultNode != ""
	for _, n := range p.Nodes {
		if n.Type == engine.TypeOutput {
			hasOutput = true
		}
	}
	if !hasOutput {
		used := map[string]bool{}
		for _, e := range p.Edges {
			fn := e.From[:strings.LastIndex(e.From, ".")]
			used[fn] = true
		}
		var sinks []string
		for _, n := range order {
			if !used[n.ID] {
				sinks = append(sinks, n.ID)
			}
		}
		sort.Strings(sinks)
		for _, id := range sinks {
			oc := outs[id]
			if oc == nil {
				continue
			}
			for _, port := range []string{"out", "true", "false"} {
				if pk := oc.Outputs[port]; pk != nil {
					if rc, err := pk.Open(); err == nil {
						io.Copy(os.Stdout, rc)
						rc.Close()
					}
					break
				}
			}
		}
	}
	if failed > 0 {
		return 1, fmt.Errorf(i18n.T("cli.err.nodes_failed"), failed)
	}
	return 0, nil
}

func indent(s string) string {
	s = strings.TrimRight(s, "\n")
	return "    " + strings.ReplaceAll(s, "\n", "\n    ")
}

func cmdCheck(args []string) (int, error) {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	p, err := loadArg(pos)
	if err != nil {
		return 2, err
	}
	probs := engine.Check(p)
	if r := engine.ParseSubRef(pos[0]); !r.Module {
		// campi del file che PipeNode Studio non conosce (errori di battitura, versioni più recenti)
		probs = append(engine.UnknownFieldsFile(r.Target), probs...)
	}
	if len(probs) == 0 {
		fmt.Println(i18n.T("cli.check.ok"))
		return 0, nil
	}
	for _, pr := range probs {
		fmt.Println("- " + pr)
	}
	return 1, nil
}

func cmdExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	out := fs.String("o", "", i18n.T("cli.flag.export_out"))
	format := fs.String("format", "bash", "bash | python | makefile | snakemake | dagman | nextflow | cwl | galaxy")
	gxURL := fs.String("galaxy-url", engine.DefaultGalaxyURL, i18n.T("cli.flag.galaxy_url"))
	gxWrappers := fs.Bool("wrappers", false, i18n.T("cli.flag.galaxy_wrappers"))
	gxOffline := fs.Bool("offline", false, i18n.T("cli.flag.galaxy_offline"))
	gxPush := fs.Bool("push", false, i18n.T("cli.flag.galaxy_push"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	p, err := loadArg(pos)
	if err != nil {
		return err
	}
	if *format == "galaxy" {
		return exportGalaxy(p, *out, *gxURL, *gxWrappers, *gxOffline, *gxPush)
	}
	if *format == "cwl" {
		res, err := engine.ExportCWL(p, version)
		if err != nil {
			return err
		}
		if *out == "" {
			return fmt.Errorf(i18n.T("cli.err.export_dir"), *format)
		}
		if err := engine.WriteSteps(res.Files, *out); err != nil {
			return err
		}
		for _, n := range res.Notes {
			fmt.Fprintln(os.Stderr, "- "+n)
		}
		fmt.Fprintf(os.Stderr, i18n.T("cli.export.written"), *format, *out, len(res.Files))
		return nil
	}
	if *format == "bash" || *format == engine.FormatPython {
		gen := engine.ExportBash
		if *format == engine.FormatPython {
			gen = engine.ExportPython
		}
		sh, err := gen(p, version)
		if err != nil {
			return err
		}
		if *out == "" {
			fmt.Print(sh)
			return nil
		}
		return os.WriteFile(*out, []byte(sh), 0o755)
	}
	files, err := engine.ExportSteps(p, version, *format)
	if err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf(i18n.T("cli.err.export_dir"), *format)
	}
	if err := engine.WriteSteps(files, *out); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, i18n.T("cli.export.written"), *format, *out, len(files))
	return nil
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	out := fs.String("o", "", i18n.T("cli.flag.import_out"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New(i18n.T("cli.err.import_cmd"))
	}
	p, err := engine.ImportShell(strings.Join(pos, " "), "n", 40, 60, false)
	if err != nil {
		return err
	}
	p.Name = i18n.T("cli.import.name")
	if *out == "" {
		b, err := p.Marshal()
		if err != nil {
			return err
		}
		os.Stdout.Write(b)
		return nil
	}
	return p.Save(*out)
}

func cmdSweep(args []string) (int, error) {
	fs := flag.NewFlagSet("sweep", flag.ExitOnError)
	varName := fs.String("var", "", i18n.T("cli.flag.var"))
	values := fs.String("values", "", i18n.T("cli.flag.values"))
	node := fs.String("node", "", i18n.T("cli.flag.node"))
	full := fs.Bool("full", false, i18n.T("cli.flag.full"))
	jobs := fs.Int("jobs", 0, i18n.T("cli.flag.sweep_jobs"))
	useCache := fs.Bool("cache", false, i18n.T("cli.flag.sweep_cache"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	p, err := loadArg(pos)
	if err != nil {
		return 2, err
	}
	if *varName == "" {
		return 2, errors.New(i18n.T("cli.err.need_var"))
	}
	vals, err := engine.ParseValues(*values)
	if err != nil {
		return 2, err
	}
	if *node == "" {
		s := engine.Sinks(p)
		if len(s) == 0 {
			// Solo nodi Output in fondo: si osserva il nodo che li alimenta.
			order, _ := p.Validate()
			pos := map[string]int{}
			for i, n := range order {
				pos[n.ID] = i
			}
			best := ""
			for _, e := range p.Edges {
				to, from := p.NodeByID(strings.SplitN(e.To, ".", 2)[0]), strings.SplitN(e.From, ".", 2)[0]
				if to != nil && to.Type == engine.TypeOutput && (best == "" || pos[from] > pos[best]) {
					best = from
				}
			}
			if best != "" {
				s = []string{best}
			}
		}
		if len(s) == 0 {
			return 2, errors.New(i18n.T("cli.err.need_node"))
		}
		*node = s[len(s)-1]
	}
	if p.NodeByID(*node) == nil {
		return 2, fmt.Errorf(i18n.T("cli.err.no_node"), *node)
	}
	mode := engine.ModeSample
	if *full {
		mode = engine.ModeFull
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	failed := 0
	results := map[int]engine.SweepRun{}
	nextOut := 0
	sopt := engine.Options{Mode: mode, Parallel: *jobs}
	if *useCache {
		if sopt.Cache, err = diskBackedCache(); err != nil {
			return 1, err
		}
	}
	engine.Sweep(ctx, p, *varName, vals, sopt, func(i int, run engine.SweepRun) {
		// Gli esiti possono arrivare in disordine: si stampano nell'ordine dei valori.
		results[i] = run
		for {
			r, ok := results[nextOut]
			if !ok {
				return
			}
			delete(results, nextOut)
			nextOut++
			printSweep(*varName, *node, r, &failed)
		}
	})
	if failed > 0 {
		return 1, fmt.Errorf(i18n.T("cli.err.runs_failed"), failed)
	}
	return 0, nil
}

func printSweep(varName, node string, run engine.SweepRun, failed *int) {
	r := run.Results[node]
	fmt.Printf("=== %s=%s · %s", varName, run.Value, engine.StatusWord(r.Status))
	if r.Out != nil {
		fmt.Printf(i18n.T("cli.sweep.lines"), r.Out.Lines)
	}
	if r.Message != "" {
		fmt.Printf(" · %s", r.Message)
	}
	fmt.Println()
	if r.Out != nil && r.Out.Text != "" {
		fmt.Print(r.Out.Text)
		if !strings.HasSuffix(r.Out.Text, "\n") {
			fmt.Println()
		}
	}
	if r.Status != engine.StOK {
		*failed++
	}
}

func cmdWatch(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	dir := fs.String("dir", "", i18n.T("cli.flag.dir"))
	pattern := fs.String("pattern", "*", i18n.T("cli.flag.pattern"))
	interval := fs.Duration("interval", 10*time.Second, i18n.T("cli.flag.interval"))
	inputNew := fs.Bool("input-new", false, i18n.T("cli.flag.input_new"))
	var mail mailFlags
	mail.register(fs)
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || *dir == "" {
		return errors.New(i18n.T("cli.err.watch_usage"))
	}
	if *interval < time.Second {
		*interval = time.Second
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	w := engine.NewWatcher(*dir, *pattern)
	fmt.Fprintf(os.Stderr, i18n.T("cli.watch.start"), credits, *dir, *pattern, *interval)
	tick := time.NewTicker(*interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		for _, f := range w.Poll() {
			p, err := engine.Load(pos[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "pipenode:", err)
				continue
			}
			if *inputNew {
				order, err := p.Validate()
				if err != nil {
					fmt.Fprintln(os.Stderr, "pipenode:", err)
					continue
				}
				for _, n := range order {
					if n.Type == engine.TypeInput {
						n.Source, n.Path = "file", f
						break
					}
				}
			}
			start := time.Now()
			outs, err := engine.Run(ctx, p, engine.Options{Mode: engine.ModeFull, RunEffects: true}, nil)
			if outs != nil {
				abs, _ := filepath.Abs(pos[0])
				engine.Record(p, abs, engine.ModeFull, version, start, outs, err)
			}
			sum := engine.Summarize(p, pos[0], engine.ModeFull, start, outs, err)
			st := "ok"
			if !sum.OK() {
				st = fmt.Sprintf(i18n.T("eng.notify.errors"), sum.Failed)
			}
			fmt.Fprintf(os.Stderr, "%s  %s → %s (%s)\n", time.Now().Format("15:04:05"), filepath.Base(f), st, sum.Duration.Round(time.Millisecond))
			if cfg := mail.config(); len(cfg.To) > 0 {
				if merr := engine.SendMail(cfg, sum); merr != nil {
					fmt.Fprintln(os.Stderr, i18n.T("cli.run.notify_failed"), merr)
				}
			}
		}
	}
}

func cmdSchedule(args []string) error {
	fs := flag.NewFlagSet("schedule", flag.ExitOnError)
	every := fs.String("every", "daily", i18n.T("cli.flag.every"))
	name := fs.String("name", "", i18n.T("cli.flag.unit"))
	install := fs.Bool("install", false, i18n.T("cli.flag.install"))
	var mail mailFlags
	mail.register(fs)
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	p, err := loadArg(pos)
	if err != nil {
		return err
	}
	abs, _ := filepath.Abs(pos[0])
	exe, _ := os.Executable()
	unit := *name
	if unit == "" {
		unit = "pipenode-" + strings.TrimSuffix(strings.TrimSuffix(filepath.Base(abs), ".yaml"), ".pipe")
	}
	title := p.Name
	if title == "" {
		title = filepath.Base(abs)
	}
	svc, tmr, cron, err := engine.ScheduleUnits(exe, abs, title, *every, mail.args())
	if err != nil {
		return err
	}
	if !*install {
		fmt.Printf(i18n.T("cli.schedule.out"), unit, svc, unit, tmr, cron)
		return nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cfg, "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, unit+".service"), []byte(svc), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, unit+".timer"), []byte(tmr), 0o644); err != nil {
		return err
	}
	fmt.Printf(i18n.T("cli.schedule.installed"), dir, unit)
	return nil
}

func cmdHistory(args []string) (int, error) {
	fs := flag.NewFlagSet("history", flag.ExitOnError)
	show := fs.String("show", "", i18n.T("cli.flag.show"))
	verify := fs.String("verify", "", i18n.T("cli.flag.verify"))
	crate := fs.String("crate", "", i18n.T("cli.flag.crate"))
	provID := fs.String("prov", "", i18n.T("cli.flag.prov"))
	reportID := fs.String("report", "", i18n.T("cli.flag.report_id"))
	out := fs.String("o", "", i18n.T("cli.flag.out"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	p, err := loadArg(pos)
	if err != nil {
		return 2, err
	}
	runs, err := engine.ListRuns(p.Dir)
	if err != nil {
		return 1, err
	}
	find := func(id string) *engine.RunRecord {
		for _, r := range runs {
			if r.ID == id || strings.HasPrefix(r.ID, id) {
				return r
			}
		}
		return nil
	}
	switch {
	case *reportID != "":
		r := find(*reportID)
		if r == nil {
			return 1, fmt.Errorf(i18n.T("cli.err.no_run"), *reportID)
		}
		dest := *out
		if dest == "" {
			dest = "run-" + r.ID + "-report.html"
		}
		if err := engine.WriteRunReport(r, dest); err != nil {
			return 1, err
		}
		fmt.Println(i18n.T("cli.history.report_written"), dest)
		return 0, nil
	case *crate != "":
		r := find(*crate)
		if r == nil {
			return 1, fmt.Errorf(i18n.T("cli.err.no_run"), *crate)
		}
		dest := *out
		if dest == "" {
			dest = "run-" + r.ID + "-crate.zip"
		}
		if err := engine.ExportCrate(r, dest); err != nil {
			return 1, err
		}
		fmt.Println(i18n.T("cli.history.crate_written"), dest)
		return 0, nil
	case *provID != "":
		r := find(*provID)
		if r == nil {
			return 1, fmt.Errorf(i18n.T("cli.err.no_run"), *provID)
		}
		b, err := engine.ExportPROV(r)
		if err != nil {
			return 1, err
		}
		if *out == "" || *out == "-" {
			os.Stdout.Write(append(b, '\n'))
			return 0, nil
		}
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			return 1, err
		}
		fmt.Println(i18n.T("cli.history.prov_written"), *out)
		return 0, nil
	case *verify != "":
		r := find(*verify)
		if r == nil {
			return 1, fmt.Errorf(i18n.T("cli.err.no_run"), *verify)
		}
		if bad := r.Verify(); len(bad) > 0 {
			for _, b := range bad {
				fmt.Println("- " + b)
			}
			return 1, fmt.Errorf(i18n.T("cli.err.mismatch"), len(bad))
		}
		fmt.Println(i18n.T("cli.history.ok"))
		return 0, nil
	case *show != "":
		r := find(*show)
		if r == nil {
			return 1, fmt.Errorf(i18n.T("cli.err.no_run"), *show)
		}
		fmt.Printf("Run %s · %s · %s@%s · %s · PipeNode Studio %s\n", r.ID, r.Mode, r.User, r.Host, r.OS, r.PipeNode)
		fmt.Printf(i18n.T("cli.history.header2"), r.Start.Format("2006-01-02 15:04:05"), r.End.Sub(r.Start).Round(time.Millisecond), r.FileSHA256[:16])
		for k, v := range r.Vars {
			fmt.Printf("  var %s = %s\n", k, v)
		}
		for _, n := range r.Nodes {
			line := fmt.Sprintf("%-10s %-24s %8.1f ms", engine.StatusWord(n.Status), n.Name, n.Ms)
			if d, ok := n.Outputs["out"]; ok {
				line += fmt.Sprintf("  out %s… %d B", d.SHA256[:12], d.Size)
			}
			if n.Version != "" {
				line += "  [" + n.Version + "]"
			}
			if n.Where != "" {
				line += "  (" + n.Where + ")"
			}
			fmt.Println(line)
		}
		fmt.Print("\n" + engine.FormatProfile(r.Profile(), 40))
		return 0, nil
	}
	if len(runs) == 0 {
		fmt.Println(i18n.T("cli.history.none"))
		return 0, nil
	}
	for _, r := range runs {
		st := "ok"
		if !r.OK {
			st = i18n.T("cli.history.errors")
		}
		fmt.Printf("%s  %s  %-6s  %s@%s  %s\n", r.ID, r.Start.Format("2006-01-02 15:04"), st, r.User, r.Host, r.End.Sub(r.Start).Round(time.Millisecond))
	}
	return 0, nil
}

// diskBackedCache restituisce una cache in memoria collegata a quella su disco.
func diskBackedCache() (*engine.Cache, error) {
	var dc *engine.DiskCache
	if shared := engine.SharedCacheDir(); shared != "" {
		// cache condivisa tra gli utenti (PNS_SHARED_CACHE)
		var err error
		if dc, err = engine.OpenSharedDiskCache(shared, 0, 0); err != nil {
			return nil, err
		}
	} else {
		dir, err := engine.DefaultDiskCacheDir()
		if err != nil {
			return nil, err
		}
		if dc, err = engine.OpenDiskCache(dir, 0, 0); err != nil {
			return nil, err
		}
	}
	c := engine.NewCache(256 << 20)
	c.SetDisk(dc)
	return c, nil
}

func cmdCache(args []string) error {
	fs := flag.NewFlagSet("cache", flag.ExitOnError)
	clear := fs.Bool("clear", false, i18n.T("cli.flag.clear"))
	prune := fs.Bool("prune", false, i18n.T("cli.flag.prune"))
	fs.Usage = usage
	if _, err := parse(fs, args); err != nil {
		return err
	}
	c, err := diskBackedCache()
	if err != nil {
		return err
	}
	dc := c.Disk()
	switch {
	case *clear:
		if err := dc.Clear(); err != nil {
			return err
		}
		fmt.Println(i18n.T("cli.cache.cleared"), dc.Dir())
		return nil
	case *prune:
		fmt.Printf(i18n.T("cli.cache.pruned"), dc.Prune())
	}
	b, n := dc.Stats()
	fmt.Printf(i18n.T("cli.cache.stats"), dc.Dir(), n, float64(b)/(1<<20))
	return nil
}

// cmdLock fissa ambienti conda (lockfile) e immagini dei container (digest).
func cmdLock(args []string) (int, error) {
	fs := flag.NewFlagSet("lock", flag.ExitOnError)
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	p, err := loadArg(pos)
	if err != nil {
		return 2, err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	res := engine.LockPipeline(ctx, p, func(msg string) { fmt.Fprintln(os.Stderr, msg) })
	for _, l := range res.Lockfiles {
		fmt.Println(i18n.T("cli.lock.written"), l)
	}
	if len(res.Pinned) > 0 {
		for id, ref := range res.Pinned {
			fmt.Printf("%s: %s\n", id, ref)
		}
		if err := p.Save(pos[0]); err != nil {
			return 1, err
		}
		fmt.Println(i18n.T("cli.lock.saved"), pos[0])
	}
	if len(res.Lockfiles) == 0 && len(res.Pinned) == 0 && len(res.Errors) == 0 {
		fmt.Println(i18n.T("cli.lock.nothing"))
	}
	for _, e := range res.Errors {
		fmt.Fprintln(os.Stderr, "- "+e)
	}
	if len(res.Errors) > 0 {
		return 1, fmt.Errorf(i18n.T("cli.err.lock_failed"), len(res.Errors))
	}
	return 0, nil
}

// cmdCheckpoint mostra o cancella i risultati salvati per riprendere un run.
func cmdCheckpoint(args []string) error {
	fs := flag.NewFlagSet("checkpoint", flag.ExitOnError)
	clear := fs.Bool("clear", false, i18n.T("cli.flag.ckpt_clear"))
	fs.Usage = usage
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New(i18n.T("cli.err.need_file"))
	}
	c, err := engine.OpenCheckpoint(pos[0])
	if err != nil {
		return err
	}
	if *clear {
		if err := c.Clear(); err != nil {
			return err
		}
		fmt.Println(i18n.T("cli.ckpt.cleared"))
		return nil
	}
	nodes, last := c.Info()
	if nodes == 0 {
		fmt.Println(i18n.T("cli.ckpt.none"))
		return nil
	}
	fmt.Printf(i18n.T("cli.ckpt.info"), nodes, last.Format("2006-01-02 15:04:05"), c.Dir())
	return nil
}

// cmdManual stampa il manuale d'uso (Markdown) nella lingua attiva o in --lang.
func cmdManual(args []string) error {
	fs := flag.NewFlagSet("manual", flag.ExitOnError)
	lang := fs.String("lang", "", "it | en")
	fs.Usage = usage
	if _, err := parse(fs, args); err != nil {
		return err
	}
	fmt.Print(docs.Manual(i18n.Normalize(*lang)))
	return nil
}
