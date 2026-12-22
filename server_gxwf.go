// PipeNode Studio — Guido Cauli
//
// Editor nel browser: workflow Galaxy importati (struttura, verifica sul
// server, download da URL) per il nodo Galaxy.

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type gxReq struct {
	Workflow  string            `json:"workflow"`
	URL       string            `json:"url"`
	Dir       string            `json:"dir"`
	Server    string            `json:"server"`
	Engine    string            `json:"engine"`
	Params    map[string]string `json:"params"`
	Connected []string          `json:"connected"`
}

func (s *server) gxRequest(w http.ResponseWriter, r *http.Request) (*gxReq, bool) {
	var req gxReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return nil, false
	}
	if req.Dir == "" {
		req.Dir = s.cwd
	}
	return &req, true
}

// handleGxInspect: ingressi, passi e uscite di un workflow (o del workflow
// scaricato da req.URL nella cartella della pipeline).
func (s *server) handleGxInspect(w http.ResponseWriter, r *http.Request) {
	req, ok := s.gxRequest(w, r)
	if !ok {
		return
	}
	var wf *engine.GxWorkflow
	var err error
	path := req.Workflow
	if req.URL != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		path, wf, err = engine.FetchGalaxyWorkflow(ctx, req.URL, req.Dir)
	} else {
		wf, err = engine.LoadGalaxyWorkflow(path, req.Dir)
	}
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"path": path, "workflow": wf, "data_inputs": wf.DataInputs()})
}

// handleGxJobs: riepilogo dei job dell'ultimo run (jobs.json del nodo).
func (s *server) handleGxJobs(w http.ResponseWriter, r *http.Request) {
	req, ok := s.gxRequest(w, r)
	if !ok {
		return
	}
	sum, err := engine.GxJobsSummaryFile(req.Workflow)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"summary": sum, "line": sum.Line(), "text": sum.Text(), "compact": sum.Compact()})
}

// handleGxCheck: verifica del workflow sul server o per Planemo.
func (s *server) handleGxCheck(w http.ResponseWriter, r *http.Request) {
	req, ok := s.gxRequest(w, r)
	if !ok {
		return
	}
	wf, err := engine.LoadGalaxyWorkflow(req.Workflow, req.Dir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	conn := map[string]bool{}
	for _, l := range req.Connected {
		conn[l] = true
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	c := engine.CheckGalaxyWorkflow(ctx, wf, &engine.Node{GxEngine: req.Engine, GxParams: req.Params}, req.Server, conn)
	writeJSON(w, map[string]any{"check": c, "summary": c.Summary(), "text": c.Text()})
}

type gxDataReq struct {
	Pipeline *engine.Pipeline `json:"pipeline"`
	Node     string           `json:"node"`
}

// handleGxData: stato degli ingressi dati del nodo Galaxy (tipo atteso,
// sorgente, compatibilità), tipi di dato noti e casi di test del workflow.
func (s *server) handleGxData(w http.ResponseWriter, r *http.Request) {
	var req gxDataReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	s.fixDir(req.Pipeline)
	n := req.Pipeline.NodeByID(req.Node)
	if n == nil || n.Type != engine.TypeGalaxy {
		writeJSON(w, map[string]string{"error": i18n.T("srv.err.request")})
		return
	}
	wf, err := engine.LoadGalaxyWorkflow(n.GxWorkflow, req.Pipeline.Dir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	var types []string
	for _, d := range engine.GxDatatypes {
		types = append(types, d.Name)
	}
	out := map[string]any{"states": engine.GxDataStatus(req.Pipeline, n, wf), "datatypes": types}
	path := n.GxWorkflow
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.Join(req.Pipeline.Dir, path)
	}
	if tf := engine.FindGxTests(path); tf != "" {
		tests, err := engine.LoadGxTests(tf)
		if err != nil {
			out["tests_error"] = err.Error()
		}
		type plan struct {
			Doc string `json:"doc"`
			*engine.GxTestPlan
		}
		var plans []plan
		for _, t := range tests {
			plans = append(plans, plan{t.Doc, engine.PlanGxTest(t, wf, filepath.Dir(tf), req.Pipeline.Dir)})
		}
		out["tests"], out["tests_file"] = plans, filepath.Base(tf)
	}
	writeJSON(w, out)
}
