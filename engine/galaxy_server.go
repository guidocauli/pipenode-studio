// PipeNode Studio — Guido Cauli
//
// Server Galaxy: elenco dei server (usegalaxy.it e quelli personalizzati),
// chiavi API nel portachiavi, tool installati (con cache) e invio dei workflow.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// GalaxyUserAgent identifica PipeNode Studio nelle richieste ai server.
var GalaxyUserAgent = "PipeNode Studio"

// NormalizeGalaxyURL completa e controlla l'indirizzo di un server.
func NormalizeGalaxyURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return DefaultGalaxyURL, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", errors.New(i18n.T("galaxy.err.url", s))
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func galaxyHost(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host + strings.TrimRight(p.Path, "/")
	}
	return u
}

// ------------------------------------------------------------------ server

// GalaxyServer è un server configurato.
type GalaxyServer struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func galaxyConfigPath() (string, error) {
	if p := os.Getenv("PNS_GALAXY_SERVERS"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(AppDir(dir), "galaxy-servers.json"), nil
}

// GalaxyServers restituisce i server configurati; usegalaxy.it è sempre il primo.
func GalaxyServers() []GalaxyServer {
	list := []GalaxyServer{{Name: "UseGalaxy.it", URL: DefaultGalaxyURL}}
	p, err := galaxyConfigPath()
	if err != nil {
		return list
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return list
	}
	var custom []GalaxyServer
	if json.Unmarshal(b, &custom) != nil {
		return list
	}
	seen := map[string]bool{DefaultGalaxyURL: true}
	for _, s := range custom {
		u, err := NormalizeGalaxyURL(s.URL)
		if err != nil || seen[u] {
			continue
		}
		seen[u] = true
		if strings.TrimSpace(s.Name) == "" {
			s.Name = galaxyHost(u)
		}
		list = append(list, GalaxyServer{Name: strings.TrimSpace(s.Name), URL: u})
	}
	return list
}

// SaveGalaxyServers salva i server personalizzati (usegalaxy.it è implicito).
func SaveGalaxyServers(list []GalaxyServer) error {
	custom := []GalaxyServer{}
	seen := map[string]bool{DefaultGalaxyURL: true}
	for _, s := range list {
		u, err := NormalizeGalaxyURL(s.URL)
		if err != nil {
			return err
		}
		if seen[u] {
			continue
		}
		seen[u] = true
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = galaxyHost(u)
		}
		custom = append(custom, GalaxyServer{Name: name, URL: u})
	}
	p, err := galaxyConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(custom, "", "  ")
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// ------------------------------------------------------------------ chiavi API

func galaxyKeyName(u string) string { return "galaxy:" + galaxyHost(u) }

// GalaxyKey restituisce la chiave API: PNS_GALAXY_KEY o il portachiavi.
func GalaxyKey(u string) string {
	if v := os.Getenv("PNS_GALAXY_KEY"); v != "" {
		return v
	}
	v, err := keyringGet(galaxyKeyName(u))
	if err != nil {
		return ""
	}
	return v
}

// SetGalaxyKey salva (o, se vuota, cancella) la chiave API di un server.
func SetGalaxyKey(u, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		err := keyring.Delete(keyringService, galaxyKeyName(u))
		if err == nil || errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	if err := keyring.Set(keyringService, galaxyKeyName(u), key); err != nil {
		return errors.New(i18n.T("galaxy.err.keyring", err))
	}
	return nil
}

// ------------------------------------------------------------------ API

var galaxyHTTP = &http.Client{Timeout: 90 * time.Second}

func galaxyRequest(ctx context.Context, method, u, key string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", GalaxyUserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	resp, err := galaxyHTTP.Do(req)
	if err != nil {
		return errors.New(i18n.T("galaxy.err.connect", err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(b))
		var e struct {
			Err string `json:"err_msg"`
		}
		if json.Unmarshal(b, &e) == nil && e.Err != "" {
			msg = e.Err
		}
		if r := []rune(msg); len(r) > 300 {
			msg = string(r[:300]) + "…"
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return errors.New(i18n.T("galaxy.err.auth", resp.StatusCode, msg))
		}
		return errors.New(i18n.T("galaxy.err.http", resp.StatusCode, msg))
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return errors.New(i18n.T("galaxy.err.reply", err))
		}
	}
	return nil
}

type galaxyCache struct {
	Time    time.Time    `json:"time"`
	Version string       `json:"version"`
	Tools   []GalaxyTool `json:"tools"`
}

func galaxyCachePath(u string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	name := strings.NewReplacer("/", "_", ":", "_").Replace(galaxyHost(u))
	return filepath.Join(AppDir(dir), "galaxy", name+".json")
}

// GalaxyOffline dice se le richieste ai server sono disattivate (PNS_GALAXY_OFFLINE).
func GalaxyOffline() bool { return os.Getenv("PNS_GALAXY_OFFLINE") != "" }

// GalaxyToolsTTL è la durata della cache dei tool di un server.
const GalaxyToolsTTL = 24 * time.Hour

// FetchGalaxyTools legge i tool installati su un server (con una cache di un
// giorno; refresh la ignora).
func FetchGalaxyTools(ctx context.Context, u string, refresh bool) (*GalaxyToolIndex, error) {
	u, err := NormalizeGalaxyURL(u)
	if err != nil {
		return nil, err
	}
	if GalaxyOffline() {
		return nil, errors.New(i18n.T("galaxy.err.offline"))
	}
	cp := galaxyCachePath(u)
	if !refresh && cp != "" {
		if b, err := os.ReadFile(cp); err == nil {
			var c galaxyCache
			if json.Unmarshal(b, &c) == nil && time.Since(c.Time) < GalaxyToolsTTL && len(c.Tools) > 0 {
				idx := IndexGalaxyTools(u, c.Tools)
				idx.Version = c.Version
				return idx, nil
			}
		}
	}
	var ver struct {
		Major string `json:"version_major"`
	}
	if err := galaxyRequest(ctx, "GET", u+"/api/version", "", nil, &ver); err != nil {
		return nil, err
	}
	var tools []GalaxyTool
	if err := galaxyRequest(ctx, "GET", u+"/api/tools?in_panel=false", GalaxyKey(u), nil, &tools); err != nil {
		// l'elenco dei tool è pubblico: con una chiave rifiutata si riprova senza
		if GalaxyKey(u) == "" || galaxyRequest(ctx, "GET", u+"/api/tools?in_panel=false", "", nil, &tools) != nil {
			return nil, err
		}
	}
	if len(tools) == 0 {
		return nil, errors.New(i18n.T("galaxy.err.no_tools", u))
	}
	idx := IndexGalaxyTools(u, tools)
	idx.Version = ver.Major
	if cp != "" {
		os.MkdirAll(filepath.Dir(cp), 0o755)
		b, _ := json.Marshal(galaxyCache{Time: time.Now(), Version: ver.Major, Tools: tools})
		os.WriteFile(cp, b, 0o644)
	}
	return idx, nil
}

// GalaxyPushResult è il workflow creato sul server.
type GalaxyPushResult struct {
	ID  string
	URL string // pagina del workflow nell'editor di Galaxy
}

// PushGalaxy importa il workflow (gxformat2) sul server con la chiave API.
func PushGalaxy(ctx context.Context, u, key string, workflow []byte) (*GalaxyPushResult, error) {
	u, err := NormalizeGalaxyURL(u)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New(i18n.T("galaxy.err.no_key", galaxyHost(u)))
	}
	var dict map[string]any
	if err := yaml.Unmarshal(workflow, &dict); err != nil {
		return nil, err
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := galaxyRequest(ctx, "POST", u+"/api/workflows", key, map[string]any{"workflow": dict}, &out); err != nil {
		return nil, err
	}
	if out.ID == "" {
		return nil, errors.New(i18n.T("galaxy.err.reply", "id"))
	}
	return &GalaxyPushResult{ID: out.ID, URL: u + "/workflows/edit?id=" + url.QueryEscape(out.ID)}, nil
}

// galaxyVersionAtLeast confronta la versione del server (es. "26.1").
func galaxyVersionAtLeast(v string, major, minor int) bool {
	if v == "" {
		return true // sconosciuta: si presume recente
	}
	a, b, _ := strings.Cut(v, ".")
	x, err := strconv.Atoi(a)
	if err != nil {
		return true
	}
	y, _ := strconv.Atoi(b)
	return x > major || x == major && y >= minor
}
