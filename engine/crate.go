// PipeNode Studio — Guido Cauli
//
// Provenance in formati standard, da un run dello storico:
//   - RO-Crate 1.1 con i profili Workflow Run Crate e Process Run Crate
//     (https://w3id.org/ro/wfrun): cartella o zip con ro-crate-metadata.json,
//     la pipeline e gli output salvati;
//   - W3C PROV in PROV-JSON (https://www.w3.org/submissions/prov-json/).
package engine

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const pipenodeURL = "https://github.com/guidocauli/pipenode-studio"

type jsonld = map[string]interface{}

func ref(id string) jsonld { return jsonld{"@id": id} }

func nodeStart(rec *RunRecord, n NodeRecord) time.Time {
	return rec.Start.Add(time.Duration(n.StartMs * float64(time.Millisecond)))
}

func nodeEnd(rec *RunRecord, n NodeRecord) time.Time {
	return nodeStart(rec, n).Add(time.Duration(n.Ms * float64(time.Millisecond)))
}

func iso(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z07:00") }

// dataID è l'identificatore del dato su una porta: il file salvato se c'è.
func dataID(n NodeRecord, port string) string {
	if d, ok := n.Outputs[port]; ok && d.Saved != "" {
		return d.Saved
	}
	return "#data-" + n.ID + "." + port
}

func actionStatus(st string) string {
	if st == StOK {
		return "http://schema.org/CompletedActionStatus"
	}
	return "http://schema.org/FailedActionStatus"
}

// CrateMetadata costruisce ro-crate-metadata.json di un run.
func CrateMetadata(rec *RunRecord) ([]byte, error) {
	name := rec.Pipeline
	if name == "" {
		name = "pipeline"
	}
	runID := "#run-" + rec.ID
	graph := []jsonld{
		{"@id": "ro-crate-metadata.json", "@type": "CreativeWork",
			"conformsTo": ref("https://w3id.org/ro/crate/1.1"), "about": ref("./")},
	}
	var hasPart, runObjects, runResults []jsonld
	hasPart = append(hasPart, ref("pipeline.pipe.yaml"))
	nodes := map[string]NodeRecord{}
	for _, n := range rec.Nodes {
		nodes[n.ID] = n
	}
	// dati: un'entità per ogni porta con un digest
	var dataEnts []jsonld
	consumed := map[string]bool{}
	for _, n := range rec.Nodes {
		for _, src := range n.Inputs {
			consumed[src] = true
		}
	}
	for _, n := range rec.Nodes {
		ports := make([]string, 0, len(n.Outputs))
		for p := range n.Outputs {
			ports = append(ports, p)
		}
		sort.Strings(ports)
		for _, port := range ports {
			d := n.Outputs[port]
			e := jsonld{"@id": dataID(n, port), "@type": "File", "name": n.Name + " · " + port,
				"sha256": d.SHA256, "contentSize": fmt.Sprint(d.Size)}
			if d.Saved != "" {
				e["encodingFormat"] = "text/plain"
				hasPart = append(hasPart, ref(d.Saved))
			}
			dataEnts = append(dataEnts, e)
			if n.Type == TypeInput {
				runObjects = append(runObjects, ref(dataID(n, port)))
			} else if !consumed[n.ID+"."+port] && port == "out" {
				runResults = append(runResults, ref(dataID(n, port)))
			}
		}
	}
	steps := []jsonld{}
	var actions []jsonld
	tools := map[string]jsonld{}
	for i, n := range rec.Nodes {
		stepID := "#step-" + n.ID
		steps = append(steps, jsonld{"@id": stepID, "@type": "HowToStep", "position": fmt.Sprint(i), "name": n.Name,
			"description": n.Type})
		if n.Status == "" || n.Status == StSkipped || n.Status == StBlocked || n.Status == StWaiting {
			continue
		}
		act := jsonld{"@id": "#action-" + n.ID, "@type": "CreateAction", "name": n.Name,
			"startTime": iso(nodeStart(rec, n)), "endTime": iso(nodeEnd(rec, n)),
			"actionStatus": actionStatus(n.Status)}
		if n.Message != "" && n.Status != StOK {
			act["error"] = n.Message
		}
		if n.Command != "" {
			act["description"] = n.Command
		}
		if n.Tool != "" {
			tid := "#tool-" + filepath.Base(n.Tool)
			if _, ok := tools[tid]; !ok {
				t := jsonld{"@id": tid, "@type": "SoftwareApplication", "name": filepath.Base(n.Tool)}
				if n.Version != "" {
					t["softwareVersion"] = n.Version
				}
				tools[tid] = t
			}
			act["instrument"] = ref(tid)
		}
		var obj, res []jsonld
		ins := make([]string, 0, len(n.Inputs))
		for p := range n.Inputs {
			ins = append(ins, p)
		}
		sort.Strings(ins)
		for _, p := range ins {
			src := n.Inputs[p]
			up, port, _ := strings.Cut(src, ".")
			if un, ok := nodes[up]; ok {
				if _, ok := un.Outputs[port]; ok {
					obj = append(obj, ref(dataID(un, port)))
				}
			}
		}
		for p := range n.Outputs {
			res = append(res, ref(dataID(n, p)))
		}
		for _, k := range sortedKeys(n.Reports) {
			f := n.Reports[k]
			e := jsonld{"@id": f, "@type": "File", "name": n.Name + " · " + k, "encodingFormat": reportFormat(f)}
			switch {
			case isURL(f):
				e = jsonld{"@id": f, "@type": "CreativeWork", "name": n.Name + " · " + k, "url": f}
			case strings.HasSuffix(f, "/"):
				// RO-Crate annidato (invocazione Galaxy): Dataset conforme a
				// RO-Crate, descritto dal proprio ro-crate-metadata.json
				md := f + "ro-crate-metadata.json"
				e = jsonld{"@id": f, "@type": "Dataset", "name": n.Name + " · " + k,
					"conformsTo": ref("https://w3id.org/ro/crate"), "subjectOf": ref(md)}
				dataEnts = append(dataEnts, jsonld{"@id": md, "@type": "File", "name": "ro-crate-metadata.json",
					"encodingFormat": "application/ld+json", "about": ref(f)})
			}
			dataEnts = append(dataEnts, e)
			hasPart = append(hasPart, ref(f))
			res = append(res, ref(f))
		}
		sort.Slice(res, func(i, j int) bool { return res[i]["@id"].(string) < res[j]["@id"].(string) })
		if len(obj) > 0 {
			act["object"] = obj
		}
		if len(res) > 0 {
			act["result"] = res
		}
		actions = append(actions, act)
	}
	status := StOK
	if !rec.OK {
		status = StError
	}
	run := jsonld{"@id": runID, "@type": "CreateAction", "name": "Run " + rec.ID + " · " + name,
		"instrument": ref("pipeline.pipe.yaml"), "startTime": iso(rec.Start), "endTime": iso(rec.End),
		"actionStatus": actionStatus(status), "agent": ref("#user")}
	if rec.Error != "" {
		run["error"] = rec.Error
	}
	if len(runObjects) > 0 {
		run["object"] = runObjects
	}
	if len(runResults) > 0 {
		run["result"] = runResults
	}
	var props []jsonld
	keys := make([]string, 0, len(rec.Vars))
	for k := range rec.Vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		props = append(props, jsonld{"@id": "#var-" + k, "@type": "PropertyValue", "name": k, "value": rec.Vars[k]})
	}
	if len(props) > 0 {
		var objs []jsonld
		if o, ok := run["object"].([]jsonld); ok {
			objs = o
		}
		for _, p := range props {
			objs = append(objs, ref(p["@id"].(string)))
		}
		run["object"] = objs
	}
	var mentions []jsonld
	mentions = append(mentions, ref(runID))
	for _, a := range actions {
		mentions = append(mentions, ref(a["@id"].(string)))
	}
	var stepRefs []jsonld
	for _, s := range steps {
		stepRefs = append(stepRefs, ref(s["@id"].(string)))
	}
	root := jsonld{"@id": "./", "@type": "Dataset", "name": "PipeNode Studio run " + rec.ID + " · " + name,
		"description":   fmt.Sprintf("Run of the PipeNode Studio pipeline %q (%s mode) on %s", name, rec.Mode, rec.OS),
		"datePublished": iso(rec.End),
		"conformsTo": []jsonld{ref("https://w3id.org/ro/wfrun/process/0.5"), ref("https://w3id.org/ro/wfrun/workflow/0.5"),
			ref("https://w3id.org/workflowhub/workflow-ro-crate/1.0")},
		"mainEntity": ref("pipeline.pipe.yaml"), "hasPart": hasPart, "mentions": mentions}
	wf := jsonld{"@id": "pipeline.pipe.yaml", "@type": []string{"File", "SoftwareSourceCode", "ComputationalWorkflow", "HowTo"},
		"name": name, "programmingLanguage": ref("#pipenode"), "sha256": rec.FileSHA256, "step": stepRefs}
	lang := jsonld{"@id": "#pipenode", "@type": "ComputerLanguage", "name": "PipeNode Studio", "url": ref(pipenodeURL),
		"version": rec.PipeNode}
	user := jsonld{"@id": "#user", "@type": "Person", "name": rec.User}
	profiles := []jsonld{
		{"@id": "https://w3id.org/ro/wfrun/process/0.5", "@type": "CreativeWork", "name": "Process Run Crate", "version": "0.5"},
		{"@id": "https://w3id.org/ro/wfrun/workflow/0.5", "@type": "CreativeWork", "name": "Workflow Run Crate", "version": "0.5"},
		{"@id": "https://w3id.org/workflowhub/workflow-ro-crate/1.0", "@type": "CreativeWork", "name": "Workflow RO-Crate", "version": "1.0"},
	}
	graph = append(graph, root, wf, lang, user, run)
	graph = append(graph, steps...)
	graph = append(graph, actions...)
	tkeys := make([]string, 0, len(tools))
	for k := range tools {
		tkeys = append(tkeys, k)
	}
	sort.Strings(tkeys)
	for _, k := range tkeys {
		graph = append(graph, tools[k])
	}
	graph = append(graph, dataEnts...)
	graph = append(graph, props...)
	graph = append(graph, profiles...)
	return json.MarshalIndent(jsonld{"@context": "https://w3id.org/ro/crate/1.1/context", "@graph": graph}, "", "  ")
}

// ExportCrate scrive l'RO-Crate di un run in una cartella o, se dest finisce
// con .zip, in un archivio zip.
func ExportCrate(rec *RunRecord, dest string) error {
	meta, err := CrateMetadata(rec)
	if err != nil {
		return err
	}
	files := map[string]string{"pipeline.pipe.yaml": filepath.Join(rec.Dir, "pipeline.pipe.yaml")}
	for _, n := range rec.Nodes {
		for _, d := range n.Outputs {
			if d.Saved != "" {
				files[d.Saved] = filepath.Join(rec.Dir, filepath.FromSlash(d.Saved))
			}
		}
		for _, f := range n.Reports {
			switch {
			case isURL(f):
			case strings.HasSuffix(f, "/"): // crate annidato: tutti i suoi file
				root := filepath.Join(rec.Dir, filepath.FromSlash(f))
				filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						if rel, err := filepath.Rel(root, p); err == nil {
							files[f+filepath.ToSlash(rel)] = p
						}
					}
					return nil
				})
			default:
				files[f] = filepath.Join(rec.Dir, filepath.FromSlash(f))
			}
		}
	}
	if strings.HasSuffix(strings.ToLower(dest), ".zip") {
		f, err := os.Create(dest)
		if err != nil {
			return err
		}
		zw := zip.NewWriter(f)
		add := func(name string, r io.Reader) error {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: rec.End})
			if err != nil {
				return err
			}
			_, err = io.Copy(w, r)
			return err
		}
		if err := add("ro-crate-metadata.json", strings.NewReader(string(meta))); err != nil {
			f.Close()
			return err
		}
		for _, name := range sortedKeys(files) {
			src, err := os.Open(files[name])
			if err != nil {
				f.Close()
				return err
			}
			err = add(name, src)
			src.Close()
			if err != nil {
				f.Close()
				return err
			}
		}
		if err := zw.Close(); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dest, "ro-crate-metadata.json"), meta, 0o644); err != nil {
		return err
	}
	for name, src := range files {
		dst := filepath.Join(dest, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := copyPacket(&Packet{File: src, Size: fileSize(src)}, dst); err != nil {
			return err
		}
	}
	return nil
}

func fileSize(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ExportPROV restituisce il run in W3C PROV-JSON.
func ExportPROV(rec *RunRecord) ([]byte, error) {
	run := "run:" + rec.ID
	entity, activity, agent := jsonld{}, jsonld{}, jsonld{}
	used, gen, assoc, informed := jsonld{}, jsonld{}, jsonld{}, jsonld{}
	k := 0
	id := func(prefix string) string { k++; return fmt.Sprintf("_:%s%d", prefix, k) }

	agent["dp:pipenode"] = jsonld{"prov:type": "prov:SoftwareAgent", "prov:label": "PipeNode Studio", "dp:version": rec.PipeNode}
	agent["run:user"] = jsonld{"prov:type": "prov:Person", "prov:label": rec.User}
	entity["run:pipeline"] = jsonld{"prov:type": "dp:Pipeline", "prov:label": rec.Pipeline, "dp:sha256": rec.FileSHA256}
	act := jsonld{"prov:type": "dp:Run", "prov:label": "Run " + rec.ID, "prov:startTime": iso(rec.Start), "prov:endTime": iso(rec.End),
		"dp:mode": rec.Mode, "dp:ok": rec.OK, "dp:host": rec.Host, "dp:os": rec.OS}
	for k, v := range rec.Vars {
		act["dp:var_"+sanitize(k)] = v
	}
	activity[run] = act
	used[id("u")] = jsonld{"prov:activity": run, "prov:entity": "run:pipeline"}
	assoc[id("a")] = jsonld{"prov:activity": run, "prov:agent": "run:user", "prov:plan": "run:pipeline"}
	assoc[id("a")] = jsonld{"prov:activity": run, "prov:agent": "dp:pipenode"}
	nodes := map[string]NodeRecord{}
	for _, n := range rec.Nodes {
		nodes[n.ID] = n
	}
	for _, n := range rec.Nodes {
		for port, d := range n.Outputs {
			e := jsonld{"prov:type": "dp:Data", "prov:label": n.Name + " · " + port, "dp:sha256": d.SHA256, "dp:size": d.Size}
			if d.Saved != "" {
				e["prov:location"] = d.Saved
			}
			entity["run:"+n.ID+"."+port] = e
		}
		if n.Status == "" || n.Status == StSkipped || n.Status == StBlocked || n.Status == StWaiting {
			continue
		}
		aid := "run:" + n.ID
		a := jsonld{"prov:type": "dp:" + n.Type, "prov:label": n.Name, "prov:startTime": iso(nodeStart(rec, n)),
			"prov:endTime": iso(nodeEnd(rec, n)), "dp:status": n.Status, "dp:exit_code": n.ExitCode}
		if n.Command != "" {
			a["dp:command"] = n.Command
		}
		if n.Where != "" {
			a["dp:where"] = n.Where
		}
		if n.CPUMs > 0 {
			a["dp:cpu_ms"] = n.CPUMs
		}
		if n.MaxRSS > 0 {
			a["dp:max_rss"] = n.MaxRSS
		}
		if n.Cached || n.Resumed {
			a["dp:reused"] = true
		}
		activity[aid] = a
		informed[id("i")] = jsonld{"prov:informed": aid, "prov:informant": run}
		if n.Tool != "" {
			tid := "run:tool-" + sanitize(filepath.Base(n.Tool))
			t := jsonld{"prov:type": "prov:SoftwareAgent", "prov:label": filepath.Base(n.Tool), "dp:path": n.Tool}
			if n.Version != "" {
				t["dp:version"] = n.Version
			}
			agent[tid] = t
			assoc[id("a")] = jsonld{"prov:activity": aid, "prov:agent": tid}
		}
		for port := range n.Outputs {
			gen[id("g")] = jsonld{"prov:entity": "run:" + n.ID + "." + port, "prov:activity": aid, "prov:time": iso(nodeEnd(rec, n))}
		}
		for _, src := range n.Inputs {
			up, port, _ := strings.Cut(src, ".")
			if un, ok := nodes[up]; ok {
				if _, ok := un.Outputs[port]; ok {
					used[id("u")] = jsonld{"prov:activity": aid, "prov:entity": "run:" + src, "prov:time": iso(nodeStart(rec, n))}
				}
			}
		}
	}
	doc := jsonld{
		"prefix": jsonld{"dp": pipenodeURL + "#", "run": "urn:pipenode:run:" + rec.ID + ":"},
		"entity": entity, "activity": activity, "agent": agent,
		"used": used, "wasGeneratedBy": gen, "wasAssociatedWith": assoc, "wasInformedBy": informed,
	}
	return json.MarshalIndent(doc, "", "  ")
}

// fileSHA256 è l'impronta di un file (verifica degli RO-Crate).
func fileSHA256(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

func reportFormat(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html":
		return "text/html"
	case ".json":
		return "application/json"
	case ".yml", ".yaml":
		return "application/yaml"
	case ".tsv":
		return "text/tab-separated-values"
	case ".md":
		return "text/markdown"
	case ".zip":
		return "application/zip"
	}
	return "text/plain"
}

// extractCrateZip estrae un RO-Crate zip in dest, rifiutando percorsi fuori
// dalla cartella e archivi troppo grandi.
func extractCrateZip(src, dest string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	var total uint64
	found := false
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if f.Name == "ro-crate-metadata.json" {
			found = true
		}
	}
	if !found || total > 4*maxSavedReport {
		return errors.New("not an RO-Crate")
	}
	os.RemoveAll(dest)
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		if filepath.IsAbs(name) || strings.HasPrefix(filepath.Clean(name), "..") {
			return errors.New("unsafe path in RO-Crate: " + f.Name)
		}
		out := filepath.Join(dest, name)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(out)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
		rc.Close()
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
