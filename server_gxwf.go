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
