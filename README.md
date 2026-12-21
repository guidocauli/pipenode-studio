# PipeNode Studio

**PipeNode Studio 2026.12.14 — Guido Cauli <guido.cauli@gmail.com>**

*[Leggi in italiano](README.it.md)* · [Documentation](https://guidocauli.github.io/pipenode-studio/en/manual/) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md)

[![ci](https://github.com/guidocauli/pipenode-studio/actions/workflows/ci.yml/badge.svg)](https://github.com/guidocauli/pipenode-studio/actions/workflows/ci.yml)

PipeNode Studio is a graphical editor of node pipelines for Linux, Windows and macOS. Each node is an installed program (a binary, a bash or python script, any interpreter) or a construct: condition, merge, "for each" loop, sub-pipeline. The output preview of every node is updated in real time during editing.

The interface is available in **English** and **Italian**, with a user manual built into the program: **?** in the toolbar or F1 (in the browser editor, **?** opens it in a new tab; from the terminal, `pipenode manual`). Every button explains itself in a tooltip.

## Key features

- **Results are visible while the pipeline is built.** At every change each node shows its output on a sample of the data: filters, thresholds and regular expressions are tuned by observing their effect, without write–run–fix cycles.
- **From prototype to production without rewriting.** The same pipeline becomes a Snakemake, Nextflow, CWL, Galaxy or HTCondor DAGMan workflow, or a standalone bash or Python script: it is designed with the preview and executed with the tool adopted by the group or the computing centre.
- **Bioinformatics with the usual tools.** Any bioconda program or container image becomes a node, with the conda environment created and pinned by PipeNode Studio: FASTQ quality control, variant comparison, proteomics, iterative estimates up to convergence.
- **Shell one-liners become documented pipelines.** A `grep | sort | uniq -c` chain is imported as a readable, editable graph; log reports, inventory-versus-monitoring checks, lists of addresses or accounts are maintained over time instead of remaining in the terminal history.
- **Automation for system administration.** Execution over SSH on remote hosts without agents, scheduling with systemd timers or cron, folder watching and email notifications; a default user for the project and a user per step, elevated privileges included, with the method of each system (pkexec, sudo, doas or run0 on Linux, osascript on macOS, gsudo on Windows); the exported script runs on servers without PipeNode Studio, Windows included.
- **Set comparisons with logic gates.** Intersections, differences and "at least K of N" conditions on lines, fields or regular expressions: variants shared by several samples, hosts present in the inventory but missing from monitoring, accounts defined on a single server.
- **Documented reproducibility.** Conda lockfiles, container digests, SHA-256 hashes of inputs and outputs, RO-Crate and W3C PROV export: the methods section of a publication or the evidence for an audit are obtained from the run itself.
- **From the laptop to the cluster.** Locally with multiple cores and a cache, on Slurm or HTCondor with the resources set for each node; failed steps are retried with memory and time increased at every attempt.
- **Teaching and training.** The data flow is visible and every step shows its effect immediately: a concrete introduction to workflows also for those who do not program, with an interactive tutorial and ready-made examples.

> Up to version 2026.12.5 the program was called **DataPipe**. Files, settings, run history, environment variables (`DATAPIPE_*`) and conda environments of DataPipe keep working; the new packages replace the old one (details in the [changelog](CHANGELOG.md)).

## Installation

| System | File | How |
| --- | --- | --- |
| Debian, Ubuntu | `pipenode_2026.12.14-1_amd64.deb` (or `arm64`) | `sudo apt install ./pipenode_2026.12.14-1_amd64.deb` |
| RHEL, AlmaLinux, Fedora | `pipenode-2026.12.14-1.x86_64.rpm` (or `aarch64`) | `sudo dnf install ./pipenode-2026.12.14-1.x86_64.rpm` |
| Arch Linux | `pipenode-2026.12.14-1-x86_64.pkg.tar.zst` (or `aarch64`) | `sudo pacman -U pipenode-2026.12.14-1-x86_64.pkg.tar.zst` |
| Any Linux | `pipenode-linux.tar.gz` | unpack, then `./install.sh` (for the user, in `~/.local`) or `sudo ./install.sh --system` (in `/usr/local`); `--uninstall` removes it |
| Windows | `pipenode-windows-setup.exe` | run the installer; a desktop shortcut, the PATH entry and "Open with" for `.yaml` files are optional; uninstallation is performed from Settings → Apps |
| macOS | `pipenode-macos.pkg` | run the installer, which installs PipeNode Studio in Applications and examples and manuals in `Library/PipeNodeStudio`, for all users or for the current user only (`~/Applications`, `~/Library/PipeNodeStudio`); on first start, select right click → Open (the application is not notarised) |
| macOS | `pipenode-macos.dmg` | contains the same installer, or drag PipeNode Studio to Applications; the `Examples` folder and the manuals are beside it |

Every installer adds PipeNode Studio to the applications menu with its icon.

The examples are installed with every package (`/usr/share/doc/pipenode/examples` on Linux, `C:\Program Files\PipeNodeStudio\examples` on Windows with a Start menu shortcut, `Library/PipeNodeStudio/examples` and inside the app on macOS) and are also built into the program: **File → Open example…** (or `pipenode examples`) copies them to `~/PipeNodeStudio/examples`, where they can be run and their changes saved. On Linux the `.desktop` entry also registers `.pipe.yaml` files, so they open in PipeNode Studio with a double click.

Portable packages, to run without installing: `pipenode-linux.tar.gz`, `pipenode-windows.zip`, `pipenode-macos.zip` (CLI and browser editor) and `pipenode-macos-app.zip` (the app), one folder per architecture. `pipenode-2026.12.14-bin.tar.gz` contains all the packages, `pipenode-2026.12.14-src.tar.gz` the source code.

## Getting started

```sh
pipenode                                   # native interface with a new pipeline
pipenode examples/en/failed-logins.pipe.yaml
pipenode serve file.pipe.yaml              # editor in the browser (also remotely with an SSH tunnel)
pipenode examples                          # built-in examples; "examples path NAME" copies them to ~/PipeNodeStudio/examples
```

All the functions of the native interface are in the menu bar (File, Edit, View, Pipeline, Run, Versions, Help), with icons and keyboard shortcuts; the toolbar keeps the most used ones.

## Features

**Building pipelines**
- Nodes for any program, inline scripts (bash, sh, python, PowerShell, node, perl, ruby or any interpreter), conditions, merges, *For each* (lines, blocks, files, samplesheet rows, groups of lines with the same key), *Repeat* (loop with a condition) and sub-pipelines.
- **Repeat**: the body (command, script or sub-pipeline) runs on its own data until a condition, checked before or after each iteration: data unchanged (convergence), regular expression, number of lines, exit code or command; with a mandatory iteration limit.
- Import of a shell one-liner (`cat log | grep -i error | sort | uniq -c`) as a chain of nodes; 40 built-in node templates plus user-defined templates.
- Undo/redo, autosave with recovery after a crash, multiple selection with editing of the common options, alignment, copy/paste of nodes between pipelines, node search.
- **Node groups**: named, coloured frames around nodes, collapsible into a single box with the boundary ports; purely graphical.
- Inspector with collapsible sections, hidden with F4 or detached into a separate window.
- Program autocompletion from the PATH, with the resolved path and the version on request.
- Input from a file, pasted text, the **output of a command** with its options or a **stream** (character device, FIFO), with limits of lines, bytes and seconds.
- **Logic gates** on streams: union, intersection, exclusion, exclusive, at least K inputs, comparing whole lines, one or more fields or the part found by a regular expression.
- Optional **wizard** for every node type, and a **regular expression tester** with highlighted matches (RE2, POSIX ERE, grep -E/-P/BRE).
- **Run up to here**: full run of a node and of the nodes it depends on only (`run --until id`).

**Live preview**
- Only the nodes whose configuration or input changed are rerun; the others come from the cache.
- The input is a sample (1000 lines or 1 MB, adjustable); *For each* processes the first 20 files; 10 s timeout per node.
- Table (CSV/TSV) and tree (JSON) views, coloured logs, comparison with the previous output or a reference, sweep of a variable.
- **Freeze output** pins the output of a slow or remote node in `.pipenode/frozen/`.
- Optional sandbox (Linux, bubblewrap): preview commands see a read-only filesystem and have no network.

**Execution**
- Local, via **SSH** or in a **container** (podman/docker).
- **Multiple cores**: every node reserves the cores it uses (`{cpus}`, `PNS_CPUS`), with priority to the critical path. Line-by-line filters can split the input and run the parts in parallel; with a recombination command (`sort -m {parts}`) this also works for nodes that need the full input.
- **Large files**: outputs over 32 MB go to disk; with `--stream` linear chains of commands run as a system pipe.
- **Persistent cache**: results of slow local nodes survive between sessions; a **shared cache** on a common filesystem serves a whole group.
- **Resume** of an interrupted full run: the nodes already completed are not rerun (`run --resume`).
- **Retries after an error** per node, limited to given exit codes, with memory limit and timeout multiplied at each attempt; in the exports they become `retries` (Snakemake), `errorStrategy`/`maxRetries` (Nextflow) and `RETRY` (DAGMan).
- **HTML run report** with timeline, resources, errors and outputs; **resume per item** in *For each* nodes.
- **Run profile**: time, CPU, peak memory and cores of every node, with a Gantt chart (`run --profile`); per-node **memory limit**.
- **Cluster execution** on **Slurm** or **HTCondor**: command, script and *For each* nodes become jobs, with their state (queued, running, job number) on the canvas; several items of a *For each* can share one job or run as a single **job array**; queue limit and submission rate for thousands of samples; a memory-aware scheduler on the local machine.
- **nf-core node**: runs a pipeline of the nf-co.re catalogue, any Nextflow repository or a local folder, with the samplesheet from the upstream node, parameters from `nextflow_schema.json`, `-resume`, process state, MultiQC and execution reports in the history and RO-Crate, and offline copies.
- **Galaxy node**: imports a Galaxy workflow (`.ga`, gxformat2, IWC, published workflows), checks it against a server (tools, versions, inputs, parameters) and runs it on usegalaxy.it or another server — or locally with Planemo — with uploads from the upstream nodes, job state, downloaded outputs, invocation reports and Galaxy RO-Crate in the history.
- **Nextflow engine** for the full run: the pipeline is exported and executed with `nextflow run -resume` (cloud, Kubernetes, cluster queues), with task state, previews and history in the interface.
- Export to a standalone **bash** or **Python 3** script (standard library only, also on Windows), to a folder of steps for **make**, **Snakemake** or **HTCondor DAGMan**, to a **Nextflow** pipeline on the complete nf-core template (passes `nf-core pipelines lint`), to a **CWL v1.2** workflow, or to a **Galaxy** workflow (usegalaxy.it or custom servers).
- Scheduling with systemd timers or cron, folder watching, e-mail notifications.

**Reproducibility**
- History of full runs with program versions, SHA-256 hashes and outputs (provenance), with integrity check; export of a run as **RO-Crate** (Workflow Run Crate) or **W3C PROV-JSON**.
- **Conda environment per node** (`conda: environment.yml`), created with micromamba, mamba or conda and pinned by a **lockfile**; container images pinned by digest (`pipenode lock`).
- Secret variables in the system keyring, never written to the pipeline file and masked in previews.

**Reuse and collaboration**
- **Typed parameters** (int, float, bool, choice, file, folder) with description and requirement, checked by `--set`, sub-pipelines and the full run.
- **Module library**: a pipeline is published as an immutable version (`pipenode module publish`) with the local files it uses; other pipelines use it as `module:name@^1.2`, from a project, group (`PNS_MODULES`) or personal library.
- **Visual diff** between versions (saved file, git commit, another file), with the changed nodes highlighted on the canvas; `pipenode diff` also works as a git diff driver.
- **Git**: history of the pipeline file, restore of a revision, commit with the conda environments of the nodes.

**Ease of use**
- **Interactive tutorial** (Shift+F1), offered on the first start.
- **Guided error messages**: the probable cause of a failure and, where possible, a one-click fix.
- Autosave with **recovery** of every unsaved pipeline after a crash, also in the browser editor.
- **Accessibility**: interface size, high contrast, keyboard use of the canvas, nodes connected from the inspector without dragging, screen-reader labels in the browser editor.

## Command line

```sh
pipenode run      file.pipe.yaml [-i input] [--set var=value]... [--sample] [--stream] [--jobs N] [--cache] [--until id]
                  [--resume] [--no-checkpoint] [--profile] [--cluster slurm|htcondor|none] [-q] [notifications]
pipenode check    file.pipe.yaml
pipenode export   file.pipe.yaml [--format bash|python|makefile|snakemake|dagman|nextflow|cwl|galaxy] [-o destination]
pipenode galaxy   servers | add URL [name] | remove URL | key URL | tools URL
pipenode import   'cat log | grep -i error | sort | uniq -c' [-o new.pipe.yaml]
pipenode sweep    file.pipe.yaml --var threshold --values 5,10,20|1:50:5 [--node id] [--full] [--jobs N] [--cache]
pipenode watch    file.pipe.yaml --dir /srv/incoming [--pattern '*.csv'] [--interval 10s] [--input-new]
pipenode schedule file.pipe.yaml --every hourly|daily|weekly|"<OnCalendar>" [--install]
pipenode history  file.pipe.yaml [--show id] [--verify id] [--crate id [-o run.zip]] [--prov id [-o prov.json]]
pipenode cache    [--clear] [--prune]
pipenode checkpoint file.pipe.yaml [--clear]
pipenode lock     file.pipe.yaml
pipenode diff     a.pipe.yaml b.pipe.yaml | file.pipe.yaml [--rev revision]
pipenode module   list | show name[@constraint] | publish file.pipe.yaml [--version v | --bump minor]
pipenode git      log file.pipe.yaml | commit file.pipe.yaml -m message
pipenode examples [list] | install [--force] [-d folder] | path name
pipenode manual   [--lang it|en]
pipenode version
```

Notifications (`run`, `watch`, `schedule`) are configured with `--mail-to a@b,c@d`, `--mail-on error` to receive them only on errors, and `--smtp host:port --smtp-user user` (without `--smtp` sendmail is used). The SMTP password is read from `PNS_SMTP_PASSWORD` or from the `smtp` secret in the keyring.

## Language

PipeNode Studio follows the system language: Italian on an Italian system, English otherwise. To choose:

- **GUI**: pipeline settings → *Language* (applied at the next start).
- **Environment**: `PNS_LANG=it` or `PNS_LANG=en`, for the GUI, the CLI and the browser editor.
- **Browser editor**: it follows the browser language, unless `PNS_LANG` is set.

The texts are in `i18n/locales/it.json` and `i18n/locales/en.json` as key → text pairs; a test checks that both languages have the same keys and the same placeholders.

## Nodes

| Type | Inputs | Outputs | Function |
| --- | --- | --- | --- |
| Input | — | out | Reads a file or pasted text |
| Command | in, in2… | stdout, stderr | Runs a program, without a shell; locally, via SSH or in a container |
| Script | in, in2… | stdout, stderr | Inline code: bash, sh, python, PowerShell, node, perl, ruby or another interpreter |
| Condition | in | true, false | Regex, exit code, number of lines, empty input, test command |
| Merge | in1, in2… | out | First active branch (if/else) or concatenation |
| For each | in | stdout, stderr | A command, a script or a sub-pipeline for each line, block or file, also in parallel |
| Repeat | in, in2… | stdout, stderr | A command, a script or a sub-pipeline repeated on its own data until a condition |
| Sub-pipeline | in | stdout, stderr | Another .pipe.yaml file used as a node |
| Output | in | — | Writes to a file, only in the full run |

Placeholders: `{in}` `{in2}` (input as a file), `{out}` (the program writes to a file), `{dir}` (pipeline folder), `{tmp}`, `{cpus}`, `{var:name}`; in *For each* also `{item}`, `{index}`, `{file}`.

Node flags: **side effects** (runs only in the full run), **nondeterministic** (no cache), **needs the full input** (a preview on a sample is marked as partial).

## Remote nodes and containers

- **SSH**: the node runs on the given host, with the `~/.ssh` configuration (aliases, keys, ProxyJump) in BatchMode. Stdin and stdout pass directly; if the command uses `{in}`, `{in2}`…, `{out}` or `{tmp}`, the files go to a temporary folder on the host (`/tmp/pipenode-…`, removed at the end) and travel in a tar archive over the same connection: the host only needs `sh` and `tar`. The node's environment variables and `PNS_CPUS` apply on the host. The SSH command is configurable, so a wrapper can be used.
- **Container**: `podman` or `docker run --rm -i`, with the pipeline folder on `/work` read-only and the node's files on `/pd`; no network by default.

## Cache

- Results stay in memory during the session. Results of local nodes that take at least 250 ms also go to disk (`~/.cache/pipenode/results` on Linux), with a 2 GB limit and a 7-day lifetime.
- A result is no longer valid if the configuration, the input, the program or interpreter executable, or a file named in the arguments (e.g. `grep -f patterns.txt`) changes.
- Remote and container nodes, nodes with secret variables and nondeterministic nodes never go to disk.
- GUI: pipeline settings → *Cache*. CLI: `pipenode run --cache` uses it, `pipenode cache --clear` clears it. `PNS_NO_DISK_CACHE=1` disables it.

## History and provenance

Every full run (from the GUI, `run` or `watch`) creates `.pipenode/runs/<id>/` with:

- the pipeline used and its hash;
- host, user, variables (secret ones stay masked);
- for each node: status, duration, command, program version, SHA-256 hash and output (up to 16 MB per output), and whether the result came from the cache.

`pipenode history --verify` checks the hashes again; `--crate` exports the run as an RO-Crate (for WorkflowHub or Zenodo) and `--prov` as W3C PROV-JSON. In the GUI, *History* reopens the results, compares them with the current preview, shows the profile, exports the run or restores the pipeline of that run.

## Secret variables

A variable marked as secret is never written to the .pipe.yaml file. Its value is read from `PNS_SECRET_<NAME>` or from the system keyring: Secret Service on Linux, Keychain on macOS, Credential Manager on Windows.

## Galaxy

`Export → Galaxy workflow` (also `pipenode export --format galaxy`) translates the pipeline into a Galaxy workflow in gxformat2 format using the tools installed on the server: **usegalaxy.it** by default, or any custom server added in *Servers…* / `pipenode galaxy add URL`. Text commands (`grep`, `sed`, `awk`, `head`, `tail`, `sort`, `uniq`, `wc`, `cut`, `tr`, `tac`) become the *Text processing* tools, conditions become conditional steps (`when`), merges become `pick_value`/`tp_cat`, *For each* over files becomes a list collection and sub-pipelines become subworkflows. On a self-administered server, **wrappers** turn every other node into a Galaxy tool (XML) to install. The workflow can be saved (folder or zip with data to upload, wrappers and report) or imported directly into the user account with the API key (`--push`, *Send to Galaxy*). Secret variables are never written into a workflow.

## Examples

In the program: **File → Open example…** (Ctrl+Shift+E, also in the browser editor) lists them by group and copies them to `~/PipeNodeStudio/examples` (or `PNS_EXAMPLES`) before opening them: files already copied are not overwritten, so any changes are preserved unless *Restore the original files* is selected. From the command line: `pipenode examples` lists them, `pipenode examples install [--force]` copies them all, `pipenode examples path NAME` copies them and prints the path of one.

The same examples are in `examples/en` (English names and texts) and `examples/it` (Italian):

- `failed-logins.pipe.yaml` / `accessi-falliti.pipe.yaml`: failed SSH attempts per IP, with a python script, a slider variable, a condition and an Output.
- `compare-configs.pipe.yaml` / `confronto-config.pipe.yaml`: two-input `diff`, condition on the exit code, Merge.
- `log-summary.pipe.yaml` / `riepilogo-log.pipe.yaml`: For each `.log` file of the folder, with the sub-pipeline `extract-ips.pipe.yaml` / `estrai-ip.pipe.yaml`.

The logs `auth-sample.log` and `auth-esempio.log` contain synthetic data.

**Advanced examples** (`examples/advanced/en` and `examples/advanced/it`, data in `examples/advanced/data`):

- `web-traffic.pipe.yaml`: nginx log report: status codes, 5xx errors with a threshold condition, traffic per IP, Python histogram of requests per hour, four-branch report.
- `security-correlation.pipe.yaml`: failed SSH logins, firewall blocklist and allowlist compared with three logic gates (regex key on the IPv4 address); writes `nft` rules.
- `inventory-check.pipe.yaml`: server inventory against the monitoring system (logic gates on a CSV field, case-insensitive), JSON summary from a four-input Python script.
- `disk-usage.pipe.yaml`: input from a command (`df -P -k`) with an adjustable threshold.
- `url-decoding.pipe.yaml`: repeated decoding (Repeat node, until convergence) of HTTP requests encoded several times, with detection of path traversal, SQL injection and XSS.

**Bioinformatics examples** (`examples/bio`), with seqkit, samtools, bcftools and pandas from a conda environment (bioconda). PipeNode Studio creates the environment automatically on the first run, from `environment.yml` and its lockfile; micromamba, mamba or conda is required:

```sh
pipenode run examples/bio/en/variant-comparison.pipe.yaml
```

- `fastq-qc.pipe.yaml`: FASTQ quality control and filtering, share of reads kept, GC histogram.
- `variant-comparison.pipe.yaml`: VCF filter, shared and private variants of two samples with logic gates, annotation with the GFF3 genes, `bcftools stats` for every VCF.
- `genome-gc.pipe.yaml`: `samtools faidx`, GC in sliding windows, anomalous regions in BED format.
- `sample-qc.pipe.yaml`: quality control of four samples described in a samplesheet (*For each* over the rows, `{col:…}`) with a summary per condition (*For each* over groups).
- `gc-baseline.pipe.yaml`: baseline GC of the genome with iterative sigma clipping (Repeat node, until convergence) and excluded regions; retries when memory runs out.
- `proteomics.pipe.yaml`: FDR filter of PSMs, proteins per sample with logic gates, pandas quantification (log2 fold change), sequence coverage.

All data are synthetic; `examples/generate.py` regenerates pipelines and data. The manual has a chapter for each group of examples.

## User manual (PDF)

The release includes the manual as PDF (`PipeNodeStudio-manual.pdf`, `PipeNodeStudio-manuale.pdf`), also in every package. To build it: `docs/pdf/build.sh` (pandoc and xelatex; on Debian/Ubuntu `sudo apt install pandoc texlive-xetex texlive-latex-extra texlive-fonts-recommended texlive-lang-italian fonts-dejavu`, on RedHat/Fedora `sudo dnf install pandoc texlive-xetex texlive-collection-latexextra texlive-collection-langitalian dejavu-sans-fonts dejavu-serif-fonts dejavu-sans-mono-fonts`, on Arch `sudo pacman -S pandoc-cli texlive-xetex texlive-latexextra texlive-langitalian ttf-dejavu`); `--shots` regenerates the screenshots.

## Linux notes

Running the binaries only needs the system graphics libraries (OpenGL, X11 or Wayland), normally present on a desktop.

Menu entry and icon: the packages and `install.sh` install `it.guidocauli.pns.desktop` and the icons in the hicolor theme. The binary of the portable package, started without installing it, registers them for the user in `~/.local/share` on first start (disabled with `PNS_NO_DESKTOP_ENTRY=1`).

Packages to **build** the native GUI:

- **Debian / Ubuntu**: `sudo apt install golang gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install golang gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel wayland-devel libxkbcommon-devel wayland-protocols-devel`
- **Arch**: `sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi mesa wayland libxkbcommon wayland-protocols`

Optional: `bubblewrap` (preview sandbox), `podman` or `docker` (container nodes), `openssh` (remote nodes), a Secret Service provider such as gnome-keyring or KeePassXC (secret variables).

## Windows and macOS notes

- **Windows**: `pipenode.exe` opens the GUI and offers the CLI from the console; `pipenode-gui.exe` opens only the window. Bash scripts need Git Bash or WSL. Every node runs in a job object, so child processes still running at the end of the node are terminated too.
- **macOS**: the app, the `.pkg` installer and the `.dmg` are built on a Mac by the GitHub Action `.github/workflows/release.yml` (`packaging/macos/make-app.sh`, `packaging/macos/distribution.xml`), which attaches them to each published release. The `pipenode-macos.zip` package built on Linux includes only the CLI and the browser editor. The app is signed ad hoc but not notarised: on first start, select right click → Open. Started from the Finder, PipeNode Studio reads the PATH of the login shell, so programs installed with Homebrew are found.

## Building

Go 1.26 or later is required. `build.sh` also creates the installers when the tools are available: `nfpm` for .deb, .rpm and Arch packages, `makensis` (NSIS) for the Windows setup, `go-winres` for the icon and version information of the Windows executables, `zig` (`pip install ziglang`) for a Linux GUI binary that runs on glibc 2.28 or later.

```sh
go build -o pipenode .                # with the native GUI (CGO)
go build -tags nogui -o pipenode .    # CLI and browser editor only, without CGO
./build.sh                            # packages and installers for Linux, Windows and macOS in dist/
assets/icon/make-icons.sh            # regenerates the icons from assets/icon/pipenode.svg
go test ./...
```

### Releases on GitHub

The `release` workflow (`.github/workflows/release.yml`) runs when a `v*` tag is pushed, also when the release is created on the GitHub site. It checks that the tag matches the version in `main.go`, runs the tests and `build.sh` on Ubuntu, creates the release if missing (notes from `.github/release-notes/<tag>.md`, otherwise generated) and attaches the Linux and Windows packages, the installers and the combined archive. A second job builds the macOS app and `.dmg` on a Mac runner; the repository variable `BUILD_MACOS=false` disables it. From *Actions → release → Run workflow* the workflow can be started manually for an existing tag, or without a tag to get only the artifacts.

Three more workflows use it:

- **build** (`.github/workflows/build.yml`): at every push to `main` that modifies the code, or manually, builds all the packages without publishing them; they are downloadable from the run's artifacts (`pipenode-linux-windows`, `pipenode-manual`, and `pipenode-macos` when started manually with the *macos* option).
- **prepare-release** (`.github/workflows/prepare-release.yml`): release preparation from *Actions → prepare-release → Run workflow* on `main`. It sets the new version (empty field = the next `year.month.N`) in `main.go` and the READMEs, closes the *Unreleased* section of `CHANGELOG.md` with version and date, writes `.github/release-notes/v<version>.md` from it (unless already present, so that the notes can be written in advance), runs gofmt and the tests, commits, tags, pushes and starts the release build. It stops if *Unreleased* is empty or the tag exists. The same preparation runs locally with `.github/scripts/prepare_release.py [version]`.
- **publish-release** (`.github/workflows/publish-release.yml`): publication of a release already prepared on `main` (for example locally with `prepare_release.py` and the *Release <version>* commit), from *Actions → publish-release → Run workflow*. It checks that the tag `v<version of main.go>` does not exist yet, that the release notes and the CHANGELOG section are present and that the tests pass, then creates the tag on the last commit of `main` and starts the release build.

Manually, without the workflows:

```sh
git tag v2026.12.14 && git push origin v2026.12.14
```

## Known limitations

- Data spooled to disk stays in the temporary folder until PipeNode Studio is closed.
- *For each* in lines or blocks mode loads its input in memory.
- In streaming mode intermediate nodes cannot be frozen and the history records only their outcome.
- No cycles in the graph: use *For each* for repetitions.
- The browser editor covers editing and running, not all the features of the native interface (history, sweep, scheduling, cache settings).

## License

PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> — is free software, distributed under the [GNU Affero General Public License v3.0 or later](LICENSE) (`AGPL-3.0-or-later`). It may be used, studied, modified and redistributed; modified versions, including those offered to users over a network (for example the browser editor), must make their source code available under the same license.

### Disclaimer

PipeNode Studio is provided "as is", without warranty of any kind, express or implied, including the warranties of merchantability, fitness for a particular purpose and non-infringement (sections 15 and 16 of the license). The author shall not be liable for any direct or indirect damage, data loss, service interruption, incorrect results or other consequences arising from the use of the program, of the pipelines, of the exports and of the examples.

Users are responsible for verifying the results and for authorising only pipelines from trusted sources, in particular those received from third parties or run on remote hosts, in containers and on clusters, in compliance with the policies of the systems used. Results of bioinformatics analyses obtained with PipeNode Studio are not intended for diagnosis or clinical decisions. The examples use synthetic data and are for illustration only.
