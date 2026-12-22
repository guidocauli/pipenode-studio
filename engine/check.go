// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"github.com/guidocauli/pipenode-studio/i18n"
	"time"

	"fmt"
	"os"
	"os/exec"
)

// Check verifica struttura, programmi, interpreti e file di input.
func Check(p *Pipeline) []string { return checkAt(p, 0) }

func checkAt(p *Pipeline, depth int) []string {
	var probs []string
	if _, err := p.Validate(); err != nil {
		return []string{err.Error()}
	}
	r := &Runner{p: p, vars: map[string]string{}, opt: Options{depth: depth}}
	for _, v := range p.Vars {
		r.vars[v.Name] = v.Value
	}
	probs = append(probs, p.ParamProblems()...)
	if depth == 0 && p.Settings != nil && p.Settings.Cluster != "" {
		probs = append(probs, checkCluster(r)...)
	}
	if depth == 0 && p.Settings != nil && p.Settings.Executor == ExecNextflow {
		bin := os.Getenv("PNS_NEXTFLOW")
		if bin == "" {
			bin = "nextflow"
		}
		if _, err := exec.LookPath(bin); err != nil {
			probs = append(probs, i18n.T("eng.nf.not_found"))
		}
	}
	for _, n := range p.Nodes {
		probs = append(probs, checkRunAs(r, n)...)
	}
	for _, n := range p.Nodes {
		switch n.Type {
		case TypeInput:
			switch n.Source {
			case SourceText:
			case SourceCommand:
				if n.Host != "" || n.Container != "" {
					probs = append(probs, checkTarget(n)...)
				} else if _, err := r.lookProgram(n.Program); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			default:
				path := r.resolvePath(r.subst(n.Path, nil))
				if _, err := os.Stat(path); err != nil {
					probs = append(probs, fmt.Sprintf(i18n.T("eng.check.input_missing"), n.Name(), path))
				}
			}
		case TypeGalaxy:
			w, err := LoadGalaxyWorkflow(r.subst(n.GxWorkflow, nil), r.p.Dir)
			if err != nil {
				probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				continue
			}
			connected := map[string]bool{}
			for i, l := range n.GxInputs {
				port := "in"
				if i > 0 {
					port = fmt.Sprintf("in%d", i+1)
				}
				for _, e := range r.p.Edges {
					if e.To == n.ID+"."+port {
						connected[l] = true
					}
				}
			}
			if SyncGalaxyNode(&Node{GxInputs: append([]string(nil), n.GxInputs...)}, w) {
				probs = append(probs, fmt.Sprintf("%s: %s", n.Name(), i18n.T("eng.gx.inputs_changed")))
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			c := CheckGalaxyWorkflow(ctx, w, n, r.subst(n.GxServer, nil), connected)
			cancel()
			c.Issues = append(c.Issues, GxInputProblems(w, n, GxSources(r.p, n, w))...)
			for _, is := range c.Issues {
				if is.Level == GxIssueErr {
					if is.Step != "" {
						probs = append(probs, fmt.Sprintf("%s: %s: %s", n.Name(), is.Step, is.Msg))
					} else {
						probs = append(probs, fmt.Sprintf("%s: %s", n.Name(), is.Msg))
					}
				}
			}
		case TypeNfCore:
			if _, err := nextflowBin(); err != nil {
				probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
			}
			ref, err := ParseNfRef(r.subst(n.NfPipeline, nil), r.p.Dir)
			if err != nil {
				probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
			} else if n.NfOffline && ref.Local == "" {
				if _, _, err := ref.OfflineMain(r.subst(n.NfRevision, nil)); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			}
		case TypeCommand:
			if n.Conda != "" {
				probs = append(probs, checkConda(r, n)...)
				continue
			}
			if n.Host != "" || n.Container != "" {
				probs = append(probs, checkTarget(n)...)
				continue
			}
			if _, err := r.lookProgram(n.Program); err != nil {
				probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
			}
		case TypeScript:
			if n.Conda != "" {
				probs = append(probs, checkConda(r, n)...)
				continue
			}
			if n.Host != "" || n.Container != "" {
				probs = append(probs, checkTarget(n)...)
				continue
			}
			if _, err := ResolveInterpreter(n); err != nil {
				probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
			}
		case TypeForEach, TypeRepeat:
			if n.Type == TypeForEach && n.Split == "files" && n.Glob == "" {
				probs = append(probs, fmt.Sprintf(i18n.T("eng.check.no_glob"), n.Name()))
			}
			if n.Type == TypeRepeat && n.Test == "command" {
				if _, err := r.lookProgram(n.TestProgram); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			}
			if n.Conda != "" && n.Body != "pipeline" {
				probs = append(probs, checkConda(r, n)...)
				continue
			}
			switch n.Body {
			case "script":
				if _, err := ResolveInterpreter(n); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			case "pipeline":
				probs = append(probs, r.checkSub(n)...)
			default:
				if _, err := r.lookProgram(n.Program); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			}
		case TypeSub:
			probs = append(probs, r.checkSub(n)...)
		case TypeCondition:
			if n.Test == "command" {
				if _, err := r.lookProgram(n.Program); err != nil {
					probs = append(probs, fmt.Sprintf("%s: %v", n.Name(), err))
				}
			}
		}
	}
	return probs
}

func (r *Runner) checkSub(n *Node) []string {
	if r.opt.depth >= maxDepth {
		return []string{fmt.Sprintf(i18n.T("eng.check.too_deep"), n.Name())}
	}
	path, err := r.subPath(n, nil)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", n.Name(), err)}
	}
	sub, err := Load(path)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", n.Name(), err)}
	}
	var out []string
	set := map[string]string{}
	for k, v := range n.SetVars {
		set[k] = r.subst(v, nil)
	}
	if err := sub.ApplySetVars(set, r.p.Dir); err != nil {
		return []string{fmt.Sprintf("%s: %v", n.Name(), err)}
	}
	for _, pr := range checkAt(sub, r.opt.depth+1) {
		out = append(out, fmt.Sprintf("%s → %s", n.Name(), pr))
	}
	return out
}

// checkTarget verifica i prerequisiti locali dei nodi remoti o in container
// (programmi e interpreti sul lato remoto non si possono controllare da qui).
func checkTarget(n *Node) []string {
	if n.Host != "" {
		ssh := SSHArgs(n)
		if _, err := exec.LookPath(ssh[0]); err != nil {
			return []string{fmt.Sprintf(i18n.T("eng.check.no_ssh"), n.Name(), ssh[0])}
		}
	}
	if n.Container != "" {
		if _, err := ContainerRuntime(n); err != nil {
			return []string{fmt.Sprintf("%s: %v", n.Name(), err)}
		}
	}
	return nil
}

// checkCluster verifica i comandi del gestore di code e la cartella dei job.
func checkCluster(r *Runner) []string {
	var probs []string
	kind := r.p.Settings.Cluster
	tools := ClusterTools(kind)
	if tools == nil {
		return []string{fmt.Sprintf(i18n.T("eng.cluster.unknown"), kind)}
	}
	for _, t := range tools {
		if _, err := exec.LookPath(t); err != nil {
			probs = append(probs, fmt.Sprintf(i18n.T("eng.check.cluster_tool"), kind, t))
		}
	}
	dir := r.clusterDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		probs = append(probs, fmt.Sprintf(i18n.T("eng.check.cluster_dir"), dir, err))
	} else if f, err := os.CreateTemp(dir, ".check-"); err != nil {
		probs = append(probs, fmt.Sprintf(i18n.T("eng.check.cluster_dir"), dir, err))
	} else {
		f.Close()
		os.Remove(f.Name())
	}
	return probs
}

// checkConda: il file dell'ambiente e micromamba/mamba/conda.
func checkConda(r *Runner, n *Node) []string {
	var probs []string
	env := r.resolvePath(r.subst(n.Conda, nil))
	if _, err := os.Stat(env); err != nil {
		probs = append(probs, fmt.Sprintf(i18n.T("eng.conda.missing_file"), n.Name(), env))
	}
	if _, err := CondaFrontend(); err != nil {
		probs = append(probs, n.Name()+": "+err.Error())
	}
	return probs
}

// checkRunAs: metodo di Esegui come del sistema attuale e suo programma.
func checkRunAs(r *Runner, n *Node) []string {
	e := r.runAs(n)
	if e == nil {
		return nil
	}
	sys := HostOS()
	if err := RunAsCheck(n, e, sys); err != nil {
		return []string{fmt.Sprintf("%s: %v", n.Name(), err)}
	}
	if r.sandboxSetting() == "always" {
		return []string{fmt.Sprintf("%s: %s", n.Name(), i18n.T("eng.runas.sandbox"))}
	}
	prog := e.For(sys).Method
	if _, err := exec.LookPath(prog); err != nil {
		return []string{fmt.Sprintf(i18n.T("eng.runas.not_found"), n.Name(), prog)}
	}
	return nil
}
