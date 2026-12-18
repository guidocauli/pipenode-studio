// PipeNode Studio — Guido Cauli
//
// pipenode nfcore: catalogo di nf-co.re, parametri di una pipeline, copia
// per l'esecuzione offline e nodo nf-core pronto da aggiungere a una pipeline.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
	"gopkg.in/yaml.v3"
)

func cmdNfCore(args []string) (int, error) {
	if len(args) == 0 {
		args = []string{"search"}
	}
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("nfcore "+sub, flag.ExitOnError)
	fs.Usage = usage
	rev := fs.String("r", "", i18n.T("cli.flag.nf_rev"))
	containers := fs.String("containers", "none", i18n.T("cli.flag.nf_containers"))
	refresh := fs.Bool("refresh", false, i18n.T("cli.flag.nf_refresh"))
	all := fs.Bool("all", false, i18n.T("cli.flag.nf_all"))
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	ctx := context.Background()
	cwd, _ := os.Getwd()
	switch sub {
	case "search", "list":
		c, err := engine.NfCatalog(ctx, *refresh)
		if err != nil {
			return 1, err
		}
		for _, e := range engine.SearchNfCatalog(c, strings.Join(pos, " "), *all) {
			rel := e.Latest()
			if rel == "" {
				rel = "-"
			}
			fmt.Printf("%-22s %-9s %s\n", e.Name, rel, e.Description)
		}
		return 0, nil
	case "params":
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.err.nf_pipeline"))
		}
		ref, err := engine.ParseNfRef(pos[0], cwd)
		if err != nil {
			return 2, err
		}
		s, err := engine.NfSchemaFor(ctx, ref, *rev, true)
		if err != nil {
			return 1, err
		}
		group := "\x00"
		for _, p := range s.Params {
			if p.Hidden && !*all {
				continue
			}
			if p.Group != group {
				group = p.Group
				fmt.Printf("\n[%s]\n", group)
			}
			req := ""
			if p.Required {
				req = " *"
			}
			typ := p.Type
			if p.Format != "" {
				typ += " (" + p.Format + ")"
			}
			fmt.Printf("  --%-28s %-22s %s%s\n", p.Name, typ, p.Description, req)
			if p.Default != "" {
				fmt.Printf("    %-28s %s: %s\n", "", i18n.T("cli.nf.default"), p.Default)
			}
			if len(p.Enum) > 0 {
				fmt.Printf("    %-28s %s\n", "", strings.Join(p.Enum, " | "))
			}
		}
		return 0, nil
	case "download":
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.err.nf_pipeline"))
		}
		ref, err := engine.ParseNfRef(pos[0], cwd)
		if err != nil {
			return 2, err
		}
		r := *rev
		if r == "" && ref.IsNfCore() {
			if c, err := engine.NfCatalog(ctx, false); err == nil {
				for _, e := range c {
					if "nf-core/"+e.Name == ref.Repo {
						r = e.Latest()
					}
				}
			}
		}
		dir, err := engine.DownloadNfPipeline(ctx, ref, r, *containers, os.Stderr)
		if err != nil {
			return 1, err
		}
		fmt.Println(dir)
		return 0, nil
	case "node":
		// nodo YAML da incollare in una pipeline, con i parametri obbligatori
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.err.nf_pipeline"))
		}
		ref, err := engine.ParseNfRef(pos[0], cwd)
		if err != nil {
			return 2, err
		}
		n := &engine.Node{ID: engine.NfNodeID(ref), Type: engine.TypeNfCore, NfPipeline: pos[0], NfRevision: *rev}
		if s, err := engine.NfSchemaFor(ctx, ref, *rev, true); err == nil {
			for _, p := range s.Params {
				if p.Required && p.Name != "input" && p.Name != "outdir" {
					if n.NfParams == nil {
						n.NfParams = map[string]string{}
					}
					n.NfParams[p.Name] = p.Default
				}
			}
		}
		b, err := yaml.Marshal([]*engine.Node{n})
		if err != nil {
			return 1, err
		}
		os.Stdout.Write(b)
		return 0, nil
	case "history":
		if len(pos) != 2 {
			return 2, errors.New(i18n.T("cli.err.nf_history"))
		}
		p, err := engine.Load(pos[0])
		if err != nil {
			return 2, err
		}
		h := engine.NfHistory(p, pos[1])
		sort.SliceStable(h, func(i, j int) bool { return h[i].Start.After(h[j].Start) })
		for _, e := range h {
			st := "OK"
			if !e.OK {
				st = i18n.T("cli.nf.failed")
			}
			fmt.Printf("%s  %-6s %s %s  %d/%d/%d  %s\n", e.Start.Format("2006-01-02 15:04:05"), st, e.Pipeline, e.Revision,
				e.Processes, e.Cached, e.Failed, e.Outdir)
		}
		return 0, nil
	}
	return 2, fmt.Errorf(i18n.T("cli.err.nf_sub"), sub)
}
