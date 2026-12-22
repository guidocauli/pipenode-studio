# Changelog

PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>

All notable changes to PipeNode Studio (called DataPipe up to version 2026.12.5) are listed here, newest first. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are `year.month.number`. The release notes of each version (in English and Italian) are in `.github/release-notes/`.

## [Unreleased]

### Added
- **Galaxy**: files of any format can always be used; a type different from the expected one is a warning (not an error) with the type it will be uploaded as, and the upload datatype accepts any Galaxy datatype typed by hand (GUI and browser editor).
- **Galaxy**: when a workflow input does not declare its datatype, the types mentioned in its description (e.g. "paired-end raw reads in fastqsanger or fastqsanger.gz format", also "fastqsanger(.gz)") are used as expected types, marked "from the description"; HTML entities in descriptions are decoded.

## [2026.12.15] — 2026-12-22

### Added
- **Galaxy workflow data**: inspector section with, for each data input, the expected type (declared or inferred from the receiving tools), compatible extensions, the author's description, the connected source and its compatibility; files (several, with glob search, for collections) and URLs written to a connected Input node; datatype on upload (`gx_formats`); test data from the workflow `-tests.yml` file (also downloaded with IWC workflows). Same section in the browser editor.
- **Galaxy uploads**: datatype from the workflow when compatible with the file, CSV converted to tabular, URLs downloaded by Galaxy, collection lists with identifiers (`id<TAB>file`, `id<TAB>forward<TAB>reverse`) and globs; Planemo `job.yml` with identifiers, pairs, filetypes and `location`.
- **Parameter checks**: limits and allowed values of Galaxy workflow parameters, checked in the inspector, in the browser editor and in the server check together with the file types.
- **CLI**: `pipenode galaxy run` accepts URLs and globs in `--input`, `--format label=type` and `--test N`; `inspect` shows inferred types, descriptions and parameter limits.
- **File chooser**: editable path (Enter, `~`, globs), breadcrumbs, places and recent folders, extension filters, glob search in the subtree (`**` supported), multiple selection, hidden files, new folder, overwrite confirmation; used by every open, save and folder dialog.

## [2026.12.14] — 2026-12-21

### Added
- **Galaxy node**: imports a Galaxy workflow (`.ga` or gxformat2, from a file, a published/shared workflow page, the API or GitHub) as a node with one port per data or collection input and the workflow parameters in the inspector. **Check on the server** evaluates it before the run (tools and versions on the server, also in subworkflows and hidden tools, required inputs and parameters, API key, pause steps) with the outcome *runnable*, *runnable with differences* or *not runnable*; also part of `pipenode check`. Execution on a configured server through the Galaxy API: workflow imported once per content, dedicated history, uploads (datasets, lists, lists of pairs from `_1/_2` or `_R1/_R2`), invocation with job states, failed jobs with exit code and stderr, cancellation on the server, labelled outputs (or the visible history datasets) downloaded and listed on `out`; invocation report, jobs and metrics, Galaxy RO-Crate and server links in the history and RO-Crate; run history per node. Local execution with Planemo (`planemo run`). Exported as a `pipenode galaxy run` step; browser editor support. New `pipenode galaxy inspect | check | fetch | node | run | history` commands. File format version 8. Tested against Galaxy 25.1 and usegalaxy.it (26.1).
- **Galaxy job summary**: per tool wall time, CPU time, memory peak, allocated memory and cores, with totals and a flag when the server allocates far more memory than used; in the inspector, in the node message and in the HTML run report.
- **Nested Galaxy RO-Crate**: the Workflow Run Crate exported by Galaxy is extracted into the PipeNode RO-Crate as a nested crate linked to the node action.

## [2026.12.13] — 2026-12-18

### Added
- **nf-core node**: runs an nf-core or Nextflow pipeline as a step — from the nf-co.re catalogue (search by name, description or topic, releases; cached for one day and available offline), any repository (GitHub, GitLab, Bitbucket) or a local folder. Revision, profiles and parameters; the *Parameter form* reads `nextflow_schema.json` (groups, types, allowed values, defaults, required and hidden parameters) and values are converted to the schema types. The samplesheet comes from the upstream node (relative paths made absolute); the output is the list of the result files. Runs with `-resume` in a persistent launch folder, shows the processes completed, cached, running and failed from the trace, reports failed processes with exit code and log lines; MultiQC, execution report, timeline and DAG linked in the inspector, copied to the history and included in the RO-Crate; run history per node. Offline execution of a copy downloaded with `nf-core pipelines download` (configurations and Singularity/Docker images) or `git clone`. On a cluster Nextflow uses the Slurm/HTCondor executor with the queue limits of the pipeline. Exported as a bash step in every export format. Also in the browser editor. New `pipenode nfcore search | params | download | node | history` command.
- **Large-scale cluster runs**: maximum number of queued jobs (`max_queued`, default 1000) and submission rate (`submit_rate`, default 10/s); the state of all running jobs is queried with one `squeue`/`sacct` or `condor_q` call per cycle; **job arrays** for *For each* nodes (`sbatch --array` with `%N`, HTCondor `queue N` with `max_materialize`), split by the queue limit, resuming only the failed items.
- **Memory-aware scheduler**: the pool reserves memory (node memory limit, `max_memory`, default 90% of the machine) together with cores; items of a *For each* reserve resources one by one; a large node waiting too long is no longer overtaken indefinitely.
- **Resume and data on disk**: large item outputs of a *For each* are spilled to disk and assembled in order; checkpoints are synced to disk (fsync) before the atomic rename.

### Changed
- **Nextflow export** follows the complete nf-core template (nf-core/tools 4.2.2) and passes `nf-core pipelines lint` without failures: `workflows/`, initialisation and completion subworkflows, local modules with `meta.yml` and `environment.yml`, `conf/base.config`, `conf/modules.config` with per-process resources and `ext.args`, `conf/test.config`, nf-schema validation, `--input` samplesheet with `assets/schema_input.json`, topic-channel software versions, nf-test tests and documentation. Requires Nextflow 25.10.4 or later.
- **Nextflow engine**: local runs cap process requests to the cores and memory of the machine (`executor` and `process.resourceLimits`); the Nextflow 26 log format is recognised.
- File format version 7 (nf-core node, job arrays, `max_memory`, `max_queued`, `submit_rate`).

## [2026.12.12] — 2026-12-09

### Added
- **Inspector**: hidden and shown with F4, the toolbar icon or its close button, and detachable into a separate window; its options are arranged in collapsible sections whose state is remembered.
- **Multiple editing**: with several nodes selected, the inspector edits the options common to the selection (all the options of the type for nodes of the same type, the shared options for different types); differing values are listed and left empty, a change applies to every selected node and is undone in one step.
- **Node groups**: *Group* (Ctrl+G) gathers the selected nodes in a frame with name, optional description and colour; a group can be collapsed into a single box exposing its boundary ports ("node · port"), moved, edited in the inspector together with the common options of its nodes, and separated with *Ungroup* (Ctrl+Shift+G). Groups are purely graphical (`groups` section of the file, no change of file format version) and are shown, collapsed, expanded, moved and ungrouped in the browser editor as well.

## [2026.12.11] — 2026-12-09

### Added
- **Context menu of the nodes** (right click): Cut, Copy, Paste, **Paste over**, Duplicate, Delete, *First row as header* and *Export the result*; on the canvas background, Paste at the clicked point and Select all. *Paste over* replaces the settings of a node with those of the copied node of the same type, after a confirmation, keeping identifier, position and connections (undoable). Cut (Ctrl+X) and Paste over are also in the *Edit* menu.
- **Merge line by line**: the Merge node joins the corresponding lines of the active branches, in port order, with a separator of any length (`\t`, `\n` and `\\` escapes; like `paste`), also in the bash, Python and CWL exports. File format 6.
- **Table view header**: the table view of a result can use the first row as column header or as data (numbered columns); the choice is saved with the node.
- **Export of node results** as TXT, CSV, TSV, ODS (OpenDocument) and XLSX (Excel), from the context menu and the table view; spreadsheets keep numbers as numbers and have a bold, frozen header. ODS and XLSX are written without external libraries.
- **Download page on the website**: the *Download* button and menu item open a page of the site that lists the files of the latest GitHub release by operating system (Windows, macOS, Linux, source code and manuals), with direct download links, sizes and the visitor's system first. The list is built with the site and refreshed in the browser from the GitHub API; the site is rebuilt at the end of every release.

## [2026.12.10] — 2026-12-08

### Added
- **Node type icons**: each node type has its own drawn icon (Input, Command, Script, Condition, Merge, Logic gate, Output, For each, Repeat, Sub-pipeline) in the palette, the *Add node* menu, the canvas, the inspector and the browser editor.
- **Run as**: a default user for the programs of the project (pipeline settings; empty = the user who starts PipeNode Studio) and a specific user per node (Command, Script, For each, Repeat, Input from a command); `root` means elevated privileges. The user is switched with a method and options for each operating system — pkexec, sudo, doas or run0 on Linux and BSD, osascript or sudo on macOS, gsudo or sudo on Windows — and passwords are always asked by the system, never by PipeNode Studio. Such nodes run in the live preview only with a non-interactive method (`sudo -n`, `doas -n`), never on the cluster; they are marked in the canvas and in the authorisation request and checked by `pipenode check`; shell and Python exports keep the switch. File format 5.
- **Draggable dialogs and wizards**: every modal window, including the file chooser, is moved by dragging its background, title or labels, and stays at least partly inside the main window.

### Changed
- **Interactive tutorial** rewritten: 16 shorter steps that also cover the modal windows (node wizards, new variable, shell command import, save), with the tutorial panel at the top of each window; the texts to enter are already written in the fields, the **Insert** button performs the changes of a step, steps inside windows advance by themselves, and **Previous step** closes the open windows and undoes the operations of the step it returns to. The new pipeline also counts the errors with an imported `sort | uniq -c`.
- **Application icon while running**: on Linux/X11 every window has the class `PipeNode Studio` (matching `StartupWMClass` of the desktop entry), so the taskbar shows the program icon also for the manual window; on macOS the Dock shows the icon also for the binary started outside the app bundle.

### Fixed
- The core meter in the toolbar could be drawn outside the window until the next layout.

## [2026.12.9] — 2026-12-08

### Added
- **Nextflow engine for the full run** (pipeline settings → *Full run engine*, or `pipenode run --executor nextflow`): the pipeline is exported in the nf-core style and executed with `nextflow run -resume`, with the profile of the queue manager and optional `nextflow run` options (reports, cloud executors, Kubernetes). Task progress, outputs, retries and errors appear in the canvas as with the internal engine; nodes already completed are taken from the Nextflow cache in later runs.

- **For each over a samplesheet** (CSV/TSV with a header, quoted fields; `{item}` is the first field, `{col:NAME}` any column) and **over groups of lines** with the same key (line, fields or regular expression, as in logic gates). Supported by the full run, the Nextflow engine and the bash, step-based and Python exports.
- **Items per job** for *For each* nodes on Slurm or HTCondor: several items run in sequence in a single job, with separate results per item.
- Example *Per-sample quality control (samplesheet)* (bioinformatics), with four samples and a summary per condition.
- File format 4, used only by pipelines with samplesheets, groups, batches or the Nextflow engine.
- **Resume per item** in *For each* nodes: items already completed are not run again when an interrupted run is resumed, nor in the later attempts of the same run.
- **HTML run report** (history → *HTML report*, `pipenode run --report file.html`, `pipenode history --report id`): summary, timeline, times and resources per node, errors with stderr, outputs with SHA-256; the history now keeps the start of stderr of failed nodes and the job of each node.

### Changed
- **Nextflow export in the nf-core style**: one module per node in `modules/local/`, step scripts in `bin/`, parameters in `nextflow.config` and `nextflow_schema.json` (types, limits, choices), strict syntax checked with `nextflow lint`. Data pass between processes as files, so no shared work folder is needed and `-resume` works per node; results are published to `--outdir` (`--publish_all true` for every node). Requires Nextflow 24.04 or later.
- The bash and step exports of *For each* nodes over files pass absolute, normalised paths to `{file}`, as the full run does (previously `dir/../data/x` instead of `data/x`).

## [2026.12.8] — 2026-12-07

### Changed
- Python 3 export: the memory limit is applied on all systems — on Linux and macOS by checking the memory of the process group (on macOS through `ps`), on Windows through a job object that also terminates the processes left over.
- Site: Repeat node, retries and Python export in the presentation, with the *GC baseline* example.

## [2026.12.7] — 2026-12-07

### Added
- **Repeat node**: runs its body (command, script or sub-pipeline) on its own output until a condition, checked after each iteration (repeat until) or before (repeat while): data unchanged (convergence), regular expression, number of lines, empty data, exit code or command, optionally negated; mandatory iteration limit (`max_iter`, default 10) and optional error when it is reached (`max_fail`); constant inputs `in2`… and the `{iter}` placeholder. The preview stops at 5 iterations.
- **Retries after an error** for Command, Script, For each and Repeat nodes, in the full run: `retries`, `retry_codes` (memory limit and timeout always trigger a retry) and `retry_factor`, which multiplies memory limit and timeout at each attempt.
- Exports: loops and retries run in the steps of bash and make; Snakemake (`retries`, resources by attempt), Nextflow (`errorStrategy`, `maxRetries`, `memory` and `time` by attempt) and HTCondor DAGMan (`RETRY`, `$(RETRY)`, POST script for the retry codes) retry natively; CWL and Galaxy, which have no loops, get the Repeat node unrolled up to `max_iter` with `when` gates.
- Examples: *Repeated URL decoding* (advanced) and *GC baseline* with iterative sigma clipping (bioinformatics).
- **Python 3 export** (`export --format python`, also in the interface and in the browser editor): a standalone script that uses the standard library only and needs neither awk, sed nor coreutils, so it also runs on Windows. It contains the pipeline description and an engine with all node types, conda environments, SSH (including file transfer) and container nodes, timeouts, memory limit on Linux, retries and Repeat nodes; options `--set`, `--dir` and `--jobs` for independent nodes in parallel. Its results match the full run on all the examples.

### Changed
- File format 3, used only by pipelines with Repeat nodes or retries.
- The bash export applies the node timeouts (`timeout` from coreutils, `gtimeout` on macOS), as the full run does; an exported script that fails exits with the exit code of the failed node.
- Documentation, site and in-app help in a formal, impersonal register.

## [2026.12.6] — 2026-12-07

### Changed
- **New name: PipeNode Studio** (previously DataPipe, a name already used by other software). The command is `pipenode` (with `pns` as a shortcut on Linux), the repository `guidocauli/pipenode-studio`, the site `guidocauli.github.io/pipenode-studio`, the application ID `it.guidocauli.pns`, the environment variables `PNS_*`, the file format key `pipenode:`, the folder next to the pipeline `.pipenode/`, the user examples folder `~/PipeNodeStudio/examples`.
- **Compatibility with DataPipe**: `.pipe.yaml` files with `datapipe:` open as they are (and are saved with `pipenode:`); the `DATAPIPE_*` variables still apply when the `PNS_*` ones are not set, and node processes get both `PNS_CPUS` and `DATAPIPE_CPUS`; the run history in `.datapipe/runs`, the configuration and cache folders (modules, templates, Galaxy servers, conda environments, results), the secrets in the keyring and the interface preferences of DataPipe are used until the new ones exist. The Linux packages replace the `datapipe` package, the Windows installer removes DataPipe, `install.sh` removes the files of the previous name; the menu entry written by DataPipe for the user is removed.

## [2026.12.5] — 2026-12-07

### Added
- **Resume of interrupted runs**: the full run saves the result of every node (checkpoint); `run --resume` (or **Resume** in the interface) reruns only what did not complete. `datapipe checkpoint` shows or clears what is saved.
- **Run profile**: time, CPU, peak memory and cores of every node with a Gantt chart (`run --profile`, **Profile** in the interface and in the history).
- **Memory limit** per node (`mem_limit`, in MB): the node is stopped if it exceeds it (process group on Linux and macOS, job object on Windows).
- **Cluster execution** on **Slurm** and **HTCondor**: command, script and *For each* nodes become jobs, with queued/running state and job number on the canvas; cores, memory and timeout become resource requests; `local` keeps a node on the DataPipe machine; `run --cluster`.
- **Shared result cache** for a group on a common filesystem (`DATAPIPE_SHARED_CACHE` or the pipeline settings).
- **Conda environment per node** (`conda: environment.yml`), created with micromamba, mamba or conda and pinned by a platform **lockfile** written next to it; exports create the environment from the lockfile where they run.
- `datapipe lock` (**Pin versions**): regenerates the conda lockfiles and pins container images to their digest.
- **RO-Crate** (Workflow Run Crate 0.5) and **W3C PROV-JSON** export of a recorded run (`history --crate`, `history --prov`).
- **Nextflow** (DSL2, with `standard`, `slurm` and `htcondor` profiles) and **CWL v1.2** export; folder formats download as a zip from the browser editor.
- **Typed parameters**: variables with type (int, float, bool, choice, file, folder), description and requirement, checked by `--set`, sub-pipelines and the full run.
- **Module library**: a pipeline is published as an immutable version with the local files it uses (`datapipe module publish`, **Publish as module**); other pipelines use it as `module:name@^1.2` from a project, group (`DATAPIPE_MODULES`) or personal library. Sub-pipeline files can also carry a version constraint (`file.pipe.yaml@^1`).
- **Visual diff** between versions of a pipeline (saved file, git commit, another file), with changed nodes highlighted on the canvas; `datapipe diff`, usable as a git diff driver.
- **Git integration**: history of the pipeline file, restore of a revision, commit together with the conda environments (`datapipe git log|commit`).
- **Format versions with migrations**: files are saved with the lowest format version that describes them (1 or 2), so older DataPipe versions refuse files using newer features instead of silently dropping them; `datapipe check` reports unknown fields with their line number.
- Continuous integration (lint, `go vet` for Linux/Windows/macOS, race-detector tests, GUI tests, CWL runs with cwltool) and weekly fuzzing of the file format, the argument parser, the one-liner import, version constraints and logic gates.
- `CONTRIBUTING.md`, this changelog and the documentation site.
- **Guided error messages**: when a node fails, the preview explains the probable cause (no match for grep, missing program, Python module or R package, permissions, timeout, memory, Windows line endings, SSH, container images, conda…) and offers a one-click fix where possible; the same in the browser editor and in `datapipe run`.
- **Interactive tutorial** (native interface and browser editor): builds, tries, runs and saves a pipeline step by step, with the area to use highlighted; offered on the first start, then Shift+F1.
- **Recovery** lists every pipeline left unsaved after a crash, warns when the file on disk is newer and can compare the two; the browser editor also keeps a copy of unsaved changes and offers to restore it.
- **Accessibility**: interface size and high contrast, keyboard navigation of the canvas (Page Down/Up, arrows, + − 0), **Connect to** in the inspector to link nodes without dragging; in the browser editor focusable nodes with screen-reader labels, announced status, focus kept in dialogs, system contrast and reduced-motion preferences.
- **Documentation site home** (English and Italian): presentation with the main window, the biological applications (sequencing QC, variants, genomics, proteomics, clusters, reproducibility) linked to the `examples/bio` pipelines and the manual, and a screenshot gallery.
- **Menu bar** in the native interface: File, Edit, View, Pipeline, Run, Versions and Help, with icons, keyboard shortcuts (new: Ctrl+N, Ctrl+Shift+S, Ctrl+E, Ctrl+Q) and items enabled according to the state; Add node submenu, pipeline settings, About dialog. In text fields copy, paste, undo and select all act on the text.
- **Open example…** (GUI, browser editor, Ctrl+Shift+E) and `datapipe examples [list|install|path]`: the examples are built into the program, grouped (basic, advanced, bioinformatics) and copied to `~/DataPipe/examples` (or `DATAPIPE_EXAMPLES`), where they run and changes are saved; files already copied are kept unless restored.
- **macOS installer** `datapipe-macos.pkg`: the app in Applications, examples and manuals in `Library/DataPipe`, for all users or only the current one; the `.dmg` also contains the installer and the `Examples` folder, and the app carries the examples in its resources. Windows: Start menu shortcut to the examples.
- **Screenshots** of the manual and of the site updated with the menu bar; new ones of the File menu and of *Open example…*.
- **Build and release workflows**: every push to `main` builds all the packages as downloadable artifacts; *prepare-release* makes a release in one click (version, changelog, notes, tag, packages).

### Changed
- DataPipe is now free software under the **GNU Affero General Public License v3.0 or later** (`LICENSE`, also installed by the packages).
- The bioinformatics examples use the `conda` field: the environment is created by DataPipe on the first run and pinned by `examples/bio/environment.linux-64.lock`.
- The browser editor can pass variables to sub-pipelines (it could not before).

### Fixed
- The buttons and texts of the toolkit's own dialogs (Yes/No of confirmations, Open/Save/Cancel and folders of the file dialogs) were always in English or in the system language: they now follow the interface language.
- A file with an empty item in `nodes:` crashed DataPipe; it is now reported as an error.
- Text values starting with an empty line or a space lost them when the pipeline was saved.
- A long pipeline path widened the inspector and cut off the fields on the right.

## [2026.12.4] — 2026-12-04

### Added
- User manual in PDF (English and Italian), attached to the release and included in every package and in the Windows installer; new chapters on the file format, the examples, bioinformatics and every command of the command line.
- Advanced examples (web traffic, security correlation, inventory check, disk usage) and bioinformatics examples (FASTQ quality control, variant comparison, genome GC, proteomics).
- Logic gates: the field separator can be written as `\t`.

### Fixed
- The status labels of the preview no longer cover the first line of the output.
- The history no longer records an error message as the version of a program.

## [2026.12.3] — 2026-12-04

### Added
- Input from a command (with limits of lines, bytes and seconds) or from a stream (character device, FIFO).
- Logic gates on streams: union, intersection, exclusion, XOR and "in at least K inputs", by line, fields or regular expression.
- Optional wizards for every node type; regular expression tester (RE2, POSIX ERE, grep -E/-P/BRE).
- **Run up to here** for every node; `run --until id`.

## [2026.12.2] — 2026-12-04

### Changed
- Toolbars with icons, names and descriptions in the tooltips.
- On Linux the portable binary registers its menu entry and icons for the user on first start.

## [2026.12.1] — 2026-12-04

First public release.

### Added
- Graphical editor of node pipelines with live preview (native interface and browser editor), in English and Italian, with a built-in manual.
- Nodes for any program, inline scripts, conditions, merges, *For each* and sub-pipelines; local, SSH or container execution; multiple cores with input splitting.
- Persistent result cache, run history with SHA-256 provenance, secret variables in the system keyring.
- Export to bash, make, Snakemake, HTCondor DAGMan and Galaxy (usegalaxy.it or custom servers); scheduling with systemd or cron.
- Installers for Linux (.deb, .rpm, Arch), Windows and macOS.

[Unreleased]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.11...HEAD
[2026.12.11]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.10...v2026.12.11
[2026.12.10]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.9...v2026.12.10
[2026.12.9]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.8...v2026.12.9
[2026.12.8]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.7...v2026.12.8
[2026.12.7]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.6...v2026.12.7
[2026.12.6]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.5...v2026.12.6
[2026.12.5]: https://github.com/guidocauli/pipenode-studio/compare/v2026.12.4...v2026.12.5
[2026.12.4]: https://github.com/guidocauli/pipenode-studio/releases/tag/v2026.12.4
[2026.12.3]: https://github.com/guidocauli/pipenode-studio/releases/tag/v2026.12.3
[2026.12.2]: https://github.com/guidocauli/pipenode-studio/releases/tag/v2026.12.2
[2026.12.1]: https://github.com/guidocauli/pipenode-studio/releases/tag/v2026.12.1
