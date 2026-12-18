// PipeNode Studio — Guido Cauli
//
// Editor nel browser: catalogo di nf-co.re, parametri di una pipeline e
// copia offline per i nodi nf-core.

package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type nfReq struct {
	Query      string `json:"query"`
	Refresh    bool   `json:"refresh"`
	Pipeline   string `json:"pipeline"`
	Revision   string `json:"revision"`
	Containers string `json:"containers"`
	Dir        string `json:"dir"`
}

func (s *server) nfRequest(w http.ResponseWriter, r *http.Request) (*nfReq, bool) {
	var req nfReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return nil, false
	}
	if req.Dir == "" {
		req.Dir = s.cwd
	}
	return &req, true
}

// handleNfCatalog: pipeline del catalogo che corrispondono alla ricerca.
func (s *server) handleNfCatalog(w http.ResponseWriter, r *http.Request) {
	req, ok := s.nfRequest(w, r)
	if !ok {
		return
	}
	c, err := engine.NfCatalog(r.Context(), req.Refresh)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	found := engine.SearchNfCatalog(c, req.Query, false)
	writeJSON(w, map[string]interface{}{"total": len(c), "pipelines": found})
}

// handleNfSchema: parametri di nextflow_schema.json della pipeline.
func (s *server) handleNfSchema(w http.ResponseWriter, r *http.Request) {
	req, ok := s.nfRequest(w, r)
	if !ok {
		return
	}
	ref, err := engine.ParseNfRef(req.Pipeline, req.Dir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	sc, err := engine.NfSchemaFor(r.Context(), ref, req.Revision, true)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	offline := ""
	if main, _, err := ref.OfflineMain(req.Revision); err == nil && ref.Local == "" {
		offline = main
	}
	writeJSON(w, map[string]interface{}{"title": sc.Title, "params": sc.Params, "local": ref.Local != "", "offline": offline})
}

// handleNfDownload scarica la copia offline della pipeline.
func (s *server) handleNfDownload(w http.ResponseWriter, r *http.Request) {
	req, ok := s.nfRequest(w, r)
	if !ok {
		return
	}
	ref, err := engine.ParseNfRef(req.Pipeline, req.Dir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	dir, err := engine.DownloadNfPipeline(r.Context(), ref, req.Revision, req.Containers, io.Discard)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"dir": dir})
}
