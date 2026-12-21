# PipeNode Studio

**PipeNode Studio 2026.12.14 — Guido Cauli <guido.cauli@gmail.com>**

*[Read in English](README.md)* · [Documentazione](https://guidocauli.github.io/pipenode-studio/it/manual/) · [Novità](CHANGELOG.md) · [Contribuire](CONTRIBUTING.md)

[![ci](https://github.com/guidocauli/pipenode-studio/actions/workflows/ci.yml/badge.svg)](https://github.com/guidocauli/pipenode-studio/actions/workflows/ci.yml)

PipeNode Studio è un editor grafico di pipeline a nodi per Linux, Windows e macOS. Ogni nodo è un programma installato (binario, script bash o python, qualsiasi interprete) oppure un costrutto: condizione, unione, ciclo "per ogni", sotto-pipeline. L'anteprima dell'output di ogni nodo viene aggiornata in tempo reale durante la modifica.

L'interfaccia è disponibile in **italiano** e in **inglese**, con un manuale d'uso incluso nel programma: **?** nella barra degli strumenti o F1 (nell'editor nel browser **?** lo apre in una nuova scheda; da terminale `pipenode manual`). Ogni pulsante è descritto da un tooltip.

## Caratteristiche

- **Il risultato è visibile durante la costruzione.** A ogni modifica ciascun nodo mostra il proprio output su un campione dei dati: filtri, soglie ed espressioni regolari si regolano osservandone l'effetto, senza cicli di scrittura, esecuzione e correzione.
- **Dal prototipo alla produzione senza riscrivere.** La stessa pipeline diventa un workflow Snakemake, Nextflow, CWL, Galaxy o HTCondor DAGMan, oppure uno script bash o Python autonomo: si progetta con l'anteprima e si esegue con lo strumento adottato dal gruppo o dal centro di calcolo.
- **Bioinformatica con gli strumenti consueti.** Qualunque programma di bioconda o immagine container diventa un nodo, con l'ambiente conda creato e fissato da PipeNode Studio: controllo qualità dei FASTQ, confronto di varianti, proteomica, stime iterative fino a convergenza.
- **I one-liner di shell diventano pipeline documentate.** Una catena `grep | sort | uniq -c` si importa come grafo leggibile e modificabile; report sui log, confronti tra inventario e monitoraggio, elenchi di indirizzi o di account si mantengono nel tempo invece di restare nella cronologia del terminale.
- **Automazione per l'amministrazione di sistema.** Esecuzione via SSH su host remoti senza agenti, pianificazione con timer systemd o cron, osservazione di cartelle e notifiche email; utente di default del progetto e utente per singolo passo, privilegi elevati compresi, con il metodo di ciascun sistema (pkexec, sudo, doas o run0 su Linux, osascript su macOS, gsudo su Windows); lo script esportato funziona su server privi di PipeNode Studio, anche Windows.
- **Confronti tra insiemi con le porte logiche.** Intersezioni, differenze e condizioni «almeno K su N» su righe, campi o espressioni regolari: varianti comuni a più campioni, host presenti nell'inventario ma assenti dal monitoraggio, account definiti su un solo server.
- **Riproducibilità documentata.** Lockfile conda, digest dei container, hash SHA-256 di input e output, export RO-Crate e W3C PROV: la sezione metodologica di una pubblicazione o le evidenze per un audit si ricavano dal run stesso.
- **Dal portatile al cluster.** In locale con core multipli e cache, su Slurm o HTCondor con le risorse indicate per ogni nodo; i passi non riusciti vengono ritentati con memoria e tempo aumentati a ogni tentativo.
- **Didattica e formazione.** Il flusso dei dati è visibile e ogni passaggio mostra subito il proprio effetto: un'introduzione concreta ai workflow anche per chi non programma, con tutorial interattivo ed esempi pronti.

> Fino alla versione 2026.12.5 il programma si chiamava **DataPipe**. File, impostazioni, storico dei run, variabili d'ambiente (`DATAPIPE_*`) e ambienti conda di DataPipe continuano a funzionare; i nuovi pacchetti sostituiscono quello vecchio (dettagli nelle [novità](CHANGELOG.md)).

## Installazione

| Sistema | File | Come |
| --- | --- | --- |
| Debian, Ubuntu | `pipenode_2026.12.14-1_amd64.deb` (o `arm64`) | `sudo apt install ./pipenode_2026.12.14-1_amd64.deb` |
| RHEL, AlmaLinux, Fedora | `pipenode-2026.12.14-1.x86_64.rpm` (o `aarch64`) | `sudo dnf install ./pipenode-2026.12.14-1.x86_64.rpm` |
| Arch Linux | `pipenode-2026.12.14-1-x86_64.pkg.tar.zst` (o `aarch64`) | `sudo pacman -U pipenode-2026.12.14-1-x86_64.pkg.tar.zst` |
| Qualsiasi Linux | `pipenode-linux.tar.gz` | estrarre l'archivio ed eseguire `./install.sh` (per l'utente, in `~/.local`) o `sudo ./install.sh --system` (in `/usr/local`); `--uninstall` lo rimuove |
| Windows | `pipenode-windows-setup.exe` | eseguire l'installer; sono disponibili il collegamento sul desktop, la voce nel PATH e "Apri con" per i file `.yaml`; la disinstallazione si effettua da Impostazioni → App |
| macOS | `pipenode-macos.pkg` | eseguire l'installer, che installa PipeNode Studio in Applicazioni ed esempi e manuali in `Library/PipeNodeStudio`, per tutti gli utenti o per il solo utente corrente (`~/Applications`, `~/Library/PipeNodeStudio`); al primo avvio selezionare clic destro → Apri (applicazione non notarizzata) |
| macOS | `pipenode-macos.dmg` | contiene lo stesso installer; in alternativa è possibile trascinare PipeNode Studio in Applicazioni; sono inclusi la cartella `Examples` e i manuali |

Ogni installer aggiunge PipeNode Studio al menu delle applicazioni con la sua icona.

Gli esempi si installano con ogni pacchetto (`/usr/share/doc/pipenode/examples` su Linux, `C:\Program Files\PipeNodeStudio\examples` su Windows con un collegamento nel menu Start, `Library/PipeNodeStudio/examples` e dentro l'app su macOS) e sono anche incorporati nel programma: **File → Apri esempio…** (o `pipenode examples`) li copia in `~/PipeNodeStudio/examples`, dove è possibile eseguirli e salvarne le modifiche. Su Linux la voce `.desktop` registra anche i file `.pipe.yaml`, che si aprono in PipeNode Studio con un doppio clic.

Pacchetti portabili, utilizzabili senza installazione: `pipenode-linux.tar.gz`, `pipenode-windows.zip`, `pipenode-macos.zip` (CLI ed editor nel browser) e `pipenode-macos-app.zip` (l'app), con una cartella per architettura. `pipenode-2026.12.14-bin.tar.gz` contiene tutti i pacchetti, `pipenode-2026.12.14-src.tar.gz` i sorgenti.

## Avvio

```sh
pipenode                                   # interfaccia nativa con una pipeline nuova
pipenode examples/it/accessi-falliti.pipe.yaml
pipenode serve file.pipe.yaml              # editor nel browser (anche da remoto con un tunnel SSH)
pipenode examples                          # esempi incorporati; "examples path NOME" li copia in ~/PipeNodeStudio/examples
```

Tutte le funzioni dell'interfaccia nativa sono nella barra dei menu (File, Modifica, Visualizza, Pipeline, Esegui, Versioni, Aiuto), con icone e scorciatoie da tastiera; la barra degli strumenti contiene quelle di uso più frequente.

## Funzioni

**Costruzione delle pipeline**
- Nodi per qualsiasi programma, script inline (bash, sh, python, PowerShell, node, perl, ruby o qualsiasi interprete), condizioni, unioni, *Per ogni* (righe, blocchi, file, righe di un samplesheet, gruppi di righe con la stessa chiave), *Ripeti* (ciclo con condizione) e sotto-pipeline.
- **Ripeti**: il corpo (comando, script o sotto-pipeline) viene eseguito sui propri dati fino a una condizione, verificata prima o dopo ogni giro: dati invariati (convergenza), espressione regolare, numero di righe, codice di uscita o comando; con un limite di giri obbligatorio.
- Import di un one-liner di shell (`cat log | grep -i error | sort | uniq -c`) come catena di nodi; 40 modelli di nodo inclusi più quelli personali.
- Annulla/Ripeti, salvataggio automatico con recupero dopo una chiusura anomala, selezione multipla con modifica delle opzioni comuni, allineamento, copia e incolla di nodi tra pipeline, ricerca dei nodi.
- **Gruppi di nodi**: cornici con nome e colore attorno ai nodi, comprimibili in un unico riquadro con le porte di confine; solo grafici.
- Ispettore a sezioni comprimibili, nascondibile con F4 o sganciabile in una finestra separata.
- Autocompletamento dei programmi dal PATH, con il percorso risolto e la versione a richiesta.
- Input da file, testo incollato, **output di un comando** con le sue opzioni o **stream** (device a caratteri, FIFO), con limiti di righe, byte e secondi.
- **Porte logiche** sui flussi: unione, intersezione, esclusione, esclusiva, almeno K ingressi, confrontando righe intere, uno o più campi o la parte trovata da un'espressione regolare.
- **Wizard** facoltativo per ogni tipo di nodo e **tester delle espressioni regolari** con le corrispondenze evidenziate (RE2, ERE POSIX, grep -E/-P/BRE).
- **Esegui fino a qui**: run completo di un nodo e solo dei nodi da cui dipende (`run --until id`).

**Anteprima live**
- Si rieseguono solo i nodi la cui configurazione o il cui input è cambiato; per gli altri si utilizzano i risultati in cache.
- L'input è un campione (1000 righe o 1 MB, regolabili); il *Per ogni* elabora i primi 20 file; timeout di 10 s per nodo.
- Viste tabella (CSV/TSV) e albero (JSON), log colorati, confronto con l'output precedente o con un riferimento, sweep di una variabile.
- **Congela output** fissa l'output di un nodo lento o remoto in `.pipenode/frozen/`.
- Sandbox facoltativa (Linux, bubblewrap): i comandi dell'anteprima vedono il filesystem in sola lettura e non hanno rete.

**Esecuzione**
- In locale, via **SSH** o in un **container** (podman/docker).
- **Core multipli**: ogni nodo prenota i core che usa (`{cpus}`, `PNS_CPUS`), con precedenza al percorso critico. I filtri riga per riga possono dividere l'input ed elaborarne le parti in parallelo; con un comando di ricomposizione (`sort -m {parts}`) funziona anche per i nodi che richiedono l'input completo.
- **File grandi**: gli output oltre 32 MB vengono scritti su disco; con `--stream` le catene lineari di comandi vengono eseguite come una pipe di sistema.
- **Cache persistente**: i risultati dei nodi locali lenti vengono conservati tra le sessioni; una **cache condivisa** su un filesystem comune è utilizzabile da un intero gruppo.
- **Ripresa** di un run completo interrotto: i nodi già completati non si rieseguono (`run --resume`).
- **Tentativi in caso di errore** per nodo, limitati a codici di uscita indicati, con limite di memoria e timeout moltiplicati a ogni tentativo; negli export diventano `retries` (Snakemake), `errorStrategy`/`maxRetries` (Nextflow) e `RETRY` (DAGMan).
- **Report HTML del run** con diagramma temporale, risorse, errori e output; **ripresa per elemento** nei *Per ogni*.
- **Profilo del run**: tempo, CPU, picco di memoria e core di ogni nodo, con diagramma di Gantt (`run --profile`); **limite di memoria** per nodo.
- **Esecuzione su cluster** **Slurm** o **HTCondor**: i nodi Comando, Script e *Per ogni* vengono sottomessi come job, con il loro stato (in coda, in corso, numero del job) nel canvas; più elementi di un *Per ogni* possono condividere un job o partire come un unico **job array**; limite della coda e ritmo di sottomissione per migliaia di campioni; scheduler locale che tiene conto della memoria.
- **Nodo nf-core**: esegue una pipeline del catalogo di nf-co.re, un repository Nextflow qualsiasi o una cartella locale, con il samplesheet dal nodo a monte, i parametri da `nextflow_schema.json`, `-resume`, stato dei processi, report MultiQC e di esecuzione nello storico e nell'RO-Crate, e copie offline.
- **Nodo Galaxy**: importa un workflow Galaxy (`.ga`, gxformat2, IWC, workflow pubblicati), lo verifica su un server (tool, versioni, ingressi, parametri) e lo esegue su usegalaxy.it o un altro server — o in locale con Planemo — con caricamento degli ingressi dai nodi a monte, stato dei job, uscite scaricate, report dell'invocazione e RO-Crate di Galaxy nello storico.
- **Motore Nextflow** per il run completo: la pipeline viene esportata ed eseguita con `nextflow run -resume` (cloud, Kubernetes, code di cluster), con stato dei task, anteprime e storico nell'interfaccia.
- Export come script **bash** o **Python 3** autonomo (solo libreria standard, anche su Windows), come cartella di passi per **make**, **Snakemake** o **HTCondor DAGMan**, come pipeline **Nextflow** sul template completo di nf-core (supera `nf-core pipelines lint`), come workflow **CWL v1.2**, o come workflow **Galaxy** (usegalaxy.it o server personalizzati).
- Pianificazione con timer systemd o cron, osservazione di cartelle, notifiche email.

**Riproducibilità**
- Storico dei run completi con versioni dei programmi, hash SHA-256 e output (provenance), con verifica di integrità; export di un run come **RO-Crate** (Workflow Run Crate) o **W3C PROV-JSON**.
- **Ambiente conda per nodo** (`conda: environment.yml`), creato con micromamba, mamba o conda e fissato da un **lockfile**; immagini dei container fissate con il digest (`pipenode lock`).
- Variabili segrete nel portachiavi di sistema, mai scritte nel file della pipeline e oscurate nelle anteprime.

**Riuso e collaborazione**
- **Parametri tipizzati** (int, float, bool, choice, file, cartella) con descrizione e obbligatorietà, controllati da `--set`, dalle sotto-pipeline e dal run completo.
- **Libreria dei moduli**: una pipeline si pubblica come versione immutabile (`pipenode module publish`) con i file locali che usa; le altre pipeline la usano come `module:nome@^1.2`, da una libreria di progetto, di gruppo (`PNS_MODULES`) o personale.
- **Confronto visivo** tra versioni (file salvato, commit git, altro file), con i nodi cambiati evidenziati nel canvas; `pipenode diff` funziona anche come driver di diff di git.
- **Git**: storia del file della pipeline, ripristino di una revisione, commit con gli ambienti conda dei nodi.

**Facilità d'uso**
- **Tutorial interattivo** (Maiusc+F1), proposto al primo avvio.
- **Messaggi d'errore guidati**: la causa probabile di un errore e, quando possibile, la correzione con un clic.
- Salvataggio automatico con **recupero** di tutte le pipeline non salvate dopo un crash, anche nell'editor nel browser.
- **Accessibilità**: dimensione dell'interfaccia, alto contrasto, uso del canvas da tastiera, collegamento dei nodi dall'ispettore senza trascinamento, etichette per i lettori di schermo nell'editor nel browser.

## Riga di comando

```sh
pipenode run      file.pipe.yaml [-i input] [--set var=valore]... [--sample] [--stream] [--jobs N] [--cache] [--until id]
                  [--resume] [--no-checkpoint] [--profile] [--cluster slurm|htcondor|none] [-q] [notifiche]
pipenode check    file.pipe.yaml
pipenode export   file.pipe.yaml [--format bash|python|makefile|snakemake|dagman|nextflow|cwl|galaxy] [-o destinazione]
pipenode galaxy   servers | add URL [nome] | remove URL | key URL | tools URL
pipenode import   'cat log | grep -i error | sort | uniq -c' [-o nuova.pipe.yaml]
pipenode sweep    file.pipe.yaml --var soglia --values 5,10,20|1:50:5 [--node id] [--full] [--jobs N] [--cache]
pipenode watch    file.pipe.yaml --dir /srv/incoming [--pattern '*.csv'] [--interval 10s] [--input-new]
pipenode schedule file.pipe.yaml --every hourly|daily|weekly|"<OnCalendar>" [--install]
pipenode history  file.pipe.yaml [--show id] [--verify id] [--crate id [-o run.zip]] [--prov id [-o prov.json]]
pipenode cache    [--clear] [--prune]
pipenode checkpoint file.pipe.yaml [--clear]
pipenode lock     file.pipe.yaml
pipenode diff     a.pipe.yaml b.pipe.yaml | file.pipe.yaml [--rev revisione]
pipenode module   list | show nome[@vincolo] | publish file.pipe.yaml [--version v | --bump minor]
pipenode git      log file.pipe.yaml | commit file.pipe.yaml -m messaggio
pipenode examples [list] | install [--force] [-d cartella] | path nome
pipenode manual   [--lang it|en]
pipenode version
```

Le notifiche (`run`, `watch`, `schedule`) si configurano con `--mail-to a@b,c@d`, `--mail-on error` per riceverle solo in caso di errore, e `--smtp host:porta --smtp-user utente` (senza `--smtp` si usa sendmail). La password SMTP si legge da `PNS_SMTP_PASSWORD` o dal segreto `smtp` del portachiavi.

## Lingua

PipeNode Studio adotta la lingua del sistema: italiano su un sistema in lingua italiana, inglese negli altri casi. La lingua si imposta come segue:

- **GUI**: impostazioni della pipeline → *Lingua* (applicata al prossimo avvio).
- **Ambiente**: `PNS_LANG=it` o `PNS_LANG=en`, per GUI, CLI ed editor nel browser.
- **Editor nel browser**: adotta la lingua del browser, salvo diversa impostazione di `PNS_LANG`.

I testi si trovano in `i18n/locales/it.json` e `i18n/locales/en.json` come coppie chiave → testo; un test verifica che le due lingue abbiano le stesse chiavi e gli stessi segnaposto.

## Nodi

| Tipo | Ingressi | Uscite | Funzione |
| --- | --- | --- | --- |
| Input | — | out | Legge un file o un testo incollato |
| Comando | in, in2… | stdout, stderr | Esegue un programma, senza shell; in locale, via SSH o in container |
| Script | in, in2… | stdout, stderr | Codice inline: bash, sh, python, PowerShell, node, perl, ruby o altro interprete |
| Condizione | in | vero, falso | Regex, exit code, numero di righe, input vuoto, comando di test |
| Unione | in1, in2… | out | Primo ramo attivo (if/else) o concatenazione |
| Per ogni | in | stdout, stderr | Un comando, uno script o una sotto-pipeline per ogni riga, blocco o file, anche in parallelo |
| Ripeti | in, in2… | stdout, stderr | Un comando, uno script o una sotto-pipeline ripetuti sui propri dati fino a una condizione |
| Sotto-pipeline | in | stdout, stderr | Un altro file .pipe.yaml usato come nodo |
| Output | in | — | Scrive su file, solo nel run completo |

Segnaposto: `{in}` `{in2}` (input come file), `{out}` (il programma scrive su file), `{dir}` (cartella della pipeline), `{tmp}`, `{cpus}`, `{var:nome}`; nel *Per ogni* anche `{item}`, `{index}`, `{file}`.

Flag dei nodi: **effetti** (eseguito solo nel run completo), **non deterministico** (niente cache), **richiede input completo** (anteprima su campione marcata come parziale).

## Nodi remoti e container

- **SSH**: il nodo viene eseguito sull'host indicato, con la configurazione di `~/.ssh` (alias, chiavi, ProxyJump) in BatchMode. Stdin e stdout passano direttamente; se il comando usa `{in}`, `{in2}`…, `{out}` o `{tmp}`, i file vengono collocati in una cartella temporanea sull'host (`/tmp/pipenode-…`, rimossa al termine) e trasferiti in un archivio tar sulla stessa connessione: sull'host sono richiesti solo `sh` e `tar`. Le variabili d'ambiente del nodo e `PNS_CPUS` sono valide sull'host. Il comando SSH è configurabile, ed è quindi possibile utilizzare un wrapper.
- **Container**: `podman` o `docker run --rm -i`, con la cartella della pipeline su `/work` in sola lettura e i file del nodo su `/pd`; senza rete per default.

## Cache

- I risultati vengono conservati in memoria durante la sessione. Quelli dei nodi locali che impiegano almeno 250 ms vengono scritti anche su disco (`~/.cache/pipenode/results` su Linux), con un tetto di 2 GB e una durata di 7 giorni.
- Un risultato viene invalidato se cambiano configurazione, input, l'eseguibile del programma o dell'interprete, o un file citato negli argomenti (per esempio `grep -f modelli.txt`).
- Non vengono mai scritti su disco i risultati dei nodi remoti o in container, quelli con variabili segrete e quelli non deterministici.
- GUI: impostazioni della pipeline → *Cache*. CLI: `pipenode run --cache` la utilizza, `pipenode cache --clear` la svuota. `PNS_NO_DISK_CACHE=1` la disattiva.

## Storico e provenance

Ogni run completo (dalla GUI, da `run` o da `watch`) crea `.pipenode/runs/<id>/` con:

- la pipeline usata e il suo hash;
- host, utente, variabili (le variabili segrete vengono oscurate);
- per ogni nodo: stato, durata, comando, versione del programma, hash SHA-256 e output (fino a 16 MB per output), e se il risultato è stato riusato dalla cache.

`pipenode history --verify` ricontrolla gli hash; `--crate` esporta il run come RO-Crate (per WorkflowHub o Zenodo) e `--prov` come W3C PROV-JSON. Dalla GUI, *Storico* riapre i risultati, li confronta con l'anteprima attuale, mostra il profilo, esporta il run o ripristina la pipeline di quel run.

## Variabili segrete

Una variabile marcata come segreta non viene mai scritta nel file .pipe.yaml. Il valore si legge da `PNS_SECRET_<NOME>` oppure dal portachiavi di sistema: Secret Service su Linux, Keychain su macOS, Credential Manager su Windows.

## Galaxy

`Export → Workflow Galaxy` (anche `pipenode export --format galaxy`) traduce la pipeline in un workflow Galaxy in formato gxformat2 con i tool installati sul server: **usegalaxy.it** di default, o qualunque server personalizzato aggiunto in *Server…* / `pipenode galaxy add URL`. I comandi di testo (`grep`, `sed`, `awk`, `head`, `tail`, `sort`, `uniq`, `wc`, `cut`, `tr`, `tac`) diventano i tool *Text processing*, le condizioni passi condizionali (`when`), le unioni `pick_value`/`tp_cat`, *Per ogni* sui file una collection list e le sotto-pipeline sottoworkflow. Su un server amministrato in proprio, i **wrapper** trasformano ogni altro nodo in un tool Galaxy (XML) da installare. Il workflow viene salvato (cartella o zip con i dati da caricare, i wrapper e il rapporto) oppure importato direttamente nell'account dell'utente con la chiave API (`--push`, *Invia a Galaxy*). Le variabili segrete non vengono mai scritte in un workflow.

## Esempi

Nel programma: **File → Apri esempio…** (Ctrl+Maiusc+E, anche nell'editor nel browser) li elenca per gruppo e li copia in `~/PipeNodeStudio/examples` (o `PNS_EXAMPLES`) prima di aprirli: i file già copiati non vengono sovrascritti, pertanto le modifiche vengono conservate, salvo l'uso di *Ripristina gli originali*. Da riga di comando: `pipenode examples` li elenca, `pipenode examples install [--force]` li copia tutti, `pipenode examples path NOME` li copia e stampa il percorso di uno.

Gli stessi esempi sono in `examples/it` (nomi e testi in italiano) e in `examples/en` (in inglese):

- `accessi-falliti.pipe.yaml` / `failed-logins.pipe.yaml`: tentativi SSH falliti per IP, con script python, variabile con cursore, condizione e Output.
- `confronto-config.pipe.yaml` / `compare-configs.pipe.yaml`: `diff` a due ingressi, condizione sull'exit code, Unione.
- `riepilogo-log.pipe.yaml` / `log-summary.pipe.yaml`: Per ogni file `.log` della cartella con la sotto-pipeline `estrai-ip.pipe.yaml` / `extract-ips.pipe.yaml`.

I log `auth-esempio.log` e `auth-sample.log` contengono dati sintetici.

**Esempi avanzati** (`examples/advanced/it` ed `examples/advanced/en`, dati in `examples/advanced/data`):

- `traffico-web.pipe.yaml`: rapporto su un log nginx: codici di stato, errori 5xx con una condizione a soglia, traffico per IP, istogramma Python delle richieste per ora, rapporto a quattro rami.
- `correlazione-sicurezza.pipe.yaml`: accessi SSH falliti, blocklist del firewall e allowlist confrontati con tre porte logiche (chiave a espressione regolare sull'indirizzo IPv4); scrive le regole `nft`.
- `verifica-inventario.pipe.yaml`: inventario dei server confrontato con il monitoraggio (porte logiche su un campo CSV, senza distinguere le maiuscole), riepilogo JSON da uno script Python a quattro ingressi.
- `spazio-dischi.pipe.yaml`: input da un comando (`df -P -k`) con soglia regolabile.
- `decodifica-url.pipe.yaml`: decodifica ripetuta (nodo Ripeti, fino alla convergenza) di richieste HTTP codificate più volte, con individuazione di path traversal, SQL injection e XSS.

**Esempi bioinformatici** (`examples/bio`), con seqkit, samtools, bcftools e pandas da un ambiente conda (bioconda). PipeNode Studio crea automaticamente l'ambiente al primo run, da `environment.yml` e dal relativo lockfile; è sufficiente disporre di micromamba, mamba o conda:

```sh
pipenode run examples/bio/it/confronto-varianti.pipe.yaml
```

- `qc-fastq.pipe.yaml`: controllo di qualità e filtro di letture FASTQ, quota di letture conservate, istogramma del GC.
- `confronto-varianti.pipe.yaml`: filtro dei VCF, varianti comuni ed esclusive di due campioni con le porte logiche, annotazione con i geni del GFF3, `bcftools stats` di ogni VCF.
- `gc-genoma.pipe.yaml`: `samtools faidx`, GC a finestre scorrevoli, regioni anomale in formato BED.
- `qc-campioni.pipe.yaml`: controllo qualità di quattro campioni descritti in un samplesheet (*Per ogni* sulle righe, `{col:…}`) con riepilogo per condizione (*Per ogni* per gruppi).
- `gc-fondo.pipe.yaml`: GC di fondo del genoma con sigma clipping iterativo (nodo Ripeti, fino alla convergenza) e regioni escluse; tentativi in caso di esaurimento della memoria.
- `proteomica.pipe.yaml`: filtro FDR dei PSM, proteine per campione con le porte logiche, quantificazione con pandas (log2 fold change), copertura di sequenza.

Tutti i dati sono sintetici; `examples/generate.py` rigenera pipeline e dati. Il manuale ha un capitolo per ogni gruppo di esempi.

## Manuale d'uso (PDF)

La release contiene il manuale in PDF (`PipeNodeStudio-manuale.pdf`, `PipeNodeStudio-manual.pdf`), presente anche in ogni pacchetto. Per generarlo: `docs/pdf/build.sh` (pandoc e xelatex; su Debian/Ubuntu `sudo apt install pandoc texlive-xetex texlive-latex-extra texlive-fonts-recommended texlive-lang-italian fonts-dejavu`, su RedHat/Fedora `sudo dnf install pandoc texlive-xetex texlive-collection-latexextra texlive-collection-langitalian dejavu-sans-fonts dejavu-serif-fonts dejavu-sans-mono-fonts`, su Arch `sudo pacman -S pandoc-cli texlive-xetex texlive-latexextra texlive-langitalian ttf-dejavu`); `--shots` rigenera le schermate.

## Note Linux

Per eseguire i binari sono sufficienti le librerie grafiche di sistema (OpenGL, X11 o Wayland), normalmente già presenti in un desktop.

Voce del menu e icona: i pacchetti e `install.sh` installano `it.guidocauli.pns.desktop` e le icone nel tema hicolor. Il binario del pacchetto portabile, avviato senza installarlo, le registra per l'utente in `~/.local/share` al primo avvio (si disattiva con `PNS_NO_DESKTOP_ENTRY=1`).

Pacchetti per **compilare** la GUI nativa:

- **Debian / Ubuntu**: `sudo apt install golang gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install golang gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel wayland-devel libxkbcommon-devel wayland-protocols-devel`
- **Arch**: `sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi mesa wayland libxkbcommon wayland-protocols`

Facoltativi: `bubblewrap` (sandbox dell'anteprima), `podman` o `docker` (nodi in container), `openssh` (nodi remoti), un servizio Secret Service come gnome-keyring o KeePassXC (variabili segrete).

## Note Windows e macOS

- **Windows**: `pipenode.exe` apre la GUI e offre la CLI dalla console; `pipenode-gui.exe` apre solo la finestra. Gli script bash richiedono Git Bash o WSL. Ogni nodo viene eseguito in un job object: al termine del nodo vengono terminati anche i processi figli ancora attivi.
- **macOS**: l'app, l'installer `.pkg` e il `.dmg` si compilano su un Mac con la GitHub Action `.github/workflows/release.yml` (`packaging/macos/make-app.sh`, `packaging/macos/distribution.xml`), che li allega a ogni release pubblicata. Il pacchetto `pipenode-macos.zip` compilato su Linux include solo CLI ed editor nel browser. L'app ha una firma ad hoc ma non è notarizzata: al primo avvio occorre selezionare clic destro → Apri. Avviato dal Finder, PipeNode Studio legge il PATH della shell di login, quindi trova i programmi installati con Homebrew.

## Compilazione

È richiesto Go 1.26 o successivo. `build.sh` crea anche gli installer se gli strumenti necessari sono disponibili: `nfpm` per i pacchetti .deb, .rpm e Arch, `makensis` (NSIS) per il setup Windows, `go-winres` per icona e informazioni di versione degli eseguibili Windows, `zig` (`pip install ziglang`) per un binario Linux con GUI compatibile con la glibc 2.28 o successiva.

```sh
go build -o pipenode .                # con GUI nativa (CGO)
go build -tags nogui -o pipenode .    # solo CLI ed editor nel browser, senza CGO
./build.sh                            # pacchetti e installer per Linux, Windows e macOS in dist/
assets/icon/make-icons.sh            # rigenera le icone da assets/icon/pipenode.svg
go test ./...
```

### Release su GitHub

Il workflow `release` (`.github/workflows/release.yml`) si avvia al push di un tag `v*`, anche quando la release viene creata dal sito di GitHub. Controlla che il tag corrisponda alla versione in `main.go`, esegue i test e `build.sh` su Ubuntu, crea la release se manca (note da `.github/release-notes/<tag>.md`, altrimenti generate) e allega i pacchetti Linux e Windows, gli installer e l'archivio complessivo. Un secondo job compila l'app macOS e il `.dmg` su un runner Mac; con la variabile di repository `BUILD_MACOS=false` viene omesso. Da *Actions → release → Run workflow* il workflow si avvia manualmente per un tag esistente, o senza tag per avere solo gli artifact.

Altri tre workflow lo utilizzano:

- **build** (`.github/workflows/build.yml`): a ogni push su `main` che modifica il codice, oppure manualmente, compila tutti i pacchetti senza pubblicarli; i pacchetti sono scaricabili dagli artifact dell'esecuzione (`pipenode-linux-windows`, `pipenode-manual` e `pipenode-macos` se avviato manualmente con l'opzione *macos*).
- **prepare-release** (`.github/workflows/prepare-release.yml`): preparazione della release da *Actions → prepare-release → Run workflow* su `main`. Imposta la nuova versione (campo vuoto = la successiva `anno.mese.N`) in `main.go` e nei README, chiude la sezione *Unreleased* di `CHANGELOG.md` con versione e data, ne ricava `.github/release-notes/v<versione>.md` (se non già presente, in modo che le note possano essere redatte in anticipo), esegue gofmt e i test, fa commit, tag e push e avvia la compilazione della release. Si ferma se *Unreleased* è vuota o se il tag esiste. La stessa preparazione si esegue in locale con `.github/scripts/prepare_release.py [versione]`.
- **publish-release** (`.github/workflows/publish-release.yml`): pubblicazione di una release già preparata su `main` (ad esempio in locale con `prepare_release.py` e il commit *Release <versione>*), da *Actions → publish-release → Run workflow*. Verifica che il tag `v<versione di main.go>` non esista ancora, che le note di rilascio e la sezione del CHANGELOG siano presenti e che i test passino, quindi crea il tag sull'ultimo commit di `main` e avvia la compilazione della release.

Manualmente, senza i workflow:

```sh
git tag v2026.12.14 && git push origin v2026.12.14
```

## Limiti noti

- I dati su disco (spool) vengono conservati nella cartella temporanea fino alla chiusura di PipeNode Studio.
- Il nodo *Per ogni* in modalità righe o blocchi carica il proprio input in memoria.
- In streaming i nodi intermedi non possono essere congelati e lo storico ne registra solo l'esito.
- Il grafo non ammette cicli: per le ripetizioni è disponibile il nodo *Per ogni*.
- L'editor nel browser copre modifica ed esecuzione, non tutte le funzioni dell'interfaccia nativa (storico, sweep, pianificazione, impostazioni della cache).

## Licenza

PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> — è software libero, distribuito con la [GNU Affero General Public License v3.0 o successiva](LICENSE) (`AGPL-3.0-or-later`). Può essere utilizzato, studiato, modificato e ridistribuito; le versioni modificate, anche quelle offerte agli utenti in rete (per esempio l'editor nel browser), devono rendere disponibile il loro codice sorgente con la stessa licenza.

### Esclusione di responsabilità

PipeNode Studio è fornito «così com'è», senza garanzie di alcun tipo, esplicite o implicite, comprese le garanzie di commerciabilità, di idoneità a uno scopo particolare e di non violazione di diritti di terzi (sezioni 15 e 16 della licenza). L'autore non risponde di danni diretti o indiretti, perdite di dati, interruzioni di servizio, risultati errati o altre conseguenze derivanti dall'uso del programma, delle pipeline, degli export e degli esempi.

Spetta all'utente verificare i risultati e autorizzare soltanto pipeline di provenienza affidabile, in particolare quelle ricevute da terzi o eseguite su host remoti, in container e su cluster, nel rispetto delle politiche dei sistemi utilizzati. I risultati delle analisi bioinformatiche ottenuti con PipeNode Studio non sono destinati alla diagnosi né a decisioni cliniche. Gli esempi utilizzano dati sintetici e hanno scopo esclusivamente illustrativo.
