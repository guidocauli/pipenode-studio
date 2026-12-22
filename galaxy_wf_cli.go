// PipeNode Studio — Guido Cauli
//
// pipenode galaxy inspect | check | fetch | node | run | history: workflow
// Galaxy importati (.ga, gxformat2) ed eseguiti su un server o con Planemo.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
	"gopkg.in/yaml.v3"
)

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

var galaxyWFCommands = map[string]bool{"inspect": true, "check": true, "fetch": true, "node": true, "run": true, "history": true}

func cmdGalaxyWorkflow(sub string, args []string) error {
	fs := flag.NewFlagSet("galaxy "+sub, flag.ExitOnError)
	fs.Usage = usage
	server := fs.String("server", "", i18n.T("cli.flag.gx_server"))
	planemo := fs.Bool("planemo", false, i18n.T("cli.flag.gx_planemo"))
	out := fs.String("o", "", i18n.T("cli.flag.gx_out"))
	history := fs.String("history", "", i18n.T("cli.flag.gx_history"))
	var inputs, params, formats multiFlag
	fs.Var(&inputs, "input", i18n.T("cli.flag.gx_input"))
	fs.Var(&params, "param", i18n.T("cli.flag.gx_param"))
	fs.Var(&formats, "format", i18n.T("cli.flag.gx_format"))
	testCase := fs.Int("test", 0, i18n.T("cli.flag.gx_test"))
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 {
		return errors.New(i18n.T("cli.err.gx_workflow"))
	}
	ctx := context.Background()
	cwd, _ := os.Getwd()
	switch sub {
	case "fetch":
		dir := *out
		if dir == "" {
			dir = cwd
		}
		path, w, err := engine.FetchGalaxyWorkflow(ctx, pos[0], dir)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s: %s\n", w.Name, path)
		fmt.Println(path)
		return nil
	case "history":
		if len(pos) != 2 {
			return errors.New(i18n.T("cli.err.gx_history"))
		}
		p, err := engine.Load(pos[0])
		if err != nil {
			return err
		}
		for _, e := range engine.GxHistory(p, pos[1]) {
			st := "OK"
			if !e.OK {
				st = i18n.T("cli.nf.failed")
			}
			fmt.Printf("%s  %-6s %s  %s  %s\n", e.Start.Format("2006-01-02 15:04:05"), st, e.Pipeline, e.Profile, e.Error)
		}
		return nil
	}
	w, err := engine.LoadGalaxyWorkflow(pos[0], cwd)
	if err != nil {
		return err
	}
	switch sub {
	case "inspect":
		fmt.Printf("%s\n", w.Name)
		if w.Annotation != "" {
			fmt.Printf("  %s\n", w.Annotation)
		}
		fmt.Println(i18n.T("cli.gx.inputs"))
		for _, in := range w.Inputs {
			typ := in.Kind
			switch in.Kind {
			case engine.GxInCollection:
				typ += " (" + in.CollectionType + ")"
			case engine.GxInParameter:
				typ += " (" + in.ParamType + ")"
			}
			opt := ""
			if in.Optional {
				opt = " " + i18n.T("cli.gx.optional")
			}
			formats := strings.Join(in.Formats, ",")
			if formats == "" && len(in.Described) > 0 {
				formats = strings.Join(in.Described, ",") + " " + i18n.T("cli.gx.described")
			} else if formats == "" && len(in.Inferred) > 0 {
				formats = strings.Join(in.Inferred, ",") + " " + i18n.T("cli.gx.inferred")
			}
			if in.Kind == engine.GxInParameter {
				formats = in.Default
				if r := engine.GxRange(in); r != "" {
					formats = strings.TrimSpace(formats + " " + r)
				}
			}
			fmt.Printf("  %-28s %-26s %s%s\n", in.Label, typ, formats, opt)
			if in.Annotation != "" {
				fmt.Printf("  %-28s %s\n", "", in.Annotation)
			}
		}
		fmt.Println(i18n.T("cli.gx.steps", len(w.Steps)))
		for _, s := range w.Steps {
			sub := ""
			if s.Sub != "" {
				sub = s.Sub + " › "
			}
			fmt.Printf("  %s#%-3d %s %s\n", sub, s.Index, s.ToolID, s.ToolVersion)
		}
		if len(w.Outputs) > 0 {
			fmt.Println(i18n.T("cli.gx.outputs"), strings.Join(w.Outputs, ", "))
		}
		return nil
	case "check":
		n := &engine.Node{Type: engine.TypeGalaxy, GxParams: map[string]string{}}
		if *planemo {
			n.GxEngine = "planemo"
		}
		for _, kv := range params {
			k, v, _ := strings.Cut(kv, "=")
			n.GxParams[k] = v
		}
		c := engine.CheckGalaxyWorkflow(ctx, w, n, *server, nil)
		fmt.Print(c.Text())
		if c.Verdict == engine.GxBlocked {
			return errors.New(c.Summary())
		}
		return nil
	case "node":
		n := engine.NewGalaxyNode(pos[0], w, *server)
		if *planemo {
			n.GxEngine = "planemo"
		}
		b, err := yaml.Marshal([]*engine.Node{n})
		if err != nil {
			return err
		}
		os.Stdout.Write(b)
		return nil
	case "run":
		abs, _ := filepath.Abs(pos[0])
		p := &engine.Pipeline{Dir: cwd}
		n := engine.NewGalaxyNode(abs, w, *server)
		n.GxServer, n.GxHistory = *server, *history
		if *planemo {
			n.GxEngine = "planemo"
		}
		bind := func(idx int, x *engine.Node) {
			id := fmt.Sprintf("in_%d", idx)
			for p.NodeByID(id) != nil {
				id += "x"
			}
			x.ID, x.Type = id, engine.TypeInput
			p.Nodes = append(p.Nodes, x)
			p.Edges = append(p.Edges, engine.Edge{From: id + ".out", To: n.ID + "." + engine.GxPort(idx)})
		}
		bound := map[string]bool{}
		if *testCase > 0 {
			tf := engine.FindGxTests(abs)
			if tf == "" {
				return errors.New(i18n.T("cli.err.gx_no_tests"))
			}
			tests, err := engine.LoadGxTests(tf)
			if err != nil {
				return err
			}
			if *testCase > len(tests) {
				return fmt.Errorf(i18n.T("cli.err.gx_test_n"), *testCase, len(tests))
			}
			plan := engine.PlanGxTest(tests[*testCase-1], w, filepath.Dir(tf), cwd)
			for _, wn := range plan.Warnings {
				fmt.Fprintln(os.Stderr, "⚠ "+wn)
			}
			for _, in := range plan.Inputs {
				for i, l := range n.GxInputs {
					if l != in.Label {
						continue
					}
					x := &engine.Node{Source: engine.SourceText, Text: in.Text}
					if in.Path != "" {
						x = &engine.Node{Source: engine.SourceFile, Path: in.Path}
					}
					bind(i, x)
					bound[l] = true
					if in.Format != "" {
						if n.GxFormats == nil {
							n.GxFormats = map[string]string{}
						}
						n.GxFormats[l] = in.Format
					}
				}
			}
			for k, v := range plan.Params {
				if n.GxParams == nil {
					n.GxParams = map[string]string{}
				}
				n.GxParams[k] = v
			}
		}
		for _, kv := range params {
			k, v, _ := strings.Cut(kv, "=")
			if n.GxParams == nil {
				n.GxParams = map[string]string{}
			}
			n.GxParams[k] = v
		}
		for _, kv := range formats {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || w.Input(k) == nil {
				return fmt.Errorf(i18n.T("cli.err.gx_input"), kv)
			}
			if n.GxFormats == nil {
				n.GxFormats = map[string]string{}
			}
			n.GxFormats[k] = v
		}
		for _, kv := range inputs {
			k, v, ok := strings.Cut(kv, "=")
			idx := -1
			for i, l := range n.GxInputs {
				if l == k {
					idx = i
				}
			}
			if !ok || idx < 0 {
				return fmt.Errorf(i18n.T("cli.err.gx_input"), kv)
			}
			if bound[k] {
				// --input sostituisce l'ingresso del caso di test
				var keep []engine.Edge
				for _, e := range p.Edges {
					if e.To != n.ID+"."+engine.GxPort(idx) {
						keep = append(keep, e)
						continue
					}
					from := strings.TrimSuffix(e.From, ".out")
					var nodes []*engine.Node
					for _, x := range p.Nodes {
						if x.ID != from {
							nodes = append(nodes, x)
						}
					}
					p.Nodes = nodes
				}
				p.Edges = keep
			}
			// URL e glob: Galaxy scarica gli URL; i glob diventano elenchi
			glob := !strings.Contains(v, "://") && strings.ContainsAny(filepath.Base(v), "*?[")
			if glob && !filepath.IsAbs(v) {
				v = filepath.Join(cwd, v)
			}
			if glob && w.Input(k).Kind == engine.GxInData {
				// un dataset: il glob deve indicare un solo file
				m, _ := filepath.Glob(v)
				if len(m) != 1 {
					return fmt.Errorf(i18n.T("cli.err.gx_glob_one"), kv, len(m))
				}
				v, glob = m[0], false
			}
			if strings.Contains(v, "://") || glob {
				bind(idx, &engine.Node{Source: engine.SourceText, Text: v + "\n"})
				continue
			}
			path := v
			if !filepath.IsAbs(path) {
				path = filepath.Join(cwd, path)
			}
			bind(idx, &engine.Node{Source: engine.SourceFile, Path: path})
		}
		p.Nodes = append(p.Nodes, n)
		outs, err := engine.Run(ctx, p, engine.Options{Mode: engine.ModeFull, RunEffects: true}, func(r engine.Result) {
			if r.Node == n.ID && r.Status == engine.StRunning && r.Message != "" {
				fmt.Fprintln(os.Stderr, r.Message)
			}
		})
		if err != nil {
			return err
		}
		oc := outs[n.ID]
		if oc == nil {
			return errors.New(i18n.T("cli.err.gx_run"))
		}
		fmt.Fprintln(os.Stderr, oc.Result.Message)
		for _, k := range []string{engine.ReportGxInvocation, engine.ReportGxHistory} {
			if v := oc.Result.Reports[k]; v != "" {
				fmt.Fprintln(os.Stderr, v)
			}
		}
		if oc.Result.Status != engine.StOK {
			return errors.New(i18n.T("cli.err.gx_run"))
		}
		files := strings.Fields(string(oc.Outputs["out"].Data))
		if *out != "" {
			src := oc.Result.Reports[engine.ReportOutdir]
			for i, f := range files {
				rel, _ := filepath.Rel(src, f)
				dest := filepath.Join(*out, rel)
				if err := copyFile(f, dest); err != nil {
					return err
				}
				files[i] = dest
			}
		}
		for _, f := range files {
			fmt.Println(f)
		}
		return nil
	}
	return fmt.Errorf(i18n.T("cli.err.gx_sub"), sub)
}

func copyFile(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}
