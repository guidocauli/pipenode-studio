// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Server locale: serve l'editor web e l'API del motore su 127.0.0.1.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"github.com/guidocauli/pipenode-studio/docs"
	"github.com/guidocauli/pipenode-studio/i18n"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"regexp"
	"sort"

	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/web"
)

type server struct {
	token     string
	port      int
	cache     *engine.Cache
	cwd       string
	initial   string // pipeline da aprire all'avvio
	uploadDir string

	mu     sync.Mutex
	cancel context.CancelFunc
	runID  int
}

func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, i18n.T("srv.err.host"), http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			t := r.Header.Get("X-PNS-Token")
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) != 1 {
				http.Error(w, i18n.T("srv.err.token"), http.StatusUnauthorized)
				return
			}
			// Il server è locale e per un solo utente: i messaggi seguono la
			// lingua del browser, salvo PNS_LANG.
			if l := i18n.Normalize(r.Header.Get("X-PNS-Lang")); l != "" && i18n.Normalize(os.Getenv("PNS_LANG")) == "" && l != i18n.Lang() {
				i18n.SetLang(l)
			}
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *server) fixDir(p *engine.Pipeline) {
	if p.Dir == "" {
		p.Dir = s.cwd
	}
}

func (s *server) handleInit(w http.ResponseWriter, r *http.Request) {
	resp := map[string]interface{}{"version": version, "cwd": s.cwd, "os": runtime.GOOS}
	if s.initial != "" {
		p, err := engine.Load(s.initial)
		if err != nil {
			resp["error"] = err.Error()
		} else {
			abs, _ := filepath.Abs(s.initial)
			resp["pipeline"] = p
			resp["path"] = abs
			resp["programs"] = p.Programs()
		}
	}
	writeJSON(w, resp)
}

type runReq struct {
	Pipeline *engine.Pipeline `json:"pipeline"`
	Mode     string           `json:"mode"`
	Until    string           `json:"until"`
	Path     string           `json:"path"`   // file della pipeline (checkpoint)
	Format   string           `json:"format"` // export: bash (default) o formato a cartella
	Resume   bool             `json:"resume"` // riprende il run completo interrotto
}

func (s *server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	s.fixDir(req.Pipeline)
	mode := engine.ModeSample
	if req.Mode == engine.ModeFull {
		mode = engine.ModeFull
	}

	// Una nuova esecuzione annulla la precedente.
	ctx, cancel := context.WithCancel(r.Context())
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = cancel
	s.runID++
	id := s.runID
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.runID == id {
			s.cancel = nil
		}
		s.mu.Unlock()
		cancel()
	}()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	fl, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	var wmu sync.Mutex
	emit := func(v interface{}) {
		wmu.Lock()
		defer wmu.Unlock()
		if ctx.Err() != nil {
			return
		}
		enc.Encode(v)
		if fl != nil {
			fl.Flush()
		}
	}
	t0 := time.Now()
	hits0 := s.cache.Hits()
	opt := engine.Options{Mode: mode, RunEffects: mode == engine.ModeFull, Cache: s.cache, Until: req.Until}
	path := s.ckptPath(req)
	if path != "" {
		if c, err := engine.OpenCheckpoint(path); err == nil {
			opt.Checkpoint, opt.Resume = c, req.Resume
		}
	}
	ptimeout := 10.0
	if req.Pipeline.Settings != nil && req.Pipeline.Settings.Timeout > 0 {
		ptimeout = req.Pipeline.Settings.Timeout
	}
	nodes := map[string]*engine.Node{}
	for _, n := range req.Pipeline.Nodes {
		nodes[n.ID] = n
	}
	_, err := engine.Run(ctx, req.Pipeline, opt, func(res engine.Result) {
		if res.Status != engine.StError && res.Status != engine.StBlocked {
			emit(res)
			return
		}
		// errore: con la spiegazione e le correzioni proposte
		stderr := ""
		if res.Err != nil {
			stderr = res.Err.Text
		}
		emit(struct {
			engine.Result
			Hints []engine.Hint `json:"hints,omitempty"`
		}{res, engine.Explain(nodes[res.Node], res, stderr, ptimeout)})
	})
	done := map[string]interface{}{"done": true, "ms": time.Since(t0).Milliseconds(), "mode": mode,
		"cache_hits": s.cache.Hits() - hits0}
	if path != "" {
		done["can_resume"] = engine.HasCheckpoint(path)
	}
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		done["error"] = err.Error()
	}
	emit(done)
}

// ckptPath è il file della pipeline per il checkpoint, se il run lo prevede.
func (s *server) ckptPath(req runReq) string {
	if req.Mode != engine.ModeFull || req.Path == "" {
		return ""
	}
	if st := req.Pipeline.Settings; st != nil && st.NoCheckpoint {
		return ""
	}
	path := expandHome(req.Path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.cwd, path)
	}
	return path
}

// handleCheckpoint: GET ?path= dice se c'è un run da riprendere.
func (s *server) handleCheckpoint(w http.ResponseWriter, r *http.Request) {
	path := expandHome(r.URL.Query().Get("path"))
	out := map[string]interface{}{"nodes": 0}
	if path != "" && engine.HasCheckpoint(path) {
		if c, err := engine.OpenCheckpoint(path); err == nil {
			n, last := c.Info()
			out["nodes"], out["last"] = n, last.Format("2006-01-02 15:04")
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (s *server) handleOpen(w http.ResponseWriter, r *http.Request) {
	path := expandHome(r.URL.Query().Get("path"))
	if path == "" {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.path"))
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.cwd, path)
	}
	p, err := engine.Load(path)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"pipeline": p, "path": path, "programs": p.Programs()})
}

type saveReq struct {
	Path     string           `json:"path"`
	Pipeline *engine.Pipeline `json:"pipeline"`
}

func (s *server) handleSave(w http.ResponseWriter, r *http.Request) {
	var req saveReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	path := expandHome(req.Path)
	if path == "" {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.path"))
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.cwd, path)
	}
	if !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml") {
		path += ".pipe.yaml"
	}
	if _, err := req.Pipeline.Validate(); err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Pipeline.Save(path); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]string{"path": path, "dir": filepath.Dir(path)})
}

func (s *server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req runReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	s.fixDir(req.Pipeline)
	if req.Format != "" && req.Format != "bash" && req.Format != engine.FormatPython {
		// formati a cartella (make, Snakemake, DAGMan, Nextflow, CWL): zip in base64
		files, err := engine.ExportFiles(req.Pipeline, version, req.Format)
		if err != nil {
			jsonErr(w, http.StatusBadRequest, err.Error())
			return
		}
		main := map[string]string{engine.FormatMake: "Makefile", engine.FormatSnakemake: "Snakefile", engine.FormatDAGMan: "pipeline.dag",
			engine.FormatNextflow: "main.nf", engine.FormatCWL: "workflow.cwl"}[req.Format]
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		names := make([]string, 0, len(files))
		for k := range files {
			names = append(names, k)
		}
		sort.Strings(names)
		name := "pipeline"
		if req.Pipeline.Name != "" {
			name = strings.Trim(regexp.MustCompile(`[^\w.-]+`).ReplaceAllString(req.Pipeline.Name, "-"), "-")
		}
		base := name + "-" + req.Format
		for _, k := range names {
			mode := os.FileMode(0o644)
			if strings.HasSuffix(k, ".sh") {
				mode = 0o755
			}
			hdr := &zip.FileHeader{Name: base + "/" + k, Method: zip.Deflate, Modified: time.Now()}
			hdr.SetMode(mode)
			f, err := zw.CreateHeader(hdr)
			if err != nil {
				jsonErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			f.Write([]byte(files[k]))
		}
		zw.Close()
		preview := files[main]
		if req.Format == engine.FormatCWL {
			preview = files["README.txt"] + "\n" + preview
		}
		writeJSON(w, map[string]string{"script": preview, "zip": base64.StdEncoding.EncodeToString(buf.Bytes()),
			"zip_name": base + ".zip", "files": strings.Join(names, ", ")})
		return
	}
	gen := engine.ExportBash
	if req.Format == engine.FormatPython {
		gen = engine.ExportPython
	}
	sh, err := gen(req.Pipeline, version)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]string{"script": sh})
}

func (s *server) handleCheck(w http.ResponseWriter, r *http.Request) {
	var req runReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	s.fixDir(req.Pipeline)
	writeJSON(w, map[string]interface{}{"problems": engine.Check(req.Pipeline)})
}

func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Query().Get("name"))
	if name == "" || name == "." || name == "/" {
		name = "upload"
	}
	dir, err := os.MkdirTemp(s.uploadDir, "u-")
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	if _, err := io.Copy(f, io.LimitReader(r.Body, 4<<30)); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]string{"path": path})
}

func expandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func serve(addrPort int, initial string, browser bool) error {
	cwd, _ := os.Getwd()
	up, err := os.MkdirTemp("", "pipenode-uploads-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(up)
	cache := engine.NewCache(256 << 20)
	if os.Getenv("PNS_NO_DISK_CACHE") == "" {
		if c, err := diskBackedCache(); err == nil {
			cache = c
		}
	}
	s := &server{token: newToken(), cache: cache, cwd: cwd, initial: initial, uploadDir: up}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", addrPort))
	if err != nil {
		return err
	}
	s.port = ln.Addr().(*net.TCPAddr).Port

	static, _ := fs.Sub(web.Files, "static")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/init", s.guard(s.handleInit))
	mux.HandleFunc("/api/run", s.guard(s.handleRun))
	mux.HandleFunc("/api/checkpoint", s.guard(s.handleCheckpoint))
	mux.HandleFunc("/api/open", s.guard(s.handleOpen))
	mux.HandleFunc("/api/save", s.guard(s.handleSave))
	mux.HandleFunc("/api/export", s.guard(s.handleExport))
	mux.HandleFunc("/api/check", s.guard(s.handleCheck))
	mux.HandleFunc("/api/galaxy/export", s.guard(s.handleGalaxyExport))
	mux.HandleFunc("/api/galaxy/push", s.guard(s.handleGalaxyPush))
	mux.HandleFunc("/api/galaxy/servers", s.guard(s.handleGalaxyServers))
	mux.HandleFunc("/api/upload", s.guard(s.handleUpload))
	mux.HandleFunc("/api/modules", s.guard(s.handleModules))
	mux.HandleFunc("/api/subinfo", s.guard(s.handleSubInfo))
	mux.HandleFunc("/api/diff", s.guard(s.handleDiff))
	mux.HandleFunc("/api/git/log", s.guard(s.handleGitLog))
	mux.HandleFunc("/api/git/commit", s.guard(s.handleGitCommit))
	mux.HandleFunc("/api/git/show", s.guard(s.handleGitShow))
	mux.HandleFunc("/api/module/publish", s.guard(s.handleModulePublish))
	mux.HandleFunc("/api/examples", s.guard(s.handleExamples))
	mux.HandleFunc("/api/examples/open", s.guard(s.handleExampleOpen))
	mux.HandleFunc("/api/nfcore/catalog", s.guard(s.handleNfCatalog))
	mux.HandleFunc("/api/nfcore/schema", s.guard(s.handleNfSchema))
	mux.HandleFunc("/api/nfcore/download", s.guard(s.handleNfDownload))
	mux.HandleFunc("/api/gxwf/inspect", s.guard(s.handleGxInspect))
	mux.HandleFunc("/api/gxwf/check", s.guard(s.handleGxCheck))
	mux.HandleFunc("/api/gxwf/jobs", s.guard(s.handleGxJobs))
	mux.HandleFunc("/api/gxwf/data", s.guard(s.handleGxData))
	mux.HandleFunc("/i18n.js", s.guard(handleI18N))
	mux.HandleFunc("/manual", s.guard(handleManual))
	fileSrv := http.FileServer(http.FS(static))
	mux.HandleFunc("/", s.guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		fileSrv.ServeHTTP(w, r)
	}))

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", s.port, s.token)
	fmt.Printf("PipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>\n", version)
	fmt.Printf(i18n.T("srv.editor_at"), url)
	fmt.Println(i18n.T("srv.ctrl_c"))
	if browser {
		openBrowser(url)
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.SetFlags(0)
	// Con Ctrl+C si chiude il server in ordine, così la cartella degli upload
	// e lo spool vengono rimossi.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		return err
	}
	fmt.Println(i18n.T("srv.stopped"))
	return nil
}

// handleI18N serve i cataloghi delle traduzioni all'editor web. Con
// PNS_LANG la lingua è imposta; altrimenti la sceglie il browser.
func handleI18N(w http.ResponseWriter, r *http.Request) {
	langs := map[string]map[string]string{}
	for _, l := range i18n.Langs() {
		langs[l] = i18n.Catalog(l, "")
	}
	// user e os: utente e sistema del server, per Esegui come
	b, err := json.Marshal(map[string]interface{}{"langs": langs, "forced": i18n.Normalize(os.Getenv("PNS_LANG")),
		"user": engine.CurrentUser(), "os": engine.HostOS()})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, "window.PNS_I18N = %s;\n", b)
}

// handleManual mostra il manuale d'uso come pagina HTML (?lang=it|en).
func handleManual(w http.ResponseWriter, r *http.Request) {
	lang := i18n.Normalize(r.URL.Query().Get("lang"))
	if lang == "" {
		lang = i18n.Lang()
	}
	md := goldmark.New(goldmark.WithExtensions(extension.Table))
	var body bytes.Buffer
	if err := md.Convert([]byte(docs.Manual(lang)), &body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>PipeNode Studio</title>
<style>
body{font:15px/1.55 system-ui,sans-serif;max-width:860px;margin:2em auto;padding:0 1.2em;color:#d7dce4;background:#14171c}
h1,h2{color:#fff}h2{margin-top:1.8em;border-bottom:1px solid #2a2f38;padding-bottom:.2em}
code,pre{font-family:ui-monospace,monospace;background:#1d2128;border-radius:4px}
code{padding:.1em .3em}pre{padding:.8em;overflow-x:auto}
table{border-collapse:collapse;margin:1em 0}td,th{border:1px solid #2a2f38;padding:.35em .6em;text-align:left;vertical-align:top}
a{color:#5fd4c4}
</style></head><body>%s
<p style="color:#7d8590;margin-top:3em">PipeNode Studio %s — Guido Cauli &lt;guido.cauli@gmail.com&gt;</p></body></html>`, lang, body.String(), version)
}
