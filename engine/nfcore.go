// PipeNode Studio — Guido Cauli
//
// Export Nextflow sul template nf-core (nf-core/tools 4.2.2, pipeline non
// nf-core con organizzazione "pipenode"): main.nf, workflows/, sotto-flussi
// di utilità nf-core (copiati in engine/nfcore, licenza MIT), conf/base.config
// e conf/modules.config con le risorse dei nodi, nextflow_schema.json per il
// plugin nf-schema, un modulo locale per nodo (main.nf, meta.yml ed
// environment.yml), versions.yml raccolti per topic, test nf-test e
// documentazione. Il risultato supera `nf-core pipelines lint` senza errori.

package engine

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed all:nfcore
var nfcoreFS embed.FS

// NfCoreToolsVersion è la versione del template nf-core su cui si basa l'export.
const NfCoreToolsVersion = "4.2.2"

const (
	nfTokName   = "pnsxname"
	nfTokUpper  = "PNSXNAME"
	nfTokDesc   = "PNSXDESC"
	nfTokAuthor = "PNSXAUTHOR"
)

var nfSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

// nfSlug è il nome breve della pipeline nf-core: lettere minuscole e cifre,
// con una lettera in testa.
func nfSlug(name string) string {
	// parole intere finché il nome resta breve (al massimo 40 caratteri)
	var s string
	for _, w := range nfSlugRe.Split(strings.ToLower(name), -1) {
		if w == "" {
			continue
		}
		if s != "" && len(s)+len(w) > 24 {
			break
		}
		s += w
	}
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "pipeline" + s
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

// nfcoreText legge un file del template incorporato e sostituisce i segnaposto.
func nfcoreText(path string, rep *strings.Replacer) string {
	b, err := nfcoreFS.ReadFile("nfcore/" + path)
	if err != nil {
		panic(err) // file incorporato: manca solo per un errore di build
	}
	return rep.Replace(string(b))
}

// nfPrimaryInput è il nodo Input da file che --input sostituisce: quello che
// alimenta un Per ogni su samplesheet o per gruppi, altrimenti il primo.
func nfPrimaryInput(p *Pipeline, ids []string) (n *Node, sheet bool) {
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		src, dst := p.NodeByID(fn), p.NodeByID(tn)
		if src != nil && dst != nil && src.Type == TypeInput && (src.Source == "" || src.Source == SourceFile) &&
			dst.Type == TypeForEach && (dst.Split == SplitSamplesheet || dst.Split == SplitGroups) {
			return src, true
		}
	}
	for _, id := range ids {
		if x := p.NodeByID(id); x != nil && x.Type == TypeInput && (x.Source == "" || x.Source == SourceFile) && x.Path != "" {
			return x, false
		}
	}
	return nil, false
}

func nfcoreFiles(files map[string]string, version, header, name string, ids []string, parents map[string][]string, p *Pipeline) {
	slug := nfSlug(name)
	upper := strings.ToUpper(slug)
	desc := strings.TrimSpace(strings.SplitN(strings.TrimSpace(p.Description), "\n", 2)[0])
	if desc == "" {
		desc = "Pipeline " + name + " exported from PipeNode Studio"
	}
	desc = strings.NewReplacer(`"`, "'", `\`, "/", "$", "").Replace(desc)
	author := "PipeNode Studio"
	rep := strings.NewReplacer(nfTokUpper, upper, nfTokName, slug, nfTokDesc, desc, nfTokAuthor, author)

	// file del template copiati senza modifiche (con i nomi sostituiti)
	fs.WalkDir(nfcoreFS, "nfcore", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(path, "nfcore/")
		switch rel {
		case "nextflow.config", "nextflow_schema.json", ".nf-core.yml":
			return nil // basi elaborate sotto
		}
		files[rel] = nfcoreText(rel, rep)
		return nil
	})

	sinks := map[string]bool{}
	for _, id := range Sinks(p) {
		sinks[id] = true
	}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if n := p.NodeByID(tn); n != nil && n.Type == TypeOutput {
			sinks[fn] = true
		}
	}
	primary, sheet := nfPrimaryInput(p, ids)

	files[".nf-core.yml"] = nfCoreYml(rep, desc)
	files["main.nf"] = nfMain(header, slug, upper, name)
	files["workflows/"+slug+".nf"] = nfWorkflow(header, slug, upper, ids, parents, files)
	files["subworkflows/local/utils_nfcore_"+slug+"_pipeline/main.nf"] = nfUtils(header, slug, p)
	for _, id := range ids {
		n := p.NodeByID(id)
		dir := strings.TrimSuffix(nfModule(id), "/main.nf")
		env := nfCondaEnv(p, n)
		files[nfModule(id)] = nfProcess(version, header, p, n, env != "", primary != nil && primary.ID == id)
		files[dir+"/meta.yml"] = nfMetaYml(p, n)
		if env != "" {
			files[dir+"/environment.yml"] = env
		}
	}
	files["nextflow.config"] = nfConfig(header, slug, rep, p)
	files["nextflow_schema.json"] = nfSchema(name, slug, rep, p, primary, sheet)
	files["conf/base.config"] = nfBaseConfig(header, slug)
	files["conf/modules.config"] = nfModulesConfig(header, p, ids, sinks)
	files["conf/test.config"] = nfTestConfig(header, slug, false)
	files["conf/test_full.config"] = nfTestConfig(header, slug, true)
	if sheet {
		files["assets/schema_input.json"] = nfSchemaInput(p, primary, slug)
		if s := nfSampleExample(p, primary); s != "" {
			files["assets/samplesheet.csv"] = s
		}
	}
	files["README.md"] = nfReadme(header, slug, name, desc, p, ids, primary, sheet)
	files["docs/usage.md"] = nfUsage(slug, p, primary, sheet)
	files["docs/output.md"] = nfOutput(slug, p, ids, sinks)
	files["CHANGELOG.md"] = nfChangelog(slug, version)
	files["CITATIONS.md"] = nfCitations(slug, version, p, ids)
	files["tests/default.nf.test"] = nfTestFile(slug)
	files["tests/nextflow.config"] = "/*\n========================================================================================\n    Nextflow config file for running nf-test tests\n========================================================================================\n*/\n\n// Test data of the nf-core modules and pipelines (not used by the default test)\nparams {\n    modules_testdata_base_path = 'https://raw.githubusercontent.com/nf-core/test-datasets/modules/data/'\n    pipelines_testdata_base_path = 'https://raw.githubusercontent.com/nf-core/test-datasets/'\n}\n\n// Fixes S3 access issues on self-hosted runners\naws.client.anonymous = true\n"
	files["subworkflows/local/utils_nfcore_"+slug+"_pipeline/meta.yml"] = nfUtilsMeta(slug)
}

func nfCoreYml(rep *strings.Replacer, desc string) string {
	s := nfcoreText(".nf-core.yml", strings.NewReplacer("description: "+nfTokDesc, "description: "+yamlStr(desc)))
	s = rep.Replace(s)
	// file e variabili che una pipeline esportata non ha (gli stessi del
	// template per le pipeline non nf-core, più RO-Crate e il diagramma)
	s = strings.Replace(s, "  files_exist:\n", "  files_exist:\n    - ro-crate-metadata.json\n", 1)
	s = strings.Replace(s, "  nextflow_config:\n", "  nextflow_config:\n    - manifest.diagram\n", 1)
	s = strings.Replace(s, "  outdir: /tmp/nft/tok\n", "  outdir: .\n", 1)
	return s
}

func nfMain(header, slug, upper, name string) string {
	return fmt.Sprintf(`#!/usr/bin/env nextflow
/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    pipenode/%[1]s
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    %[3]s
    Pipeline: %[4]s
----------------------------------------------------------------------------------------
*/

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    IMPORT FUNCTIONS / MODULES / SUBWORKFLOWS / WORKFLOWS
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

include { %[2]s                   } from './workflows/%[1]s'
include { PIPELINE_INITIALISATION } from './subworkflows/local/utils_nfcore_%[1]s_pipeline'
include { PIPELINE_COMPLETION     } from './subworkflows/local/utils_nfcore_%[1]s_pipeline'

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    NAMED WORKFLOWS FOR PIPELINE
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

//
// WORKFLOW: Run main analysis pipeline
//
workflow PIPENODE_%[2]s {

    main:
    %[2]s (
        params.outdir
    )
}

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    RUN MAIN WORKFLOW
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

workflow {

    main:
    //
    // SUBWORKFLOW: Run initialisation tasks
    //
    PIPELINE_INITIALISATION (
        params.version,
        params.validate_params,
        params.monochrome_logs,
        args,
        params.outdir,
        params.input,
        params.help,
        params.help_full,
        params.show_hidden
    )

    //
    // WORKFLOW: Run main workflow
    //
    PIPENODE_%[2]s ()

    //
    // SUBWORKFLOW: Run completion tasks
    //
    PIPELINE_COMPLETION (
        params.monochrome_logs
    )
}

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    THE END
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/
`, slug, upper, header, strings.ReplaceAll(name, "*/", "* /"))
}

func nfWorkflow(header, slug, upper string, ids []string, parents map[string][]string, files map[string]string) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w(`/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    IMPORT MODULES / SUBWORKFLOWS / FUNCTIONS
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/
// %s
`, header)
	for _, id := range ids {
		w("include { %s } from '../%s'\n", nfName(id), strings.TrimSuffix(nfModule(id), "/main.nf"))
	}
	w(`include { softwareVersionsToYAML } from '../subworkflows/nf-core/utils_nfcore_pipeline'

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    RUN MAIN WORKFLOW
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

workflow %s {

    take:
    outdir // string: output directory

    main:

    // Each node of the PipeNode Studio graph is a process: it receives the
    // files of the upstream nodes and produces <node>.* files.
`, upper)
	for _, id := range ids {
		ps := nfInputs(files[stepPath(FormatNextflow, id)], id, ids, parents[id])
		switch len(ps) {
		case 0:
			w("    %s ( [] )\n", nfName(id))
		case 1:
			w("    %s ( %s.out.files.collect() )\n", nfName(id), nfName(ps[0]))
		default:
			var ch []string
			for _, up := range ps[1:] {
				ch = append(ch, nfName(up)+".out.files")
			}
			w("    %s ( %s.out.files.mix(%s).collect() )\n", nfName(id), nfName(ps[0]), strings.Join(ch, ", "))
		}
	}
	w(`
    //
    // Collate and save software versions
    //
    def ch_versions = channel.empty()
    def topic_versions = channel.topic("versions")
        .distinct()
        .branch { entry ->
            versions_file: entry instanceof Path
            versions_tuple: true
        }

    def topic_versions_string = topic_versions.versions_tuple
        .map { process, tool, version ->
            [ process[process.lastIndexOf(':')+1..-1], "  ${tool}: ${version}" ]
        }
        .groupTuple(by:0)
        .map { process, tool_versions ->
            tool_versions.unique().sort()
            "${process}:\n${tool_versions.join('\n')}"
        }

    softwareVersionsToYAML(ch_versions.mix(topic_versions.versions_file))
        .mix(topic_versions_string)
        .collectFile(
            storeDir: "${outdir}/pipeline_info",
            name: '%s_software_versions.yml',
            sort: true,
            newLine: true
        )

    emit:
    versions = ch_versions // channel: [ path(versions.yml) ]
}

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    THE END
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/
`, slug)
	return sb.String()
}

func nfUtils(header, slug string, p *Pipeline) string {
	return fmt.Sprintf(`//
// Subworkflow with functionality specific to the pipenode/%[1]s pipeline
// %[2]s
//

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    IMPORT FUNCTIONS / MODULES / SUBWORKFLOWS
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

include { UTILS_NFSCHEMA_PLUGIN     } from '../../nf-core/utils_nfschema_plugin'
include { completionSummary         } from '../../nf-core/utils_nfcore_pipeline'
include { UTILS_NFCORE_PIPELINE     } from '../../nf-core/utils_nfcore_pipeline'
include { UTILS_NEXTFLOW_PIPELINE   } from '../../nf-core/utils_nextflow_pipeline'

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    SUBWORKFLOW TO INITIALISE PIPELINE
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

workflow PIPELINE_INITIALISATION {

    take:
    version           // boolean: Display version and exit
    validate_params   // boolean: Boolean whether to validate parameters against the schema at runtime
    monochrome_logs   // boolean: Do not use coloured log outputs
    nextflow_cli_args //   array: List of positional nextflow CLI args
    outdir            //  string: The output directory where the results will be saved
    input             //  string: Input file that replaces the file of the main Input node (optional)
    help              // boolean: Display help message and exit
    help_full         // boolean: Show the full help message
    show_hidden       // boolean: Show hidden parameters in the help message

    main:

    def ch_versions = channel.empty()

    //
    // Print version and exit if required and dump pipeline parameters to JSON file
    //
    UTILS_NEXTFLOW_PIPELINE (
        version,
        true,
        outdir,
        workflow.profile.tokenize(',').intersect(['conda', 'mamba']).size() >= 1
    )

    //
    // Validate parameters and generate parameter summary to stdout
    //
    def before_text = ""
    def after_text = ""
    def command = "nextflow run ${workflow.manifest.name} -profile <conda/docker/singularity/.../institute> --outdir <OUTDIR>"

    UTILS_NFSCHEMA_PLUGIN (
        workflow,
        validate_params,
        null,
        help,
        help_full,
        show_hidden,
        before_text,
        after_text,
        command,
        null
    )

    //
    // Check config provided to the pipeline
    //
    UTILS_NFCORE_PIPELINE (
        nextflow_cli_args
    )

    if (input) {
        log.info "Input file: ${input}"
    }

    emit:
    versions = ch_versions
}

/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    SUBWORKFLOW FOR PIPELINE COMPLETION
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
*/

workflow PIPELINE_COMPLETION {

    take:
    monochrome_logs // boolean: Disable ANSI colour codes in log output

    main:

    workflow.onComplete {
        completionSummary(monochrome_logs)
    }

    workflow.onError {
        log.error "Pipeline failed. The stderr of the failed task is in its work directory (.command.err)."
    }
}
`, slug, header)
}

// nfCondaEnv è environment.yml del modulo: il file conda del nodo.
func nfCondaEnv(p *Pipeline, n *Node) string {
	if n.Conda == "" || strings.Contains(n.Conda, "{") {
		return ""
	}
	path := n.Conda
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	s := string(b)
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	if !strings.HasPrefix(s, "---") && !strings.Contains(s, "yaml-language-server") {
		s = "---\n# yaml-language-server: $schema=https://raw.githubusercontent.com/nf-core/modules/master/modules/environment-schema.json\n" + s
	}
	return s
}

// nfLabel è l'etichetta di risorse nf-core del nodo.
func nfLabel(n *Node) string {
	switch c := n.CPUs; {
	case c <= 1:
		return "process_single"
	case c <= 2:
		return "process_low"
	case c <= 6:
		return "process_medium"
	}
	return "process_high"
}

// nfVersionTool è il programma di cui il modulo registra la versione.
func nfVersionTool(n *Node) string {
	var t string
	switch n.Type {
	case TypeCommand:
		t = n.Program
	case TypeScript:
		t = n.Interpreter
		if t == "" {
			if c, ok := interpreters[n.Lang]; ok {
				t = c[0]
			}
		}
	}
	if t == "" || strings.ContainsAny(t, "{}$`'\"\\ \t") || n.Container != "" || n.Host != "" {
		return ""
	}
	return t
}

func nfProcess(version, header string, p *Pipeline, n *Node, conda, primary bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	id := n.ID
	w("// %s\n// Node %s (%s)\n", header, id, n.Type)
	w("process %s {\n", nfName(id))
	w("    tag %s\n", groovyStr(n.Name()))
	w("    label '%s'\n", nfLabel(n))
	if conda {
		w("\n    conda \"${moduleDir}/environment.yml\"\n")
	}
	w("\n    input:\n    path upstream\n\n    output:\n    path '%s.*'     , emit: files\n    path 'versions.yml', topic: versions\n\n", id)
	w("    when:\n    task.ext.when == null || task.ext.when\n\n")
	w("    script:\n")
	w("    def args = task.ext.args ?: ''\n")
	if conda {
		w("    def env_active = workflow.profile.tokenize(',').intersect(['conda', 'mamba']).size() >= 1 ? 1 : 0\n")
	} else {
		w("    def env_active = 0\n")
	}
	// valori tra apici singoli per bash: ogni ' diventa '"'"'
	esc := ".toString().replace(\"'\", \"'\\\"'\\\"'\")"
	w("    def q_args = args%s\n", esc)
	w("    def q_dir = params.dir%s\n", esc)
	input := ""
	if primary {
		w("    def q_input = (params.input ?: '')%s\n", esc)
		input = "PNS_INPUT_" + sanitize(id) + "='${q_input}' "
	}
	w("    \"\"\"\n")
	w("    PNS_EXT_ARGS='${q_args}' PNS_ENV_ACTIVE=${env_active} PNS_ATTEMPT=${task.attempt} %sPNS_WORK=\"\\$PWD\" PNS_DIR='${q_dir}' %s\n\n", input, nfScript(id))
	w("    cat <<-END_VERSIONS > versions.yml\n    \"${task.process}\":\n        pipenode: %s\n", version)
	if t := nfVersionTool(n); t != "" {
		w("        %s: \"\\$( (%s --version </dev/null 2>&1 || true) | sed -n '1{s/\"//g;p}' )\"\n", nfYamlKey(t), t)
	}
	w("    END_VERSIONS\n    \"\"\"\n\n")
	w("    stub:\n    \"\"\"\n    touch %s.out\n    cat <<-END_VERSIONS > versions.yml\n    \"${task.process}\":\n        pipenode: %s\n    END_VERSIONS\n    \"\"\"\n}\n", id, version)
	return sb.String()
}

func nfYamlKey(s string) string {
	s = filepath.Base(s)
	return regexp.MustCompile(`[^A-Za-z0-9_.-]`).ReplaceAllString(s, "_")
}

func nfMetaYml(p *Pipeline, n *Node) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	desc := fmt.Sprintf("PipeNode Studio node %s (%s): %s", n.ID, n.Type, strings.ReplaceAll(n.Name(), "\n", " "))
	w("# yaml-language-server: $schema=https://raw.githubusercontent.com/nf-core/modules/master/modules/meta-schema.json\n")
	w("name: %s\n", yamlStr(strings.ToLower(nfName(n.ID))))
	w("description: %s\n", yamlStr(desc))
	w("keywords:\n  - pipenode\n  - %s\n", n.Type)
	tool := nfVersionTool(n)
	if tool == "" {
		tool = "pipenode"
	}
	w("tools:\n  - %s:\n      description: %s\n      homepage: https://github.com/guidocauli/pipenode-studio\n      licence: [\"GPL-3.0-or-later\"]\n", nfYamlKey(tool), yamlStr("Step "+n.ID+" generated by PipeNode Studio"))
	w("input:\n  - upstream:\n      type: file\n      description: Files produced by the upstream nodes\n      pattern: \"*\"\n")
	w("output:\n  files:\n    - \"%s.*\":\n        type: file\n        description: Output, stderr and port states of the node\n        pattern: \"%s.*\"\n", n.ID, n.ID)
	w("topics:\n  versions:\n    - versions.yml:\n        type: file\n        description: File containing software versions\n        pattern: \"versions.yml\"\n")
	w("authors:\n  - \"PipeNode Studio\"\n")
	return sb.String()
}

func yamlStr(s string) string {
	b, _ := json.Marshal(strings.ReplaceAll(s, "\n", " "))
	return string(b)
}

// nfValue è il valore di default di un parametro nel file di configurazione.
func nfConfig(header, slug string, rep *strings.Replacer, p *Pipeline) string {
	s := nfcoreText("nextflow.config", rep)
	var params strings.Builder
	pw := func(f string, a ...interface{}) { fmt.Fprintf(&params, f, a...) }
	pw("    // Input options\n    input                      = null\n\n")
	pw("    // PipeNode Studio options\n    dir                        = %s\n    publish_all                = false\n", groovyStr(p.Dir))
	vs := nfVars(p)
	if len(vs) > 0 {
		pw("\n    // Pipeline variables\n")
		for _, v := range vs {
			pw("    %-26s = %s\n", v.Name, nfValue(v))
		}
	}
	s = nfReplace(s, "    // TODO nf-core: Specify your pipeline's command line flags\n    // Input options\n    input                      = null\n", params.String())
	var env strings.Builder
	for _, v := range vs {
		fmt.Fprintf(&env, "    %s = \"${params.%s}\"\n", v.Name, v.Name)
	}
	s = nfReplace(s, "    JULIA_DEPOT_PATH = \"/usr/local/share/julia\"\n", "    JULIA_DEPOT_PATH = \"/usr/local/share/julia\"\n"+env.String())
	s = nfReplace(s, "    test      { includeConfig 'conf/test.config'      }\n",
		"    slurm     { process.executor = 'slurm'                 }\n    htcondor  { process.executor = 'condor'                }\n    test      { includeConfig 'conf/test.config'      }\n")
	s = nfReplace(s, "        // TODO nf-core: Update the field with the details of the contributors to your pipeline. New with Nextflow version 24.10.0\n", "")
	s = nfReplace(s, "            contribution: [], // List of contribution types ('author', 'maintainer' or 'contributor')\n", "            contribution: ['author'],\n")
	s = nfReplace(s, "    // TODO nf-core: Make a metro map and add relative path to the SVG below. See https://nf-co.re/docs/community/brand/workflow-schematics\n    // diagram      = 'docs/images/metro_map.svg'\n", "")
	s = strings.Replace(s, "/*\n~~~~", "// "+header+"\n/*\n~~~~", 1)
	return s
}

// nfReplace sostituisce un brano del template; se il template non lo contiene
// è un errore di sviluppo (un test lo verifica).
func nfReplace(s, old, new string) string {
	if !strings.Contains(s, old) {
		panic("nfcore: brano del template non trovato: " + old)
	}
	return strings.Replace(s, old, new, 1)
}

// nfSchema è nextflow_schema.json: lo schema del template nf-core con il
// parametro --input facoltativo, i parametri di PipeNode Studio e le
// variabili della pipeline.
func nfSchema(name, slug string, rep *strings.Replacer, p *Pipeline, primary *Node, sheet bool) string {
	var schema map[string]interface{}
	if err := json.Unmarshal([]byte(nfcoreText("nextflow_schema.json", rep)), &schema); err != nil {
		panic(err)
	}
	defs := schema["$defs"].(map[string]interface{})
	io := defs["input_output_options"].(map[string]interface{})
	io["required"] = []string{"outdir"}
	props := io["properties"].(map[string]interface{})
	in := props["input"].(map[string]interface{})
	if sheet {
		in["description"] = fmt.Sprintf("Samplesheet that replaces the file of the input node %q.", primary.ID)
		in["help_text"] = "Comma- or tab-separated file with a header row and one row per sample, read by the node that iterates over the samplesheet."
		delete(in, "pattern")
		if _, ok := nfSheetHeader(p, primary); !ok {
			delete(in, "schema")
		}
	} else {
		delete(in, "schema")
		delete(in, "pattern")
		in["mimetype"] = "text/plain"
		if primary != nil {
			in["description"] = fmt.Sprintf("File that replaces the file of the input node %q.", primary.ID)
			in["help_text"] = "Optional: by default the node reads " + primary.Path + "."
		} else {
			in["description"] = "Not used: the pipeline has no input node that reads a file."
			in["hidden"] = true
		}
		in["fa_icon"] = "fas fa-file"
	}
	props["dir"] = map[string]interface{}{"type": "string", "format": "directory-path", "default": p.Dir,
		"description": "Directory of the pipeline: relative paths of the nodes refer to it.", "fa_icon": "fas fa-folder"}
	props["publish_all"] = map[string]interface{}{"type": "boolean", "default": false,
		"description": "Copy the files of every node to the output directory, not only those of the final nodes.", "fa_icon": "fas fa-copy"}
	allOf := schema["allOf"].([]interface{})
	if vs := nfVars(p); len(vs) > 0 {
		vp := map[string]interface{}{}
		var req []string
		for _, v := range vs {
			m := nfVarSchema(v)
			m["fa_icon"] = "fas fa-sliders-h"
			vp[v.Name] = m
			if v.Required {
				req = append(req, v.Name)
			}
		}
		g := map[string]interface{}{"title": "Pipeline parameters", "type": "object", "fa_icon": "fas fa-sliders-h",
			"description": "Variables of the PipeNode Studio pipeline.", "properties": vp}
		if len(req) > 0 {
			sort.Strings(req)
			g["required"] = req
		}
		defs["pipeline_parameters"] = g
		allOf = append([]interface{}{allOf[0], map[string]interface{}{"$ref": "#/$defs/pipeline_parameters"}}, allOf[1:]...)
	}
	schema["allOf"] = allOf
	b, _ := json.MarshalIndent(schema, "", "    ")
	return string(b) + "\n"
}

func nfVarSchema(v Var) map[string]interface{} {
	m := map[string]interface{}{}
	if v.Desc != "" {
		m["description"] = v.Desc
	} else {
		m["description"] = "Pipeline variable " + v.Name + "."
	}
	switch v.Type {
	case "int":
		m["type"] = "integer"
		var n int64
		if _, err := fmt.Sscan(v.Value, &n); err == nil {
			m["default"] = n
		}
	case "float":
		m["type"] = "number"
		var f float64
		if _, err := fmt.Sscan(v.Value, &f); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			m["default"] = f
		}
	case "bool":
		m["type"] = "boolean"
		m["default"] = v.Value == "true" || v.Value == "1" || v.Value == "yes"
	default:
		m["type"] = "string"
		if v.Value != "" {
			m["default"] = v.Value
		}
		switch v.Type {
		case "choice":
			if len(v.Choices) > 0 {
				m["enum"] = v.Choices
			}
		case "file":
			m["format"] = "file-path"
		case "dir":
			m["format"] = "directory-path"
		}
	}
	if v.Type == "int" || v.Type == "float" {
		if v.Min != nil {
			m["minimum"] = *v.Min
		}
		if v.Max != nil {
			m["maximum"] = *v.Max
		}
	}
	return m
}

func nfBaseConfig(header, slug string) string {
	return fmt.Sprintf(`/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    pipenode/%s Nextflow base config file
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    %s
    Default resources. The resources set on the nodes in PipeNode Studio are
    in conf/modules.config and take precedence over the labels below.
----------------------------------------------------------------------------------------
*/

process {

    cpus   = { 1      * task.attempt }
    memory = { 6.GB   * task.attempt }
    time   = { 24.h   * task.attempt }

    errorStrategy = { task.exitStatus in ((130..145) + 104 + (175..177)) ? 'retry' : 'finish' }
    maxRetries    = 1
    maxErrors     = '-1'

    // Labels of the nf-core modules, assigned from the CPUs of each node
    withLabel:process_single {
        cpus   = { 1                   }
        memory = { 6.GB * task.attempt }
        time   = { 24.h * task.attempt }
    }
    withLabel:process_low {
        cpus   = { 2     * task.attempt }
        memory = { 12.GB * task.attempt }
        time   = { 24.h  * task.attempt }
    }
    withLabel:process_medium {
        cpus   = { 6     * task.attempt }
        memory = { 36.GB * task.attempt }
        time   = { 24.h  * task.attempt }
    }
    withLabel:process_high {
        cpus   = { 12    * task.attempt }
        memory = { 72.GB * task.attempt }
        time   = { 48.h  * task.attempt }
    }
    withLabel:process_long {
        time   = { 72.h  * task.attempt }
    }
    withLabel:process_low_memory {
        memory = { 1.GB * task.attempt }
    }
    withLabel:process_high_memory {
        memory = { 200.GB * task.attempt }
    }
    withLabel:error_ignore {
        errorStrategy = 'ignore'
    }
    withLabel:error_retry {
        errorStrategy = 'retry'
        maxRetries    = 2
    }
    withLabel: process_gpu {
        accelerator = { workflow.profile.contains('gpu') ? 1 : null }
    }
}
`, slug, header)
}

func nfModulesConfig(header string, p *Pipeline, ids []string, sinks map[string]bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w(`/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    Config file for defining DSL2 per module options and publishing paths
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    %s
    Available keys to override module options:
        ext.args   = Additional arguments appended to the command of a Command
                     or Script node (words separated by spaces).
    Resources, retries and publishing of each node, as set in PipeNode Studio.
----------------------------------------------------------------------------------------
*/

process {

    publishDir = [
        path: { "${params.outdir}" },
        mode: params.publish_dir_mode,
        saveAs: { filename -> filename.equals('versions.yml') ? null : filename },
        enabled: params.publish_all
    ]
`, header)
	for _, id := range ids {
		n := p.NodeByID(id)
		var lines []string
		if sinks[id] {
			lines = append(lines, "publishDir = [\n            path: { \"${params.outdir}\" },\n            mode: params.publish_dir_mode,\n            saveAs: { filename -> filename.equals('versions.yml') ? null : filename }\n        ]")
		}
		if n.Local {
			lines = append(lines, "executor = 'local'")
		}
		if c := cpusOf(p, id); c > 1 {
			lines = append(lines, fmt.Sprintf("cpus = %d", c))
		} else {
			lines = append(lines, "cpus = 1")
		}
		scaled := n.Retries > 0 && n.RetryFactor > 0 && n.RetryFactor != 1
		if m := memOf(p, id); m > 0 {
			if scaled {
				lines = append(lines, fmt.Sprintf("memory = { %d.MB * Math.pow(%g, task.attempt - 1) }", m, n.RetryFactor))
			} else {
				lines = append(lines, fmt.Sprintf("memory = '%d MB'", m))
			}
		}
		if n.Timeout > 0 && n.CanRetry() {
			if scaled {
				lines = append(lines, fmt.Sprintf("time = { %d.s * Math.pow(%g, task.attempt - 1) }", int(math.Ceil(n.Timeout)), n.RetryFactor))
			} else {
				lines = append(lines, fmt.Sprintf("time = '%ds'", int(math.Ceil(n.Timeout))))
			}
		}
		if n.Retries > 0 {
			if len(n.RetryCodes) > 0 {
				var cs []string
				for _, c := range n.RetryCodes {
					cs = append(cs, fmt.Sprint(c))
				}
				if n.Timeout > 0 {
					cs = append(cs, "124")
				}
				lines = append(lines, fmt.Sprintf("errorStrategy = { task.exitStatus in [%s] ? 'retry' : 'finish' }", strings.Join(cs, ", ")))
			} else {
				lines = append(lines, "errorStrategy = 'retry'")
			}
			lines = append(lines, fmt.Sprintf("maxRetries = %d", n.Retries))
		}
		w("\n    withName: '%s' {\n", nfName(id))
		for _, l := range lines {
			w("        %s\n", l)
		}
		w("    }\n")
	}
	w("}\n")
	return sb.String()
}

func nfTestConfig(header, slug string, full bool) string {
	kind, desc := "minimal tests", "Minimal test with the default inputs of the pipeline"
	name := "test"
	if full {
		kind, desc, name = "full-size tests", "Full test with the default inputs of the pipeline", "test_full"
	}
	limits := ""
	if !full {
		limits = "process {\n    resourceLimits = [\n        cpus: 4,\n        memory: '15.GB',\n        time: '1.h'\n    ]\n}\n\n"
	}
	return fmt.Sprintf(`/*
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    Nextflow config file for running %s
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
    %s
    Runs the pipeline on the inputs configured in PipeNode Studio (params.dir).

    Use as follows:
        nextflow run pipenode/%s -profile %s,<conda/docker/singularity> --outdir <OUTDIR>

----------------------------------------------------------------------------------------
*/

%sparams {
    config_profile_name        = '%s profile'
    config_profile_description = '%s'
}
`, kind, header, slug, name, limits, strings.ToUpper(name[:1])+name[1:], desc)
}

// nfSheetHeader legge l'intestazione del samplesheet del nodo Input.
func nfSheetHeader(p *Pipeline, n *Node) ([]string, bool) {
	if n == nil || n.Path == "" || strings.Contains(n.Path, "{") {
		return nil, false
	}
	path := n.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	line := strings.TrimRight(strings.SplitN(string(b), "\n", 2)[0], "\r")
	sep := ","
	if strings.Count(line, "\t") > strings.Count(line, ",") {
		sep = "\t"
	}
	var cols []string
	for _, c := range strings.Split(line, sep) {
		c = strings.Trim(strings.TrimSpace(c), `"`)
		if c == "" {
			return nil, false
		}
		cols = append(cols, c)
	}
	return cols, len(cols) > 0
}

func nfSchemaInput(p *Pipeline, n *Node, slug string) string {
	cols, _ := nfSheetHeader(p, n)
	props := map[string]interface{}{}
	for i, c := range cols {
		m := map[string]interface{}{"type": "string"}
		if i == 0 {
			m["pattern"] = `^\S+$`
			m["errorMessage"] = "The first column (" + c + ") must be provided and cannot contain spaces"
			m["meta"] = []string{"id"}
		}
		props[c] = m
	}
	schema := map[string]interface{}{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"$id":         "https://raw.githubusercontent.com/pipenode/" + slug + "/master/assets/schema_input.json",
		"title":       "pipenode/" + slug + " pipeline - params.input schema",
		"description": "Schema for the samplesheet provided with params.input",
		"type":        "array",
		"items":       map[string]interface{}{"type": "object", "properties": props},
	}
	if len(cols) > 0 {
		schema["items"].(map[string]interface{})["required"] = []string{cols[0]}
	}
	b, _ := json.MarshalIndent(schema, "", "    ")
	return string(b) + "\n"
}

func nfSampleExample(p *Pipeline, n *Node) string {
	if n == nil || n.Path == "" || strings.Contains(n.Path, "{") {
		return ""
	}
	path := n.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.SplitAfter(string(b), "\n")
	if len(lines) > 4 {
		lines = lines[:4]
	}
	s := strings.Join(lines, "")
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func nfReadme(header, slug, name, desc string, p *Pipeline, ids []string, primary *Node, sheet bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("# pipenode/%s\n\n<!-- %s -->\n\n## Introduction\n\n**pipenode/%s** is the Nextflow version of the PipeNode Studio pipeline *%s*: %s\n\n", slug, header, slug, name, desc)
	w("The pipeline follows the structure of the [nf-core](https://nf-co.re) template (nf-core/tools %s). Each node of the graph is a local module in `modules/local/`; the commands of the nodes are the scripts in `bin/`.\n\n", NfCoreToolsVersion)
	w("Steps of the pipeline:\n\n")
	for i, id := range ids {
		n := p.NodeByID(id)
		w("%d. `%s` — %s (%s)\n", i+1, nfName(id), strings.ReplaceAll(n.Name(), "\n", " "), n.Type)
	}
	w("\n## Usage\n\n> [!NOTE]\n> If you are new to Nextflow, please refer to [this page](https://nf-co.re/docs/get_started/environment_setup/overview) on how to set-up Nextflow. Make sure to test your setup with `-profile test` before running the workflow on actual data.\n\n")
	if sheet {
		w("Prepare a samplesheet with one row per sample, as in `assets/samplesheet.csv`, then run:\n\n```bash\nnextflow run pipenode/%s \\\n   -profile <conda/docker/singularity/.../institute> \\\n   --input samplesheet.csv \\\n   --outdir <OUTDIR>\n```\n\n", slug)
	} else {
		w("Run the pipeline with:\n\n```bash\nnextflow run pipenode/%s \\\n   -profile <conda/docker/singularity/.../institute> \\\n   --outdir <OUTDIR>\n```\n\n", slug)
	}
	w("The profiles `slurm` and `htcondor` select the corresponding executors. Relative paths in the nodes refer to `--dir` (default: the directory of the pipeline in PipeNode Studio).\n\n")
	w("> [!WARNING]\n> Please provide pipeline parameters via the CLI or Nextflow `-params-file` option. Custom config files including those provided by the `-c` Nextflow option can be used to provide any configuration _**except for parameters**_; see [docs](https://nf-co.re/docs/running/run-pipelines#using-parameter-files).\n\n")
	w("For more details, see the [usage documentation](docs/usage.md) and the [output documentation](docs/output.md).\n\n")
	w("## Credits\n\npipenode/%s was generated by [PipeNode Studio](https://github.com/guidocauli/pipenode-studio) (Guido Cauli).\n\n", slug)
	w("## Citations\n\nAn extensive list of references for the tools used by the pipeline can be found in the [`CITATIONS.md`](CITATIONS.md) file.\n\n")
	w("This pipeline uses code and infrastructure developed and maintained by the [nf-core](https://nf-co.re) community, reused here under the [MIT license](https://github.com/nf-core/tools/blob/main/LICENSE).\n\n")
	w("> **The nf-core framework for community-curated bioinformatics pipelines.**\n>\n> Philip Ewels, Alexander Peltzer, Sven Fillinger, Harshil Patel, Johannes Alneberg, Andreas Wilm, Maxime Ulysse Garcia, Paolo Di Tommaso & Sven Nahnsen.\n>\n> _Nat Biotechnol._ 2020 Feb 13. doi: [10.1038/s41587-020-0439-x](https://dx.doi.org/10.1038/s41587-020-0439-x).\n")
	return sb.String()
}

func nfUsage(slug string, p *Pipeline, primary *Node, sheet bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("# pipenode/%s: Usage\n\n## Introduction\n\nThis pipeline was exported from PipeNode Studio. The commands of the nodes read their files relative to `--dir`, so the input files must be reachable from the compute nodes (shared filesystem).\n\n", slug)
	switch {
	case sheet:
		w("## Samplesheet input\n\n`--input` is the samplesheet read by the node that iterates over the samples (default: `%s`). It is a comma- or tab-separated file with a header row and one row per sample; the first column identifies the sample:\n\n```bash\n--input '[path to samplesheet file]'\n```\n\nAn example is in `assets/samplesheet.csv`.\n\n", primary.Path)
	case primary != nil:
		w("## Input\n\n`--input` replaces the file read by the input node `%s` (default: `%s`).\n\n", primary.ID, primary.Path)
	}
	w("## Running the pipeline\n\n```bash\nnextflow run pipenode/%s --outdir ./results -profile conda\n```\n\nNextflow writes the results to `--outdir` (the files of the final nodes, or of every node with `--publish_all true`), the reports and the software versions to `<outdir>/pipeline_info`, and its working files to `work/`.\n\n", slug)
	if vs := nfVars(p); len(vs) > 0 {
		w("## Pipeline parameters\n\n| Parameter | Default | Description |\n|---|---|---|\n")
		for _, v := range vs {
			w("| `--%s` | `%s` | %s |\n", v.Name, strings.ReplaceAll(v.Value, "|", "\\|"), strings.ReplaceAll(v.Desc, "|", "\\|"))
		}
		w("\n")
	}
	w("## Core Nextflow arguments\n\n### `-profile`\n\nProfiles: `conda`, `mamba`, `docker`, `singularity`, `podman`, `shifter`, `charliecloud`, `apptainer`, `wave` for the software environments; `slurm` and `htcondor` for the executors; `test` and `test_full` to test the pipeline. Several profiles can be combined, separated by commas.\n\n### `-resume`\n\nResumes a run: the tasks whose inputs and configuration have not changed are taken from the cache.\n\n### `-c`\n\nAdditional configuration file, for example to set `process.resourceLimits` on a workstation or the queue of a cluster.\n\n## Custom configuration\n\nThe resources of each node (CPUs, memory, time, retries) are in `conf/modules.config` and can be overridden with `withName` selectors in a configuration file passed with `-c`. `ext.args` adds arguments to the command of a Command or Script node.\n")
	return sb.String()
}

func nfOutput(slug string, p *Pipeline, ids []string, sinks map[string]bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("# pipenode/%s: Output\n\n## Introduction\n\nThis document describes the output produced by the pipeline. The files are written to the directory given with `--outdir`.\n\n## Pipeline overview\n\nEach node produces files named after its identifier: `<node>.out` (output), `<node>.err` (stderr) and, for nodes with several output ports, the state of the ports.\n\n", slug)
	w("| Node | Type | Published by default |\n|---|---|---|\n")
	for _, id := range ids {
		n := p.NodeByID(id)
		pub := "with `--publish_all true`"
		if sinks[id] {
			pub = "yes"
		}
		w("| `%s` | %s | %s |\n", id, n.Type, pub)
	}
	w("\n### Pipeline information\n\n<details markdown=\"1\">\n<summary>Output files</summary>\n\n- `pipeline_info/`\n  - Reports generated by Nextflow: `execution_report.html`, `execution_timeline.html`, `execution_trace.txt` and `pipeline_dag.html`.\n  - Parameters used by the pipeline run: `params.json`.\n  - Software versions: `%s_software_versions.yml`.\n\n</details>\n\n[Nextflow](https://www.nextflow.io/docs/latest/tracing.html) provides excellent functionality for generating various reports relevant to the running and execution of the pipeline. This will allow you to troubleshoot errors with the running of the pipeline, and also provide you with other information such as launch commands, run times and resource usage.\n", slug)
	return sb.String()
}

func nfChangelog(slug, version string) string {
	return fmt.Sprintf("# pipenode/%s: Changelog\n\nThe format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/)\nand this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).\n\n## v1.0.0dev\n\nInitial release of pipenode/%s, exported from PipeNode Studio %s on the [nf-core](https://nf-co.re/) template.\n", slug, slug, version)
}

func nfCitations(slug, version string, p *Pipeline, ids []string) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("# pipenode/%s: Citations\n\n", slug)
	w("## [nf-core](https://pubmed.ncbi.nlm.nih.gov/32055031/)\n\n> Ewels PA, Peltzer A, Fillinger S, Patel H, Alneberg J, Wilm A, Garcia MU, Di Tommaso P, Nahnsen S. The nf-core framework for community-curated bioinformatics pipelines. Nat Biotechnol. 2020 Mar;38(3):276-278. doi: 10.1038/s41587-020-0439-x. PubMed PMID: 32055031.\n\n")
	w("## [Nextflow](https://pubmed.ncbi.nlm.nih.gov/28398311/)\n\n> Di Tommaso P, Chatzou M, Floden EW, Barja PP, Palumbo E, Notredame C. Nextflow enables reproducible computational workflows. Nat Biotechnol. 2017 Apr 11;35(4):316-319. doi: 10.1038/nbt.3820. PubMed PMID: 28398311.\n\n")
	w("## Pipeline tools\n\n- [PipeNode Studio](https://github.com/guidocauli/pipenode-studio)\n\n  > Cauli G. PipeNode Studio: design, verification and execution of node-based pipelines. Software, version %s.\n\n", version)
	tools := map[string]bool{}
	for _, id := range ids {
		if t := nfVersionTool(p.NodeByID(id)); t != "" {
			tools[filepath.Base(t)] = true
		}
	}
	if len(tools) > 0 {
		var ts []string
		for t := range tools {
			ts = append(ts, "`"+t+"`")
		}
		sort.Strings(ts)
		w("- Programs used by the nodes: %s. Please cite them as indicated by their authors.\n\n", strings.Join(ts, ", "))
	}
	w("## Software packaging/containerisation tools\n\n- [Anaconda](https://anaconda.com)\n\n  > Anaconda Software Distribution. Computer software. Vers. 2-2.4.0. Anaconda, Nov. 2016. Web.\n\n")
	w("- [Bioconda](https://pubmed.ncbi.nlm.nih.gov/29967506/)\n\n  > Grüning B, Dale R, Sjödin A, Chapman BA, Rowe J, Tomkins-Tinch CH, Valieris R, Köster J; Bioconda Team. Bioconda: sustainable and comprehensive software distribution for the life sciences. Nat Methods. 2018 Jul;15(7):475-476. doi: 10.1038/s41592-018-0046-7. PubMed PMID: 29967506.\n\n")
	w("- [BioContainers](https://pubmed.ncbi.nlm.nih.gov/28379341/)\n\n  > da Veiga Leprevost F, Grüning B, Aflitos SA, Röst HL, Uszkoreit J, Barsnes H, Vaudel M, Moreno P, Gatto L, Weber J, Bai M, Jimenez RC, Sachsenberg T, Pfeuffer J, Alvarez RV, Griss J, Nesvizhskii AI, Perez-Riverol Y. BioContainers: an open-source and community-driven framework for software standardization. Bioinformatics. 2017 Aug 15;33(16):2580-2582. doi: 10.1093/bioinformatics/btx192. PubMed PMID: 28379341; PubMed Central PMCID: PMC5870671.\n\n")
	w("- [Docker](https://dl.acm.org/doi/10.5555/2600239.2600241)\n\n  > Merkel, D. (2014). Docker: lightweight linux containers for consistent development and deployment. Linux Journal, 2014(239), 2. doi: 10.5555/2600239.2600241.\n\n")
	w("- [Singularity](https://pubmed.ncbi.nlm.nih.gov/28494014/)\n\n  > Kurtzer GM, Sochat V, Bauer MW. Singularity: Scientific containers for mobility of compute. PLoS One. 2017 May 11;12(5):e0177459. doi: 10.1371/journal.pone.0177459. eCollection 2017. PubMed PMID: 28494014; PubMed Central PMCID: PMC5426675.\n")
	return sb.String()
}

func nfTestFile(slug string) string {
	return fmt.Sprintf(`nextflow_pipeline {

    name "Test pipeline"
    script "../main.nf"
    tag "pipeline"

    test("-profile test") {

        when {
            params {
                outdir = "$outputDir"
            }
        }

        then {
            // stable_path: All files + folders in ${params.outdir}/ with a stable path (including file name)
            def stable_path = getAllFilesFromDir(params.outdir, relative: true, includeDir: true, ignore: ['pipeline_info/*.{html,json,txt}'])
            // stable_content: All files in ${params.outdir}/ with stable content
            def stable_content = getAllFilesFromDir(params.outdir, ignoreFile: 'tests/.nftignore')
            assert workflow.success
            assertAll(
                { assert snapshot(
                    // software versions, without the version of Nextflow
                    removeNextflowVersion("$outputDir/pipeline_info/%s_software_versions.yml"),
                    // All stable path name, with a relative path
                    stable_path,
                    // All files with stable contents
                    stable_content
                ).match() }
            )
        }
    }
}
`, slug)
}

func nfUtilsMeta(slug string) string {
	return fmt.Sprintf(`# yaml-language-server: $schema=https://raw.githubusercontent.com/nf-core/modules/master/subworkflows/yaml-schema.json
name: "pipeline_initialisation"
description: Initialisation and completion of the pipenode/%s pipeline
keywords:
  - utility
  - pipeline
  - initialise
  - completion
components:
  - utils_nfschema_plugin
  - utils_nfcore_pipeline
  - utils_nextflow_pipeline
  - completionsummary
input:
  - version:
      type: boolean
      description: Display version and exit
  - validate_params:
      type: boolean
      description: Validate the parameters against the schema at runtime
  - monochrome_logs:
      type: boolean
      description: Do not use coloured log outputs
  - nextflow_cli_args:
      type: list
      description: Positional Nextflow command line arguments
  - outdir:
      type: string
      description: The output directory where the results will be saved
  - input:
      type: string
      description: Input file that replaces the file of the main input node
  - help:
      type: boolean
      description: Display the help message and exit
  - help_full:
      type: boolean
      description: Show the full help message
  - show_hidden:
      type: boolean
      description: Show hidden parameters in the help message
output:
  - versions:
      type: file
      description: Software versions of the initialisation
      pattern: "versions.yml"
authors:
  - "PipeNode Studio"
maintainers:
  - "PipeNode Studio"
`, slug)
}
