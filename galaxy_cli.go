// PipeNode Studio — Guido Cauli
//
// Comandi per Galaxy: export (formato galaxy), server e chiavi API.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// galaxyTools legge i tool del server; offline usa l'elenco di usegalaxy.it.
func galaxyTools(u string, offline bool) (*engine.GalaxyToolIndex, error) {
	u, err := engine.NormalizeGalaxyURL(u)
	if err != nil {
		return nil, err
	}
	if offline {
		idx := engine.DefaultGalaxyTools()
		idx.URL = u
		return idx, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	idx, err := engine.FetchGalaxyTools(ctx, u, false)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, i18n.T("cli.galaxy.offline_hint"))
	}
	return idx, nil
}

func exportGalaxy(p *engine.Pipeline, out, u string, wrappers, offline, push bool) error {
	idx, err := galaxyTools(u, offline)
	if err != nil {
		return err
	}
	ex, err := engine.ExportGalaxy(p, engine.GalaxyOptions{Tools: idx, Wrappers: wrappers})
	if err != nil {
		return err
	}
	switch {
	case out != "":
		files, err := engine.WriteGalaxy(ex, out)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, i18n.T("cli.export.written_galaxy"), out, len(files))
	case !push:
		os.Stdout.Write(ex.Workflow)
	}
	fmt.Fprint(os.Stderr, ex.Report())
	if !push {
		if !ex.OK {
			return errors.New(i18n.T("cli.galaxy.incomplete"))
		}
		return nil
	}
	if !ex.OK {
		return errors.New(i18n.T("cli.galaxy.no_push_incomplete"))
	}
	if len(ex.Wrappers) > 0 {
		fmt.Fprintln(os.Stderr, i18n.T("cli.galaxy.wrappers_first"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := engine.PushGalaxy(ctx, idx.URL, engine.GalaxyKey(idx.URL), ex.Workflow)
	if err != nil {
		return err
	}
	fmt.Println(i18n.T("cli.galaxy.pushed", res.URL))
	return nil
}

// cmdGalaxy: pipenode galaxy servers | add URL [nome] | remove URL | key URL | tools URL
func cmdGalaxy(args []string) error {
	if len(args) == 0 {
		args = []string{"servers"}
	}
	if galaxyWFCommands[args[0]] {
		return cmdGalaxyWorkflow(args[0], args[1:])
	}
	fs := flag.NewFlagSet("galaxy", flag.ExitOnError)
	fs.Usage = usage
	pos, err := parse(fs, args[1:])
	if err != nil {
		return err
	}
	arg := func(i int) string {
		if i < len(pos) {
			return pos[i]
		}
		return ""
	}
	switch args[0] {
	case "servers":
		for _, s := range engine.GalaxyServers() {
			key := i18n.T("cli.galaxy.key_none")
			if engine.GalaxyKey(s.URL) != "" {
				key = i18n.T("cli.galaxy.key_set")
			}
			fmt.Printf("%-24s %-40s %s\n", s.Name, s.URL, key)
		}
		return nil
	case "add":
		if arg(0) == "" {
			return errors.New(i18n.T("cli.galaxy.need_url"))
		}
		list := append(engine.GalaxyServers(), engine.GalaxyServer{URL: arg(0), Name: strings.Join(pos[1:], " ")})
		return engine.SaveGalaxyServers(list)
	case "remove":
		u, err := engine.NormalizeGalaxyURL(arg(0))
		if err != nil || arg(0) == "" {
			return errors.New(i18n.T("cli.galaxy.need_url"))
		}
		if u == engine.DefaultGalaxyURL {
			return errors.New(i18n.T("cli.galaxy.default_fixed"))
		}
		var list []engine.GalaxyServer
		for _, s := range engine.GalaxyServers() {
			if s.URL != u {
				list = append(list, s)
			}
		}
		return engine.SaveGalaxyServers(list)
	case "key":
		u, err := engine.NormalizeGalaxyURL(arg(0))
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, i18n.T("cli.galaxy.key_prompt"), u)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if err := engine.SetGalaxyKey(u, line); err != nil {
			return err
		}
		return nil
	case "tools":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		idx, err := engine.FetchGalaxyTools(ctx, arg(0), true)
		if err != nil {
			return err
		}
		fmt.Printf(i18n.T("cli.galaxy.tools"), idx.URL, idx.Version, len(idx.Tools))
		for _, k := range engine.GalaxyExportTools() {
			t, ok := idx.Tools[k]
			st := t.ID
			if !ok {
				st = i18n.T("cli.galaxy.missing")
			}
			fmt.Printf("  %-24s %s\n", k, st)
		}
		return nil
	}
	usage()
	return errors.New(i18n.T("cli.galaxy.usage"))
}
