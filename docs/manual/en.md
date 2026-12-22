# PipeNode Studio user manual

## Introduction

PipeNode Studio builds **pipelines**: chains of programs that pass text or files to each other, drawn as nodes connected by edges. Each node is a program installed on the system (grep, sed, awk, jq, python, Rscript, samtools…), an inline script, or a construct: condition, merge, "for each" loop, sub-pipeline.

During editing, PipeNode Studio runs the pipeline on a **sample** of the input and shows the output of every node. When the result is right, a **full run** processes the whole input and writes the files.

A pipeline is saved as a readable `.pipe.yaml` file, which can be versioned with git, run from the command line, scheduled, or exported as a bash or Python script, as steps for make, Snakemake and HTCondor DAGMan, as a Nextflow pipeline on the nf-core template, or as a CWL or Galaxy workflow. A pipeline can also include existing nf-core pipelines and Galaxy workflows as nodes, run with Nextflow and on a Galaxy server respectively.

### Concepts

- **Node**: a step of the pipeline (a program, a script, a construct). It has an identifier (`id`), a label and a position on the canvas.
- **Port**: an input point (on the left) or an output point (on the right) of a node. A Command node has the input `in` and the outputs `out` (stdout) and `err` (stderr).
- **Edge**: connects an output port to an input port; data flow along the edge. An output can feed several inputs, while an input receives a single edge.
- **Sample**: the first part of the input, used by the live preview.
- **Full run**: the run on the whole input, which writes the files of the Output nodes and records the run in the history.
- **Branch**: the part of the pipeline downstream of a *true* or *false* output of a Condition; an inactive branch is skipped.
- **Variable**: a named value (`{var:name}`) used in arguments, changed from the panel, with `--set` and by sweeps.

The pipeline is an acyclic graph: nodes run in dependency order, independent ones in parallel.

## Installation

- **Debian and Ubuntu**: `sudo apt install ./pipenode_<version>_amd64.deb`.
- **RHEL, AlmaLinux, Fedora**: `sudo dnf install ./pipenode-<version>.x86_64.rpm`.
- **Arch Linux**: `sudo pacman -U pipenode-<version>-x86_64.pkg.tar.zst`.
- **Other Linux distributions**: unpack `pipenode-linux.tar.gz` and run `./install.sh` (for the current user) or `sudo ./install.sh --system` (for everybody). `./install.sh --uninstall` removes it.
- **Windows**: run `pipenode-windows-setup.exe`. The installer offers a desktop shortcut, the PATH entry for the command line and "Open with" for `.yaml` files. PipeNode Studio is uninstalled from Settings → Apps.
- **macOS**: run `pipenode-macos.pkg`, which installs the app in Applications and examples and manuals in `Library/PipeNodeStudio`, or open `pipenode-macos.dmg` and drag PipeNode Studio to Applications. The first time, right click → Open, because the app is not notarised.

From the terminal the command is `pipenode`; on Linux there is also the `pns` shortcut.

Up to version 2026.12.5 the program was called **DataPipe**. The new packages replace the old one, and everything DataPipe wrote still applies: files with `datapipe:` (they become `pipenode:` when saved again), the history in `.datapipe/runs`, the `DATAPIPE_*` variables, modules, templates, conda environments, secrets in the keyring and the interface settings.

After installing, PipeNode Studio is in the applications menu, with its icon. On Linux the binary of the portable package, started without installing it, also registers the menu entry and the icon for the user on first start (in `~/.local/share`); the entry follows the program if it is moved and gives way to the entry of the package if the package is installed. `PNS_NO_DESKTOP_ENTRY=1` turns this off. On Linux, `.pipe.yaml` files open in PipeNode Studio with a double click. The programs used by the nodes (grep, python…) are those installed on the system: PipeNode Studio does not include them.

### System libraries on Linux

The `.deb`, `.rpm` and Arch packages install their dependencies by themselves. The portable package needs the graphics libraries (OpenGL, X11 or Wayland), normally already present on a desktop:

- **Debian / Ubuntu**: `sudo apt install libgl1 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libwayland-client0 libxkbcommon0`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install mesa-libGL libXcursor libXrandr libXinerama libXi libXxf86vm libwayland-client libxkbcommon`
- **Arch**: `sudo pacman -S mesa libxcursor libxrandr libxinerama libxi libxxf86vm wayland libxkbcommon`

Optional: `bubblewrap` (preview sandbox), `podman` or `docker` (container nodes), `openssh` (remote nodes), a Secret Service provider such as gnome-keyring or KeePassXC (secret variables), `gawk` (logic gates in the bash export). The command line alone (`run`, `check`, `export`…) needs no graphics libraries.

Building PipeNode Studio from source needs Go, gcc and the development libraries listed in the Linux notes of the README.

## First steps

The recommended starting point is the **interactive tutorial**: PipeNode Studio offers it on the first start, and it opens later from the manual (**Interactive tutorial** button), with Shift+F1 or, in the browser editor, with the mortarboard button. In a new pipeline it guides the user through building, testing, parameterising, running and saving a pipeline that filters and counts log lines. Each step asks for a single operation and is completed automatically once it has been performed; the relevant area of the interface is highlighted by an amber frame. The tutorial panel also appears at the top of the windows opened along the way (node wizards, new variable, import, save), and the texts to enter (log lines, program and arguments, variable name, line to import, file name) are already written in the fields; the **Insert** button performs the changes described in the step. **Previous step** closes the open windows and undoes the operations of the step it returns to, restoring the pipeline as it was at the start of that step.

1. Open an example: **File → Open example…** (Ctrl+Shift+E) and choose *Failed login attempts*. PipeNode Studio copies it to the user's examples folder (`~/PipeNodeStudio/examples`) and opens it from there, already authorised, so that it can be run, modified and saved.
2. A pipeline opened with **File → Open…** instead first shows the programs that it launches and asks whether to trust it: **Authorise and run** runs it.
3. Click a node: the **Preview** at the bottom shows its output, the **inspector** on the right its settings.
4. Change something, for example the `threshold` variable on the left: the previews update by themselves (the **Live** box in the toolbar must be checked).
5. When the result is right, **▶ Full run** processes the whole input and writes the files of the Output nodes.
6. **Save** writes the `.pipe.yaml` file.

To build a new pipeline: **New**, then add nodes from the **Nodes** palette on the left and connect them by dragging from an output port (right side of a node) to an input port (left side of another node).

As an alternative starting point, **Import** turns a shell command with pipes, such as `cat auth.log | grep -i failed | sort | uniq -c`, into a chain of nodes.

Unsaved changes are copied automatically every 20 seconds (every 5 seconds in the browser editor, in the browser's storage). If PipeNode Studio closes without saving, because of a crash or a shutdown, at the next start the **Recovery** window lists the pipelines to reopen, with the date of the copy; **Recover and compare** reopens one and compares it with the file on disk, useful if the file was changed afterwards. A recovered pipeline must be authorised again before running it.

## The window

- **Menu bar**: all the functions, grouped, with icons and keyboard shortcuts.
  - **File**: New pipeline (Ctrl+N), Open… (Ctrl+O), Open example… (Ctrl+Shift+E), Save (Ctrl+S), Save as… (Ctrl+Shift+S), Import shell command…, Export… (Ctrl+E), Quit (Ctrl+Q).
  - **Edit**: Undo (Ctrl+Z), Redo (Ctrl+Y), Cut (Ctrl+X), Copy, Paste, Paste over, Duplicate (Ctrl+D), Delete, Group (Ctrl+G), Ungroup (Ctrl+Shift+G), Select all (Ctrl+A), Find node… (Ctrl+F). With the cursor in a text field, copy, paste, undo and select all act on the text.
  - **View**: Inspector (F4), Inspector in a window, zoom in and out, Fit to window.
  - **Pipeline**: Add node (submenu with all the types), Add variable, Check, Go to error, Pipeline settings.
  - **Run**: Live preview, Full run (Ctrl+R), Resume run, Stop (Ctrl+.), Run profile…, Run history…, Schedule….
  - **Versions**: Compare versions…, Git history…, Publish as module…, Galaxy servers….
  - **Help**: User manual (F1), Tutorial (Shift+F1), Examples…, Website, Source code, About PipeNode Studio.

  Items that cannot be used at the moment (Undo without changes, Copy without selected nodes, Stop without a running run) are disabled.
- **Toolbar**: icons for New, Open, Save, Save as, undo/redo, **Live**, **Full run** (▶), **Stop**, Import, Check, Export, Schedule, History and this manual (?). Hover over an icon to see the name of the command and what it does.
- **Left panel**: the node palette (each type has its own icon and colour, also used in the canvas and the inspector), the node **templates** (ready-made commands, searchable) and the pipeline **variables**.
- **Canvas**: the nodes and their connections. Drag the background to move the view, use the mouse wheel to zoom and the icons at the bottom right to zoom and fit the view. Right-clicking a node opens the **context menu**: Cut, Copy, Paste, **Paste over**, Duplicate, Delete, **First row as header** and **Export the result** (TXT, CSV, TSV, ODS, XLSX); on the background, Paste at the clicked point and Select all.

  **Paste over** replaces the settings of the node with those of the single node in the clipboard, if it has the same type, after a confirmation: the identifier, position and connections of the node stay the same (only connections to ports that no longer exist are dropped), and Ctrl+Z undoes the operation. **Duplicate** instead creates a copy next to the original.
- **Inspector** (right): the settings of the selected node; with no node selected, the settings of the pipeline. The **i** icons next to the fields show a description when the pointer is placed over them. The options are arranged in collapsible sections (General, Execution, Multiple cores, Inputs and outputs, Connections, Retries on error, Run as…): clicking a title opens or closes the section, and the state of the sections is kept from one node to the next and between sessions. F4, the toolbar icon or the close button hide and show the inspector; the detach button moves it into a separate window, which reattaches it when closed.

  **Multiple editing**: with several nodes selected (Shift+click, Shift+drag on the background, Ctrl+A) the inspector shows only the options common to the selection. Nodes of the same type offer all the options of the type except the name; nodes of different types offer the shared options (execution, multiple cores, inputs and outputs for Command and Script, retries, Run as). The fields whose values differ between the nodes are listed at the top and are left empty; a change applies to every selected node and a single Ctrl+Z undoes it. The fields left unchanged keep the value of each node.
- **Node groups**: see the section *Node groups*.
- **Preview** (bottom): the output of the selected node, with the tabs Output, Text, Errors, Compare and Details.
- **Dialogs** and wizards: they can be moved by dragging their background, title or labels; part of them always stays inside the main window.

The status line at the top right reports the result of the last run; the core meter shows how many processor cores are in use.

### File chooser

The open, save and folder dialogs share the same chooser:

- **Path**: the field at the top is editable. Enter opens the folder or, if the path is a file, picks it (when saving, it takes its name); `~` and paths relative to the current folder are accepted. A glob in the last part of the path (`~/data/*.fastq.gz`) opens the folder and starts the search.
- **Breadcrumbs**: each part of the path is a button that opens the corresponding folder; the up arrow opens the parent folder.
- **Places**: Home, the pipeline folder, Desktop, Documents and Downloads when they exist, the file system root (the drives on Windows) and the last folders from which a file was chosen.
- **Extension filter**: the menu next to the name limits the list to the relevant types (YAML pipelines, Galaxy workflows, datatypes expected by an input…); *All files* removes the filter.
- **Glob search**: the search field accepts patterns such as `*.fastq.gz` or `sample_*_R?.fq`; with **Subfolders** the search covers the whole subtree. A pattern containing `/` is matched against the relative path and `**` matches several levels (`**/reads/*.gz`). The search runs in the background and stops at 5000 results; results show the relative path.
- **Selection**: a click on a folder opens it; a click on a file selects it and a double click confirms. Where several files are allowed (for example Galaxy collections) a click adds the file to or removes it from the selection and **Select all** selects the visible results; the **Name** field lists the chosen files and also accepts names or paths typed by hand.
- **Hidden** shows files and folders whose name starts with a dot; **New folder** is available when saving and when choosing a folder; saving over an existing file asks for confirmation.

## Nodes

| Node | What it does |
| --- | --- |
| **Input** | Reads a file, pasted text, the output of a command with its options or a stream (character device, FIFO). |
| **Command** | Runs a program with its arguments, without a shell. |
| **Script** | Runs inline code: bash, sh, python, PowerShell, node, perl, ruby or another interpreter. |
| **Condition** | Sends the data to the *true* or the *false* branch. |
| **Merge** | Joins branches: the first active one, all of them concatenated, or the corresponding lines side by side with a separator. |
| **Logic gate** | Combines streams as sets: union, intersection, exclusion, exclusive, at least K inputs, by key. |
| **For each** | Runs a command, a script or a sub-pipeline for each line, block or file. |
| **Repeat** | Runs a command, a script or a sub-pipeline several times on its own data, until a condition is met (for example convergence). |
| **Sub-pipeline** | Uses another `.pipe.yaml` file as a single node. |
| **Galaxy** | Runs an imported Galaxy workflow (`.ga`) on a server or with Planemo, only in the full run. |
| **nf-core** | Runs an nf-core or Nextflow pipeline (nf-co.re catalogue, repository or folder) with the samplesheet received from the upstream node, only in the full run. |
| **Output** | Writes the data to a file, only in the full run. |

### Wizard

Clicking a type in the palette opens a short wizard: a few steps with the main choices of the node (the source for Input, the test for Condition, the operation and the key for Logic gate…), a summary and **Create**. **Without wizard** adds the node directly; unchecking **Use the wizard** (or, in the pipeline settings, **Wizard for new nodes**) makes the palette always add nodes without the wizard.

### Input sources


- **File**: a file; relative paths start from the folder of the pipeline.
- **Pasted text**: text written in the node.
- **Command output**: a program with its options (`journalctl -u nginx --since today`, `df -h`, `curl -s URL`…); its stdout is the input. The accepted codes apply, as for the Command node.
- **Stream (device)**: a character device (serial port `/dev/ttyUSB0`, `/dev/urandom`…) or a FIFO.

For commands and streams, **Max lines**, **Max bytes** and **Max seconds** stop reading at the first limit reached: stopping at a limit is normal, not an error, so even endless commands such as `tail -f` can be read. A character device never ends: the full run needs at least one limit. In the preview the sample limits and the preview timeout apply as well, and the result is marked as a sample. A stream is never cached. In the wizard, **Try** reads a short sample right away. To configure a serial port before reading it use a command: `sh -c 'stty -F /dev/ttyUSB0 115200 raw; cat /dev/ttyUSB0'` with a limit.

### Ports

Data enters from the left (`in`, `in2`…) and leaves from the right. Command and Script nodes have two outputs: `stdout` and `stderr`. A Condition has `true` and `false`.

### Command node

The program is looked up in the PATH or given as a path; the field suggests the installed programs. The arguments are written as in bash, quotes included, but no shell is involved: for pipes, redirections and globs use a Script node. Other settings:

- **Input**: `stdin` (the data arrives on standard input), `file {in}` (the data is written to a file whose path replaces `{in}` in the arguments) or none.
- **Output**: `stdout`, or `file {out}` when the program writes to a file given in the arguments.
- **Accepted codes**: the exit codes that count as success (for `grep`, 1 means "nothing found": use `0, 1`).
- **Inputs**: how many input ports the node has (for programs such as `diff` or `join`).
- **Timeout**: seconds after which the program is stopped, in the preview and in the full run; without a value, the preview uses the pipeline timeout (10 seconds) and the full run has no limit.

### Node flags


- **Side effects**: the node writes, deletes or uses the network. It never runs in the live preview, only in the full run.
- **Nondeterministic**: the result changes from one run to the next (dates, random numbers, network). The node is never cached.
- **Needs the full input**: the node gives meaningful results only on the whole input (`sort`, `wc`, `tail`). On a sample its preview is marked as *partial*.

### Node groups

Group (Ctrl+G, Edit menu or context menu) gathers the selected nodes into a group, drawn as a coloured frame with a name. A node belongs to one group only and groups are not nested. Clicking the header selects the group: the inspector shows its name, optional description and colour, followed by the options common to the nodes of the group. Dragging the header moves the group.

The triangle, a double click on the header or the **Collapse** button reduce the group to a single box that exposes its **boundary ports**, i.e. the internal ports connected to external nodes, labelled "node · port"; internal connections are not drawn and boundary ports are connected like the ports of a node. **Ungroup** (Ctrl+Shift+G) removes the group and leaves the nodes unchanged.

Groups are purely graphical: the file stores them in the `groups` section (id, name, desc, color, nodes, collapsed), while execution, cache and exports ignore them, and the file format version does not change. The browser editor shows groups and can collapse, expand, move and ungroup them.

## Placeholders and variables

Placeholders can be used in arguments, paths and environment variables:

| Placeholder | Value |
| --- | --- |
| `{in}`, `{in2}`… | the data of the input ports, written to files |
| `{out}` | the file the program must write (with output `file {out}`) |
| `{dir}` | the folder of the pipeline file |
| `{tmp}` | a temporary folder of the node, deleted at the end |
| `{cpus}` | the cores reserved for the node |
| `{var:name}` | the value of a pipeline variable |
| `{item}`, `{index}`, `{file}` | in *For each*: the item, its number, the file name |
| `{col:name}` | in *For each* over a samplesheet: the field of column *name* |

**Variables** are created with **+** in the left panel. A numeric variable can have minimum, maximum and step: it then shows a slider, and moving it updates the previews. **Sweep…** runs the pipeline for several values of the variable (for example `5, 10, 20` or `1:50:5`) and shows the results side by side.

With **⚙** a variable becomes a **typed parameter**: type (*string*, *integer*, *number*, *boolean*, *choice*, *file*, *folder*), allowed choices, description and requirement. The panel shows the matching control (a checkbox for booleans, a list for choices) and flags an invalid value at once; `--set`, Sub-pipeline nodes and the full run reject values of the wrong type, and `pipenode check` also reports files and folders that do not exist.

## Live preview and full run

The **live preview** runs after every change, if **Live** is checked:

- the input is a sample: the first 1000 lines or 1 MB, adjustable in the pipeline settings;
- only the nodes whose configuration or input changed are run again; the others come from the cache;
- nodes with side effects do not run (their status is *waiting*), and Output nodes write nothing;
- every node has a timeout (10 s by default).

The **full run** (▶ Full run, Ctrl+R) processes the whole input, runs the nodes with side effects and writes the Output files. **Stop** (Ctrl+.) interrupts it. If a node fails, **Go to error** selects it.

When a node fails, the preview explains the **probable cause** in a box above the output and, when there is one, offers the **fix** with a button: for example grep exiting with 1 because it finds no lines (accept code 1), a timeout or memory limit that is too low, a script with Windows line endings. It also recognises missing programs, Python modules and R packages, files that do not exist, permissions, awk syntax errors, invalid JSON for jq, SSH problems, container images and conda environments. The same explanations appear in the browser editor and, preceded by →, in the output of `pipenode run`.

**Run up to here**, in the inspector of every node except Output, makes a full run of that node and of the nodes it depends on only: the rest of the pipeline does not run and keeps the results it had. It is not recorded in the history. From the command line: `pipenode run file.pipe.yaml --until id`, which writes the data of the node to stdout.

**Node status** is shown in the header of each node: *ok*, *error*, *skipped* (its branch is not active), *blocked* (a node upstream failed), *waiting* (side effects, only in the full run), *cache*, *partial*, *frozen*.

### Preview tabs


- **Output**: the output, with table view for CSV/TSV, tree view for JSON and colours for logs. Below the table, **First row as header** sets whether the first row names the columns or is data (the columns are then numbered); the choice is saved with the node and also applies to export. **Export the result** saves the complete output of the node as TXT (the text as it is), CSV, TSV, ODS (LibreOffice) or XLSX (Excel): the output is split into columns if it is CSV or TSV, or if all lines have the same number of space-separated fields, otherwise each line becomes one cell; in spreadsheets numbers stay numbers (those with leading zeros stay text) and the header is bold and frozen. The result of the last execution is exported: the sample in the preview, the complete data after the full run.
- **Text**: the plain output.
- **Errors**: the standard error of the program.
- **Compare**: the differences from the previous output, or from a pinned reference (**Pin**).
- **Details**: status, message, exit code, duration and configuration.

## Logic gates

The **Logic gate** node compares the records (lines) of its inputs by **key** and combines them as sets:

| Operation | Result |
| --- | --- |
| **Union (OR)** | the records of all the inputs, in order |
| **Intersection (AND)** | the records of the first input whose key is in all the others |
| **Exclusion** | the records of the first input whose key is in none of the others |
| **Exclusive (XOR)** | the records whose key is in one input only |
| **In at least K inputs** | the records whose key is in at least K inputs |

The **key** is the whole line, one or more **fields** (`2`, `1,3`, `2-4`, `3-`: several fields form a composite key; literal separator such as `,` `;` `:`, or spaces and tabs) or the part found by a **regular expression** (POSIX ERE, longest leftmost match; lines without a match are ignored). **Ignore case** compares in lowercase (with the regular expression the line is lowercased: write the expression in lowercase), **Trim spaces** removes the spaces around the key, **Keep duplicates** outputs every record, not only the first one of each key.

There are 2 or more inputs (up to 8). An input whose branch is not active counts as empty. Example: failed logins in input 1, banned IPs in input 2, key the field with the IP: the intersection gives the logins from IPs already banned, the exclusion those still to ban. In the bash export the gate becomes an equivalent `awk` program; towards Galaxy a wrapper tool (custom servers).

## Regular expression tester

**Test…** next to the regular expressions (Condition, key of the Logic gate, arguments of `grep` and `sed` in the Command node) opens the tester: the expression is tried on the data that reach the node (the sample can be edited), the matches are highlighted line by line, with the count and the groups of the first match. The **dialect** follows the node: RE2 for Conditions (`\d`, `(?i)`), POSIX ERE for the logic gates and awk, `grep -E`, `grep -P` and basic grep (BRE, as in sed) tried with the system grep. **Use** puts the expression back in the node.

## Conditions and branches

A **Condition** node tests its input and passes it unchanged to the *true* or the *false* output; the nodes on the other branch are skipped. Available tests:

- **regular expression**: true if at least one line matches (RE2 syntax);
- **exit code of the upstream node**, compared with a value;
- **number of lines**, compared with a value;
- **empty input**;
- **command**: a program that reads the input; exit code 0 means true.

A **Merge** node joins the branches again: *first active branch* behaves like if/else, *concatenate* joins all the active branches in order, *line by line* puts the corresponding lines of the active branches side by side. In line-by-line mode line N of the output is made of lines N of the inputs, in port order (`in1`, `in2`…), separated by the chosen **Separator**, also several characters long (`\t` tab, `\n` newline, `\\` backslash; empty = tab); shorter inputs contribute empty fields, as with `paste`. For example, with the inputs `a`/`b` and `1`/`2` and the separator ` = ` the result is `a = 1` and `b = 2`.

## For each and sub-pipelines

**For each** repeats a body for every item of its input:

- **items**: each line, each block (separated by blank lines), each file matching a pattern (`{dir}/*.log`), each row of a samplesheet or each group of lines with the same key;
- **body**: a command, a script or a sub-pipeline;
- **parallel**: how many items run at the same time.

The outputs of the items are joined in the order of the items. In the preview only the first 20 files are processed.

**Samplesheet.** The input is a table with a header, of the kind used by nf-core pipelines to describe samples (`sample,condition,fastq`). The separator is the tab if the header contains one, otherwise the comma; fields may be enclosed in quotes (`""` for a quote), but each record must fit on one line. Every row after the header is an item: `{item}` is the first field, `{col:name}` the field of column *name*, and the input of the item is the row itself. A column given with `{col:…}` and missing from the header stops the node with the list of the available columns.

**Groups.** The lines of the input are grouped by key, with the same options as logic gates (whole line, fields with a separator, regular expression, case-insensitive, outer spaces ignored); groups follow the order in which each key first appears. Every group is an item: `{item}` is the key (with several fields, joined by the separator) and the input of the item is the lines of the group. Lines without a key (regular expression without a match) are discarded.

**Items per job.** With a queue manager configured, this field sets how many items run in sequence in a single job (batch): with many short items it reduces the number of submitted jobs and the load on the manager. The job timeout is the node timeout multiplied by the number of items in the batch; result, output and errors remain separate for each item. In local execution the value has no effect.

In the bash, step-based (make, Snakemake, DAGMan, Nextflow) and Python exports, samplesheets and groups are translated with the same behaviour as the full run; the CWL and Galaxy exports do not support them and report them in the notes.

A **Sub-pipeline** node runs another `.pipe.yaml` file or a module of the library (chapter *Modules, versions and collaboration*): the data goes to its first Input node, and the output is the data reaching its Output nodes, or, if it has none, that of its final nodes (or the node given in *Output node*). If the sub-pipeline declares variables, the inspector shows a field for each one, with the default as a hint; otherwise variables are passed one per line as `name=value`. **Open** opens the sub-pipeline for editing.

## Repetitions and retries

The graph of a pipeline admits no cycles: repetitions are expressed with the **Repeat** node, which contains the loop, and with the **retries** of single nodes. The other needs that a program would cover with a jump are met by existing constructs: steps are skipped with a **Condition** and a **Merge**, and a run is restarted from a given point with **Run up to here** and with the resume of an interrupted run.

### Repeat node

The **Repeat** node runs its body (a command, a script or a sub-pipeline) several times: the output of each iteration becomes the input of the next one. Typical applications are iterative procedures that stop at convergence: repeated correction of an assembly (polishing), iterative mapping on a consensus, iterative removal of outliers (sigma clipping), decoding of data encoded several times.

- **Check**: *repeat until* (checked after each iteration: the body runs at least once and the loop ends when the condition is true) or *repeat while* (checked before each iteration: the loop continues while the condition is true and may run no iteration at all).
- **Condition**: *data unchanged* (true when the last iteration did not modify the data: the convergence criterion), regular expression, number of lines, empty data, exit code of the last iteration, or a command that receives the data on stdin (true with code 0). **Negated condition** inverts the condition, for example to repeat while the data are not empty.
- **Maximum iterations**: a mandatory limit, 10 by default. When the limit is reached the node returns the data of the last iteration; with **Error when the limit is reached** it ends with an error instead.
- **Constant inputs**: with a command or script body, the inputs `in2`, `in3`… stay the same at every iteration (for example the reads, while the reference changes); they are used in the arguments as `{in2}`, `{in3}`.
- **Placeholders**: `{iter}` is the iteration number, from 1; `{in}` holds the data of the iteration as a file.

In the preview iterations stop at 5 and the result is marked as partial. The message of the node reports the number of iterations and the reason for stopping; the history records the number of iterations.

### Retries after an error

Command, Script, For each and Repeat nodes have the **Retries after an error** section, which applies to the full run (in the preview an error is shown at once):

- **Additional attempts**: the maximum number of new runs after an error (up to 20);
- **Codes that trigger a retry**: exit codes that cause a retry, for example 137 (process killed when memory ran out) or 140 (Slurm time limit); with an empty field any error causes a retry. Exceeding the memory limit or the timeout of the node always causes a retry;
- **Resource factor**: at each new attempt the memory limit and the timeout are multiplied by the given factor (with 2: 4 GB, 8 GB, 16 GB); the value 1 leaves them unchanged. On clusters the factor applies to the resources requested by the jobs.

The message of the node reports the attempt with which it ended; the history records it.

### Repetitions and retries in exports

| Export | Repeat node | Retries |
| --- | --- | --- |
| Bash script, Makefile | `while` loop in the step of the node | retry loop in the step, with timeout and factor |
| Python script | loop in the engine of the script | retries in the engine of the script, with timeout, memory limit and factor |
| Snakemake | loop in the step of the node | `retries` and resources (`mem_mb`, `runtime`) as functions of the attempt; Snakemake retries after any error |
| Nextflow | loop in the step of the node | `errorStrategy` with the given codes, `maxRetries`, `memory` and `time` as functions of `task.attempt` |
| HTCondor DAGMan | loop in the step of the node | `RETRY`, `request_memory` as a function of `$(RETRY)`; with the given codes, a POST script decides whether to retry |
| CWL | unrolled up to the maximum iterations: each iteration after the first is a step with `when` | not translated: configured in the engine (for example `toil-cwl-runner --retryCount`) |
| Galaxy | unrolled up to the maximum iterations, with `when` and `pick_value`; the *data unchanged* condition requires the wrappers | not translated: configured on the server |

CWL and Galaxy have no loops: unrolling produces one step per iteration up to the given maximum, and each iteration after the first runs only if the condition requires it; the result is that of the last iteration executed. The export report notes the unrolling and the parts not translated.

## Multiple cores

PipeNode Studio runs independent nodes at the same time and assigns the cores of the machine:

- **Program cores**: the number of cores used by the program itself (`sort --parallel`, `samtools -@`). The scheduler reserves them, and the value is available as `{cpus}` and in the `PNS_CPUS` variable.
- **Split the input**: a line-by-line filter (grep, sed, awk, `jq -c`) can split its input at line boundaries and run the parts in parallel; the results are joined in order. Inputs under 256 KB are not split.
- **Recombination**: for nodes that need the full input, a command recombines the parts: `sort -m {parts}` for `sort`, `awk '{s+=$1} END {print s}'` for `wc -l`.
- **Maximum cores** (pipeline settings) limits the cores used by the pipeline; from the command line `--jobs N`.
- **Maximum memory (MB)** (pipeline settings) is the memory that the nodes with a *Memory limit* can reserve together (default: 90% of the memory of the machine). A node, or an item of a *For each*, starts only when enough free cores and memory are available, so several items with a high limit do not exhaust the memory of the machine.

When resources are short, the node with the most work downstream starts first. Smaller nodes may use the resources left free, but a node that has waited too long stops this overtaking until it starts, so a node with many cores or much memory does not wait indefinitely.

## Long runs: resume, profile and memory

### Resuming an interrupted run

In the full run the result of every successful node is saved in a *checkpoint* (in the user cache, `~/.cache/pipenode/checkpoints`). If the run stops because of an error, a cancellation or a machine turned off, **Resume run** (next to **Run**, visible only when there is something to resume) starts again from where it stopped: the nodes already completed are not run again, not even those with side effects.

A node is resumed only if configuration, variables used and upstream nodes are the same and if all the upstream nodes have been resumed too; for file Inputs and for the files named in the arguments the size and date count. Resumed command or stream Inputs are not read again: the data captured then are used. So it is enough to fix the node that failed (or the data) and resume: only what depends on the change runs again. When a full run ends without errors the checkpoint is deleted.

- Resuming works for pipelines saved to a file; nodes with secret variables are not saved to disk and run again.
- In the pipeline settings, **Save results for resuming** turns the checkpoint off (`no_checkpoint: true`): useful when the outputs are huge and disk space matters.
- From the command line: `pipenode run file --resume`; `pipenode checkpoint file` shows what is saved, `--clear` deletes it.

**Resume per item.** In a *For each* every successful item is saved as well: if the node fails for some items, resuming runs again only those that failed, and the same happens in the later attempts of the same run (*Retries after an error*). An item is reused when the node configuration, the variables used and the data of the item (line, samplesheet fields, file content) are unchanged; the node message states how many items were reused. Nodes marked as nondeterministic always run all their items again.

**Data on disk.** With thousands of items the results are not kept in memory: the output of an item above the spool threshold is written to a temporary file, and the result of the node is assembled by reading these files in item order; the temporary files are removed at the end of the run. Checkpoints are written to a temporary folder and made final with an atomic rename, after files and folders have been synchronised to disk (fsync): a power failure leaves no incomplete checkpoint, and resuming continues from the last saved item.

### Run profile

**Profile** (toolbar) shows the last run as a Gantt chart: for every node start and duration, CPU time, peak memory (RSS) and granted cores. At the top there are the total duration, the overall CPU and the average busy cores: a value close to 1 on a machine with many cores means that the pipeline is mostly sequential. Light bars are nodes taken from the cache or resumed. A click on the name selects the node.

- The profile is also recorded in the history: **Profile** in the history window, `pipenode history file --show id`.
- `pipenode run file --profile` prints the table with a text timeline.
- CPU and memory are those of the processes started by the node (summed for CPU, the maximum for memory); for remote or container nodes they refer to the local client. On Linux the memory is read during the full run; on macOS and Windows it is the one reported by the system at the end of the process.

### Memory limit

**Memory limit (MB)**, in Command, Script and For each nodes, stops the node with the error *memory limit exceeded* when its processes (with their children) go beyond the threshold, before they slow down or freeze the machine. On Linux and macOS PipeNode Studio checks the memory of the node's process group; on Windows the limit is that of the job object (allocations beyond the threshold fail).

The limit is also passed to the exports: `resources: mem_mb` in Snakemake and `request_memory` in HTCondor DAGMan, together with the program cores (`threads`, `request_cpus`).

## Remote nodes and containers

In the **Execution** field of a Command or Script node:

- **on a remote host (SSH)**: the node runs on the given host (`user@server` or an alias of `~/.ssh/config`), in BatchMode, so key authentication is needed. Stdin and stdout pass over the connection. If the command uses `{in}`, `{out}` or `{tmp}`, the files are copied to a temporary folder on the host and back, in a tar archive over the same connection: the host only needs `sh` and `tar`. The node's environment variables apply on the host.
- **in a container**: the node runs with `podman` or `docker run --rm -i`. The pipeline folder is mounted read-only on `/work`, the node's files on `/pd`. The network is off unless **Network enabled** is checked.

The result of a remote node depends on the state of the host: consider the *Nondeterministic* flag, or **Freeze output** to avoid running it at every change.

## Cluster execution and shared cache

### Slurm and HTCondor

In the pipeline settings, **Queue manager** chooses Slurm or HTCondor. In the full run the Command, Script and For each nodes become jobs of the manager; Input, Condition, Merge, Logic gate and Output run on the PipeNode Studio machine, like the whole live preview. Every item of a *For each* and every part of a split input is a job of its own, so the work spreads over the compute nodes.

For every job PipeNode Studio writes input data and script in the **job folder** (default `{dir}/.pipenode/cluster`), submits it (`sbatch` or `condor_submit`), follows its state and at the end reads output, errors and exit code; the job folder is deleted. On the canvas the node shows **queued** while the job waits and *running* while it runs; the preview shows the job number (*slurm 4242*). Cancelling the run cancels the jobs (`scancel`, `condor_rm`).

- The node's **Program cores** and **Memory limit** become `--cpus-per-task` and `--mem` (Slurm) or `request_cpus` and `request_memory` (HTCondor); the node timeout becomes `--time`.
- **Manager options**: one per line, `sbatch` options (`--partition=short`, `--account=project`, `--qos=…`) or lines added to the HTCondor submit file (`requirements = …`, `+AccountingGroup = "group"`).
- **Never on the cluster** (in the node) keeps a node on this machine: light programs, licences or resources available only here.
- **Queued jobs (max)** limits the jobs queued or running at the same time (default 1000): further jobs are submitted as the queue frees up, within the per-user limits of the manager. **Submissions per second** limits the rate of `sbatch` or `condor_submit` (default 10). The state of the jobs is queried with a single command for all running jobs (`squeue`/`sacct` or `condor_q`, in groups of 400), whatever the number of jobs.
- **Job array** (*For each* node): all items, or the batches defined by **Items per job**, are submitted as a single job array (`sbatch --array`, `queue N` in HTCondor) instead of one submission per item; the **Parallel** field limits the tasks running at the same time (`%N` in Slurm, `max_materialize` in HTCondor). An array larger than the queue limit is split into several arrays. Each task writes its own exit code: when resuming, only the failed items are submitted again.
- From the command line `pipenode run file --cluster slurm|htcondor|none` changes the manager for that run.

Requirements: the manager's commands on the PipeNode Studio machine (`sbatch`, `squeue`, `scancel`, and `sacct` for the profile; or `condor_submit`, `condor_q`, `condor_rm`, `condor_history`), the pipeline folder and the job folder on a filesystem visible from the compute nodes, and the same programs and interpreters at the same paths (or a shared conda environment, see *Bioinformatics*). `pipenode check` checks commands and folder. The run profile reports CPU and memory of the jobs when the manager records them (`sacct`, `condor_history`).

If a job ends without an exit code (killed for time or memory, broken node) the node fails with the final state of the job; a job held by HTCondor stops the node with the reason. With resuming (*Long runs*) a run continues without submitting the successful jobs again.

### Nextflow engine

In the pipeline settings, **Engine** (section *Full run engine*) assigns the full run to **Nextflow** instead of the PipeNode Studio engine. In this case the pipeline is exported in the nf-core style (see *Export*) to the `{dir}/.pipenode/nextflow` folder and executed with `nextflow run -resume`; the progress of the tasks is shown in the canvas as for the internal engine (nodes running, completed, retries, errors with the content of `.command.err`), and the outputs of the nodes are read from the task folders, so previews, history and provenance remain available.

- **Resume**: through `-resume`, nodes already completed with the same data and configuration are taken from the Nextflow cache also in later runs, not only after an interruption.
- **Profile**: it follows the **Queue manager** (`slurm`, `htcondor` or `standard` for local execution). When a job folder is set, the Nextflow work folder is created inside it (`nextflow-work`), so that it is visible to the compute nodes.
- **nextflow run options**: options added to the command, for example `-with-report report.html` or `-c resources.config` for cloud executors (AWS Batch, Google Batch, Azure Batch), Kubernetes, containers and per-process resources.
- The pipeline variables are passed as parameters (`params.json` file), secret variables as environment variables.
- The live preview and *Run up to here* always use the PipeNode Studio engine.
- From the command line, `pipenode run file --executor nextflow|local` selects the engine for a single run.

Requirements: Nextflow 25.10.4 or later in the PATH (or in the `PNS_NEXTFLOW` variable) and, for *For each* and Sub-pipeline nodes, `pipenode` in the PATH also on the compute nodes. In local execution the requests of the processes are capped to the cores and memory of the machine (`process.resourceLimits`).

### Internal engine or Nextflow at large scale

For hundreds or thousands of samples on a cluster the internal engine is adequate when job arrays, queue control and per-item resume are used: each submission groups many items and the state is queried in aggregate. For the cloud (AWS Batch, Google Batch, Azure Batch, Kubernetes) and for per-process containers the Nextflow engine, or the Nextflow export run directly, is the appropriate choice, as it inherits the executors, data staging and reports of Nextflow.

### Shared cache

The on-disk results cache is personal (`~/.cache/pipenode`). In a group working on the same data a **shared cache** can be used: a folder on a common filesystem, given in **Shared cache** (pipeline settings) or with the `PNS_SHARED_CACHE` variable. Entries are written with group permissions (folders 2775, files 664), so a result computed by one user is valid for the others too: same node, same input data and same program (path, size and date of the executable).

```bash
sudo mkdir /shared/pipenode-cache
sudo chgrp bioinfo /shared/pipenode-cache
sudo chmod 2775 /shared/pipenode-cache
```

The shared cache has a 20 GB cap and a 30-day lifetime. Whoever can write to the folder can also alter the results of the others: share it only between trusted users, like any common working folder.

## nf-core pipelines

The **nf-core** node runs an existing Nextflow pipeline as a step of the pipeline: a pipeline of the [nf-co.re](https://nf-co.re) catalogue (`nf-core/rnaseq`, `nf-core/sarek`…), any repository (`owner/repo` on GitHub, a GitHub, GitLab or Bitbucket URL) or a local folder containing `main.nf`. The node runs only in the full run; in the live preview it waits.

### Choosing the pipeline

Adding the node from the palette, or **Catalogue…** in the inspector, opens the selection window:

- **nf-co.re catalogue**: the nf-core pipelines with description, topics and releases, filtered by name, description or topic; archived pipelines are excluded. The catalogue is kept for one day in the user cache (**Refresh** reloads it) and remains available without network, in the last saved version.
- **Repository or folder**: free reference to the pipeline, and revision.

In the inspector:

- **Revision**: release, branch or commit (`-r`); when empty the default branch of the repository is used. For reproducibility a release should always be given.
- **Profiles**: configuration profiles (`-profile`), comma separated: `test`, `docker`, `singularity`, `conda` or an institutional profile of nf-core/configs.
- **Parameters**: one parameter per line as `name=value`. **Parameter form…** reads the `nextflow_schema.json` of the pipeline at the given revision and presents the parameters by group, with description, type, allowed values, defaults and required parameters (marked `*`); hidden parameters are available with **Show hidden parameters**. The values are written to a parameter file converted to the types of the schema (integers, decimals, booleans, text), so `07` remains the number 7 and not the text "07"; a value that cannot be converted is reported before the run. `{var:name}` and `{dir}` are allowed; parameters with relative paths are resolved against the pipeline folder.
- **Nextflow options**: additional `nextflow run` options, for example `-stub` for a trial without programs.

### Input data and results

The node receives the **samplesheet** from the upstream node (for example an Input from a file or text, or the result of a node that generates it): the content is written to the launch folder as CSV, TSV or JSON according to the detected format and passed as `--input`. In CSV and TSV samplesheets, relative paths of existing files (`data/s1_R1.fastq.gz`) are made absolute against the pipeline folder. The `input` parameter, when given, takes precedence over the upstream node; with neither samplesheet nor parameter the pipeline uses its own defaults (for example those of the `test` profile).

The `out` output contains the list of the files of the results folder (one absolute path per line), usable by a *For each* over files or by a downstream Command; the `err` output contains the Nextflow log. The results folder is `{dir}/.pipenode/nfcore/<id>/results`, unless the `outdir` parameter states otherwise, and is emptied at the start of each run.

### Execution, resume and process state

The pipeline runs with `nextflow run … -resume` in the launch folder `{dir}/.pipenode/nfcore/<id>`, which keeps the work folder (`work`) and the Nextflow cache between runs: an interrupted run, or one repeated after changing a parameter, resumes from the processes already completed. During execution the node reports the number of processes completed, taken from the cache, running and failed, read from the trace file; on error the message lists the failed processes with their exit code and the error lines of the log. *Retries after an error* and *Timeout* apply to the whole execution: each attempt resumes with `-resume`.

- **Local execution**: the node reserves all the cores of the pipeline (or those given in **Program cores**) and the available memory; the requests of the processes are capped to these resources.
- **Cluster**: with a queue manager configured, Nextflow submits the processes to Slurm or HTCondor (`slurm` or `condor` executor), with the limits on queued jobs and submissions per minute of the pipeline settings and the *Manager options* as `clusterOptions`; the work folder is created in the job folder, when given. **Never on the cluster** keeps the execution local.
- **Configuration parser**: nf-core releases older than Nextflow 25.10 are not compatible with the strict parser; the node sets `NXF_SYNTAX_PARSER=v1`, unless the environment or the environment variables of the node state otherwise.

### Reports, history and RO-Crate

At the end the inspector presents links to the **MultiQC report**, the Nextflow execution report, timeline and DAG and the results folder, together with the **run history** of the node (date, revision, processes completed, cached and failed). In the full run the reports are copied to the history (`reports/<id>/` in the run folder) and included in the RO-Crate as result files of the node action, together with the `nextflow run` command with revision, profiles and parameters.

### Offline execution

With **Offline execution** the node runs a previously downloaded copy of the pipeline with `NXF_OFFLINE=true`. **Download copy** prepares it at the given revision: for nf-core pipelines with `nf-core pipelines download` (when nf-core tools is installed), together with the institutional configurations and, if requested, the Singularity or Docker container images; for other repositories with `git clone`. The copies are kept in `~/.cache/pipenode/nf-core/offline` (or in the folder given by `PNS_NFCORE_HOME`). The parameter schema is read from the offline copy or from the saved copy, without network access.

### Export and command line

In the exports (bash, Python, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy) the node becomes a bash step that runs `nextflow run` with the same parameters, profiles and revision, in the `nfcore/<id>` folder (or in the one given by `PNS_NFCORE_DIR`), and returns the list of the result files.

From the command line:

```
# nf-co.re catalogue
pipenode nfcore search rna
# parameters of the pipeline
pipenode nfcore params nf-core/rnaseq -r 3.28.0
pipenode nfcore download nf-core/rnaseq -r 3.28.0 --containers singularity
# YAML node with the required parameters
pipenode nfcore node nf-core/rnaseq -r 3.28.0
pipenode nfcore history analysis.pipe.yaml nf_rnaseq
```

Requirements: Nextflow in the PATH (or in `PNS_NEXTFLOW`), Java, and the tools of the chosen profiles (Docker, Singularity/Apptainer or conda); for the offline copy nf-core tools or git.

## Imported Galaxy workflows

The **Galaxy** node runs an existing Galaxy workflow as a step of the pipeline: a workflow downloaded from a server (`.ga` format), a gxformat2 workflow (`.gxwf.yml`) or one of the [Intergalactic Workflow Commission](https://iwc.galaxyproject.org). The workflow runs on a Galaxy server (usegalaxy.it or another configured server) or locally with Planemo; it is not translated into PipeNode nodes, because the steps of a workflow are Galaxy tools whose command is defined by the tool wrapper and by the server. The node runs only in the full run; in the live preview it waits.

### Import and check

The workflow is added from the palette (**Galaxy** node), with **File → Import Galaxy workflow…** or with **Open…** in the inspector, by choosing a file or giving a URL: the page of a workflow published or shared on a Galaxy server, the API URL (`/api/workflows/<id>`) or a `.ga` file on GitHub. The downloaded workflow is saved in the pipeline folder.

The node has one input for each data or collection input of the workflow (`in`, `in2`… in workflow order); the inspector shows the mapping between ports and labels, with formats and collection type. Parameter inputs (text, numbers, booleans) appear in the **Workflow parameters** section, with the default of the workflow; `{var:name}` is allowed. When the workflow changes and its inputs no longer match the ports, **Update the ports** realigns them and removes the connections to ports that no longer exist.

**Check on the server** evaluates the workflow before the run, with an outcome among *Runnable*, *Runnable with differences* and *Not runnable*:

- the tools of each step, also inside subworkflows, available on the server at the given version; for a missing version the most recent installed versions are listed (Galaxy runs the step with an installed version, so the outcome is *with differences*); a missing tool makes the workflow not runnable;
- required inputs connected and required parameters with a value; types of the connected files compatible with the expected ones; parameters within their limits and among the allowed values;
- API key of the server;
- pause steps, which require a manual action in Galaxy;
- labelled outputs (without them all visible datasets of the history are downloaded).

The tool list of the server is kept for one day; hidden tools (converters, internal tools) are looked up one by one. The same check is part of the pipeline **Check** and of `pipenode check`.

### Workflow data

Many workflows need data to analyse: raw FASTQ reads, a table, a reference genome. The **Workflow data** section of the inspector shows for each data input:

- the **expected type**: the one declared by the workflow; when the workflow does not declare it, the types mentioned in the input description (for example *paired-end raw reads in fastqsanger or fastqsanger.gz format*, marked as *from the description*) or, failing that, those inferred from the tools receiving the input (marked as *inferred*); with the compatible extensions; for collections the collection type and its layout (list, forward/reverse pairs);
- the **description** of the input written by the workflow author;
- the **source**: the connected node and the file, list of files or URL it provides, with the result of comparing the file type with the expected one. A file of a type other than the expected one (a FASTA where a FASTQ is needed) is reported with a warning but not blocked: a file of any format can always be used, and it is uploaded with the detected type or with the one set in **Datatype**. A CSV expected as tabular is converted to tab-separated text on upload.

**Files…** opens the file chooser filtered on the compatible extensions (the *All files* filter shows any file): for a dataset one file is chosen, for a collection several files, also with the glob search in the subfolders. The chosen files are written to an Input node connected to the port, created to the left of the Galaxy node or updated if it is already connected to this input only. For collections the Input node contains a list with one element per line: `identifier<TAB>file` for lists, `identifier<TAB>forward<TAB>reverse` for pairs; the identifier becomes the element name in Galaxy. Pairs are recognised by the `_1`/`_2` or `_R1`/`_R2` suffixes.

**URL…** sets one or more `http`, `https` or `ftp` addresses that Galaxy downloads directly, without going through the local computer: it is the fastest way for large public data (ENA, Zenodo). In collection lists files and URLs can be mixed, and a line with a glob (`reads/*_R?.fastq.gz`) stands for the matching files at run time.

**Datatype** sets the type declared to Galaxy on upload: it is chosen from the menu of known types or typed as any Galaxy datatype (for example `fastqillumina` or `h5mu`); with *Automatic* the type expected by the workflow that matches the file is used or, failing that, the one detected from the extension.

When the tests file sits next to the workflow (`<name>-tests.yml`, as in the IWC repositories; it is downloaded together with the workflow from GitHub), **Test data…** shows the test cases and applies one: inputs (remote files stay URLs), datatypes and parameters. It is the simplest way to try a workflow before using it on one's own data.

Numeric parameters with limits (for example *number of items ≥ 1*) and those with a list of allowed values are checked while typing; the check of file and parameter types is also part of **Check on the server** and of `pipenode check`.

### Execution on a server

**Run on** selects the server among the configured ones (see *Export to Galaxy* for servers and API keys); the key is set with **API key…**. At each run:

1. the workflow is imported into the account of the user, only once as long as the file does not change;
2. a history is created (default name *PipeNode · workflow · date*, editable in **History**);
3. the inputs are uploaded to the history with the datatype described in *Workflow data* (CSV files expected as tabular are converted, URLs are downloaded by Galaxy): a data input as a dataset; a collection from a list of files or URLs, one per line (for example an Input with the list or the output of an `ls` Command), as a list or, for `list:paired`, as a list of pairs;
4. the workflow is invoked and the node reports the invocation state and the jobs completed, running, queued, failed and paused;
5. at the end the labelled outputs are downloaded to `{dir}/.pipenode/galaxy/<id>/outputs` (collections in subfolders per element) and the `out` output of the node contains the list of files.

On error the message lists the failed jobs with tool, exit code and last lines of the standard error. Stopping the run also cancels the invocation on the server. *Retries after an error* and *Timeout* apply to the whole execution.

### Local execution with Planemo

With **Planemo (local)** the workflow runs with `planemo run`, which starts a temporary Galaxy on this machine and installs the tools from the ToolShed: no account is needed, but the first run takes time and disk space. The inputs are described in a `job.yml` file (collections as lists or lists of pairs, with identifiers and datatypes; URLs as `location`) and the outputs are downloaded to the node folder. Requirements: Planemo (`pip install planemo`) in the PATH or in `PNS_PLANEMO`.

### Reports, jobs and RO-Crate

At the end the inspector presents links to the invocation and the history on the server, the invocation report (Markdown), the jobs with tool, state, times and metrics and the RO-Crate of the invocation exported by Galaxy, when the server allows it, together with the run history of the node.

**Jobs of the last run** summarises the jobs per tool: number of jobs (and failed ones), wall time, CPU time, memory peak, memory and cores allocated by the server, with totals. A tool to which the server allocates at least 1 GB and at least four times the memory actually used is flagged. CPU time and memory peak are available when the server collects cgroup metrics (as usegalaxy.it does); the summary also appears in the node message and in the HTML run report.

In the full run the reports are copied to the history and included in the PipeNode RO-Crate, with the links to the server pages. The Galaxy RO-Crate (a Workflow Run Crate with the workflow in `.ga`, gxformat2 and abstract CWL format, inputs, outputs and steps) is extracted into `reports/<id>/galaxy-crate/` as a nested crate: an RO-Crate-conformant `Dataset`, described by its own `ro-crate-metadata.json` and linked as a result of the node action, so the provenance of the pipeline and of the Galaxy workflow are found in a single RO-Crate.

### Export and command line

In the exports the node becomes a bash step that runs `pipenode galaxy run` with the same inputs, parameters and server: `pipenode` must be available where the export runs.

```
# download the workflow from a server or GitHub
pipenode galaxy fetch 'https://usegalaxy.eu/published/workflow?id=…'
# inputs, steps and outputs; check on the server
pipenode galaxy inspect rnaseq-pe.ga
pipenode galaxy check rnaseq-pe.ga --server usegalaxy.it
# YAML node to add to a pipeline
pipenode galaxy node rnaseq-pe.ga
# run with inputs and parameters, outputs copied to results/
pipenode galaxy run rnaseq-pe.ga \
    --input 'GTF file of annotation=genes.gtf' \
    --input 'Collection paired FASTQ files=reads/*_R?.fastq.gz' \
    --param 'Strandedness=reverse' -o results
# run with the data of the first test case of the workflow
pipenode galaxy run rnaseq-pe.ga --test 1 -o trial
# previous runs of the gx_rnaseq node
pipenode galaxy history analysis.pipe.yaml gx_rnaseq
```

## Reproducibility: environments, versions and provenance

A pipeline is reproducible when whoever runs it again, elsewhere and months later, uses the same programs in the same versions and can show where the results come from. PipeNode Studio does this with three tools: a conda environment per node with its lockfile, container images pinned by digest, and the export of a run as RO-Crate or W3C PROV.

### Conda environment per node

In Command, Script and For each nodes, **Conda environment (.yml)** names an `environment.yml` file (path relative to the pipeline folder). The node runs in an environment created from that file: program and interpreter are looked up inside it, so `seqkit`, `samtools` or a `python` with pandas need not be installed on the system.

- PipeNode Studio creates the environment on the first run with **micromamba**, **mamba** or **conda**, in this order; `PNS_CONDA` chooses the executable. On the canvas the node shows the progress of the creation, which can take a few minutes.
- Environments live in `~/.cache/pipenode/conda` (`PNS_CONDA_DIR` for another folder) and are shared between the pipelines that use the same file: different nodes with the same `.yml` use a single environment.
- A node with a conda environment cannot also run on an SSH host or in a container: in those cases the environment must be prepared on the host or in the image.
- `pipenode check` reports a missing `.yml` file or the absence of micromamba, mamba and conda.

### Lockfile

On the first creation PipeNode Studio writes the platform **lockfile** next to the `.yml` file, for example `environment.linux-64.lock` (or `osx-arm64`, `linux-aarch64`…): the explicit list of packages with version, build and MD5 hash. From then on the environment is always recreated from the lockfile, on every machine of the same platform, with the same exact versions, even when the channels publish new versions. Keep the lockfile under version control together with the pipeline.

The node field shows whether the lockfile exists; **Update lockfile** recreates the environment from the `.yml` (the latest compatible versions) and rewrites the lockfile. Changing the environment or the lockfile invalidates the cache and the resume of the nodes that use it.

### Pinning versions

**Pin versions** (pipeline settings, *Reproducibility* section) or, from the command line,

```
pipenode lock analysis.pipe.yaml
```

regenerates the lockfiles of all the conda environments of the pipeline and pins the container images to their digest: `quay.io/biocontainers/samtools:1.21--h50ea8bc_0` becomes `quay.io/biocontainers/samtools:1.21--h50ea8bc_0@sha256:…`, so a tag moved in the registry does not change the image used. For a single node there is **Pin image** next to the image field. The digest is read with `podman` or `docker`, which pull the image if it is missing.

### RO-Crate and W3C PROV

From **History**, for the selected run:

- **RO-Crate** exports the run as a *Workflow Run Crate* (RO-Crate 1.1, Process/Workflow Run Crate 0.5 profiles): a zip with the pipeline, the saved outputs and `ro-crate-metadata.json` in JSON-LD, with one action per node (command, program and version, start and end, inputs and outputs with SHA-256 hash). It is the format accepted by WorkflowHub and readable by Zenodo and by the `ro-crate-py` tools.
- **PROV** exports the same provenance as **W3C PROV-JSON**: activities (the nodes), entities (the data with their hash), agents (user and PipeNode Studio) and the *used*, *wasGeneratedBy*, *wasAssociatedWith* relations.

From the command line: `pipenode history file --crate id [-o run.zip]` (with `-o folder/` it writes the folder instead of the zip) and `pipenode history file --prov id [-o prov.json]`.

## Modules, versions and collaboration

A well-made pipeline becomes a reusable piece: a **module** with a version, typed parameters and a description, which other pipelines use as a sub-pipeline. Versions are compared visually and kept in git.

### Parameters

The parameters of a module are its variables (chapter *Placeholders and variables*). A pipeline that declares at least one typed, described or required parameter is treated as a module: a node using it can pass only the declared parameters, with values of the right type, and must give a value to the required ones. A relative path passed to a *file* or *folder* parameter is taken relative to the pipeline that uses the module.

### Version and publishing

In the pipeline inspector, section **Module and versions**, the **version** is set (semver `major.minor.patch`: major for incompatible changes of parameters or outputs, minor for additions, patch for fixes) and the **description**.

**Publish as module** copies the saved pipeline into the library as a new version: `<library>/<name>/<version>/module.pipe.yaml`, together with the local files it uses (conda environments with their lockfiles, input files, scripts referenced as `{dir}/…`, sub-pipelines). A published version is never modified again: a fix is a new version, so whoever uses 1.2.0 always gets the same result. From the command line:

```
pipenode module publish qc.pipe.yaml                  # next version (patch) or the version of the pipeline
pipenode module publish qc.pipe.yaml --bump minor --lib /shared/pipenode-modules
pipenode module list
pipenode module show qc@^1
```

### The library

The library is the set of these folders, in this order:

1. `modules/` next to the pipeline (project modules, in its repository);
2. the folders of `PNS_MODULES`, separated as in the PATH (a group library on a shared filesystem);
3. the personal library, `~/.config/pipenode/modules`.

A folder can also hold a hand-written `<name>.pipe.yaml` file with the `version` field. Modules appear in the **Templates** panel, in the *Modules* category: a click adds a Sub-pipeline node with the latest version.

### Using a module

In the **Pipeline** field of the Sub-pipeline node (or of the body of a *For each*):

| Value | Meaning |
| --- | --- |
| `module:qc` | the latest version of module `qc` |
| `module:qc@^1.2` | the latest compatible one: 1.2.0 or later, with major 1 |
| `module:qc@~1.2` | the latest one with the same minor: 1.2.x |
| `module:qc@1.2.3` | only that version |
| `module:qc@>=1.2, <2` | a range |
| `analysis/qc.pipe.yaml@^1` | a file, which must have a compatible version |

Pre-releases (`2.0.0-rc1`) are used only if the constraint names them. **Modules…** picks module, version and constraint from a list with description and parameters; below the field the version actually used is shown. Changing the version of a module invalidates the cache and the resume of the nodes using it. In exports (bash, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy) the module becomes the file of the version chosen at export time. `pipenode run module:qc@^1 -i data.fastq` also runs a module directly.

### Comparing versions

**Compare…** compares the pipeline in the editor, unsaved changes included, with the version saved on disk, with the last or another git commit, or with another file. The comparison lists, field by field, the added, removed and changed nodes, the edges, the variables and the settings; **Highlight on the canvas** outlines the added (green), changed (amber) and only moved (blue) nodes. The highlight disappears at the first change or with Esc.

From the command line:

```
pipenode diff old.pipe.yaml new.pipe.yaml
pipenode diff analysis.pipe.yaml                 # against the last commit
pipenode diff analysis.pipe.yaml --rev v1.0      # against a tag or a commit
```

`pipenode diff` exits with 1 if there are differences. To see the node-level comparison in `git diff` and `git log -p` too:

```
echo '*.pipe.yaml diff=pipenode' >> .gitattributes
git config diff.pipenode.command 'pipenode diff'
```

### Git

**Git history** (section *Module and versions*) lists the commits that touched the file, with branch and status. For a commit: **Compare with the editor** and **Restore in the editor**, which opens that version without saving it (save it to restore it; it must be authorised again before running). **Commit** saves the pipeline and records it with the given message, together with the `.yml` files of the nodes' conda environments and their lockfiles. From the command line: `pipenode git log file` and `pipenode git commit file -m "message"`. The system `git` command is required; the repository is created and connected to its remote with git.

## Cache and frozen outputs

### Cache

Results are kept in memory during the session. Results of local nodes that take at least a quarter of a second are also kept on disk between sessions (2 GB limit, 7-day lifetime). A result stops being valid when the configuration, the input, the program executable or a file named in the arguments changes. Remote and container nodes, nodes with secret variables and nondeterministic nodes never go to disk. In the pipeline settings, **Disk cache** turns it on or off and **Clear** empties it.

### Freeze output

For a slow or remote node, **Freeze output** saves its current output in `.pipenode/frozen/`: the nodes downstream work on that data and the node is no longer run, until **Unfreeze**. It is not available for a node whose output was not kept (streaming run).

## Export and scheduling

**Export** produces:

- **Bash script**: a standalone script equivalent to the full run, including the node timeouts (with the coreutils `timeout` command, or `gtimeout` on macOS);
- **Python 3 script**: a standalone script equivalent to the full run, which uses the standard library only (Python 3.8 or later) and needs neither awk, sed nor coreutils; it therefore also works on Windows. It contains the description of the pipeline (`PIPELINE`) and the engine that runs it: all node types, conda environments, SSH and container nodes, timeouts and memory limit (on all systems: on Linux and macOS through the check of the process group, on Windows through a job object), retries and Repeat nodes. Options: `--set NAME=VALUE` for variables, `--dir` for the pipeline folder, `--jobs N` to run independent nodes in parallel. Sub-pipelines require `pipenode` in the PATH, as in the bash script;
- **Makefile**, **Snakemake** or **HTCondor DAGMan**: a folder with one script per node in `steps/` and the orchestration file. Conditions and merges work through state files in the work folder (`work/`). DAGMan requires a shared filesystem;
- **Nextflow**: a complete pipeline following the nf-core template (nf-core/tools 4.2), checked with `nf-core pipelines lint` and `nextflow lint`: `main.nf` with the initialisation and completion subworkflows, `workflows/<name>.nf`, one module per node (`modules/local/<node>/` with `main.nf`, `meta.yml` and an `environment.yml` from the conda environment of the node), configuration in `nextflow.config`, `conf/base.config`, `conf/modules.config` (cores, memory, timeout, retries and `ext.args` per process) and `conf/test.config`, parameters validated by the nf-schema plugin through `nextflow_schema.json`, program versions collected in a YAML file, nf-test tests, README, usage and output documentation, CITATIONS and CHANGELOG. When a *For each* over samples is fed by an Input from a file, the samplesheet becomes the `--input` parameter, validated with `assets/schema_input.json`. Data pass between processes as files: `-resume` continues an interrupted run without running again the nodes already completed. Variables are set with `--name value`, the pipeline folder with `--dir`; the results of the final nodes and of those connected to an Output are copied to `--outdir`, those of all nodes with `--publish_all true`. The `slurm` and `htcondor` profiles select the executor, in addition to the standard nf-core profiles (`docker`, `singularity`, `conda`, `test`). Requires Nextflow 25.10.4 or later;
- **CWL v1.2**: `workflow.cwl` (one `CommandLineTool` per node, in *packed* form), `inputs.yml` with files and variables, and `README.txt` with notes on the nodes translated approximately. It runs with `cwltool workflow.cwl inputs.yml` or with Toil, Arvados and the other CWL engines. Conditions become steps with `when`, For each nodes a `scatter`, sub-pipelines a nested workflow; the node's conda environment becomes a `SoftwareRequirement` (`cwltool --beta-conda-dependencies`), the container a `DockerRequirement`, cores and memory a `ResourceRequirement`;
- **Galaxy workflow**: see *Export to Galaxy*.

Secret variables are not written to the exported files: the script asks for them in the environment. For nodes with a conda environment the exported scripts use the `dp_env_run` function, which creates the environment from the lockfile (or the `.yml`) with micromamba, mamba or conda where the script runs; the `.yml` file and the lockfile must be reachable at the same paths. In the browser editor the folder formats are downloaded as a zip.

**Schedule** generates a systemd service and timer (hourly, daily, weekly or an OnCalendar expression) and the equivalent crontab line. **Install** writes the units to `~/.config/systemd/user`. An address for e-mail notifications (optionally only on errors) and a folder to watch can also be specified: the pipeline then runs on every new file.

## Export to Galaxy

The opposite direction, running an existing Galaxy workflow as a node of the pipeline, is described in *Imported Galaxy workflows*.

**Export → Galaxy workflow (gxformat2)** translates the pipeline into a [Galaxy](https://galaxyproject.org) workflow that uses the tools installed on the server. The default server is **usegalaxy.it**; **Servers…** adds custom servers (an institutional Galaxy server, a local instance) and stores the API key of each one in the system keyring. PipeNode Studio reads the list of tools installed on the chosen server (kept in cache for one day; **Reload tools** reads it again) and uses only tools that are present.

How the nodes are translated:

| PipeNode Studio | Galaxy |
|---|---|
| Input | workflow input (dataset); pasted text is saved in `data/` to be uploaded |
| Command, Script | `grep`, `sed`, `awk`, `head`, `tail`, `tac` become the *Text processing* tools; `sort`, `uniq`, `wc`, `cut`, `tr` become `awk` programs; one-line bash scripts with pipes become a chain of steps |
| Condition (lines, empty, regex) | a boolean computed from the data that enables the steps of the branch (`when`, Galaxy 23.0 or later) |
| Merge | *first active branch* → `pick_value`; *concatenate* → `tp_cat`; *line by line* cannot be converted |
| For each (files) | list collection input, steps mapped over the collection, then `tp_cat` |
| Sub-pipeline | subworkflow |
| Output (or the final nodes) | workflow outputs |

Variables get their current values; **secret variables are never written** into a workflow. SSH and container nodes, `{dir}` and `{tmp}`, the `.err` port and nested conditions cannot be exported. The report lists, node by node, the translation and any approximation (for example `sort` emulated with `gawk` in the C locale).

**Wrappers** (custom servers): a node without an equivalent tool becomes a Galaxy tool written for it (`tools/pipenode_….xml`, with the script and the accepted exit codes), plus `tools/pipenode_tool_conf.xml` to add to `tool_config_file` in `galaxy.yml`. On a self-administered server this makes every pipeline exportable, including conditions on the exit code. On public servers such as usegalaxy.it tools cannot be installed, and the option must remain disabled.

**Save…** writes a folder with the workflow (`.gxwf.yml`), the data to upload, the wrappers and `REPORT.txt`. The workflow can be imported from *Workflows → Import* in Galaxy. **Send to Galaxy** imports it directly into the user account through the API: the key is in *User → Preferences → Manage API Key*.

From the command line:

```
pipenode export file.pipe.yaml --format galaxy [--galaxy-url URL] [--wrappers] [--offline] [--push] [-o folder]
pipenode galaxy servers | add URL [name] | remove URL | key URL | tools URL
                  | inspect wf.ga | check wf.ga | fetch URL | node wf.ga | run wf.ga | history file node-id
```

`--offline` uses the list of usegalaxy.it tools without contacting the server; the API key can also be given in `PNS_GALAXY_KEY`.

## History and provenance

Every full run is recorded in `.pipenode/runs/<id>/`: the pipeline used, host, user, variables (secret ones masked) and, for each node, status, duration, command, program version, SHA-256 hash and output (up to 16 MB).

**History** lists the runs. For each run it is possible to view the saved outputs, **Verify** the hashes, **Compare** an output with the current preview, **Restore** the pipeline of that run, view the **Profile** with times and resources of the nodes, save the **HTML report** of the run, and export the run as **RO-Crate** or **PROV** (see *Reproducibility*). Recording can be turned off in the pipeline settings.

The **HTML report** of a run is a single file without external resources, readable in a browser and printable: summary (duration, nodes succeeded, failed, reused and retried), execution data and variables, node timeline, a table with time, CPU, peak memory, cores, program and version of every node, errors with exit code and the start of stderr, outputs with size and SHA-256 digest. From the command line: `pipenode run file --report report.html` at the end of the run, or `pipenode history file --report id -o report.html` for a run in the history.

## Secret variables and security

### Trusting a pipeline

A pipeline is executable code. When a file is opened, PipeNode Studio lists the programs it launches and runs nothing until the pipeline is authorised.

### Secret variables

Check **secret** on a variable: its value is saved in the system keyring (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows), never in the `.pipe.yaml` file, and is masked in previews and history. It can also be given as `PNS_SECRET_<NAME>`.

### Sandbox

On Linux with bubblewrap installed, the **Sandbox** setting runs the preview commands with a read-only filesystem, a private `/tmp` and no network; optionally also in the full run.

### Run as: user and elevated privileges

The programs of a pipeline normally run as the user who started PipeNode Studio. In the pipeline settings, section **Run as**, a **default user of the project** can be set for all the programs (Command, Script, *For each*, Repeat and Input-from-command nodes); each node can then set its own user with the option **Specific user for this node**. The user `root` means elevated privileges (administrator on Windows). If the user set is the one running the pipeline, the program is started directly.

The user is switched with a method of the operating system, chosen for each system together with its options (separated by spaces); methods left empty in a node are the project's, and those empty in the project are the defaults (the first of each row). The system running PipeNode Studio is marked as *this system*.

| System | Methods | Notes |
| --- | --- | --- |
| Linux and BSD | `pkexec`, `sudo`, `doas`, `run0` | `pkexec` and `run0` show the graphical polkit prompt (a polkit agent is needed, as found in desktops); `sudo` and `doas` ask for the password in the terminal or use credentials that are still valid, and with the option `-n` never ask (suitable for `NOPASSWD` rules and scheduled runs) |
| macOS | `osascript`, `sudo` | `osascript` shows the administrator authentication window (for a user other than root the program then goes through `sudo -u`); input, output and exit code pass through temporary files |
| Windows | `gsudo`, `sudo` | `gsudo` (to be installed, for example with `winget install gerardog.gsudo`) shows the UAC or credentials prompt and connects input and output; the Windows 11 `sudo` runs only as administrator, in *inline* mode |

**Passwords.** PipeNode Studio neither asks for nor stores passwords: the method asks for them (polkit, `sudo`, UAC, the macOS window). For runs without prompts, for example scheduled ones, use `sudo -n` or `doas -n` with a rule that allows only the program needed without a password.

**Preview and cluster.** A node run as another user runs in the live preview only if the method never asks for a password (`sudo -n`, `doas -n`) and the preview sandbox is off; otherwise only in the full run. It is never submitted to the cluster nor cached. The environment variables of the node reach the program through `env`, since `sudo` and similar methods reset them.

`pkexec`, `run0` and `osascript` ask for authentication at every execution: with these methods the items of a *For each* and the parts of an input split across cores run one at a time. With `pkexec` and `doas` the program replaces the process that starts it: if it runs as root, **Stop** and the timeout cannot interrupt it; `sudo`, `run0` and `gsudo` forward the interruption instead.

Run as does not apply to nodes run over SSH or in a container and is not compatible with the sandbox also active in the full run; nodes run as another user cannot be exported to CWL and Galaxy. The shell exports (bash, make, Snakemake, DAGMan, Nextflow) use the Linux and BSD method and skip it if the script already runs as the user set; the Python export uses the method of the system it runs on. When a pipeline is opened from a file, the authorisation request marks the nodes run as another user with ⚠, and in the canvas the node summary starts with the user in square brackets; `pipenode check` verifies that the program of the method is installed.

## Browser editor

`pipenode serve file.pipe.yaml` opens the editor in the browser, listening only on 127.0.0.1 with a random token. It can be used on a remote server through an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 server`, then `pipenode serve --port 8080` on the server). The browser editor covers editing, live preview, full run, check, bash export and Galaxy export; history, sweep, scheduling and cache settings are in the native interface and on the command line.

## Command line

```
pipenode run      file.pipe.yaml [-i input] [--set var=value]... [--sample] [--stream] [--jobs N] [--cache] [--until id]
                  [--resume] [--no-checkpoint] [--profile] [--cluster slurm|htcondor|none]
                  [--executor local|nextflow] [--report file.html] [-q]
pipenode check    file.pipe.yaml
pipenode export   file.pipe.yaml [--format bash|python|makefile|snakemake|dagman|nextflow|cwl|galaxy] [-o destination]
pipenode galaxy   servers | add URL [name] | remove URL | key URL | tools URL
pipenode import   'cmd | cmd ...' [-o new.pipe.yaml]
pipenode sweep    file.pipe.yaml --var name --values 5,10,20|min:max:step [--node id] [--full]
pipenode watch    file.pipe.yaml --dir folder [--pattern '*.log'] [--interval 10s] [--input-new]
pipenode schedule file.pipe.yaml --every hourly|daily|weekly|OnCalendar [--install]
pipenode history  file.pipe.yaml [--show id] [--verify id] [--crate id [-o run.zip]] [--prov id [-o prov.json]]
                  [--report id [-o report.html]]
pipenode cache    [--clear] [--prune]
pipenode checkpoint file.pipe.yaml [--clear]
pipenode lock     file.pipe.yaml
pipenode diff     a.pipe.yaml b.pipe.yaml | file.pipe.yaml [--rev revision] [--moved]
pipenode module   list | show name[@constraint] | publish file.pipe.yaml [--name n] [--version v | --bump patch|minor|major] [--lib folder]
pipenode git      log file.pipe.yaml [-n N] | commit file.pipe.yaml -m message
pipenode nfcore   search [text] | params pipeline [-r rev] | download pipeline [-r rev] [--containers singularity]
                  | node pipeline [-r rev] | history file.pipe.yaml node-id
pipenode manual
```

`run` returns a non-zero exit code if a node fails. Notifications: `--mail-to a@b,c@d`, `--mail-on error`, `--smtp host:port --smtp-user user` (password in `PNS_SMTP_PASSWORD`).

The main commands, one by one:

### run

Runs the pipeline without an interface and writes to stdout the data of the final nodes (or of the `--until` node), to stderr the outcome of every node.

- `-i file`: uses this file as the source of the first Input node.
- `--set name=value`: changes a variable (can be repeated).
- `--sample`: runs like the preview (sample, no side effects, no Output files).
- `--stream`: linear chains of commands run as a system pipe, without keeping the intermediate outputs.
- `--jobs N`: usable cores. `--cache`: uses the disk cache. `-q`: no per-node outcome.
- `--until id`: only the given node and the ones it depends on; the run is not recorded in the history.
- `--resume`: resumes the interrupted full run (see *Long runs*); `--no-checkpoint` does not save the results for resuming.
- `--cluster slurm|htcondor|none`: queue manager for this run (see *Cluster execution*).
- `--profile`: at the end prints the run profile (times, CPU, memory, cores and timeline).
- `--executor local|nextflow`: engine of the current run (see *Nextflow engine*).
- `--report file.html`: at the end writes the HTML report of the run (see *History*).

```
pipenode run examples/en/failed-logins.pipe.yaml --set threshold=5
pipenode run analysis.pipe.yaml -i new-data.csv --jobs 8 -q > result.txt
```

### check

Checks, without running anything, that programs, interpreters, input files and folders exist, and reports validation problems (unconnected ports, cycles, missing fields), parameters with an invalid value and the fields of the file PipeNode Studio does not know. If it finds problems it exits with a nonzero code.

### export

Generates a bash script (`--format bash`, the default) or a Python 3 script (`--format python`), a folder of steps for make, Snakemake, HTCondor DAGMan or Nextflow, a CWL workflow (`--format cwl`), or a Galaxy workflow. `-o` gives the destination file or folder.

### import

Turns a shell command with pipes into a pipeline: `pipenode import 'zcat access.log.gz | grep -v bot | awk "{print \$1}" | sort | uniq -c' -o ips.pipe.yaml`.

### sweep

Runs the pipeline for several values of a variable and shows the outputs of a node (`--node id`) side by side. `--values` takes a list (`5,10,20`) or a `min:max:step` range; `--full` uses the whole input instead of the sample.

### watch and schedule

`watch` watches a folder and runs the pipeline when a file matching `--pattern` appears or changes; with `--input-new` the new file becomes the input. `schedule` generates a systemd service and timer and the crontab line; with `--install` it installs the units for the user.

### diff, module, git

`diff` compares two pipelines by nodes, edges, variables and settings, or a file with one of its git revisions (default: the last commit); with `--moved` it also shows nodes that were only moved. `module` lists, describes and publishes the modules of the library. `git log` lists the commits of the file, `git commit` records it with the files of the conda environments. See *Modules, versions and collaboration*.

### nfcore

`search` searches the nf-co.re catalogue (`--refresh` reloads it, `--all` includes archived pipelines); `params` lists the parameters of a pipeline by group, with type, description and default (`--all` includes hidden ones); `download` prepares the copy for offline execution (`--containers none|singularity|docker`; without `-r` the latest release is used); `node` prints a YAML node ready to be added to a pipeline; `history` lists the runs of an nf-core node. See *nf-core pipelines*.

### galaxy

`servers`, `add`, `remove` and `key` manage the servers and API keys; `tools` lists the server tools used by the export. For imported workflows: `inspect` shows inputs (with the expected types, also inferred from the tools, the description and the parameter limits), steps and outputs; `check` checks the workflow on a server (`--server`, with `--param label=value` for the parameters) or for Planemo (`--planemo`); `fetch` downloads a workflow from a URL; `node` prints a YAML node ready to be added; `run` runs the workflow with `--input label=file` (also a URL or a glob; for a collection also a file with one path or URL per line), `--param`, `--format label=type` and `--test N` (inputs and parameters of test case N), prints the output files and, with `-o`, copies them to a folder; `history` lists the runs of a Galaxy node. See *Imported Galaxy workflows*.

### history, cache, lock, manual

`history` lists the recorded runs, `--show id` shows the details of one with its profile, `--verify id` checks the output hashes again, `--crate id` and `--prov id` export the run as RO-Crate or W3C PROV-JSON, `--report id` writes its HTML report. `lock` regenerates the lockfiles of the conda environments and pins the container images to their digest. `cache --prune` removes the expired entries and `cache --clear` empties the disk cache. `manual` prints this manual (`--lang it|en`).

## The .pipe.yaml file format

A pipeline is a YAML file. PipeNode Studio reads it and writes it back keeping the order of the fields; empty fields and fields with the default value are omitted.

### Structure

```
pipenode: 1              # format version
name: "Report"           # name shown in the window
version: 1.2.0           # optional: version of the pipeline as a module
description: "…"         # optional: what it is for
settings:                # optional
  sample_lines: 1000
vars:                    # optional
  - name: threshold
    value: "10"
    min: 1
    max: 100
    step: 1
nodes:
  - id: log
    type: input
    label: "access.log"
    pos: [40, 120]
    path: "access.log"
  - id: err
    type: command
    pos: [320, 120]
    program: grep
    args: ["-c", " 5[0-9][0-9] "]
    ok_codes: [0, 1]
edges:
  - [log.out, err.in]
```

### Format versions

`pipenode:` is the format version. PipeNode Studio saves every file with the lowest version that describes its content: a pipeline that does not use the features of format 2 (typed parameters, modules and versions, conda environments, memory limit, cluster) stays at format 1 and also opens with PipeNode Studio 2026.12.4 and earlier; one that uses them declares format 2. Format 3 is required by Repeat nodes and by retries after an error (versions after 2026.12.6), format 4 by *For each* over samplesheets or groups, by items per job and by the Nextflow engine (versions after 2026.12.8), format 5 by Run as, in nodes or settings (versions after 2026.12.9), format 6 by the line-by-line merge (versions after 2026.12.10), format 7 by the nf-core node, by job arrays and by the `max_memory`, `max_queued` and `submit_rate` settings (versions after 2026.12.12), format 8 by the Galaxy node (versions after 2026.12.13). An older version of the program refuses a newer format with a message instead of ignoring its fields. Files of an earlier format are upgraded automatically when opened.

`pipenode check` (and **Check** in the interface) reports the fields PipeNode Studio does not know, with their line number: usually typos (`condaa`, `tipe`), which would otherwise be ignored and lost at the first save.

### Settings

| Field | Meaning |
| --- | --- |
| `sample_lines`, `sample_kb` | size of the preview sample (default 1000 lines, 1024 KB) |
| `preview_timeout` | maximum seconds of a node in the preview (default 10) |
| `sandbox` | `preview` (preview only) or `always` (full run too); needs bubblewrap |
| `max_cpus` | cores usable by the pipeline (0 = all) |
| `stream` | streaming full run for linear chains |
| `no_history` | do not record full runs in the history |
| `no_checkpoint` | do not save the node results for resuming |
| `cluster` | `slurm` or `htcondor`: the heavy nodes of the full run become jobs |
| `cluster_args` | `sbatch` options or lines of the HTCondor submit file |
| `cluster_dir` | job folder, shared with the compute nodes |
| `max_memory` | memory (MB) that the nodes with a memory limit can reserve together (default: 90% of the memory of the machine) |
| `max_queued` | cluster jobs queued or running at the same time (default 1000) |
| `submit_rate` | submissions to the queue manager per second (default 10) |
| `run_as` | default user of the programs (`user`, empty: who starts PipeNode Studio) and methods per system (`linux`, `macos`, `windows` with `method` and `flags`) |

### Variables (vars)

Every variable has `name` and `value` (always a string). `min`, `max` and `step` make it numeric, with a slider in the panel. `secret: true` makes it secret: the value is not written in the file but in the keyring. `type` sets its type (`string`, `int`, `float`, `bool`, `choice`, `file`, `dir`), `choices` lists the values of a `choice`, `desc` describes it and `required: true` makes it required:

```
vars:
  - name: min_len
    type: int
    value: "50"
    min: 20
    max: 150
    desc: minimum read length
  - name: genome
    type: file
    required: true
```

### Common node fields

| Field | Meaning |
| --- | --- |
| `id` | unique identifier, used in edges and by `--until` |
| `type` | `input`, `command`, `script`, `condition`, `merge`, `logic`, `foreach`, `repeat`, `subpipeline`, `nfcore`, `galaxy`, `output` |
| `label` | label shown on the canvas |
| `pos` | `[x, y]` position on the canvas |
| `flags` | `effects`, `nondeterministic`, `full_input` |
| `env` | environment variables of the program (`NAME: value`) |
| `timeout` | maximum seconds of the node, in the preview and in the full run (for For each and Repeat: of each item or iteration) |
| `retries`, `retry_codes`, `retry_factor` | additional attempts, exit codes that trigger a retry, growth factor of memory and timeout (Command, Script, For each, Repeat) |
| `frozen`, `frozen_file` | frozen output and the file that holds it |
| `local` | with a cluster configured, the node still runs on this machine |
| `run_as` | Run as: `user` (empty: the project's; `root` = elevated privileges) and `linux`, `macos`, `windows`, each with `method` and `flags` |
| `conda` | `environment.yml` file of the node's environment (Command, Script, For each); the lockfile sits next to it |

### Fields by type

| Type | Fields |
| --- | --- |
| `input` | `source` (`file`, `text`, `command`, `stream`), `path`, `text`, `program` and `args` (command source), `limit_lines`, `limit_bytes`, `limit_seconds`, `ok_codes`, `crlf_to_lf` |
| `command` | `program`, `args`, `input` (`stdin`, `file`, `none`), `output` (`stdout`, `file`), `ok_codes`, `inputs`, `cpus`, `parallel`, `reduce`, `mem_limit` (MB), `host`, `ssh_command`, `container`, `runtime`, `container_network` |
| `script` | like `command`, plus `lang` (`bash`, `sh`, `python`, `powershell`, `node`, `perl`, `ruby`), `interpreter`, `code` |
| `condition` | `test` (`regex`, `exitcode`, `lines`, `empty`, `command`), `pattern`, `op` (`==`, `!=`, `<`, `<=`, `>`, `>=`), `value`, `program` and `args` (command test) |
| `merge` | `mode` (`first`, `concat`), `inputs` |
| `logic` | `logic_op` (`union`, `intersect`, `diff`, `xor`, `atleast`), `inputs`, `min_count`, `key` (`line`, `fields`, `regex`), `key_fields`, `key_sep`, `key_regex`, `ignore_case`, `trim`, `keep_dups` |
| `foreach` | `split` (`lines`, `blocks`, `files`, `samplesheet`, `groups`), `glob`, `body` (`command`, `script`, `pipeline`), `workers`, `batch` (items per job), `array` (job array on the cluster), plus the fields of the body |
| `repeat` | `body` (`command`, `script`, `pipeline`) and the fields of the body, `check` (`after`, `before`), `test` (`converged`, `regex`, `lines`, `empty`, `exitcode`, `command`), `pattern`, `op`, `value`, `test_program` and `test_args` (command test), `negate`, `max_iter` (default 10), `max_fail`, `inputs` (constant inputs) |
| `subpipeline` | `pipeline` (path of the file or `module:name@constraint`), `output_node`, `set_vars` |
| `nfcore` | `nf_pipeline` (`nf-core/<name>`, `owner/repo`, URL or folder), `nf_revision`, `nf_profile`, `nf_params` (`name: value`), `nf_offline`, `args` (`nextflow run` options), `cpus`, `mem_limit`, `env` |
| `galaxy` | `gx_workflow` (`.ga` or `.gxwf.yml` file), `gx_server` (default usegalaxy.it), `gx_engine` (`planemo` for local execution), `gx_inputs` (labels of the data inputs, in port order), `gx_params` (`label: value`), `gx_formats` (`label: datatype` on upload), `gx_history` |
| `output` | `path` |

For long arguments or arguments with quotes the YAML list form is preferable (`args: ["-F", "\t", "$3 > 10"]`); script code is written as a `|` block.

### Edges and ports

An edge is a `[node.port, node.port]` pair, from the output to the input. The ports:

| Node | Inputs | Outputs |
| --- | --- | --- |
| Input | none | `out` |
| Command, Script, For each, Sub-pipeline | `in`, `in2`… (according to `inputs`) | `out`, `err` |
| nf-core | `in` (samplesheet, optional) | `out` (list of the result files), `err` (Nextflow log) |
| Galaxy | `in`, `in2`… (according to `gx_inputs`) | `out` (list of the output files), `err` |
| Condition | `in` | `true`, `false` |
| Merge, Logic gate | `in1`, `in2`… | `out` |
| Output | `in` | none |

A node with `input: none` receives no data on stdin, but it can still have inputs to use as files with `{in}`, `{in2}`…: this is the way to give several files to a script (see the advanced examples).

## Examples

The examples are built into the program and installed with every package, in two versions with the same structure: `it` (names and texts in Italian) and `en` (in English). The results are the same in both languages.

**File → Open example…** (also in the browser editor) shows them grouped as *Basic*, *Advanced* and *Bioinformatics*, with a description of each. When opened, the examples are copied, with their data and scripts, to the user's `~/PipeNodeStudio/examples` folder (or the one set by `PNS_EXAMPLES`), and the pipeline opens from there: it can be run, modified and saved without altering the installed files. Files already copied are not overwritten, so any changes are preserved; **Restore the original files** brings them back to the program's version.

| System | Installed examples |
| --- | --- |
| Linux (.deb, .rpm, Arch) | `/usr/share/doc/pipenode/examples` |
| Windows | `C:\Program Files\PipeNodeStudio\examples`, with the *PipeNode Studio examples* shortcut in the Start menu |
| macOS | `/Library/PipeNodeStudio/examples` (or `~/Library/PipeNodeStudio/examples` when installed only for the user) and inside the app; in the `.dmg`, the `Examples` folder |
| portable packages | the `examples` folder beside the program |

From the command line: `pipenode examples` lists them, `pipenode examples install [--force]` copies them all to `~/PipeNodeStudio/examples`, `pipenode examples path NAME` copies them and prints the path of one, for example `pipenode gui $(pipenode examples path failed-logins)`.

### Basic examples

| File | What it shows |
| --- | --- |
| `en/failed-logins.pipe.yaml` | from an SSH log to the IPs with most failed logins; `threshold` variable with a slider |
| `en/log-summary.pipe.yaml` | *For each* over the `*.log` files of the folder and a final summary |
| `en/compare-configs.pipe.yaml` | `diff` with two file inputs |
| `en/extract-ips.pipe.yaml` | extraction of addresses with a regular expression |

### Advanced examples

In the `examples/advanced` folder, with the synthetic data in `examples/advanced/data`. The results go to `results/` next to the pipeline.

**Web traffic report** (`web-traffic.pipe.yaml`). From an nginx log in combined format:

- distribution of the status codes (sh script with `awk`, `sort`, `uniq`);
- 5xx errors with `grep -E`, and a **Condition** on the number of lines (`lines > {var:max_5xx}`): on the true branch the list of the most affected URLs, on the false branch a message; the *first active branch* **Merge** picks the result;
- traffic in bytes per IP and requests per hour (Python script with a histogram);
- a four-input *concatenate* **Merge** builds the report, written by an Output node.

The `max_5xx` and `top` variables have a slider: moving them shows at once how the report changes.

**Security correlation** (`security-correlation.pipe.yaml`). Three sources: `auth.log`, the firewall blocklist and an allowlist. A script counts the failed logins per IP (threshold `min_fail`); three **logic gates** with the *regular expression* key `[0-9]+(\.[0-9]+){3}` (the IPv4 address, wherever it is in the line) compute:

- *to block*: three-input exclusion, that is the IPs with failures that are neither already blocked nor trusted;
- *already blocked*: intersection with the blocklist;
- *trusted with failures*: intersection with the allowlist, to be verified manually.

If there are IPs to block, an `awk` node writes the `nft` rules to `results/ban-rules.nft`; the report joins the three sections.

**Inventory check** (`inventory-check.pipe.yaml`). Compares the server inventory (CSV) with the list of the monitoring system. The key of the logic gates is field 1 with the `,` separator, **Ignore case** and **Trim spaces**, because the monitoring system writes some names in upper case or with a leading space. A Python script with four inputs (`input: none`, arguments `{in}`…`{in4}`) produces a JSON summary: monitored hosts, not monitored, not in the inventory, not up.

**Repeated URL decoding** (`url-decoding.pipe.yaml`). HTTP requests whose parameters are encoded with one to three levels of percent-encoding, a common technique to evade filters. A **Repeat** node decodes one level per iteration (Python script with `urllib.parse.unquote`) until convergence; a `grep` filter then finds path traversal, SQL injection and XSS, and an `awk` node counts them by type.

**Disk usage** (`disk-usage.pipe.yaml`). The input is the **output of a command** (`df -P -k`), marked *nondeterministic*; an `awk` with the `threshold` variable finds the full filesystems and an *empty input* Condition chooses between the all-clear message and the alert.

### Running the examples

From the interface: **File → Open example…**. From the command line, in the examples folder (`cd ~/PipeNodeStudio/examples` after `pipenode examples install`):

```
pipenode run advanced/en/web-traffic.pipe.yaml --set max_5xx=100
pipenode run advanced/en/security-correlation.pipe.yaml --until toban
pipenode export advanced/en/inventory-check.pipe.yaml -o inventory.sh
```

`examples/generate.py` regenerates the pipelines in both languages and the synthetic data (always the same: the generator is deterministic).

## Bioinformatics with micromamba and bioconda

PipeNode Studio contains no bioinformatics tools: it uses the installed ones. The most practical way to get them, in the right versions and without administrator rights, is a **conda** environment with the **conda-forge** and **bioconda** channels, managed with **micromamba** (a single, very fast executable). The examples in `examples/bio` use it through the **Conda environment** field of the nodes (chapter *Reproducibility*).

### Preparing the environment

1. Install micromamba (Linux and macOS): `"${SHELL}" <(curl -L micro.mamba.pm/install.sh)`. On Arch it is also in the AUR (`micromamba-bin`); on Windows there is the PowerShell installer described in the mamba documentation. mamba or conda work too.
2. Nothing else is needed: on the first run PipeNode Studio creates the environment of the examples automatically from `examples/bio/environment.yml`, with python 3.12, pandas, numpy, seqkit, samtools and bcftools. The lockfile `environment.linux-64.lock` is included, so on Linux x86-64 the environment has exactly the versions the examples were tested with.

The environment file:

```
name: pipenode-bio
channels:
  - conda-forge
  - bioconda
dependencies:
  - python=3.12
  - pandas
  - numpy
  - seqkit
  - samtools
  - bcftools
```

### Using an environment from a node

There is no need to activate the environment before starting PipeNode Studio. Every node that uses a tool of the environment has program `seqkit`, `samtools`, `bcftools` or `python` and **Conda environment** `../environment.yml`. To try other versions of the tools, write a second `.yml` file and change the node field; **Update lockfile** brings the environment to the latest versions.

Equivalent alternatives: a node with program `micromamba` and arguments `run -n environment tool…` for an environment created manually, or the direct path of the executable in the environment. To isolate a tool completely there is the **container** execution, for example with a BioContainers image (`quay.io/biocontainers/samtools:<version>`), to be pinned by digest.

Useful tips:

- tools that read the whole input (`seqkit stats`, `bcftools stats`) have the **Needs full input** flag: in the preview their result is marked *partial*;
- for programs that want named files (`samtools faidx`), the **file {in}** input and the **file {out}** output;
- **Program cores** and `{cpus}` for multithreaded tools (`samtools sort -@ {cpus}`, `seqkit -j {cpus}`);
- **For each** over files (`{dir}/../data/*.vcf`) to apply the same step to all the samples, with several items in parallel;
- simple Python scripts run with the system python; those using pandas or numpy have the conda environment in the node, so the interpreter is the one of the environment.

### FASTQ quality control

`fastq-qc.pipe.yaml` works on `reads.fastq` (3000 synthetic reads, 12% of them of low quality):

1. `seqkit stats -T -a` on the raw reads;
2. `seqkit seq -m {var:min_len} -Q {var:min_qual}` filters by minimum length and average quality; the filtered reads go to `results/reads.filtered.fastq`;
3. the statistics of the filtered reads are concatenated to the raw ones, and a Python script computes the share of reads kept;
4. a Condition with a **command** test (`awk -v m={var:min_kept} 'NR == 1 { exit !($2 < m) }'`) compares the share with the threshold and chooses between a warning and a confirmation;
5. `seqkit fx2tab -n -i -l -g` gives the GC and length of every read, and another script makes the histogram.

The report (`results/fastq-qc-report.txt`) joins the verdict, the statistics and the GC distribution. The `min_len` and `min_qual` sliders show immediately the number of discarded reads.

### Variant comparison

`variant-comparison.pipe.yaml` compares the VCF files of two samples:

1. `bcftools view -i 'QUAL>={var:min_qual} && INFO/DP>={var:min_dp}'` filters every sample;
2. `bcftools query -f '%CHROM:%POS:%REF:%ALT\t%QUAL\t%INFO/DP\n'` produces a table with the variant as the first field;
3. three **logic gates** with the *field 1, tab separator* key: shared variants (intersection), only in A, only in B (exclusions);
4. a script with three inputs counts the SNVs and indels of every set; another one, with the table of the shared variants on stdin and the GFF3 as `{in2}`, assigns them to the genes;
5. a **For each** over the `*.vcf` files of the data folder runs `bcftools stats` on each of them; an `awk` extracts the summary lines (`SN`).

### Genome GC

`genome-gc.pipe.yaml`:

1. `samtools faidx {in} --fai-idx {out}`: index of the FASTA, with file input and output; an `awk` derives the contig lengths from it;
2. `seqkit sliding -W {var:win} -s {var:step}` splits the genome into windows and `seqkit fx2tab -n -i -g` computes their GC;
3. a Python script computes the z-score of the GC of every window and writes in BED format those beyond `{var:z}`; in the synthetic data the GC-rich region in the middle of `chr1` and the GC-poor one at the start of the plasmid stand out;
4. an *empty input* Condition writes `results/gc-outliers.bed` only if there are anomalous regions.

### GC baseline

`gc-baseline.pipe.yaml` estimates the baseline GC content of the genome, excluding the anomalous regions with iterative *sigma clipping*:

1. `seqkit sliding` and `seqkit fx2tab` compute the GC of each window, which an `awk` node converts to BED format; the `seqkit sliding` node has two retries when memory runs out (code 137), with the memory limit doubled at each attempt;
2. a **Repeat** node with an `awk` body computes mean and standard deviation of the GC on the remaining windows and discards those with |z| above `{var:k}`; the *data unchanged* condition stops the loop when no window is discarded any more;
3. an `awk` node summarises the baseline GC (number of windows, mean, standard deviation), and an exclusion logic gate derives the discarded windows, that is the regions with anomalous GC.

Compared with a threshold computed in a single pass (example *Genome GC*), the iterative estimate is not influenced by the anomalous regions themselves: on the synthetic data the baseline GC is close to the 42% set by the generator.

### Per-sample quality control

`sample-qc.pipe.yaml` describes four samples in a samplesheet (`samples.csv`, with the columns `sample`, `condition`, `fastq` and a description in quotes):

1. a **For each** over the samplesheet runs a Python script for every sample, with `{item}` (the sample), `{col:condition}` and `{col:fastq}` as arguments, and computes the number of reads, mean length, GC, mean quality and share of reads above the `{var:min_q}` threshold;
2. a second **For each**, by groups keyed on the second field (the condition), summarises the results of each condition with `awk`;
3. the two tables, with the header added by `sed`, make up the report.

On a cluster, *Items per job* runs several samples in a single job.

### Proteomics

`proteomics.pipe.yaml` starts from a table of PSMs (peptide-spectrum matches) of two samples, with decoys, and from the protein FASTA:

1. FDR filter with `awk`: q-value up to `{var:fdr}` and without the decoys (`DECOY_`);
2. proteins identified in every sample with at least `{var:min_psm}` PSMs, compared with logic gates (in A and B, only in A, only in B) and summarized by a script;
3. quantification with pandas in the environment (`scripts/protein_quant.py`): intensities summed per protein and sample and log2 of the B/A ratio; an `awk` keeps the proteins that change more than twofold;
4. sequence coverage: a script reads the FASTA on stdin and the PSMs as `{in2}`, maps the peptides onto the sequences and counts the theoretical tryptic peptides.

### Further developments

- **Real data**: replace the files in `data/` or use `-i` for the first Input; for compressed FASTQ files a `seqkit` node reads the `.gz` files directly.
- **Clusters**: with **Queue manager** (chapter *Cluster execution*) the nodes become Slurm or HTCondor jobs without leaving PipeNode Studio. The environment is created on the PipeNode Studio machine and the jobs use it from the same path: point `PNS_CONDA_DIR` to a folder on the shared filesystem. Alternatively, the **Snakemake**, **HTCondor DAGMan**, **Nextflow** or **CWL** export produces one step per node that creates the environment from the lockfile where it runs.
- **Galaxy**: on usegalaxy.it it is preferable to use the seqkit, samtools and bcftools tools of the server directly; on a self-administered server the nodes become wrapper tools.
- **Existing pipelines and workflows**: an **nf-core** node (for example nf-core/rnaseq) or a **Galaxy** node with an Intergalactic Workflow Commission workflow can replace part of the examples, receiving the samplesheet or the files from an upstream node and passing the list of results to the downstream nodes.
- **Reproducibility**: lockfile under version control, `pipenode lock` when updating the tools, and the RO-Crate export of the run to attach to a publication or deposit on WorkflowHub or Zenodo.

## Keyboard shortcuts

| Keys | Action |
| --- | --- |
| Ctrl+S / Ctrl+O | Save / Open |
| Ctrl+Z, Ctrl+Shift+Z or Ctrl+Y | Undo, Redo |
| Ctrl+X, Ctrl+C, Ctrl+V, Ctrl+D | Cut, copy, paste, duplicate nodes |
| Right click on a node or the background | Context menu |
| Ctrl+G, Ctrl+Shift+G | Group the selected nodes, ungroup |
| Double click on a group header | Collapse or expand the group |
| F4 | Show or hide the inspector |
| Ctrl+A | Select all nodes |
| Shift+click, Shift+drag | Add to the selection, select an area |
| Del | Delete the selected node or edge |
| Ctrl+F | Find a node |
| Ctrl+R / Ctrl+. | Full run / Stop |
| F1 | This manual |
| Shift+F1 | Interactive tutorial |
| Page Down / Page Up | Selects the next or previous node (left to right) |
| Arrows | Move the selected nodes (in the browser by 50 px with Shift) |
| + / − / 0 | Zooms in, out, fits the canvas |
| Esc | Clears the selection and the comparison highlight |

On macOS use Cmd instead of Ctrl.

### Accessibility

- **Interface size** (90–150%) and **High contrast**, in the pipeline settings under *Accessibility*: they apply from the next start; the canvas also has its own zoom.
- **Connect to**, in the inspector of every node with an output, connects an output to a free input of another node chosen from a list: a whole pipeline can be built without dragging.
- In the browser editor nodes are reached with Tab and selected with Enter or Space; for screen readers they have a label with type, name, status and configuration, and the status bar announces the results of the runs. The browser applies the system preferences for high contrast and reduced motion.
- The status of the nodes is always written in words too (*ok*, *error*, *waiting*…), not only shown by colour.

## Language

The interface follows the language of the system: Italian on an Italian system, English otherwise. To choose it: pipeline settings → **Language** (applied at the next start), or the variable `PNS_LANG=it` or `PNS_LANG=en`. The browser editor follows the language of the browser.

## Troubleshooting

- **"program not found"**: the program is not in the PATH. Give its full path, or check with **Check**.
- **A node is "partial"**: it needs the full input; the preview works on a sample. The full run gives the real result.
- **grep fails when nothing matches**: add 1 to the accepted codes (`0, 1`); the **Accept code 1** button in the preview applies the correction automatically.
- **Nothing runs after opening a file**: the pipeline is not authorised yet; check **Live**.
- **An SSH node fails with code 255**: the connection failed. Try `ssh -o BatchMode=yes host true` in a terminal; key authentication is required.
- **The output is cut**: in the preview only the first part of large outputs is kept; the full run keeps everything.
- **Linux, the window does not open**: the OpenGL, X11 or Wayland libraries are missing; see the Linux notes in the README.

## License and disclaimer

PipeNode Studio is free software, distributed under the GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`): it may be used, studied, modified and redistributed; modified versions, including those offered to users over a network, must make their source code available under the same license.

PipeNode Studio is provided "as is", without warranty of any kind, express or implied, including the warranties of merchantability, fitness for a particular purpose and non-infringement (sections 15 and 16 of the license). The author shall not be liable for any direct or indirect damage, data loss, service interruption, incorrect results or other consequences arising from the use of the program, of the pipelines, of the exports and of the examples.

Users are responsible for verifying the results and for authorising only pipelines from trusted sources, in particular those received from third parties or run on remote hosts, in containers and on clusters, in compliance with the policies of the systems used. Results of bioinformatics analyses obtained with PipeNode Studio are not intended for diagnosis or clinical decisions. The examples use synthetic data and are for illustration only.
