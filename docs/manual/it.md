# Manuale d'uso di PipeNode Studio

## Introduzione

PipeNode Studio è un ambiente per la costruzione di **pipeline**, ovvero catene di programmi che si scambiano testo o file, rappresentate come nodi collegati da archi. Ciascun nodo corrisponde a un programma installato nel sistema (grep, sed, awk, jq, python, Rscript, samtools…), a uno script definito nel nodo stesso oppure a un costrutto di controllo: condizione, unione, ciclo "per ogni", sotto-pipeline.

Durante la modifica, PipeNode Studio esegue la pipeline su un **campione** dei dati di ingresso e visualizza l'output di ciascun nodo. Una volta verificato il risultato, il **run completo** elabora l'intero insieme di dati e scrive i file di uscita.

Una pipeline viene salvata in un file `.pipe.yaml` in formato testuale, che può essere posto sotto controllo di versione con git, eseguito da riga di comando, pianificato oppure esportato come script bash o Python, come insieme di passi per make, Snakemake e HTCondor DAGMan, come pipeline Nextflow sul template di nf-core, come workflow CWL o Galaxy. Una pipeline può inoltre includere, come nodi, pipeline nf-core e workflow Galaxy esistenti, eseguiti rispettivamente con Nextflow e su un server Galaxy.

### Concetti

- **Nodo**: un passo della pipeline (un programma, uno script, un costrutto). È dotato di un identificatore (`id`), di un'etichetta e di una posizione nel canvas.
- **Porta**: un punto di ingresso (a sinistra) o di uscita (a destra) di un nodo. Un nodo Comando dispone dell'ingresso `in` e delle uscite `out` (stdout) ed `err` (stderr).
- **Arco**: collega una porta di uscita a una porta di ingresso; i dati transitano lungo l'arco. Un'uscita può alimentare più ingressi, mentre ciascun ingresso riceve un solo arco.
- **Campione**: la porzione iniziale dei dati di ingresso utilizzata dall'anteprima live.
- **Run completo**: l'esecuzione sull'intero insieme di dati, che scrive i file dei nodi Output e registra il run nello storico.
- **Ramo**: la parte di pipeline a valle di un'uscita *vero* o *falso* di una Condizione; un ramo non attivo non viene eseguito.
- **Variabile**: un valore dotato di nome (`{var:nome}`) utilizzabile negli argomenti e modificabile dal pannello, tramite `--set` e negli sweep.

La pipeline è un grafo aciclico: i nodi vengono eseguiti nell'ordine delle dipendenze, e quelli indipendenti tra loro in parallelo.

## Installazione

- **Debian e Ubuntu**: `sudo apt install ./pipenode_<versione>_amd64.deb`.
- **RHEL, AlmaLinux, Fedora**: `sudo dnf install ./pipenode-<versione>.x86_64.rpm`.
- **Arch Linux**: `sudo pacman -U pipenode-<versione>-x86_64.pkg.tar.zst`.
- **Altre distribuzioni Linux**: estrarre `pipenode-linux.tar.gz` ed eseguire `./install.sh` (installazione per l'utente corrente) oppure `sudo ./install.sh --system` (installazione per tutti gli utenti). Il comando `./install.sh --uninstall` rimuove l'installazione.
- **Windows**: eseguire `pipenode-windows-setup.exe`. L'installer consente di creare il collegamento sul desktop, di aggiungere il programma al PATH per l'uso da riga di comando e di registrarlo in "Apri con" per i file `.yaml`. La disinstallazione si effettua da Impostazioni → App.
- **macOS**: eseguire `pipenode-macos.pkg`, che installa l'applicazione in Applicazioni e gli esempi e i manuali in `Library/PipeNodeStudio`; in alternativa, aprire `pipenode-macos.dmg` e trascinare PipeNode Studio in Applicazioni. Al primo avvio occorre utilizzare clic destro → Apri, poiché l'applicazione non è notarizzata.

Da terminale il comando è `pipenode`; su Linux è disponibile anche l'abbreviazione `pns`.

Fino alla versione 2026.12.5 il programma era denominato **DataPipe**. I nuovi pacchetti sostituiscono quello precedente, e quanto prodotto da DataPipe rimane valido: i file con il campo `datapipe:` (che al successivo salvataggio assumono il campo `pipenode:`), lo storico in `.datapipe/runs`, le variabili `DATAPIPE_*`, i moduli, i modelli, gli ambienti conda, i segreti nel portachiavi e le impostazioni dell'interfaccia.

Al termine dell'installazione PipeNode Studio è disponibile nel menu delle applicazioni, con la relativa icona. Su Linux, anche il binario del pacchetto portabile, avviato senza installazione, registra al primo avvio la voce di menu e l'icona per l'utente (in `~/.local/share`); la voce viene aggiornata se il programma viene spostato e viene rimossa a favore di quella del pacchetto, qualora quest'ultimo venga installato. La variabile `PNS_NO_DESKTOP_ENTRY=1` disattiva la registrazione. Su Linux i file `.pipe.yaml` si aprono in PipeNode Studio con un doppio clic. I programmi utilizzati dai nodi (grep, python…) sono quelli installati nel sistema e non sono inclusi in PipeNode Studio.

### Librerie di sistema su Linux

I pacchetti `.deb`, `.rpm` e Arch installano automaticamente le dipendenze. Il pacchetto portabile richiede le librerie grafiche (OpenGL, X11 o Wayland), normalmente già presenti in un ambiente desktop:

- **Debian / Ubuntu**: `sudo apt install libgl1 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libwayland-client0 libxkbcommon0`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install mesa-libGL libXcursor libXrandr libXinerama libXi libXxf86vm libwayland-client libxkbcommon`
- **Arch**: `sudo pacman -S mesa libxcursor libxrandr libxinerama libxi libxxf86vm wayland libxkbcommon`

Componenti facoltativi: `bubblewrap` (sandbox dell'anteprima), `podman` o `docker` (nodi in container), `openssh` (nodi remoti), un provider Secret Service come gnome-keyring o KeePassXC (variabili segrete), `gawk` (porte logiche nell'export bash). L'uso esclusivo della riga di comando (`run`, `check`, `export`…) non richiede librerie grafiche.

La compilazione di PipeNode Studio dai sorgenti richiede Go, gcc e le librerie di sviluppo elencate nelle note Linux del README.

## Primi passi

Il **tutorial interattivo** costituisce il punto di partenza consigliato: PipeNode Studio lo propone al primo avvio, ed è poi disponibile dal manuale (pulsante **Tutorial interattivo**), con Maiusc+F1 oppure, nell'editor nel browser, con il pulsante dedicato. Il tutorial guida, in una pipeline nuova, la costruzione, la verifica, la parametrizzazione, l'esecuzione e il salvataggio di una pipeline che filtra e conta righe di log. Ciascun passo indica una sola operazione e si completa automaticamente quando questa viene eseguita; l'area dell'interfaccia interessata è evidenziata da una cornice ambra. Il pannello del tutorial compare anche in cima alle finestre che si aprono durante il percorso (wizard dei nodi, nuova variabile, importazione, salvataggio), e i testi da inserire (righe di log, programma e argomenti, nome della variabile, riga da importare, nome del file) sono già scritti nei campi; il pulsante **Inserisci** esegue le modifiche descritte nel passo. **Passo precedente** chiude le finestre aperte e annulla le operazioni del passo di arrivo, riportando la pipeline allo stato in cui si trovava all'inizio di quel passo.

1. Aprire un esempio: selezionare **File → Apri esempio…** (Ctrl+Maiusc+E) e scegliere *Tentativi di accesso falliti*. L'esempio viene copiato nella cartella degli esempi dell'utente (`~/PipeNodeStudio/examples`) e aperto da tale posizione, già autorizzato: è possibile eseguirlo, modificarlo e salvarlo.
2. Una pipeline aperta con **File → Apri…** mostra invece, prima dell'esecuzione, l'elenco dei programmi che avvia e richiede un'autorizzazione: **Autorizza ed esegui** ne consente l'esecuzione.
3. Selezionare un nodo: l'**Anteprima** in basso ne visualizza l'output, l'**ispettore** a destra le impostazioni.
4. Modificare un parametro, ad esempio la variabile `soglia` nel pannello sinistro: le anteprime si aggiornano automaticamente, a condizione che la casella **Live** nella barra degli strumenti sia attiva.
5. Una volta verificato il risultato, **▶ Run completo** elabora l'intero insieme di dati e scrive i file dei nodi Output.
6. **Salva** scrive il file `.pipe.yaml`.

Per costruire una nuova pipeline: selezionare **Nuova**, aggiungere i nodi dalla palette **Nodi** a sinistra e collegarli trascinando da una porta di uscita (lato destro di un nodo) a una porta di ingresso (lato sinistro di un altro nodo).

La funzione **Importa** converte un comando di shell composto da pipe, come `cat auth.log | grep -i failed | sort | uniq -c`, in una catena di nodi.

Le modifiche non salvate vengono copiate automaticamente ogni 20 secondi (nell'editor nel browser ogni 5 secondi, nella memoria del browser). In caso di chiusura senza salvataggio, dovuta ad esempio a un arresto anomalo o a uno spegnimento, al successivo avvio la finestra **Recupero** elenca le pipeline da riaprire, con la data della copia; **Recupera e confronta** riapre la pipeline e la confronta con il file su disco, operazione utile qualora il file sia stato modificato successivamente. Una pipeline recuperata deve essere nuovamente autorizzata prima dell'esecuzione.

## La finestra

- **Barra dei menu**: raccoglie tutte le funzioni, raggruppate per categoria, con icone e scorciatoie da tastiera.
  - **File**: Nuova pipeline (Ctrl+N), Apri… (Ctrl+O), Apri esempio… (Ctrl+Maiusc+E), Salva (Ctrl+S), Salva con nome… (Ctrl+Maiusc+S), Importa comando di shell…, Export… (Ctrl+E), Esci (Ctrl+Q).
  - **Modifica**: Annulla (Ctrl+Z), Ripeti (Ctrl+Y), Taglia (Ctrl+X), Copia, Incolla, Incolla sovrascrivendo, Duplica (Ctrl+D), Elimina, Raggruppa (Ctrl+G), Separa (Ctrl+Maiusc+G), Seleziona tutto (Ctrl+A), Trova nodo… (Ctrl+F). Quando il cursore si trova in un campo di testo, i comandi copia, incolla, annulla e seleziona tutto operano sul testo.
  - **Visualizza**: Ispettore (F4), Ispettore in una finestra, zoom avanti e indietro, Adatta alla finestra.
  - **Pipeline**: Aggiungi nodo (sottomenu con tutti i tipi), Aggiungi variabile, Controlla, Vai all'errore, Impostazioni della pipeline.
  - **Esegui**: Anteprima live, Run completo (Ctrl+R), Riprendi run, Stop (Ctrl+.), Profilo del run…, Storico dei run…, Pianifica….
  - **Versioni**: Confronta versioni…, Cronologia git…, Pubblica come modulo…, Server Galaxy….
  - **Aiuto**: Manuale d'uso (F1), Tutorial (Maiusc+F1), Esempi…, Sito web, Codice sorgente, Informazioni sul programma.

  Le voci non utilizzabili nello stato corrente (Annulla in assenza di modifiche, Copia senza nodi selezionati, Stop senza run in corso) sono disattivate.
- **Barra degli strumenti**: icone per Nuova, Apri, Salva, Salva come, annulla/ripeti, **Live**, **Run completo** (▶), **Stop**, Importa, Controlla, Export, Pianifica, Storico e il presente manuale (?). Il passaggio del mouse su un'icona mostra il nome del comando e la relativa descrizione.
- **Pannello sinistro**: contiene la palette dei nodi (ogni tipo ha un'icona e un colore propri, ripresi nel canvas e nell'ispettore), i **modelli** di nodo (comandi predefiniti, con funzione di ricerca) e le **variabili** della pipeline.
- **Canvas**: contiene i nodi e i collegamenti. Il trascinamento dello sfondo sposta la vista, la rotella del mouse regola lo zoom e le icone in basso a destra consentono zoom e adattamento alla finestra. Il clic destro su un nodo apre il **menu contestuale**: Taglia, Copia, Incolla, **Incolla sovrascrivendo**, Duplica, Elimina, **Prima riga come intestazione** e **Esporta il risultato** (TXT, CSV, TSV, ODS, XLSX); sullo sfondo, Incolla nel punto del clic e Seleziona tutto.

  **Incolla sovrascrivendo** sostituisce le impostazioni del nodo con quelle dell'unico nodo negli appunti, purché dello stesso tipo, dopo una richiesta di conferma: identificativo, posizione e collegamenti del nodo restano invariati (cadono solo i collegamenti verso porte che non esistono più), e l'operazione si annulla con Ctrl+Z. **Duplica** crea invece una copia accanto all'originale.
- **Ispettore** (a destra): mostra le impostazioni del nodo selezionato o, in assenza di selezione, quelle della pipeline. Le icone **i** accanto ai campi ne visualizzano la descrizione al passaggio del mouse. Le opzioni sono suddivise in sezioni comprimibili (Generale, Esecuzione, Core multipli, Ingressi e uscite, Collegamenti, Tentativi in caso di errore, Esegui come…): il clic sul titolo apre o chiude la sezione e lo stato delle sezioni viene conservato tra un nodo e l'altro e tra una sessione e l'altra. L'ispettore si nasconde e si mostra con F4, con l'icona della barra degli strumenti o con il pulsante di chiusura; il pulsante di sgancio lo trasferisce in una finestra separata, che alla chiusura lo riaggancia.

  **Modifica multipla**: con più nodi selezionati (Maiusc+clic, Maiusc+trascinamento sullo sfondo, Ctrl+A) l'ispettore mostra le sole opzioni comuni alla selezione. Con nodi dello stesso tipo sono disponibili tutte le opzioni del tipo, escluso il nome; con tipi diversi le opzioni condivise (esecuzione, core multipli, ingressi e uscite per Comando e Script, tentativi, Esegui come). I campi i cui valori differiscono tra i nodi sono elencati in testa e risultano vuoti; una modifica si applica a tutti i nodi selezionati e si annulla con un solo Ctrl+Z. I campi non modificati conservano il valore di ciascun nodo.
- **Gruppi di nodi**: si veda la sezione *Gruppi di nodi*.- **Anteprima** (in basso): mostra l'output del nodo selezionato, con le schede Output, Testo, Errori, Confronto e Dettagli.
- **Finestre di dialogo** e wizard: si spostano trascinandone lo sfondo, il titolo o le etichette; restano comunque in parte visibili all'interno della finestra principale.

La riga di stato in alto a destra riporta l'esito dell'ultima esecuzione; l'indicatore dei core mostra il numero di core del processore in uso.

### Selettore dei file

Le finestre di apertura, salvataggio e scelta di una cartella usano lo stesso selettore:

- **Percorso**: il campo in alto è modificabile. Invio apre la cartella indicata oppure, se il percorso è un file, lo sceglie (in salvataggio ne prende il nome); sono ammessi `~` e i percorsi relativi alla cartella corrente. Un glob nell'ultima parte del percorso (`~/dati/*.fastq.gz`) apre la cartella e avvia la ricerca.
- **Briciole di pane**: ogni parte del percorso è un pulsante che apre la cartella corrispondente; la freccia in alto apre la cartella superiore.
- **Posizioni**: Home, cartella della pipeline, Desktop, Documenti e Download quando esistono, la radice del file system (le unità su Windows) e le ultime cartelle da cui è stato scelto un file.
- **Filtro per estensione**: il menu accanto al nome limita l'elenco ai tipi pertinenti (pipeline YAML, workflow Galaxy, tipi di dato attesi da un ingresso…); *Tutti i file* rimuove il filtro.
- **Ricerca per glob**: il campo di ricerca accetta modelli come `*.fastq.gz` o `campione_*_R?.fq`; con **Sottocartelle** la ricerca si estende all'intero sottoalbero. Un modello che contiene `/` si confronta con il percorso relativo e `**` corrisponde a più livelli (`**/reads/*.gz`). La ricerca si svolge in background e si interrompe a 5000 risultati; i risultati riportano il percorso relativo.
- **Selezione**: un clic su una cartella la apre; un clic su un file lo seleziona e un doppio clic conferma. Dove sono ammessi più file (per esempio le collezioni Galaxy) il clic aggiunge o toglie il file dalla selezione e **Seleziona tutti** seleziona i risultati visibili; il campo **Nome** riporta i file scelti e accetta anche nomi o percorsi scritti a mano.
- **Nascosti** mostra i file e le cartelle il cui nome inizia con il punto; **Nuova cartella** è disponibile nel salvataggio e nella scelta di una cartella; il salvataggio su un file esistente chiede conferma.

## Nodi

| Nodo | Funzione |
| --- | --- |
| **Input** | Legge un file, un testo inserito nel nodo, l'output di un comando con le relative opzioni oppure uno stream (device a caratteri, FIFO). |
| **Comando** | Esegue un programma con i relativi argomenti, senza shell. |
| **Script** | Esegue codice definito nel nodo: bash, sh, python, PowerShell, node, perl, ruby o un altro interprete. |
| **Condizione** | Inoltra i dati al ramo *vero* o al ramo *falso*. |
| **Unione** | Ricongiunge i rami: il primo ramo attivo, tutti i rami concatenati, oppure le righe corrispondenti affiancate con un separatore. |
| **Porta logica** | Combina i flussi come insiemi: unione, intersezione, esclusione, differenza simmetrica, presenza in almeno K ingressi, in base a una chiave. |
| **Per ogni** | Esegue un comando, uno script o una sotto-pipeline per ciascuna riga, blocco o file. |
| **Ripeti** | Esegue più volte un comando, uno script o una sotto-pipeline sui propri dati, fino al verificarsi di una condizione (ad esempio la convergenza). |
| **Sotto-pipeline** | Utilizza un altro file `.pipe.yaml` come singolo nodo. |
| **Galaxy** | Esegue un workflow Galaxy importato (`.ga`) su un server o con Planemo, esclusivamente nel run completo. |
| **nf-core** | Esegue una pipeline nf-core o Nextflow (catalogo di nf-co.re, repository o cartella) con il samplesheet ricevuto dal nodo a monte, esclusivamente nel run completo. |
| **Output** | Scrive i dati in un file, esclusivamente nel run completo. |

### Wizard

La selezione di un tipo di nodo nella palette apre un breve wizard: alcuni passi con le scelte principali del nodo (per l'Input la sorgente, per la Condizione il test, per la Porta logica l'operazione e la chiave…), un riepilogo e il pulsante **Crea**. **Senza wizard** aggiunge il nodo direttamente; disattivando l'opzione **Usa il wizard** (oppure, nelle impostazioni della pipeline, **Wizard per i nuovi nodi**) la palette aggiunge sempre i nodi senza wizard.

### Sorgenti dell'Input

- **File**: un file; i percorsi relativi sono riferiti alla cartella della pipeline.
- **Testo incollato**: testo inserito direttamente nel nodo.
- **Output di un comando**: un programma con le relative opzioni (`journalctl -u nginx --since today`, `df -h`, `curl -s URL`…), il cui stdout costituisce l'input. Si applicano i codici di uscita accettati, come per il nodo Comando.
- **Stream (device)**: un device a caratteri (porta seriale `/dev/ttyUSB0`, `/dev/urandom`…) o una FIFO.

Per comandi e stream, i limiti **Righe max**, **Byte max** e **Secondi max** interrompono la lettura al raggiungimento del primo di essi: l'interruzione per limite non costituisce un errore, pertanto è possibile leggere anche comandi che non terminano, come `tail -f`. Poiché un device a caratteri non termina mai, nel run completo è richiesto almeno un limite. Nell'anteprima si applicano inoltre i limiti del campione e il timeout dell'anteprima, e il risultato è contrassegnato come campione. Gli stream non vengono mai memorizzati nella cache. Nel wizard, **Prova** legge immediatamente un breve campione. Per configurare una porta seriale prima della lettura si utilizza un comando, ad esempio `sh -c 'stty -F /dev/ttyUSB0 115200 raw; cat /dev/ttyUSB0'`, associato a un limite.

### Porte

I dati entrano da sinistra (`in`, `in2`…) ed escono da destra. I nodi Comando e Script dispongono di due uscite: `stdout` e `stderr`. La Condizione dispone delle uscite `vero` e `falso`.

### Nodo Comando

Il programma viene cercato nel PATH oppure indicato con il percorso completo; il campo propone i programmi installati. Gli argomenti si scrivono con la sintassi di bash, virgolette comprese, ma senza l'intervento di una shell: pipe, redirezioni e glob richiedono un nodo Script. Altre impostazioni:

- **Ingresso**: `stdin` (i dati sono forniti sullo standard input), `file {in}` (i dati sono scritti in un file il cui percorso sostituisce `{in}` negli argomenti) oppure nessuno.
- **Uscita**: `stdout`, oppure `file {out}` quando il programma scrive in un file indicato negli argomenti.
- **Codici accettati**: i codici di uscita considerati come esecuzione riuscita (per `grep` il codice 1 indica "nessuna corrispondenza": impostare `0, 1`).
- **Ingressi**: il numero di porte di ingresso del nodo (per programmi come `diff` o `join`).
- **Timeout**: il numero di secondi dopo il quale il programma viene interrotto, nell'anteprima e nel run completo; senza valore, nell'anteprima vale il timeout della pipeline (10 secondi) e nel run completo non è previsto alcun limite.

### Flag dei nodi

- **Effetti collaterali**: il nodo scrive o elimina file oppure accede alla rete. Non viene mai eseguito nell'anteprima live, ma solo nel run completo.
- **Non deterministico**: il risultato varia da un'esecuzione all'altra (date, numeri casuali, rete). Il risultato del nodo non viene mai memorizzato nella cache.
- **Richiede input completo**: il nodo produce risultati significativi solo sull'intero insieme di dati (`sort`, `wc`, `tail`). Sul campione la relativa anteprima è contrassegnata come *parziale*.

### Gruppi di nodi

Raggruppa (Ctrl+G, menu Modifica o menu contestuale) riunisce i nodi selezionati in un gruppo, disegnato come una cornice colorata con nome. Un nodo appartiene a un solo gruppo e i gruppi non si annidano. Il clic sulla testata seleziona il gruppo: l'ispettore ne mostra nome, descrizione facoltativa e colore, seguiti dalle opzioni comuni dei nodi del gruppo. Il trascinamento della testata sposta il gruppo.

Il triangolo, il doppio clic sulla testata o il pulsante **Comprimi** riducono il gruppo a un unico riquadro che espone le **porte di confine**, cioè le porte interne collegate a nodi esterni, indicate come «nodo · porta»; i collegamenti interni non sono visualizzati e le porte di confine si collegano come quelle di un nodo. **Separa** (Ctrl+Maiusc+G) elimina il gruppo lasciando i nodi invariati.

I gruppi sono esclusivamente grafici: il file li memorizza nella sezione `groups` (id, name, desc, color, nodes, collapsed), mentre esecuzione, cache ed export non ne tengono conto, e la versione del formato non cambia. L'editor nel browser visualizza i gruppi e consente di comprimerli, espanderli, spostarli e separarli.

## Segnaposto e variabili

I segnaposto si utilizzano negli argomenti, nei percorsi e nelle variabili d'ambiente:

| Segnaposto | Valore |
| --- | --- |
| `{in}`, `{in2}`… | i dati delle porte di ingresso, scritti in file |
| `{out}` | il file che il programma deve scrivere (con uscita `file {out}`) |
| `{dir}` | la cartella del file della pipeline |
| `{tmp}` | una cartella temporanea del nodo, eliminata al termine |
| `{cpus}` | i core riservati al nodo |
| `{var:nome}` | il valore di una variabile della pipeline |
| `{item}`, `{index}`, `{file}` | nel *Per ogni*: l'elemento, il relativo numero, il nome del file |
| `{col:nome}` | nel *Per ogni* su un samplesheet: il campo della colonna *nome* |

Le **variabili** si creano con il pulsante **+** nel pannello sinistro. A una variabile numerica possono essere associati un minimo, un massimo e un passo: in tal caso viene visualizzato un cursore, e il suo spostamento aggiorna le anteprime. **Sweep…** esegue la pipeline per più valori della variabile (ad esempio `5, 10, 20` oppure `1:50:5`) e ne mostra i risultati affiancati.

Il pulsante **⚙** trasforma una variabile in un **parametro tipizzato**, definendone il tipo (*stringa*, *intero*, *numero*, *booleano*, *scelta*, *file*, *cartella*), i valori ammessi, la descrizione e l'obbligatorietà. Il pannello mostra il controllo appropriato (casella per i booleani, elenco per le scelte) e segnala immediatamente i valori non validi; `--set`, i nodi Sotto-pipeline e il run completo rifiutano i valori di tipo errato, e `pipenode check` segnala inoltre i file e le cartelle inesistenti.

## Anteprima live e run completo

L'**anteprima live** viene eseguita a ogni modifica, se l'opzione **Live** è attiva:

- l'input è un campione: le prime 1000 righe o 1 MB, valori modificabili nelle impostazioni della pipeline;
- vengono rieseguiti solo i nodi la cui configurazione o il cui input è cambiato; per gli altri si utilizza la cache;
- i nodi con effetti collaterali non vengono eseguiti (stato *in attesa*) e i nodi Output non scrivono alcun file;
- ciascun nodo è soggetto a un timeout (10 s per default).

Il **run completo** (▶ Run completo, Ctrl+R) elabora l'intero insieme di dati, esegue i nodi con effetti collaterali e scrive i file dei nodi Output. **Stop** (Ctrl+.) lo interrompe. In caso di errore di un nodo, **Vai all'errore** lo seleziona.

Quando un nodo non viene eseguito correttamente, l'anteprima indica la **causa probabile** in un riquadro sopra l'output e, ove disponibile, propone la **correzione** tramite un pulsante: ad esempio grep che termina con codice 1 in assenza di corrispondenze (accettazione del codice 1), un timeout o un limite di memoria insufficienti, uno script con terminatori di riga Windows. Vengono riconosciuti inoltre programmi, moduli Python e pacchetti R mancanti, file inesistenti, permessi insufficienti, errori di sintassi di awk, JSON non valido per jq, problemi di connessione SSH, immagini dei container e ambienti conda. Le stesse indicazioni compaiono nell'editor nel browser e, precedute dal simbolo →, nell'output di `pipenode run`.

**Esegui fino a qui**, disponibile nell'ispettore di ogni nodo eccetto Output, esegue il run completo del solo nodo selezionato e dei nodi da cui dipende: il resto della pipeline non viene eseguito e conserva i risultati precedenti. L'esecuzione non viene registrata nello storico. Da riga di comando: `pipenode run file.pipe.yaml --until id`, che scrive su stdout i dati del nodo.

Lo **stato dei nodi** è indicato nella relativa intestazione: *ok*, *errore*, *saltato* (il ramo del nodo non è attivo), *bloccato* (un nodo a monte non è stato eseguito correttamente), *in attesa* (effetti collaterali, solo nel run completo), *cache*, *parziale*, *congelato*.

### Schede dell'anteprima

- **Output**: l'output, con visualizzazione tabellare per CSV/TSV, ad albero per JSON e colorata per i log. Sotto la tabella, **Prima riga come intestazione** stabilisce se la prima riga dà il nome alle colonne o è un dato (le colonne sono allora numerate); la scelta si salva con il nodo e vale anche per l'esportazione. **Esporta il risultato** salva l'output completo del nodo in TXT (il testo così com'è), CSV, TSV, ODS (LibreOffice) o XLSX (Excel): l'output viene diviso in colonne se è CSV o TSV, se le righe hanno lo stesso numero di campi separati da spazi, altrimenti ogni riga diventa una cella; nei fogli di calcolo i numeri restano numeri (quelli con zeri iniziali restano testo) e l'intestazione è in grassetto e bloccata. Si esporta il risultato dell'ultima esecuzione: il campione nell'anteprima, i dati completi dopo il run completo.
- **Testo**: l'output in forma testuale.
- **Errori**: lo standard error del programma.
- **Confronto**: le differenze rispetto all'output precedente o a un riferimento fissato (**Fissa**).
- **Dettagli**: stato, messaggio, codice di uscita, durata e configurazione.

## Porte logiche

Il nodo **Porta logica** confronta i record (le righe) dei propri ingressi in base a una **chiave** e li combina come insiemi:

| Operazione | Risultato |
| --- | --- |
| **Unione (OR)** | i record di tutti gli ingressi, in ordine |
| **Intersezione (AND)** | i record del primo ingresso la cui chiave è presente in tutti gli altri |
| **Esclusione** | i record del primo ingresso la cui chiave non è presente in nessuno degli altri |
| **Esclusiva (XOR)** | i record la cui chiave è presente in un solo ingresso |
| **In almeno K ingressi** | i record la cui chiave è presente in almeno K ingressi |

La **chiave** può essere la riga intera, uno o più **campi** (`2`, `1,3`, `2-4`, `3-`: più campi formano una chiave composta; il separatore può essere un carattere letterale come `,` `;` `:`, oppure spazi e tabulazioni) o la porzione individuata da un'**espressione regolare** (ERE POSIX, corrispondenza più lunga a partire da sinistra; le righe prive di corrispondenza vengono ignorate). **Ignora maiuscole** confronta le chiavi in minuscolo (con l'espressione regolare la riga viene convertita in minuscolo: l'espressione deve quindi essere scritta in minuscolo), **Togli spazi** rimuove gli spazi iniziali e finali della chiave, **Tieni duplicati** emette ogni record e non soltanto il primo per ciascuna chiave.

Gli ingressi sono due o più (fino a 8). Un ingresso il cui ramo non è attivo viene considerato vuoto. Esempio: accessi falliti nell'ingresso 1, indirizzi IP bloccati nell'ingresso 2, chiave costituita dal campo con l'indirizzo IP: l'intersezione restituisce gli accessi provenienti da indirizzi già bloccati, l'esclusione quelli ancora da bloccare. Nell'export bash la porta logica viene tradotta in un programma `awk` equivalente; nell'export verso Galaxy in un tool wrapper (server personalizzati).

## Tester delle espressioni regolari

Il pulsante **Prova…**, accanto ai campi che contengono espressioni regolari (Condizione, chiave della Porta logica, argomenti di `grep` e `sed` nel nodo Comando), apre il tester: l'espressione viene verificata sui dati in ingresso al nodo (il campione è modificabile) e le corrispondenze sono evidenziate riga per riga, con il conteggio e i gruppi della prima corrispondenza. Il **dialetto** corrisponde a quello del nodo: RE2 per le Condizioni (`\d`, `(?i)`), ERE POSIX per le porte logiche e awk, `grep -E`, `grep -P` e grep di base (BRE, come sed), verificati con il grep del sistema. **Usa** riporta l'espressione nel nodo.

## Condizioni e rami

Un nodo **Condizione** verifica il proprio input e lo inoltra invariato all'uscita *vero* o *falso*; i nodi dell'altro ramo non vengono eseguiti. Test disponibili:

- **espressione regolare**: vero se almeno una riga corrisponde (sintassi RE2);
- **codice di uscita del nodo a monte**, confrontato con un valore;
- **numero di righe**, confrontato con un valore;
- **input vuoto**;
- **comando**: un programma che legge l'input; il codice di uscita 0 corrisponde a vero.

Un nodo **Unione** ricongiunge i rami: la modalità *primo ramo attivo* equivale a un costrutto if/else, la modalità *concatena* unisce in ordine tutti i rami attivi, la modalità *riga per riga* affianca le righe corrispondenti dei rami attivi. Nella modalità riga per riga la riga N dell'uscita è formata dalle righe N degli ingressi, nell'ordine delle porte (`in1`, `in2`…), separate dal **Separatore** scelto, anche di più caratteri (`\t` tabulazione, `\n` a capo, `\\` barra rovesciata; vuoto = tabulazione); gli ingressi più corti contribuiscono campi vuoti, come con `paste`. Ad esempio, con gli ingressi `a`/`b` e `1`/`2` e il separatore ` = ` si ottiene `a = 1` e `b = 2`.

## Per ogni e sotto-pipeline

Il nodo **Per ogni** ripete un'elaborazione per ciascun elemento del proprio input:

- **elementi**: ciascuna riga, ciascun blocco (delimitato da righe vuote), ciascun file corrispondente a un pattern (`{dir}/*.log`), ciascuna riga di un samplesheet oppure ciascun gruppo di righe con la stessa chiave;
- **corpo**: un comando, uno script o una sotto-pipeline;
- **paralleli**: il numero di elementi elaborati contemporaneamente.

Gli output dei singoli elementi vengono uniti nell'ordine degli elementi stessi. Nell'anteprima vengono elaborati solo i primi 20 file.

**Samplesheet.** L'input è una tabella con intestazione, del tipo usato dalle pipeline nf-core per descrivere i campioni (`sample,condition,fastq`). Il separatore è la tabulazione se l'intestazione ne contiene una, altrimenti la virgola; i campi possono essere racchiusi tra virgolette (`""` per una virgoletta), ma ogni record deve stare su una riga. Ogni riga successiva all'intestazione è un elemento: `{item}` vale il primo campo, `{col:nome}` il campo della colonna *nome*, e l'input dell'elemento è la riga stessa. Una colonna indicata con `{col:…}` e assente dall'intestazione arresta il nodo con l'elenco delle colonne disponibili.

**Gruppi.** Le righe dell'input vengono raggruppate per chiave, con le stesse opzioni delle porte logiche (riga intera, campi con separatore, espressione regolare, maiuscole e minuscole indifferenti, spazi esterni ignorati); i gruppi seguono l'ordine della prima comparsa della chiave. Ogni gruppo è un elemento: `{item}` vale la chiave (con più campi, uniti dal separatore) e l'input dell'elemento sono le righe del gruppo. Le righe senza chiave (espressione regolare senza corrispondenza) vengono scartate.

**Elementi per job.** Con un gestore di code configurato, il campo indica quanti elementi eseguire in sequenza in un solo job (lotto): con molti elementi brevi riduce il numero di job sottomessi e il carico sul gestore. Il timeout del job è quello del nodo moltiplicato per il numero di elementi del lotto; l'esito, l'output e gli errori restano distinti per elemento. Nell'esecuzione locale il valore non ha effetto.

Negli export bash, a passi (make, Snakemake, DAGMan, Nextflow) e Python samplesheet e gruppi sono tradotti con lo stesso comportamento del run completo; gli export CWL e Galaxy non li supportano e li segnalano nelle note.

Un nodo **Sotto-pipeline** esegue un altro file `.pipe.yaml` o un modulo della libreria (capitolo *Moduli, versioni e collaborazione*): i dati vengono forniti al primo nodo Input della sotto-pipeline, e l'output è costituito da quanto giunge ai suoi nodi Output o, in loro assenza, dall'output dei suoi nodi finali (o del nodo indicato in *Nodo di uscita*). Se la sotto-pipeline dichiara variabili, l'ispettore presenta un campo per ciascuna di esse, con il valore di default come suggerimento; in caso contrario le variabili si indicano una per riga nella forma `nome=valore`. **Apri** apre la sotto-pipeline per la modifica.

## Ripetizioni e tentativi

Il grafo di una pipeline non ammette cicli: le ripetizioni si esprimono con il nodo **Ripeti**, che contiene il ciclo al proprio interno, e con i **tentativi** dei singoli nodi. Gli altri bisogni che in un programma si risolverebbero con un salto sono coperti da costrutti già presenti: per saltare dei passi si utilizzano una **Condizione** e un'**Unione**, per ripartire da un punto si utilizzano **Esegui fino a qui** e la ripresa del run interrotto.

### Nodo Ripeti

Il nodo **Ripeti** esegue il proprio corpo (un comando, uno script o una sotto-pipeline) più volte: l'output di ciascun giro diventa l'input del giro successivo. Le applicazioni tipiche sono i procedimenti iterativi che si arrestano alla convergenza: correzione ripetuta di un assemblaggio (polishing), mapping iterativo su un consenso, rimozione iterativa degli outlier (sigma clipping), decodifica di dati codificati più volte.

- **Verifica**: *ripeti fino a quando* (verifica dopo ogni giro: il corpo viene eseguito almeno una volta e il ciclo termina quando la condizione è vera) oppure *ripeti mentre* (verifica prima di ogni giro: il ciclo prosegue finché la condizione è vera e può non eseguire alcun giro).
- **Condizione**: *dati invariati* (vera quando l'ultimo giro non ha modificato i dati: è il criterio di convergenza), espressione regolare, numero di righe, dati vuoti, codice di uscita dell'ultimo giro, oppure un comando che riceve i dati su stdin (vero con codice 0). **Condizione negata** inverte la condizione, ad esempio per ripetere mentre i dati non sono vuoti.
- **Massimo dei giri**: limite obbligatorio, 10 per default. Al raggiungimento del limite il nodo restituisce i dati dell'ultimo giro; con **Errore al raggiungimento del limite** termina invece con un errore.
- **Ingressi costanti**: con un corpo comando o script, gli ingressi `in2`, `in3`… restano invariati a ogni giro (ad esempio le letture, mentre il riferimento cambia); si utilizzano negli argomenti come `{in2}`, `{in3}`.
- **Segnaposto**: `{iter}` è il numero del giro, da 1; `{in}` contiene i dati del giro su file.

Nell'anteprima i giri si fermano a 5 e il risultato è contrassegnato come parziale. Il messaggio del nodo indica il numero di giri eseguiti e il motivo dell'arresto; lo storico registra il numero di giri.

### Tentativi in caso di errore

I nodi Comando, Script, Per ogni e Ripeti dispongono della sezione **Tentativi in caso di errore**, che vale per il run completo (nell'anteprima un errore viene mostrato subito):

- **Tentativi aggiuntivi**: numero massimo di nuove esecuzioni dopo un errore (fino a 20);
- **Codici che fanno ripetere**: codici di uscita per cui si ripete, ad esempio 137 (processo terminato per esaurimento della memoria) o 140 (limite di tempo di Slurm); con il campo vuoto si ripete dopo qualsiasi errore. Il superamento del limite di memoria o del timeout del nodo fa sempre ripetere;
- **Fattore delle risorse**: a ogni nuovo tentativo il limite di memoria e il timeout vengono moltiplicati per il fattore indicato (con 2: 4 GB, 8 GB, 16 GB); il valore 1 li lascia invariati. Sui cluster il fattore si applica alle risorse richieste ai job.

Il messaggio del nodo riporta il tentativo con cui è terminato; lo storico lo registra.

### Ripetizioni e tentativi negli export

| Export | Nodo Ripeti | Tentativi |
| --- | --- | --- |
| Script bash, Makefile | ciclo `while` nel passo del nodo | ciclo dei tentativi nel passo, con timeout e fattore |
| Script Python | ciclo nel motore dello script | tentativi nel motore dello script, con timeout, limite di memoria e fattore |
| Snakemake | ciclo nel passo del nodo | `retries` e risorse (`mem_mb`, `runtime`) in funzione del tentativo; Snakemake ripete dopo qualsiasi errore |
| Nextflow | ciclo nel passo del nodo | `errorStrategy` con i codici indicati, `maxRetries`, `memory` e `time` in funzione di `task.attempt` |
| HTCondor DAGMan | ciclo nel passo del nodo | `RETRY`, `request_memory` in funzione di `$(RETRY)`; con i codici indicati, uno script POST decide se ripetere |
| CWL | srotolato fino al massimo dei giri: ogni giro dopo il primo è un passo con `when` | non tradotti: si configurano nel motore (ad esempio `toil-cwl-runner --retryCount`) |
| Galaxy | srotolato fino al massimo dei giri, con `when` e `pick_value`; la condizione *dati invariati* richiede i wrapper | non tradotti: si configurano sul server |

CWL e Galaxy non prevedono cicli: lo srotolamento produce un passo per giro fino al massimo indicato, e ciascun giro successivo al primo viene eseguito solo se la condizione lo richiede; il risultato è quello dell'ultimo giro eseguito. Il rapporto dell'export segnala lo srotolamento e le parti non tradotte.

## Core multipli

PipeNode Studio esegue contemporaneamente i nodi indipendenti e distribuisce tra essi i core della macchina:

- **Core del programma**: il numero di core utilizzati da un programma multithread (`sort --parallel`, `samtools -@`). Lo scheduler li riserva, e il valore è disponibile come `{cpus}` e nella variabile `PNS_CPUS`.
- **Dividi l'input**: un filtro che opera riga per riga (grep, sed, awk, `jq -c`) può suddividere l'input in corrispondenza dei fine riga ed elaborare le parti in parallelo; i risultati vengono riuniti nell'ordine originale. Gli input inferiori a 256 KB non vengono suddivisi.
- **Ricomposizione**: per i nodi che richiedono l'input completo, un comando ricompone i risultati parziali: `sort -m {parts}` per `sort`, `awk '{s+=$1} END {print s}'` per `wc -l`.
- **Core massimi** (impostazioni della pipeline) limita il numero di core utilizzati dalla pipeline; da riga di comando si utilizza `--jobs N`.
- **Memoria massima (MB)** (impostazioni della pipeline) è la memoria che i nodi con *Limite di memoria* possono prenotare insieme (default: 90% della memoria della macchina). Un nodo, o un elemento di un *Per ogni*, viene avviato solo quando core e memoria liberi sono sufficienti: più elementi con un limite elevato non esauriscono quindi la memoria della macchina.

Quando le risorse disponibili non sono sufficienti, viene avviato per primo il nodo con il maggior carico di lavoro a valle. I nodi più piccoli possono occupare le risorse rimaste libere, ma un nodo in attesa da troppo tempo blocca questo sorpasso finché non viene avviato, per cui un nodo con molti core o molta memoria non resta in attesa indefinitamente.

## Run lunghi: ripresa, profilo e memoria

### Riprendere un run interrotto

Nel run completo, il risultato di ciascun nodo eseguito correttamente viene salvato in un *checkpoint* (nella cache dell'utente, `~/.cache/pipenode/checkpoints`). Se il run si interrompe per un errore, un annullamento o lo spegnimento della macchina, **Riprendi run** (accanto a **Esegui**, visibile solo quando è presente un run da riprendere) riavvia l'esecuzione dal punto di interruzione: i nodi già completati non vengono rieseguiti, compresi quelli con effetti collaterali.

Un nodo viene ripreso solo se la configurazione, le variabili utilizzate e i nodi a monte sono invariati e se anche tutti i nodi a monte sono stati ripresi; per gli Input da file e per i file citati negli argomenti si verificano dimensione e data di modifica. Gli Input da comando o da stream ripresi non vengono riletti: si utilizzano i dati acquisiti in precedenza. È quindi sufficiente correggere il nodo che ha generato l'errore (o i dati) e riprendere il run: vengono rieseguiti soltanto i nodi che dipendono dalla modifica. Al termine di un run completo senza errori il checkpoint viene eliminato.

- La ripresa è disponibile per le pipeline salvate su file; i risultati dei nodi con variabili segrete non vengono salvati su disco e tali nodi vengono rieseguiti.
- Nelle impostazioni della pipeline, l'opzione **Salva i risultati per la ripresa** consente di disattivare il checkpoint (`no_checkpoint: true`), ad esempio quando gli output sono di grandi dimensioni e lo spazio su disco è limitato.
- Da riga di comando: `pipenode run file --resume`; `pipenode checkpoint file` mostra il contenuto salvato, `--clear` lo elimina.

**Ripresa per elemento.** In un *Per ogni* anche ciascun elemento riuscito viene salvato: se il nodo fallisce per alcuni elementi, la ripresa riesegue solo quelli non riusciti, e lo stesso avviene nei tentativi successivi di uno stesso run (*Tentativi in caso di errore*). Un elemento viene riusato se configurazione del nodo, variabili utilizzate e dati dell'elemento (riga, campi del samplesheet, contenuto del file) sono invariati; il messaggio del nodo indica quanti elementi sono stati riusati. I nodi marcati come non deterministici rieseguono sempre tutti gli elementi.

**Dati su disco.** Con migliaia di elementi i risultati non vengono conservati in memoria: l'output di un elemento che supera la soglia di spool viene scritto in un file temporaneo e il risultato del nodo viene composto leggendo tali file nell'ordine degli elementi; i file temporanei vengono eliminati al termine del run. I checkpoint vengono scritti in una cartella temporanea e resi definitivi con una rinomina atomica, dopo la sincronizzazione su disco (fsync) di file e cartelle: un'interruzione di corrente non lascia checkpoint incompleti, e la ripresa riparte dall'ultimo elemento salvato.

### Profilo del run

**Profilo** (barra degli strumenti) rappresenta l'ultimo run come diagramma di Gantt: per ciascun nodo sono indicati inizio e durata, tempo di CPU, picco di memoria (RSS) e core assegnati. In testa sono riportati la durata complessiva, il tempo di CPU totale e il numero medio di core occupati: un valore prossimo a 1 su una macchina con molti core indica che la pipeline è in prevalenza sequenziale. Le barre chiare indicano nodi provenienti dalla cache o ripresi. Un clic sul nome seleziona il nodo.

- Il profilo viene registrato anche nello storico: **Profilo** nella finestra dello storico, `pipenode history file --show id`.
- `pipenode run file --profile` stampa la tabella con la sequenza temporale in formato testuale.
- I valori di CPU e memoria si riferiscono ai processi avviati dal nodo (sommati per la CPU, valore massimo per la memoria); per i nodi remoti o in container si riferiscono al client locale. Su Linux la memoria viene rilevata durante il run completo; su macOS e Windows corrisponde al valore riportato dal sistema al termine del processo.

### Limite di memoria

Il parametro **Limite di memoria (MB)**, disponibile nei nodi Comando, Script e Per ogni, interrompe il nodo con l'errore *superato il limite di memoria* quando i suoi processi (inclusi i processi figli) superano la soglia, prima che rallentino o blocchino la macchina. Su Linux e macOS PipeNode Studio controlla la memoria del gruppo di processi del nodo; su Windows il limite è applicato tramite job object (le allocazioni oltre la soglia non vengono concesse).

Il limite è riportato anche negli export: `resources: mem_mb` in Snakemake e `request_memory` in HTCondor DAGMan, insieme ai core del programma (`threads`, `request_cpus`).

## Nodi remoti e container

Nel campo **Esecuzione** di un nodo Comando o Script:

- **su un host remoto (SSH)**: il nodo viene eseguito sull'host indicato (`utente@server` o un alias definito in `~/.ssh/config`) in modalità BatchMode; è pertanto richiesta l'autenticazione a chiave. Stdin e stdout transitano sulla connessione. Se il comando utilizza `{in}`, `{out}` o `{tmp}`, i file vengono trasferiti in una cartella temporanea sull'host e restituiti al termine, tramite un archivio tar sulla stessa connessione: sull'host sono sufficienti `sh` e `tar`. Le variabili d'ambiente del nodo vengono applicate sull'host.
- **in un container**: il nodo viene eseguito con `podman` o `docker run --rm -i`. La cartella della pipeline è montata in sola lettura su `/work`, i file del nodo su `/pd`. La rete è disattivata, salvo attivazione dell'opzione **Rete abilitata**.

Il risultato di un nodo remoto dipende dallo stato dell'host: è opportuno valutare l'uso del flag *Non deterministico*, oppure di **Congela output** per evitarne l'esecuzione a ogni modifica.

## Esecuzione su cluster e cache condivisa

### Slurm e HTCondor

Nelle impostazioni della pipeline, **Gestore di code** consente di selezionare Slurm o HTCondor. Nel run completo i nodi Comando, Script e Per ogni vengono sottomessi come job al gestore; Input, Condizione, Unione, Porta logica e Output vengono eseguiti sulla macchina di PipeNode Studio, così come l'intera anteprima live. Ciascun elemento di un *Per ogni* e ciascuna parte di un input suddiviso costituisce un job distinto, consentendo la distribuzione del carico sui nodi di calcolo.

Per ogni job, PipeNode Studio scrive i dati di ingresso e lo script nella **cartella dei job** (default `{dir}/.pipenode/cluster`), sottomette il job (`sbatch` o `condor_submit`), ne monitora lo stato e al termine acquisisce output, errori e codice di uscita; la cartella del job viene quindi eliminata. Nel canvas il nodo è contrassegnato come **in coda** durante l'attesa e *in corso* durante l'esecuzione; nell'anteprima è indicato il numero del job (*slurm 4242*). L'annullamento del run comporta la cancellazione dei job (`scancel`, `condor_rm`).

- **Core del programma** e **Limite di memoria** del nodo vengono tradotti in `--cpus-per-task` e `--mem` (Slurm) o in `request_cpus` e `request_memory` (HTCondor); il timeout del nodo diventa `--time`.
- **Opzioni del gestore**: una per riga; opzioni di `sbatch` (`--partition=short`, `--account=progetto`, `--qos=…`) oppure righe aggiunte al file di submit di HTCondor (`requirements = …`, `+AccountingGroup = "gruppo"`).
- **Mai sul cluster** (impostazione del nodo) mantiene il nodo sulla macchina locale: è indicato per programmi leggeri e per licenze o risorse disponibili solo localmente.
- **Job in coda (max)** limita i job in coda o in esecuzione contemporaneamente (default 1000): i job successivi vengono sottomessi man mano che la coda si libera, nel rispetto dei limiti per utente del gestore. **Sottomissioni al secondo** limita il ritmo di `sbatch` o `condor_submit` (default 10). Lo stato dei job viene interrogato con un solo comando per tutti i job in corso (`squeue`/`sacct` o `condor_q`, a gruppi di 400), indipendentemente dal numero di job.
- **Job array** (nodo *Per ogni*): tutti gli elementi, o i lotti definiti da **Elementi per job**, vengono sottomessi come un unico job array (`sbatch --array`, `queue N` in HTCondor) invece che con una sottomissione per elemento; il campo **In parallelo** limita i task in esecuzione contemporaneamente (`%N` in Slurm, `max_materialize` in HTCondor). Un array più grande del limite della coda viene suddiviso in più array. Ciascun task scrive il proprio codice di uscita: con la ripresa vengono sottomessi nuovamente solo gli elementi non riusciti.
- Da riga di comando, `pipenode run file --cluster slurm|htcondor|none` imposta il gestore per il singolo run.

Requisiti: i comandi del gestore sulla macchina di PipeNode Studio (`sbatch`, `squeue`, `scancel` e `sacct` per il profilo; oppure `condor_submit`, `condor_q`, `condor_rm`, `condor_history`), la cartella della pipeline e quella dei job su un filesystem accessibile dai nodi di calcolo, e gli stessi programmi e interpreti agli stessi percorsi (oppure un ambiente conda condiviso, si veda *Bioinformatica*). `pipenode check` verifica i comandi e la cartella. Il profilo del run riporta CPU e memoria dei job quando il gestore le registra (`sacct`, `condor_history`).

Se un job termina senza codice di uscita (terminazione per tempo o memoria, guasto del nodo di calcolo), il nodo passa in stato di errore con lo stato finale del job; un job sospeso in HTCondor (*held*) arresta il nodo indicandone il motivo. Con la ripresa (*Run lunghi*) l'esecuzione riprende senza sottomettere nuovamente i job già completati.

### Motore Nextflow

Nelle impostazioni della pipeline, **Motore** (sezione *Motore del run completo*) consente di affidare il run completo a **Nextflow** invece che al motore di PipeNode Studio. In questo caso la pipeline viene esportata nello stile di nf-core (si veda *Export*) nella cartella `{dir}/.pipenode/nextflow` ed eseguita con `nextflow run -resume`; l'avanzamento dei task viene riportato nel canvas come per il motore interno (nodi in corso, completati, tentativi, errori con il contenuto di `.command.err`), e gli output dei nodi sono letti dalle cartelle dei task, per cui anteprime, storico e provenance restano disponibili.

- **Ripresa**: grazie a `-resume`, i nodi già completati con gli stessi dati e la stessa configurazione vengono ripresi dalla cache di Nextflow anche in run successivi, non solo dopo un'interruzione.
- **Profilo**: segue il **Gestore di code** (`slurm`, `htcondor` o `standard` per l'esecuzione locale). Se è indicata una cartella dei job, la cartella di lavoro di Nextflow viene creata al suo interno (`nextflow-work`), così da risultare visibile ai nodi di calcolo.
- **Opzioni di nextflow run**: opzioni aggiunte al comando, per esempio `-with-report report.html` oppure `-c risorse.config` per esecutori cloud (AWS Batch, Google Batch, Azure Batch), Kubernetes, container e risorse per processo.
- Le variabili della pipeline vengono passate come parametri (file `params.json`), le variabili segrete come variabili d'ambiente.
- L'anteprima live ed *Esegui fino a qui* utilizzano sempre il motore di PipeNode Studio.
- Da riga di comando, `pipenode run file --executor nextflow|local` sceglie il motore per il singolo run.

Requisiti: Nextflow 25.10.4 o successivo nel PATH (o nella variabile `PNS_NEXTFLOW`) e, per i nodi *Per ogni* e Sotto-pipeline, `pipenode` nel PATH anche sui nodi di calcolo. Nell'esecuzione locale le richieste dei processi vengono limitate ai core e alla memoria della macchina (`process.resourceLimits`).

### Scelta tra motore interno e Nextflow su larga scala

Per centinaia o migliaia di campioni su un cluster il motore interno è adeguato quando si utilizzano job array, controllo della coda e ripresa per elemento: ogni sottomissione raggruppa molti elementi e lo stato viene interrogato in modo aggregato. Per il cloud (AWS Batch, Google Batch, Azure Batch, Kubernetes) e per i container per processo è indicato il motore Nextflow, o l'export Nextflow eseguito direttamente, che ereditano esecutori, staging dei dati e report di Nextflow.

### Cache condivisa

La cache dei risultati su disco è personale (`~/.cache/pipenode`). Un gruppo che opera sugli stessi dati può utilizzare una **cache condivisa**: una cartella su un filesystem comune, indicata nel campo **Cache condivisa** (impostazioni della pipeline) o nella variabile `PNS_SHARED_CACHE`. Le voci vengono scritte con permessi di gruppo (cartelle 2775, file 664), in modo che un risultato calcolato da un utente sia riutilizzabile dagli altri, a parità di nodo, di dati in ingresso e di programma (percorso, dimensione e data dell'eseguibile).

```bash
sudo mkdir /shared/pipenode-cache
sudo chgrp bioinfo /shared/pipenode-cache
sudo chmod 2775 /shared/pipenode-cache
```

La cache condivisa ha un limite di 20 GB e una durata di 30 giorni. Gli utenti con permesso di scrittura sulla cartella possono anche alterare i risultati altrui: la cartella va quindi condivisa solo tra utenti fidati, come qualsiasi cartella di lavoro comune.

## Pipeline nf-core

Il nodo **nf-core** esegue una pipeline Nextflow esistente come un passo della pipeline: una pipeline del catalogo di [nf-co.re](https://nf-co.re) (`nf-core/rnaseq`, `nf-core/sarek`…), un repository qualsiasi (`owner/repo` su GitHub, URL di GitHub, GitLab o Bitbucket) oppure una cartella locale che contiene `main.nf`. Il nodo viene eseguito solo nel run completo; nell'anteprima live resta in attesa.

### Scelta della pipeline

Aggiungendo il nodo dalla palette, o con **Catalogo…** nell'ispettore, si apre la finestra di scelta:

- **Catalogo nf-co.re**: elenco delle pipeline di nf-core con descrizione, argomenti e release, filtrabile per nome, descrizione o argomento; le pipeline archiviate sono escluse. Il catalogo viene salvato per un giorno nella cache dell'utente (**Aggiorna** lo rilegge) ed è disponibile anche senza rete, nell'ultima versione salvata.
- **Repository o cartella**: riferimento libero alla pipeline e revisione.

Nell'ispettore:

- **Revisione**: release, ramo o commit (`-r`); se vuota viene utilizzato il ramo predefinito del repository. Per la riproducibilità è opportuno indicare sempre una release.
- **Profili**: profili di configurazione (`-profile`), separati da virgola: `test`, `docker`, `singularity`, `conda` o un profilo istituzionale di nf-core/configs.
- **Parametri**: un parametro per riga nella forma `nome=valore`. **Modulo dei parametri…** legge `nextflow_schema.json` della pipeline alla revisione indicata e presenta i parametri per gruppo, con descrizione, tipo, valori ammessi, default e parametri obbligatori (contrassegnati da `*`); i parametri nascosti sono disponibili con **Mostra i parametri nascosti**. I valori vengono scritti in un file di parametri convertiti nei tipi dello schema (numeri interi e decimali, booleani, testo), per cui `07` resta il numero 7 e non il testo "07"; un valore non convertibile viene segnalato prima del run. Sono ammessi `{var:nome}` e `{dir}`; i parametri con percorsi relativi vengono risolti rispetto alla cartella della pipeline.
- **Opzioni di Nextflow**: opzioni aggiuntive di `nextflow run`, per esempio `-stub` per una prova senza programmi.

### Dati in ingresso e risultati

Il nodo riceve il **samplesheet** dal nodo a monte (per esempio un Input da file o da testo, o il risultato di un nodo che lo genera): il contenuto viene scritto nella cartella di lancio come CSV, TSV o JSON secondo il formato riconosciuto, e passato come `--input`. Nei samplesheet CSV e TSV i percorsi relativi di file esistenti (`data/s1_R1.fastq.gz`) vengono resi assoluti rispetto alla cartella della pipeline. Il parametro `input`, se indicato, ha la precedenza sul nodo a monte; senza samplesheet né parametro la pipeline utilizza i propri default (per esempio quelli del profilo `test`).

L'uscita `out` contiene l'elenco dei file della cartella dei risultati (un percorso assoluto per riga), utilizzabile da un *Per ogni* sui file o da un Comando a valle; l'uscita `err` contiene il log di Nextflow. La cartella dei risultati è `{dir}/.pipenode/nfcore/<id>/results`, salvo diversa indicazione del parametro `outdir`, e viene svuotata all'inizio di ciascun run.

### Esecuzione, ripresa e stato dei processi

La pipeline viene eseguita con `nextflow run … -resume` nella cartella di lancio `{dir}/.pipenode/nfcore/<id>`, che conserva la cartella di lavoro (`work`) e la cache di Nextflow tra un run e l'altro: un run interrotto, o ripetuto dopo la modifica di un parametro, riprende dai processi già completati. Durante l'esecuzione il nodo riporta il numero di processi completati, ripresi dalla cache, in corso e non riusciti, letto dal file di trace; in caso di errore il messaggio indica i processi non riusciti con il codice di uscita e le righe di errore del log. *Tentativi in caso di errore* e *Timeout* si applicano all'intera esecuzione: ciascun tentativo riprende con `-resume`.

- **Esecuzione locale**: il nodo prenota tutti i core della pipeline (o quelli indicati in **Core del programma**) e la memoria disponibile; le richieste dei processi vengono limitate a tali risorse.
- **Cluster**: con un gestore di code configurato, Nextflow sottomette i processi a Slurm o HTCondor (esecutore `slurm` o `condor`), con il limite dei job in coda e delle sottomissioni al minuto delle impostazioni della pipeline e le *Opzioni del gestore* come `clusterOptions`; la cartella di lavoro viene creata nella cartella dei job, se indicata. **Mai sul cluster** mantiene l'esecuzione locale.
- **Parser della configurazione**: le release di nf-core precedenti a Nextflow 25.10 non sono compatibili con il parser rigoroso; il nodo imposta `NXF_SYNTAX_PARSER=v1`, salvo diversa indicazione nell'ambiente o nelle variabili d'ambiente del nodo.

### Report, storico e RO-Crate

Al termine l'ispettore presenta i collegamenti al **report MultiQC**, al report di esecuzione, alla timeline e al DAG di Nextflow e alla cartella dei risultati, oltre alla **cronologia dei run** del nodo (data, revisione, processi completati, ripresi e non riusciti). Nel run completo i report vengono copiati nello storico (`reports/<id>/` nella cartella del run) e inclusi nell'RO-Crate come file risultato dell'azione del nodo, insieme al comando `nextflow run` con revisione, profili e parametri.

### Esecuzione offline

Con **Esecuzione offline** il nodo esegue una copia della pipeline scaricata in precedenza, con `NXF_OFFLINE=true`. **Scarica copia** la prepara alla revisione indicata: per le pipeline nf-core con `nf-core pipelines download` (se nf-core tools è installato), insieme alle configurazioni istituzionali e, se richiesto, alle immagini dei container Singularity o Docker; per gli altri repository con `git clone`. Le copie si trovano in `~/.cache/pipenode/nf-core/offline` (o nella cartella indicata da `PNS_NFCORE_HOME`). Lo schema dei parametri viene letto dalla copia offline o dalla copia salvata, senza accesso alla rete.

### Export e riga di comando

Negli export (bash, Python, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy) il nodo diventa un passo bash che esegue `nextflow run` con gli stessi parametri, profili e revisione, nella cartella `nfcore/<id>` (o in quella indicata da `PNS_NFCORE_DIR`), e restituisce l'elenco dei file dei risultati.

Da riga di comando:

```
# catalogo di nf-co.re
pipenode nfcore search rna
# parametri della pipeline
pipenode nfcore params nf-core/rnaseq -r 3.28.0
pipenode nfcore download nf-core/rnaseq -r 3.28.0 --containers singularity
# nodo YAML con i parametri obbligatori
pipenode nfcore node nf-core/rnaseq -r 3.28.0
pipenode nfcore history analisi.pipe.yaml nf_rnaseq
```

Requisiti: Nextflow nel PATH (o in `PNS_NEXTFLOW`), Java, e gli strumenti dei profili scelti (Docker, Singularity/Apptainer o conda); per la copia offline nf-core tools oppure git.

## Workflow Galaxy importati

Il nodo **Galaxy** esegue un workflow Galaxy esistente come un passo della pipeline: un workflow scaricato da un server (formato `.ga`), un workflow in formato gxformat2 (`.gxwf.yml`) o uno dell'[Intergalactic Workflow Commission](https://iwc.galaxyproject.org). Il workflow viene eseguito su un server Galaxy (usegalaxy.it o un altro server configurato) oppure in locale con Planemo; non viene tradotto in nodi di PipeNode, perché i passi di un workflow sono tool Galaxy il cui comando è definito dal wrapper del tool e dal server. Il nodo viene eseguito solo nel run completo; nell'anteprima live resta in attesa.

### Importazione e verifica

Il workflow si aggiunge dalla palette (nodo **Galaxy**), con **File → Importa workflow Galaxy…** oppure con **Apri…** nell'ispettore, scegliendo un file o indicando un URL: la pagina di un workflow pubblicato o condiviso su un server Galaxy, l'URL dell'API (`/api/workflows/<id>`) o un file `.ga` su GitHub. Il workflow scaricato viene salvato nella cartella della pipeline.

Il nodo ha un ingresso per ogni ingresso dati o collezione del workflow (`in`, `in2`… nell'ordine del workflow); l'ispettore riporta la corrispondenza tra porte ed etichette, con formati e tipo di collezione. Gli ingressi parametro (testo, numeri, booleani) compaiono nella sezione **Parametri del workflow**, con il default del workflow; sono ammessi `{var:nome}`. Quando il workflow cambia e i suoi ingressi non corrispondono più alle porte, **Aggiorna le porte** le riallinea e rimuove i collegamenti a porte non più esistenti.

**Verifica sul server** valuta il workflow prima del run, con un esito tra *Eseguibile*, *Eseguibile con differenze* e *Non eseguibile*:

- tool di ciascun passo, anche dentro i sottoworkflow, presenti sul server alla versione indicata; per una versione assente vengono indicate le versioni installate più recenti (Galaxy esegue il passo con una versione installata, per cui l'esito è *con differenze*); un tool assente rende il workflow non eseguibile;
- ingressi obbligatori collegati e parametri obbligatori con un valore; tipi dei file collegati compatibili con quelli attesi; parametri nei limiti e tra i valori ammessi;
- chiave API del server;
- passi di pausa, che richiedono un intervento manuale in Galaxy;
- uscite etichettate (in loro assenza vengono scaricati tutti i dataset visibili della history).

L'elenco dei tool del server viene conservato per un giorno; i tool nascosti (convertitori, tool interni) vengono cercati singolarmente. La stessa verifica fa parte di **Verifica** della pipeline e di `pipenode check`.

### Dati del workflow

Molti workflow richiedono dati da analizzare: letture grezze FASTQ, una tabella, un genoma di riferimento. La sezione **Dati del workflow** dell'ispettore riporta per ogni ingresso dati:

- il **tipo atteso**: quello dichiarato dal workflow; se il workflow non lo dichiara, i tipi citati nella descrizione dell'ingresso (per esempio *paired-end raw reads in fastqsanger or fastqsanger.gz format*, indicati come *dalla descrizione*) oppure, in mancanza, quelli dedotti dai tool che ricevono l'ingresso (indicati come *dedotto*); con le estensioni compatibili; per le collezioni il tipo di collezione e la sua organizzazione (lista, coppie forward/reverse);
- la **descrizione** dell'ingresso scritta dall'autore del workflow;
- la **sorgente**: il nodo collegato e il file, l'elenco di file o l'URL che fornisce, con l'esito del confronto tra il tipo del file e quello atteso. Un file di tipo diverso da quello atteso (un FASTA dove serve un FASTQ) viene segnalato con un avviso ma non è bloccato: si può sempre usare un file di qualsiasi formato, che viene caricato con il tipo riconosciuto o con quello indicato in **Tipo di dato**. Un CSV atteso come tabulare viene convertito in testo separato da tabulazioni al caricamento.

**File…** apre il selettore dei file filtrato sulle estensioni compatibili (il filtro *Tutti i file* mostra qualsiasi file): per un dataset si sceglie un file, per una collezione più file, anche con la ricerca per glob nelle sottocartelle. I file scelti vengono scritti in un nodo Input collegato alla porta, creato a sinistra del nodo Galaxy oppure aggiornato se è già collegato soltanto a questo ingresso. Per le collezioni il nodo Input contiene un elenco con un elemento per riga: `identificatore<TAB>file` per le liste, `identificatore<TAB>forward<TAB>reverse` per le coppie; l'identificatore diventa il nome dell'elemento in Galaxy. Le coppie vengono riconosciute dai suffissi `_1`/`_2` o `_R1`/`_R2`.

**URL…** indica uno o più indirizzi `http`, `https` o `ftp` che Galaxy scarica direttamente, senza passare dal computer locale: è il modo più rapido per i dati pubblici di grandi dimensioni (ENA, Zenodo). Negli elenchi delle collezioni file e URL si possono combinare, e una riga con un glob (`reads/*_R?.fastq.gz`) equivale ai file corrispondenti al momento del run.

**Tipo di dato** fissa il tipo dichiarato a Galaxy al caricamento: si sceglie dal menu dei tipi noti oppure si scrive un qualsiasi tipo di Galaxy (per esempio `fastqillumina` o `h5mu`); con *Automatico* si usa il tipo atteso dal workflow compatibile con il file oppure, in mancanza, quello riconosciuto dall'estensione.

Quando accanto al workflow si trova il file dei test (`<nome>-tests.yml`, come nei repository dell'IWC; viene scaricato insieme al workflow da GitHub), **Dati di test…** mostra i casi di test e ne applica uno: ingressi (i file remoti restano URL), tipi di dato e parametri. È il modo più semplice per provare un workflow prima di usarlo sui propri dati.

I parametri numerici con limiti (per esempio *numero di elementi ≥ 1*) e quelli con un elenco di valori ammessi vengono controllati durante l'inserimento; il controllo del tipo dei file e dei parametri fa parte anche di **Verifica sul server** e di `pipenode check`.

### Esecuzione su un server

**Esecuzione su** sceglie il server tra quelli configurati (si veda *Export verso Galaxy* per server e chiavi API); la chiave si imposta con **Chiave API…**. A ogni run:

1. il workflow viene importato nell'account dell'utente, una sola volta finché il file non cambia;
2. viene creata una history (nome predefinito *PipeNode · workflow · data*, modificabile in **History**);
3. gli ingressi vengono caricati nella history con il tipo di dato descritto in *Dati del workflow* (i CSV attesi come tabulari vengono convertiti, gli URL scaricati da Galaxy): un ingresso dati come dataset; una collezione da un elenco di file o URL, uno per riga (per esempio un Input con l'elenco o l'uscita di un Comando `ls`), come lista o, per `list:paired`, come lista di coppie;
4. il workflow viene invocato e il nodo riporta lo stato dell'invocazione e i job completati, in esecuzione, in coda, non riusciti e in pausa;
5. al termine le uscite etichettate vengono scaricate in `{dir}/.pipenode/galaxy/<id>/outputs` (le collezioni in sottocartelle per elemento) e l'uscita `out` del nodo contiene l'elenco dei file.

In caso di errore il messaggio indica i job non riusciti con tool, codice di uscita e ultime righe dello standard error. Interrompendo il run, l'invocazione viene annullata anche sul server. *Tentativi in caso di errore* e *Timeout* si applicano all'intera esecuzione.

### Esecuzione locale con Planemo

Con **Planemo (locale)** il workflow viene eseguito con `planemo run`, che avvia un Galaxy temporaneo su questa macchina e installa i tool dal ToolShed: non serve un account, ma il primo run richiede tempo e spazio su disco. Gli ingressi vengono descritti in un file `job.yml` (collezioni come liste o liste di coppie, con identificatori e tipi di dato; gli URL come `location`) e le uscite vengono scaricate nella cartella del nodo. Requisiti: Planemo (`pip install planemo`) nel PATH o in `PNS_PLANEMO`.

### Report, job e RO-Crate

Al termine l'ispettore presenta i collegamenti all'invocazione e alla history sul server, al report dell'invocazione (Markdown), ai job con tool, stato, tempi e metriche e all'RO-Crate dell'invocazione esportato da Galaxy, quando il server lo consente, oltre alla cronologia dei run del nodo.

**Job dell'ultimo run** riassume i job per tool: numero di job (e non riusciti), tempo reale, tempo CPU, picco di memoria, memoria e core assegnati dal server, con i totali. Viene segnalato il tool a cui il server assegna almeno 1 GB e almeno quattro volte la memoria effettivamente usata. Tempo CPU e picco di memoria sono disponibili quando il server raccoglie le metriche dei cgroup (come usegalaxy.it); il riepilogo compare anche nel messaggio del nodo e nel report HTML del run.

Nel run completo i report vengono copiati nello storico e inclusi nell'RO-Crate di PipeNode, con i collegamenti alle pagine del server. L'RO-Crate di Galaxy (un Workflow Run Crate con il workflow in formato `.ga`, gxformat2 e CWL astratto, ingressi, uscite e passi) viene estratto in `reports/<id>/galaxy-crate/` come crate annidato: un `Dataset` conforme a RO-Crate, descritto dal proprio `ro-crate-metadata.json` e collegato come risultato all'azione del nodo, per cui la provenienza della pipeline e quella del workflow Galaxy si trovano in un unico RO-Crate.

### Export e riga di comando

Negli export il nodo diventa un passo bash che esegue `pipenode galaxy run` con gli stessi ingressi, parametri e server: `pipenode` deve essere disponibile dove si esegue l'export.

```
# scarica il workflow da un server o da GitHub
pipenode galaxy fetch 'https://usegalaxy.eu/published/workflow?id=…'
# ingressi, passi e uscite; verifica sul server
pipenode galaxy inspect rnaseq-pe.ga
pipenode galaxy check rnaseq-pe.ga --server usegalaxy.it
# nodo YAML da inserire in una pipeline
pipenode galaxy node rnaseq-pe.ga
# esecuzione con ingressi e parametri, uscite copiate in risultati/
pipenode galaxy run rnaseq-pe.ga \
    --input 'GTF file of annotation=genes.gtf' \
    --input 'Collection paired FASTQ files=reads/*_R?.fastq.gz' \
    --param 'Strandedness=reverse' -o risultati
# esecuzione con i dati del primo caso di test del workflow
pipenode galaxy run rnaseq-pe.ga --test 1 -o prova
# run precedenti del nodo gx_rnaseq
pipenode galaxy history analisi.pipe.yaml gx_rnaseq
```

## Riproducibilità: ambienti, versioni e provenance

Una pipeline è riproducibile quando chi la riesegue, anche in un altro ambiente e a distanza di tempo, utilizza gli stessi programmi nelle stesse versioni e può documentare l'origine dei risultati. PipeNode Studio a tal fine mette a disposizione tre strumenti: un ambiente conda per nodo con il relativo lockfile, le immagini dei container fissate tramite digest e l'esportazione di un run in formato RO-Crate o W3C PROV.

### Ambiente conda per nodo

Nei nodi Comando, Script e Per ogni, il campo **Ambiente conda (.yml)** indica un file `environment.yml` (percorso relativo alla cartella della pipeline). Il nodo viene eseguito in un ambiente creato a partire da tale file: programma e interprete vengono cercati al suo interno, pertanto `seqkit`, `samtools` o un `python` con pandas non devono essere installati nel sistema.

- PipeNode Studio crea l'ambiente alla prima esecuzione con **micromamba**, **mamba** o **conda**, in quest'ordine; la variabile `PNS_CONDA` consente di indicare l'eseguibile. Nel canvas il nodo mostra l'avanzamento della creazione, che può richiedere alcuni minuti.
- Gli ambienti sono memorizzati in `~/.cache/pipenode/conda` (`PNS_CONDA_DIR` per una cartella diversa) e sono condivisi tra le pipeline che utilizzano lo stesso file: nodi diversi con lo stesso `.yml` utilizzano un unico ambiente.
- Un nodo con ambiente conda non può essere eseguito contemporaneamente su un host SSH o in un container: in tali casi l'ambiente deve essere predisposto sull'host o nell'immagine.
- `pipenode check` segnala l'assenza del file `.yml` o di micromamba, mamba e conda.

### Lockfile

Alla prima creazione PipeNode Studio scrive accanto al file `.yml` il **lockfile** della piattaforma, ad esempio `environment.linux-64.lock` (oppure `osx-arm64`, `linux-aarch64`…), ossia l'elenco esplicito dei pacchetti con versione, build e hash MD5. Da quel momento l'ambiente viene sempre ricreato a partire dal lockfile, su ogni macchina della stessa piattaforma e con le medesime versioni, anche quando i canali pubblicano versioni più recenti. Il lockfile deve essere posto sotto controllo di versione insieme alla pipeline.

Il campo del nodo indica la presenza del lockfile; **Aggiorna lockfile** ricrea l'ambiente dal file `.yml` (con le versioni compatibili più recenti) e riscrive il lockfile. La modifica dell'ambiente o del lockfile invalida la cache e la ripresa dei nodi che lo utilizzano.

### Fissare le versioni

La funzione **Fissa le versioni** (impostazioni della pipeline, sezione *Riproducibilità*), o da riga di comando

```
pipenode lock analisi.pipe.yaml
```

rigenera i lockfile di tutti gli ambienti conda della pipeline e fissa le immagini dei container tramite il relativo digest: `quay.io/biocontainers/samtools:1.21--h50ea8bc_0` diventa `quay.io/biocontainers/samtools:1.21--h50ea8bc_0@sha256:…`, in modo che lo spostamento di un tag nel registro non modifichi l'immagine utilizzata. Per un singolo nodo è disponibile **Fissa immagine** accanto al campo dell'immagine. Il digest viene ottenuto con `podman` o `docker`, che scaricano l'immagine se non presente.

### RO-Crate e W3C PROV

Dallo **Storico**, per il run selezionato:

- **RO-Crate** esporta il run come *Workflow Run Crate* (RO-Crate 1.1, profili Process/Workflow Run Crate 0.5): un archivio zip contenente la pipeline, gli output salvati e il file `ro-crate-metadata.json` in JSON-LD, con un'azione per ciascun nodo (comando, programma e versione, inizio e fine, ingressi e uscite con hash SHA-256). È il formato accettato da WorkflowHub e leggibile da Zenodo e dagli strumenti `ro-crate-py`.
- **PROV** esporta la medesima provenance in formato **W3C PROV-JSON**: attività (i nodi), entità (i dati con il relativo hash), agenti (l'utente e PipeNode Studio) e le relazioni *used*, *wasGeneratedBy*, *wasAssociatedWith*.

Da riga di comando: `pipenode history file --crate id [-o run.zip]` (con `-o cartella/` viene scritta una cartella anziché un archivio zip) e `pipenode history file --prov id [-o prov.json]`.

## Moduli, versioni e collaborazione

Una pipeline consolidata può diventare un componente riutilizzabile: un **modulo** dotato di versione, parametri tipizzati e descrizione, che altre pipeline utilizzano come sotto-pipeline. Le versioni si confrontano in forma grafica e si gestiscono con git.

### Parametri

I parametri di un modulo sono le sue variabili (capitolo *Segnaposto e variabili*). Una pipeline che dichiara almeno un parametro tipizzato, descritto o obbligatorio è trattata come modulo: un nodo che la utilizza può valorizzare solo i parametri dichiarati, con valori del tipo corretto, e deve assegnare un valore a quelli obbligatori. Un percorso relativo assegnato a un parametro di tipo *file* o *cartella* è riferito alla pipeline che utilizza il modulo.

### Versione e pubblicazione

Nell'ispettore della pipeline, sezione **Modulo e versioni**, si indicano la **versione** (semver `major.minor.patch`: major per le modifiche incompatibili di parametri o uscite, minor per le aggiunte, patch per le correzioni) e la **descrizione**.

**Pubblica come modulo** copia la pipeline salvata nella libreria come nuova versione, in `<libreria>/<nome>/<versione>/module.pipe.yaml`, insieme ai file locali che utilizza (ambienti conda con i lockfile, file di input, script indicati come `{dir}/…`, sotto-pipeline). Una versione pubblicata non è più modificabile: ogni correzione costituisce una nuova versione, in modo che chi utilizza la versione 1.2.0 ottenga sempre lo stesso risultato. Da riga di comando:

```
pipenode module publish qc.pipe.yaml                  # versione successiva (patch) o quella della pipeline
pipenode module publish qc.pipe.yaml --bump minor --lib /shared/pipenode-modules
pipenode module list
pipenode module show qc@^1
```

### La libreria

La libreria è costituita dalle seguenti cartelle, nell'ordine:

1. `modules/` accanto alla pipeline (moduli del progetto, nel relativo repository);
2. le cartelle indicate in `PNS_MODULES`, separate come nel PATH (libreria di gruppo su un filesystem condiviso);
3. la libreria personale, `~/.config/pipenode/modules`.

In una cartella della libreria è ammesso anche un file `<nome>.pipe.yaml` con il campo `version`, scritto manualmente. I moduli sono elencati nel pannello **Modelli**, nella categoria *Moduli*: un clic aggiunge un nodo Sotto-pipeline con l'ultima versione.

### Usare un modulo

Nel campo **Pipeline** del nodo Sotto-pipeline (o del corpo di un *Per ogni*):

| Valore | Significato |
| --- | --- |
| `module:qc` | l'ultima versione del modulo `qc` |
| `module:qc@^1.2` | la versione compatibile più recente: 1.2.0 o successive, con major 1 |
| `module:qc@~1.2` | la versione più recente con lo stesso minor: 1.2.x |
| `module:qc@1.2.3` | esclusivamente la versione indicata |
| `module:qc@>=1.2, <2` | un intervallo di versioni |
| `analisi/qc.pipe.yaml@^1` | un file, che deve dichiarare una versione compatibile |

Le pre-release (`2.0.0-rc1`) vengono utilizzate solo se esplicitamente indicate nel vincolo. **Moduli…** consente di selezionare modulo, versione e vincolo da un elenco con descrizione e parametri; sotto il campo è indicata la versione effettivamente utilizzata. La modifica della versione di un modulo invalida la cache e la ripresa dei nodi che lo utilizzano. Negli export (bash, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy) il modulo viene sostituito dal file della versione selezionata al momento dell'export. Anche `pipenode run module:qc@^1 -i dati.fastq` esegue direttamente un modulo.

### Confronto tra versioni

**Confronta…** confronta la pipeline nell'editor, comprese le modifiche non salvate, con la versione salvata su disco, con l'ultimo commit o con un altro commit git, oppure con un altro file. Il confronto elenca, campo per campo, i nodi aggiunti, rimossi e modificati, gli archi, le variabili e le impostazioni; **Evidenzia nel canvas** contorna i nodi aggiunti (verde), modificati (ambra) e solo spostati (azzurro). L'evidenziazione viene rimossa alla prima modifica o con il tasto Esc.

Da riga di comando:

```
pipenode diff vecchia.pipe.yaml nuova.pipe.yaml
pipenode diff analisi.pipe.yaml                 # rispetto all'ultimo commit
pipenode diff analisi.pipe.yaml --rev v1.0      # rispetto a un tag o a un commit
```

`pipenode diff` termina con codice 1 in presenza di differenze. Per ottenere il confronto per nodi anche in `git diff` e `git log -p`:

```
echo '*.pipe.yaml diff=pipenode' >> .gitattributes
git config diff.pipenode.command 'pipenode diff'
```

### Git

**Storia git** (sezione *Modulo e versioni*) elenca i commit che hanno interessato il file, con ramo e stato. Per ciascun commit sono disponibili **Confronta con l'editor** e **Ripristina nell'editor**, che apre la versione selezionata senza salvarla (il ripristino richiede il salvataggio, e la pipeline deve essere nuovamente autorizzata prima dell'esecuzione). **Commit** salva la pipeline e la registra con il messaggio indicato, insieme ai file `.yml` degli ambienti conda dei nodi e ai relativi lockfile. Da riga di comando: `pipenode git log file` e `pipenode git commit file -m "messaggio"`. È richiesto il comando `git` di sistema; il repository deve essere creato e collegato al remoto tramite git.

## Cache e output congelati

### Cache

I risultati vengono mantenuti in memoria per tutta la sessione. Quelli dei nodi locali con un tempo di esecuzione di almeno un quarto di secondo vengono conservati anche su disco tra una sessione e l'altra (limite di 2 GB, durata di 7 giorni). Un risultato viene invalidato quando cambiano la configurazione, l'input, l'eseguibile del programma o un file citato negli argomenti. I risultati dei nodi remoti o in container, di quelli con variabili segrete e di quelli non deterministici non vengono mai salvati su disco. Nelle impostazioni della pipeline, **Cache su disco** attiva o disattiva la cache e **Svuota** la elimina.

### Congela output

Per un nodo lento o remoto, **Congela output** salva l'output corrente in `.pipenode/frozen/`: i nodi a valle utilizzano tali dati e il nodo non viene più eseguito fino a **Scongela**. La funzione non è disponibile per un nodo il cui output non è stato conservato (run in streaming).

## Export e pianificazione

**Export** produce:

- **Script bash**: uno script autonomo equivalente al run completo, compresi i timeout dei nodi (con il comando `timeout` di coreutils, o `gtimeout` su macOS);
- **Script Python 3**: uno script autonomo equivalente al run completo, che utilizza solo la libreria standard (Python 3.8 o successivo) e non richiede awk, sed o coreutils; funziona quindi anche su Windows. Contiene la descrizione della pipeline (`PIPELINE`) e il motore che la esegue: tutti i tipi di nodo, ambienti conda, nodi SSH e in container, timeout e limite di memoria (su tutti i sistemi: su Linux e macOS tramite il controllo del gruppo di processi, su Windows tramite job object), tentativi e nodi Ripeti. Opzioni: `--set NOME=VALORE` per le variabili, `--dir` per la cartella della pipeline, `--jobs N` per eseguire in parallelo i nodi indipendenti. Le sotto-pipeline richiedono `pipenode` nel PATH, come nello script bash;
- **Makefile**, **Snakemake** o **HTCondor DAGMan**: una cartella con uno script per nodo in `steps/` e il file di orchestrazione. Condizioni e unioni sono realizzate tramite file di stato nella cartella di lavoro (`work/`). DAGMan richiede un filesystem condiviso;
- **Nextflow**: una pipeline completa secondo il template di nf-core (nf-core/tools 4.2), verificata con `nf-core pipelines lint` e `nextflow lint`: `main.nf` con i sottoworkflow di inizializzazione e completamento, `workflows/<nome>.nf`, un modulo per nodo (`modules/local/<nodo>/` con `main.nf`, `meta.yml` ed `environment.yml` dall'ambiente conda del nodo), configurazione in `nextflow.config`, `conf/base.config`, `conf/modules.config` (core, memoria, timeout, tentativi ed `ext.args` per processo) e `conf/test.config`, parametri validati dal plugin nf-schema tramite `nextflow_schema.json`, versioni dei programmi raccolte in un file YAML, test nf-test, README, documentazione d'uso e d'output, CITATIONS e CHANGELOG. Quando un *Per ogni* sui campioni è alimentato da un Input da file, il samplesheet diventa il parametro `--input`, validato con `assets/schema_input.json`. I dati passano tra i processi come file: `-resume` riprende un run interrotto senza rieseguire i nodi già completati. Le variabili si impostano con `--nome valore`, la cartella della pipeline con `--dir`; i risultati dei nodi finali e di quelli collegati a un Output vengono copiati in `--outdir`, quelli di tutti i nodi con `--publish_all true`. I profili `slurm` e `htcondor` scelgono l'esecutore, oltre ai profili standard di nf-core (`docker`, `singularity`, `conda`, `test`). Richiede Nextflow 25.10.4 o successivo;
- **CWL v1.2**: `workflow.cwl` (un `CommandLineTool` per nodo, in forma *packed*), `inputs.yml` con file e variabili, e `README.txt` con le note sui nodi tradotti in modo approssimato. Il workflow si esegue con `cwltool workflow.cwl inputs.yml` oppure con Toil, Arvados e gli altri motori CWL. Le condizioni diventano passi con `when`, i *Per ogni* uno `scatter`, le sotto-pipeline un workflow annidato; l'ambiente conda del nodo diventa un `SoftwareRequirement` (`cwltool --beta-conda-dependencies`), il container un `DockerRequirement`, core e memoria un `ResourceRequirement`;
- **Workflow Galaxy**: si veda *Export verso Galaxy*.

Le variabili segrete non vengono scritte nei file esportati: lo script le legge dall'ambiente. Nei nodi con ambiente conda gli script esportati utilizzano la funzione `dp_env_run`, che crea l'ambiente dal lockfile (o dal file `.yml`) con micromamba, mamba o conda sulla macchina in cui lo script viene eseguito; il file `.yml` e il lockfile devono essere raggiungibili agli stessi percorsi. Nell'editor nel browser i formati a cartella vengono scaricati come archivio zip.

**Pianifica** genera un servizio e un timer systemd (cadenza oraria, giornaliera, settimanale o un'espressione OnCalendar) e la riga crontab equivalente. **Installa** scrive le unità in `~/.config/systemd/user`. È possibile indicare un indirizzo per le notifiche via email, anche limitate ai soli errori, e una cartella da monitorare: in tal caso la pipeline viene eseguita a ogni nuovo file.

## Export verso Galaxy

Il verso opposto, cioè l'esecuzione di un workflow Galaxy esistente come nodo della pipeline, è descritto in *Workflow Galaxy importati*.

**Export → Workflow Galaxy (gxformat2)** traduce la pipeline in un workflow [Galaxy](https://galaxyproject.org) che utilizza i tool installati sul server. Il server predefinito è **usegalaxy.it**; **Server…** consente di aggiungere server personalizzati (l'istanza Galaxy del proprio istituto, un'istanza locale) e conserva la chiave API di ciascuno nel portachiavi di sistema. PipeNode Studio acquisisce l'elenco dei tool installati sul server selezionato (mantenuto in cache per un giorno; **Ricarica tool** lo aggiorna) e utilizza esclusivamente i tool disponibili.

Traduzione dei nodi:

| PipeNode Studio | Galaxy |
|---|---|
| Input | input del workflow (dataset); il testo inserito nel nodo viene salvato in `data/` per il caricamento |
| Comando, Script | `grep`, `sed`, `awk`, `head`, `tail`, `tac` diventano i tool *Text processing*; `sort`, `uniq`, `wc`, `cut`, `tr` diventano programmi `awk`; gli script bash di una riga composti da pipe diventano una catena di passi |
| Condizione (righe, vuoto, regex) | un valore booleano calcolato dai dati che abilita i passi del ramo (`when`, Galaxy 23.0 o successivo) |
| Unione | *primo ramo attivo* → `pick_value`; *concatena* → `tp_cat`; *riga per riga* non è convertibile |
| Per ogni (file) | input collection di tipo list, passi mappati sulla collection, quindi `tp_cat` |
| Sotto-pipeline | sottoworkflow |
| Output (o i nodi finali) | output del workflow |

Le variabili assumono il valore corrente; **le variabili segrete non vengono mai scritte** nel workflow. Non sono esportabili i nodi SSH e in container, i segnaposto `{dir}` e `{tmp}`, la porta `.err` e le condizioni annidate. Il rapporto elenca, nodo per nodo, la traduzione adottata e le eventuali approssimazioni (ad esempio `sort` emulato con `gawk` nella locale C).

**Wrapper** (server personalizzati): un nodo privo di un tool equivalente viene tradotto in un tool Galaxy generato appositamente (`tools/pipenode_….xml`, con lo script e i codici di uscita accettati), accompagnato da `tools/pipenode_tool_conf.xml` da aggiungere a `tool_config_file` in `galaxy.yml`. Su un server amministrato in proprio, in questo modo ogni pipeline risulta esportabile, comprese le condizioni sul codice di uscita. Sui server pubblici come usegalaxy.it non è possibile installare tool: l'opzione deve restare disattivata.

**Salva…** scrive una cartella contenente il workflow (`.gxwf.yml`), i dati da caricare, i wrapper e il file `REPORT.txt`. Il workflow si importa in Galaxy da *Workflows → Import*. **Invia a Galaxy** lo importa direttamente nel proprio account tramite l'API; la chiave è disponibile in *User → Preferences → Manage API Key*.

Da riga di comando:

```
pipenode export file.pipe.yaml --format galaxy [--galaxy-url URL] [--wrappers] [--offline] [--push] [-o cartella]
pipenode galaxy servers | add URL [nome] | remove URL | key URL | tools URL
                  | inspect wf.ga | check wf.ga | fetch URL | node wf.ga | run wf.ga | history file id-nodo
```

L'opzione `--offline` utilizza l'elenco dei tool di usegalaxy.it senza contattare il server; la chiave API può essere fornita anche tramite la variabile `PNS_GALAXY_KEY`.

## Storico e provenance

Ogni run completo viene registrato in `.pipenode/runs/<id>/`, con la pipeline utilizzata, host, utente, variabili (quelle segrete oscurate) e, per ciascun nodo, stato, durata, comando, versione del programma, hash SHA-256 e output (fino a 16 MB).

**Storico** elenca i run registrati. Per ciascun run sono disponibili gli output salvati; **Verifica** ricontrolla gli hash, **Confronta** confronta un output con l'anteprima corrente, **Ripristina** apre la pipeline del run, **Profilo** mostra tempi e risorse dei nodi, **Report HTML** salva il report del run, **RO-Crate** e **PROV** esportano il run (si veda *Riproducibilità*). La registrazione può essere disattivata nelle impostazioni della pipeline.

Il **report HTML** del run è un file unico, senza risorse esterne, leggibile nel browser e stampabile: riepilogo (durata, nodi riusciti, non riusciti, riusati e ritentati), dati dell'esecuzione e variabili, diagramma temporale dei nodi, tabella con tempo, CPU, memoria massima, core, programma e versione di ciascun nodo, errori con codice di uscita e inizio dello stderr, output con dimensione e impronta SHA-256. Da riga di comando: `pipenode run file --report report.html` al termine del run, oppure `pipenode history file --report id -o report.html` per un run dello storico.

## Variabili segrete e sicurezza

### Autorizzare una pipeline

Una pipeline costituisce codice eseguibile. All'apertura di un file, PipeNode Studio elenca i programmi che la pipeline avvia e non esegue alcuna operazione fino all'autorizzazione dell'utente.

### Variabili segrete

L'opzione **segreta** di una variabile fa sì che il valore venga salvato nel portachiavi di sistema (Secret Service su Linux, Keychain su macOS, Credential Manager su Windows) e mai nel file `.pipe.yaml`, e che venga oscurato nelle anteprime e nello storico. Il valore può essere fornito anche tramite la variabile d'ambiente `PNS_SECRET_<NOME>`.

### Sandbox

Su Linux, con bubblewrap installato, l'impostazione **Sandbox** esegue i comandi dell'anteprima con il filesystem in sola lettura, una directory `/tmp` privata e senza accesso alla rete; facoltativamente anche nel run completo.

### Esegui come: utente e privilegi elevati

I programmi di una pipeline girano di norma con l'utente che ha avviato PipeNode Studio. Nelle impostazioni della pipeline, sezione **Esegui come**, si può indicare un **utente di default del progetto** per tutti i programmi (nodi Comando, Script, *Per ogni*, Ripeti e Input da comando); ogni nodo può poi indicare un utente proprio con l'opzione **Utente specifico per questo nodo**. L'utente `root` indica i privilegi elevati (amministratore su Windows). Se l'utente indicato coincide con quello che esegue la pipeline, il programma viene avviato direttamente.

Per cambiare utente si usa un metodo del sistema operativo, scelto per ciascun sistema insieme alle sue opzioni (separate da spazi); i metodi lasciati vuoti in un nodo sono quelli del progetto, e quelli vuoti nel progetto i predefiniti (il primo di ogni riga). Il sistema su cui gira PipeNode Studio è indicato come *questo sistema*.

| Sistema | Metodi | Note |
| --- | --- | --- |
| Linux e BSD | `pkexec`, `sudo`, `doas`, `run0` | `pkexec` e `run0` mostrano la richiesta grafica di polkit (serve un agente polkit, presente nei desktop); `sudo` e `doas` chiedono la password nel terminale oppure usano credenziali ancora valide, e con l'opzione `-n` non la chiedono mai (adatto a regole `NOPASSWD` e alle esecuzioni pianificate) |
| macOS | `osascript`, `sudo` | `osascript` mostra la finestra di autenticazione dell'amministratore (per un utente diverso da root il programma passa poi per `sudo -u`); ingresso, uscita e codice di uscita passano da file temporanei |
| Windows | `gsudo`, `sudo` | `gsudo` (da installare, ad esempio con `winget install gerardog.gsudo`) mostra la richiesta UAC o delle credenziali e collega ingresso e uscita; `sudo` di Windows 11 esegue solo come amministratore, in modalità *inline* |

**Password.** PipeNode Studio non chiede né conserva password: le chiede il metodo (polkit, `sudo`, UAC, la finestra di macOS). Per esecuzioni senza richieste, ad esempio pianificate, si usano `sudo -n` o `doas -n` con una regola che autorizza senza password il solo programma necessario.

**Anteprima e cluster.** Un nodo eseguito come un altro utente gira nell'anteprima live solo se il metodo non chiede password (`sudo -n`, `doas -n`) e la sandbox dell'anteprima non è attiva; altrimenti solo nel run completo. Non viene mai sottomesso al cluster né inserito nella cache. Le variabili d'ambiente del nodo vengono trasmesse al programma con `env`, poiché `sudo` e i metodi analoghi le azzerano.

`pkexec`, `run0` e `osascript` chiedono l'autenticazione a ogni esecuzione: con questi metodi gli elementi di un *Per ogni* e le parti di un input diviso tra più core vengono eseguiti uno alla volta. Con `pkexec` e `doas` il programma sostituisce il processo che lo avvia: se gira come root, **Stop** e il timeout non riescono a interromperlo; `sudo`, `run0` e `gsudo` inoltrano invece l'interruzione.

Esegui come non si applica ai nodi eseguiti via SSH o in un container e non è compatibile con la sandbox attiva anche nel run completo; i nodi con un altro utente non sono esportabili in CWL e Galaxy. Gli export per la shell (bash, make, Snakemake, DAGMan, Nextflow) usano il metodo di Linux e BSD e lo saltano se lo script gira già con l'utente indicato; l'export Python usa il metodo del sistema su cui viene eseguito. Nella richiesta di autorizzazione di una pipeline aperta da file, i nodi eseguiti come un altro utente sono segnalati con ⚠, e nel canvas il riepilogo del nodo inizia con l'utente tra parentesi quadre; `pipenode check` verifica che il programma del metodo sia installato.

## Editor nel browser

`pipenode serve file.pipe.yaml` avvia l'editor nel browser, in ascolto esclusivamente su 127.0.0.1 e protetto da un token casuale. L'editor è utilizzabile su un server remoto tramite un tunnel SSH (`ssh -L 8080:127.0.0.1:8080 server`, quindi `pipenode serve --port 8080` sul server). L'editor nel browser comprende modifica, anteprima live, run completo, controllo, export bash ed export Galaxy; storico, sweep, pianificazione e impostazioni della cache sono disponibili nell'interfaccia nativa e da riga di comando.

## Riga di comando

```
pipenode run      file.pipe.yaml [-i input] [--set var=valore]... [--sample] [--stream] [--jobs N] [--cache] [--until id]
                  [--resume] [--no-checkpoint] [--profile] [--cluster slurm|htcondor|none]
                  [--executor local|nextflow] [--report file.html] [-q]
pipenode check    file.pipe.yaml
pipenode export   file.pipe.yaml [--format bash|python|makefile|snakemake|dagman|nextflow|cwl|galaxy] [-o destinazione]
pipenode galaxy   servers | add URL [nome] | remove URL | key URL | tools URL
pipenode import   'cmd | cmd ...' [-o nuova.pipe.yaml]
pipenode sweep    file.pipe.yaml --var nome --values 5,10,20|min:max:passo [--node id] [--full]
pipenode watch    file.pipe.yaml --dir cartella [--pattern '*.log'] [--interval 10s] [--input-new]
pipenode schedule file.pipe.yaml --every hourly|daily|weekly|OnCalendar [--install]
pipenode history  file.pipe.yaml [--show id] [--verify id] [--crate id [-o run.zip]] [--prov id [-o prov.json]]
                  [--report id [-o report.html]]
pipenode cache    [--clear] [--prune]
pipenode checkpoint file.pipe.yaml [--clear]
pipenode lock     file.pipe.yaml
pipenode diff     a.pipe.yaml b.pipe.yaml | file.pipe.yaml [--rev revisione] [--moved]
pipenode module   list | show nome[@vincolo] | publish file.pipe.yaml [--name n] [--version v | --bump patch|minor|major] [--lib cartella]
pipenode git      log file.pipe.yaml [-n N] | commit file.pipe.yaml -m messaggio
pipenode nfcore   search [testo] | params pipeline [-r rev] | download pipeline [-r rev] [--containers singularity]
                  | node pipeline [-r rev] | history file.pipe.yaml id-nodo
pipenode manual
```

`run` termina con un codice diverso da zero se l'esecuzione di un nodo non riesce. Notifiche: `--mail-to a@b,c@d`, `--mail-on error`, `--smtp host:porta --smtp-user utente` (password in `PNS_SMTP_PASSWORD`).

Descrizione dei comandi principali:

### run

Esegue la pipeline senza interfaccia grafica e scrive su stdout i dati dei nodi finali (o del nodo indicato con `--until`), su stderr l'esito di ciascun nodo.

- `-i file`: utilizza il file indicato come sorgente del primo nodo Input.
- `--set nome=valore`: modifica il valore di una variabile (opzione ripetibile).
- `--sample`: esegue la pipeline come l'anteprima (campione, senza effetti collaterali, senza scrittura degli Output).
- `--stream`: le catene lineari di comandi vengono eseguite come una pipe di sistema, senza conservare gli output intermedi.
- `--jobs N`: numero di core utilizzabili. `--cache`: utilizza la cache su disco. `-q`: omette l'esito dei singoli nodi.
- `--until id`: esegue solo il nodo indicato e quelli da cui dipende; il run non viene registrato nello storico.
- `--resume`: riprende il run completo interrotto (si veda *Run lunghi*); `--no-checkpoint` disattiva il salvataggio dei risultati per la ripresa.
- `--cluster slurm|htcondor|none`: gestore di code per il run corrente (si veda *Esecuzione su cluster*).
- `--profile`: al termine stampa il profilo del run (tempi, CPU, memoria, core e sequenza temporale).
- `--executor local|nextflow`: motore del run corrente (si veda *Motore Nextflow*).
- `--report file.html`: al termine scrive il report HTML del run (si veda *Storico*).

```
pipenode run examples/it/accessi-falliti.pipe.yaml --set soglia=5
pipenode run analisi.pipe.yaml -i nuovi-dati.csv --jobs 8 -q > risultato.txt
```

### check

Verifica, senza eseguire alcun programma, l'esistenza di programmi, interpreti, file di input e cartelle, e segnala i problemi di validazione (porte non collegate, cicli, campi mancanti), i parametri con valori non validi e i campi del file non riconosciuti da PipeNode Studio. In presenza di problemi termina con un codice diverso da zero.

### export

Genera uno script bash (`--format bash`, il default) o Python 3 (`--format python`), una cartella di passi per make, Snakemake, HTCondor DAGMan o Nextflow, un workflow CWL (`--format cwl`) oppure un workflow Galaxy. `-o` indica il file o la cartella di destinazione.

### import

Converte un comando di shell composto da pipe in una pipeline: `pipenode import 'zcat access.log.gz | grep -v bot | awk "{print \$1}" | sort | uniq -c' -o ip.pipe.yaml`.

### sweep

Esegue la pipeline per più valori di una variabile e presenta affiancati gli output di un nodo (`--node id`). `--values` accetta un elenco (`5,10,20`) o un intervallo `min:max:passo`; `--full` utilizza l'intero insieme di dati anziché il campione.

### watch e schedule

`watch` monitora una cartella ed esegue la pipeline alla comparsa o alla modifica di un file corrispondente a `--pattern`; con `--input-new` il nuovo file diventa l'input. `schedule` genera un servizio e un timer systemd e la riga crontab; con `--install` installa le unità per l'utente.

### diff, module, git

`diff` confronta due pipeline per nodi, archi, variabili e impostazioni, oppure un file con una sua revisione git (per default l'ultimo commit); con `--moved` mostra anche i nodi solo spostati. `module` elenca, descrive e pubblica i moduli della libreria. `git log` elenca i commit del file, `git commit` lo registra insieme ai file degli ambienti conda. Si veda *Moduli, versioni e collaborazione*.

### nfcore

`search` cerca nel catalogo di nf-co.re (`--refresh` lo rilegge, `--all` include le pipeline archiviate); `params` elenca i parametri di una pipeline per gruppo, con tipo, descrizione e default (`--all` include i nascosti); `download` prepara la copia per l'esecuzione offline (`--containers none|singularity|docker`; senza `-r` viene utilizzata l'ultima release); `node` stampa un nodo YAML pronto da inserire in una pipeline; `history` elenca i run di un nodo nf-core. Si veda *Pipeline nf-core*.

### galaxy

`servers`, `add`, `remove` e `key` gestiscono i server e le chiavi API; `tools` elenca i tool del server usati dall'export. Per i workflow importati: `inspect` mostra ingressi (con i tipi attesi, anche dedotti dai tool, la descrizione e i limiti dei parametri), passi e uscite; `check` verifica il workflow su un server (`--server`, con `--param etichetta=valore` per i parametri) o per Planemo (`--planemo`); `fetch` scarica un workflow da un URL; `node` stampa un nodo YAML pronto da inserire; `run` esegue il workflow con `--input etichetta=file` (anche un URL o un glob; per una collezione anche un file con un percorso o URL per riga), `--param`, `--format etichetta=tipo` e `--test N` (ingressi e parametri del caso di test N), stampa i file delle uscite e, con `-o`, li copia in una cartella; `history` elenca i run di un nodo Galaxy. Si veda *Workflow Galaxy importati*.

### history, cache, lock, manual

`history` elenca i run registrati; `--show id` ne mostra i dettagli con il profilo, `--verify id` ricontrolla gli hash degli output, `--crate id` e `--prov id` esportano il run in formato RO-Crate o W3C PROV-JSON, `--report id` ne scrive il report HTML. `lock` rigenera i lockfile degli ambienti conda e fissa le immagini dei container tramite digest. `cache --prune` rimuove le voci scadute e `cache --clear` svuota la cache su disco. `manual` stampa il presente manuale (`--lang it|en`).

## Formato del file .pipe.yaml

Una pipeline è un file YAML. PipeNode Studio lo legge e lo riscrive mantenendo l'ordine dei campi; i campi vuoti o con valore predefinito vengono omessi.

### Struttura

```
pipenode: 1              # versione del formato
name: "Rapporto"         # nome mostrato nella finestra
version: 1.2.0           # facoltativo: versione della pipeline come modulo
description: "…"         # facoltativo: scopo della pipeline
settings:                # facoltativo
  sample_lines: 1000
vars:                    # facoltativo
  - name: soglia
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

### Versioni del formato

Il campo `pipenode:` indica la versione del formato. PipeNode Studio salva ciascun file con la versione più bassa in grado di descriverne il contenuto: una pipeline che non utilizza le funzioni del formato 2 (parametri tipizzati, moduli e versioni, ambienti conda, limite di memoria, cluster) rimane al formato 1 ed è leggibile anche dalle versioni 2026.12.4 e precedenti; una pipeline che le utilizza dichiara il formato 2. Il formato 3 è richiesto dai nodi Ripeti e dai tentativi in caso di errore (versioni successive alla 2026.12.6), il formato 4 dai *Per ogni* su samplesheet o gruppi, dagli elementi per job e dal motore Nextflow (versioni successive alla 2026.12.8), il formato 5 da Esegui come, nei nodi o nelle impostazioni (versioni successive alla 2026.12.9), il formato 6 dall'unione riga per riga (versioni successive alla 2026.12.10), il formato 7 dal nodo nf-core, dai job array e dalle impostazioni `max_memory`, `max_queued` e `submit_rate` (versioni successive alla 2026.12.12), il formato 8 dal nodo Galaxy (versioni successive alla 2026.12.13). Una versione precedente del programma rifiuta un formato più recente con un messaggio, anziché ignorarne i campi. I file in un formato precedente vengono aggiornati automaticamente all'apertura. I file scritti da DataPipe con il campo `datapipe:` vengono letti senza modifiche.

`pipenode check` (e **Verifica** nell'interfaccia) segnala i campi non riconosciuti da PipeNode Studio, con il relativo numero di riga: si tratta di norma di errori di battitura (`condaa`, `tipe`), che altrimenti verrebbero ignorati e persi al primo salvataggio.

### Impostazioni (settings)

| Campo | Significato |
| --- | --- |
| `sample_lines`, `sample_kb` | dimensione del campione dell'anteprima (default 1000 righe, 1024 KB) |
| `preview_timeout` | durata massima in secondi di un nodo nell'anteprima (default 10) |
| `sandbox` | `preview` (solo anteprima) o `always` (anche run completo); richiede bubblewrap |
| `max_cpus` | numero di core utilizzabili dalla pipeline (0 = tutti) |
| `stream` | run completo in streaming per le catene lineari |
| `no_history` | disattiva la registrazione dei run completi nello storico |
| `no_checkpoint` | disattiva il salvataggio dei risultati dei nodi per la ripresa |
| `cluster` | `slurm` o `htcondor`: i nodi di calcolo del run completo vengono sottomessi come job |
| `cluster_args` | opzioni di `sbatch` o righe del file di submit di HTCondor |
| `cluster_dir` | cartella dei job, condivisa con i nodi di calcolo |
| `max_memory` | memoria (MB) che i nodi con limite di memoria possono prenotare insieme (default: 90% della memoria della macchina) |
| `max_queued` | job del cluster in coda o in esecuzione contemporaneamente (default 1000) |
| `submit_rate` | sottomissioni al gestore di code al secondo (default 10) |
| `run_as` | utente di default dei programmi (`user`, vuoto: chi avvia PipeNode Studio) e metodi per sistema (`linux`, `macos`, `windows` con `method` e `flags`) |

### Variabili (vars)

Ogni variabile ha i campi `name` e `value` (sempre una stringa). I campi `min`, `max` e `step` la rendono numerica, con un cursore nel pannello. `secret: true` la rende segreta: il valore non viene scritto nel file ma nel portachiavi. `type` ne definisce il tipo (`string`, `int`, `float`, `bool`, `choice`, `file`, `dir`), `choices` elenca i valori ammessi per il tipo `choice`, `desc` ne contiene la descrizione e `required: true` la rende obbligatoria:

```
vars:
  - name: min_len
    type: int
    value: "50"
    min: 20
    max: 150
    desc: lunghezza minima delle letture
  - name: genoma
    type: file
    required: true
```

### Campi comuni dei nodi

| Campo | Significato |
| --- | --- |
| `id` | identificatore univoco, utilizzato negli archi e da `--until` |
| `type` | `input`, `command`, `script`, `condition`, `merge`, `logic`, `foreach`, `repeat`, `subpipeline`, `nfcore`, `galaxy`, `output` |
| `label` | etichetta visualizzata nel canvas |
| `pos` | posizione `[x, y]` nel canvas |
| `flags` | `effects`, `nondeterministic`, `full_input` |
| `env` | variabili d'ambiente del programma (`NOME: valore`) |
| `timeout` | durata massima in secondi del nodo, nell'anteprima e nel run completo (per Per ogni e Ripeti: di ciascun elemento o giro) |
| `retries`, `retry_codes`, `retry_factor` | tentativi aggiuntivi, codici di uscita che fanno ripetere, fattore di crescita di memoria e timeout (Comando, Script, Per ogni, Ripeti) |
| `frozen`, `frozen_file` | output congelato e file che lo contiene |
| `local` | con un cluster configurato, il nodo viene comunque eseguito sulla macchina locale |
| `run_as` | Esegui come: `user` (vuoto: quello del progetto; `root` = privilegi elevati) e `linux`, `macos`, `windows`, ciascuno con `method` e `flags` |
| `conda` | file `environment.yml` dell'ambiente del nodo (Comando, Script, Per ogni); il lockfile si trova nella stessa cartella |

### Campi per tipo

| Tipo | Campi |
| --- | --- |
| `input` | `source` (`file`, `text`, `command`, `stream`), `path`, `text`, `program` e `args` (sorgente comando), `limit_lines`, `limit_bytes`, `limit_seconds`, `ok_codes`, `crlf_to_lf` |
| `command` | `program`, `args`, `input` (`stdin`, `file`, `none`), `output` (`stdout`, `file`), `ok_codes`, `inputs`, `cpus`, `parallel`, `reduce`, `mem_limit` (MB), `host`, `ssh_command`, `container`, `runtime`, `container_network` |
| `script` | come `command`, con in più `lang` (`bash`, `sh`, `python`, `powershell`, `node`, `perl`, `ruby`), `interpreter`, `code` |
| `condition` | `test` (`regex`, `exitcode`, `lines`, `empty`, `command`), `pattern`, `op` (`==`, `!=`, `<`, `<=`, `>`, `>=`), `value`, `program` e `args` (test comando) |
| `merge` | `mode` (`first`, `concat`), `inputs` |
| `logic` | `logic_op` (`union`, `intersect`, `diff`, `xor`, `atleast`), `inputs`, `min_count`, `key` (`line`, `fields`, `regex`), `key_fields`, `key_sep`, `key_regex`, `ignore_case`, `trim`, `keep_dups` |
| `foreach` | `split` (`lines`, `blocks`, `files`, `samplesheet`, `groups`), `glob`, `body` (`command`, `script`, `pipeline`), `workers`, `batch` (elementi per job), `array` (job array sul cluster), oltre ai campi del corpo |
| `repeat` | `body` (`command`, `script`, `pipeline`) e i campi del corpo, `check` (`after`, `before`), `test` (`converged`, `regex`, `lines`, `empty`, `exitcode`, `command`), `pattern`, `op`, `value`, `test_program` e `test_args` (test comando), `negate`, `max_iter` (default 10), `max_fail`, `inputs` (ingressi costanti) |
| `subpipeline` | `pipeline` (percorso del file o `module:nome@vincolo`), `output_node`, `set_vars` |
| `nfcore` | `nf_pipeline` (`nf-core/<nome>`, `owner/repo`, URL o cartella), `nf_revision`, `nf_profile`, `nf_params` (`nome: valore`), `nf_offline`, `args` (opzioni di `nextflow run`), `cpus`, `mem_limit`, `env` |
| `galaxy` | `gx_workflow` (file `.ga` o `.gxwf.yml`), `gx_server` (default usegalaxy.it), `gx_engine` (`planemo` per l'esecuzione locale), `gx_inputs` (etichette degli ingressi dati, nell'ordine delle porte), `gx_params` (`etichetta: valore`), `gx_formats` (`etichetta: tipo di dato` al caricamento), `gx_history` |
| `output` | `path` |

Per argomenti lunghi o contenenti virgolette è preferibile la forma YAML a elenco (`args: ["-F", "\t", "$3 > 10"]`); il codice degli script si scrive come blocco `|`.

### Archi e porte

Un arco è una coppia `[nodo.porta, nodo.porta]`, dall'uscita all'ingresso. Le porte:

| Nodo | Ingressi | Uscite |
| --- | --- | --- |
| Input | nessuno | `out` |
| Comando, Script, Per ogni, Sotto-pipeline | `in`, `in2`… (secondo `inputs`) | `out`, `err` |
| nf-core | `in` (samplesheet, facoltativo) | `out` (elenco dei file dei risultati), `err` (log di Nextflow) |
| Galaxy | `in`, `in2`… (secondo `gx_inputs`) | `out` (elenco dei file delle uscite), `err` |
| Condizione | `in` | `true`, `false` |
| Unione, Porta logica | `in1`, `in2`… | `out` |
| Output | `in` | nessuna |

Un nodo con `input: none` non riceve dati su stdin, ma può comunque disporre di ingressi utilizzabili come file tramite `{in}`, `{in2}`…: in questo modo è possibile fornire più file a uno script (si vedano gli esempi avanzati).

## Esempi

Gli esempi sono incorporati nel programma e installati con ogni pacchetto, in due versioni di identica struttura: `it` (nomi e testi in italiano) ed `en` (in inglese). I risultati sono identici nelle due lingue.

**File → Apri esempio…** (disponibile anche nell'editor nel browser) presenta gli esempi suddivisi nei gruppi *Base*, *Avanzati* e *Bioinformatica*, con la descrizione di ciascuno. All'apertura, gli esempi vengono copiati, con i relativi dati e script, nella cartella `~/PipeNodeStudio/examples` dell'utente (o in quella indicata dalla variabile `PNS_EXAMPLES`), e la pipeline viene aperta da tale posizione: è possibile eseguirla, modificarla e salvarla senza alterare i file installati. I file già copiati non vengono sovrascritti, pertanto le modifiche vengono conservate; l'opzione **Ripristina gli originali** riporta i file alla versione distribuita con il programma.

| Sistema | Esempi installati |
| --- | --- |
| Linux (.deb, .rpm, Arch) | `/usr/share/doc/pipenode/examples` |
| Windows | `C:\Program Files\PipeNodeStudio\examples`, con il collegamento *Esempi di PipeNode Studio* nel menu Start |
| macOS | `/Library/PipeNodeStudio/examples` (o `~/Library/PipeNodeStudio/examples` in caso di installazione per il solo utente corrente) e all'interno dell'applicazione; nel `.dmg`, la cartella `Examples` |
| pacchetti portabili | la cartella `examples` accanto al programma |

Da riga di comando: `pipenode examples` elenca gli esempi, `pipenode examples install [--force]` li copia tutti in `~/PipeNodeStudio/examples`, `pipenode examples path NOME` li copia e restituisce il percorso dell'esempio indicato, ad esempio `pipenode gui $(pipenode examples path accessi-falliti)`.

### Esempi di base

| File | Contenuto |
| --- | --- |
| `it/accessi-falliti.pipe.yaml` | da un log SSH agli indirizzi IP con il maggior numero di accessi falliti; variabile `soglia` con cursore |
| `it/riepilogo-log.pipe.yaml` | *Per ogni* sui file `*.log` della cartella e riepilogo finale |
| `it/confronto-config.pipe.yaml` | `diff` con due ingressi da file |
| `it/estrai-ip.pipe.yaml` | estrazione di indirizzi tramite espressione regolare |

### Esempi avanzati

Gli esempi avanzati si trovano nella cartella `examples/advanced`, con i dati sintetici in `examples/advanced/data`. I risultati vengono scritti in `results/` accanto alla pipeline.

**Rapporto traffico web** (`traffico-web.pipe.yaml`). A partire da un log di nginx in formato combined:

- distribuzione dei codici di stato (script sh con `awk`, `sort`, `uniq`);
- errori 5xx con `grep -E` e una **Condizione** sul numero di righe (`lines > {var:max_5xx}`): sul ramo vero l'elenco degli URL più colpiti, sul ramo falso un messaggio; l'**Unione** *primo ramo attivo* seleziona il risultato;
- traffico in byte per indirizzo IP e richieste per ora (script Python con istogramma);
- un'**Unione** *concatena* a quattro ingressi compone il rapporto, scritto da un nodo Output.

Le variabili `max_5xx` e `top` dispongono di un cursore, che consente di osservare immediatamente l'effetto sul rapporto.

**Correlazione di sicurezza** (`correlazione-sicurezza.pipe.yaml`). Tre sorgenti: `auth.log`, la blocklist del firewall e una allowlist. Uno script conta gli accessi falliti per indirizzo IP (soglia `min_fail`); tre **porte logiche** con chiave di tipo *espressione regolare* `[0-9]+(\.[0-9]+){3}` (l'indirizzo IPv4, in qualsiasi posizione nella riga) calcolano:

- *da bloccare*: esclusione a tre ingressi, ovvero gli indirizzi con accessi falliti che non risultano né già bloccati né fidati;
- *già bloccati*: intersezione con la blocklist;
- *fidati con fallimenti*: intersezione con la allowlist, da verificare manualmente.

In presenza di indirizzi da bloccare, un nodo `awk` scrive le regole `nft` in `results/ban-rules.nft`; il rapporto riunisce le tre sezioni.

**Verifica dell'inventario** (`verifica-inventario.pipe.yaml`). Confronta l'inventario dei server (CSV) con l'elenco del sistema di monitoraggio. La chiave delle porte logiche è il campo 1 con separatore `,`, con le opzioni **Ignora maiuscole** e **Togli spazi**, poiché il sistema di monitoraggio riporta alcuni nomi in maiuscolo o con uno spazio iniziale. Uno script Python con quattro ingressi (`input: none`, argomenti `{in}`…`{in4}`) produce un riepilogo JSON: host monitorati, non monitorati, non presenti in inventario, non attivi.

**Decodifica ripetuta degli URL** (`decodifica-url.pipe.yaml`). Richieste HTTP con parametri codificati da uno a tre livelli di percent-encoding, una tecnica comune per eludere i filtri. Un nodo **Ripeti** decodifica un livello per giro (script Python con `urllib.parse.unquote`) fino alla convergenza; un filtro `grep` individua quindi path traversal, SQL injection e XSS, e un nodo `awk` li conta per tipo.

**Spazio sui dischi** (`spazio-dischi.pipe.yaml`). L'input è l'**output di un comando** (`df -P -k`), contrassegnato come *non deterministico*; un nodo `awk` con la variabile `threshold` individua i filesystem in esaurimento, e una Condizione *input vuoto* seleziona tra il messaggio di esito regolare e l'allarme.

### Eseguire gli esempi

Dall'interfaccia: **File → Apri esempio…**. Da riga di comando, nella cartella degli esempi (`cd ~/PipeNodeStudio/examples` dopo `pipenode examples install`):

```
pipenode run advanced/it/traffico-web.pipe.yaml --set max_5xx=100
pipenode run advanced/it/correlazione-sicurezza.pipe.yaml --until toban
pipenode export advanced/it/verifica-inventario.pipe.yaml -o inventario.sh
```

Lo script `examples/generate.py` rigenera le pipeline nelle due lingue e i dati sintetici (il generatore è deterministico e produce sempre gli stessi dati).

## Bioinformatica con micromamba e bioconda

PipeNode Studio non include strumenti bioinformatici, ma utilizza quelli installati. Il metodo più pratico per disporne, nelle versioni richieste e senza privilegi di amministratore, è un ambiente **conda** con i canali **conda-forge** e **bioconda**, gestito con **micromamba** (un unico eseguibile, con tempi di risoluzione ridotti). Gli esempi in `examples/bio` utilizzano tale ambiente tramite il campo **Ambiente conda** dei nodi (capitolo *Riproducibilità*).

### Preparare l'ambiente

1. Installare micromamba (Linux e macOS): `"${SHELL}" <(curl -L micro.mamba.pm/install.sh)`. Su Arch è disponibile anche nell'AUR (`micromamba-bin`); su Windows si utilizza l'installer PowerShell indicato nella documentazione di mamba. In alternativa è possibile utilizzare mamba o conda.
2. Non sono richieste ulteriori operazioni: alla prima esecuzione PipeNode Studio crea automaticamente l'ambiente degli esempi da `examples/bio/environment.yml`, con python 3.12, pandas, numpy, seqkit, samtools e bcftools. Il lockfile `environment.linux-64.lock` è già incluso: su Linux x86-64 l'ambiente contiene pertanto esattamente le versioni con cui gli esempi sono stati verificati.

Il file dell'ambiente:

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

### Usare un ambiente da un nodo

Non è necessario attivare l'ambiente prima di avviare PipeNode Studio. Ciascun nodo che utilizza uno strumento dell'ambiente ha come programma `seqkit`, `samtools`, `bcftools` o `python` e come **Ambiente conda** `../environment.yml`. Per utilizzare versioni diverse degli strumenti è sufficiente un secondo file `.yml`, indicato nel campo del nodo; **Aggiorna lockfile** porta l'ambiente alle versioni più recenti.

Soluzioni equivalenti: un nodo con programma `micromamba` e argomenti `run -n ambiente strumento…` per un ambiente creato manualmente, oppure il percorso diretto dell'eseguibile all'interno dell'ambiente. Per isolare completamente uno strumento è disponibile l'esecuzione **in un container**, ad esempio con un'immagine BioContainers (`quay.io/biocontainers/samtools:<versione>`), da fissare tramite digest.

Indicazioni operative:

- gli strumenti che elaborano l'intero insieme di dati (`seqkit stats`, `bcftools stats`) hanno il flag **Richiede input completo**: nell'anteprima il loro risultato è contrassegnato come *parziale*;
- per i programmi che richiedono file con nome (`samtools faidx`) si utilizzano l'ingresso **file {in}** e l'uscita **file {out}**;
- per gli strumenti multithread si utilizzano **Core del programma** e `{cpus}` (`samtools sort -@ {cpus}`, `seqkit -j {cpus}`);
- **Per ogni** sui file (`{dir}/../data/*.vcf`) applica lo stesso passo a tutti i campioni, elaborando più elementi in parallelo;
- gli script Python elementari vengono eseguiti con l'interprete python di sistema; quelli che utilizzano pandas o numpy dichiarano l'ambiente conda nel nodo, in modo da utilizzare l'interprete dell'ambiente.

### Controllo qualità FASTQ

`qc-fastq.pipe.yaml` elabora `reads.fastq` (3000 letture sintetiche, di cui il 12% di bassa qualità):

1. `seqkit stats -T -a` sulle letture grezze;
2. `seqkit seq -m {var:min_len} -Q {var:min_qual}` filtra per lunghezza minima e qualità media; le letture filtrate vengono scritte in `results/reads.filtered.fastq`;
3. le statistiche delle letture filtrate vengono concatenate a quelle grezze, e uno script Python calcola la percentuale di letture conservate;
4. una Condizione con test di tipo **comando** (`awk -v m={var:min_kept} 'NR == 1 { exit !($2 < m) }'`) confronta la percentuale con la soglia e seleziona l'avviso o la conferma;
5. `seqkit fx2tab -n -i -l -g` restituisce GC e lunghezza di ciascuna lettura, e un secondo script ne produce l'istogramma.

Il rapporto (`results/fastq-qc-report.txt`) riunisce esito, statistiche e distribuzione del GC. I cursori di `min_len` e `min_qual` consentono di osservare immediatamente il numero di letture scartate.

### Confronto delle varianti

`confronto-varianti.pipe.yaml` confronta i file VCF di due campioni:

1. `bcftools view -i 'QUAL>={var:min_qual} && INFO/DP>={var:min_dp}'` filtra ciascun campione;
2. `bcftools query -f '%CHROM:%POS:%REF:%ALT\t%QUAL\t%INFO/DP\n'` produce una tabella con la variante come primo campo;
3. tre **porte logiche** con chiave *campo 1, separatore tabulazione* individuano le varianti comuni (intersezione), quelle presenti solo in A e quelle presenti solo in B (esclusioni);
4. uno script con tre ingressi conta SNV e indel di ciascun insieme; un secondo script, con la tabella delle varianti comuni su stdin e il file GFF3 come `{in2}`, le assegna ai geni;
5. un **Per ogni** sui file `*.vcf` della cartella dei dati esegue `bcftools stats` su ciascuno; un nodo `awk` ne estrae le righe di riepilogo (`SN`).

### GC del genoma

`gc-genoma.pipe.yaml`:

1. `samtools faidx {in} --fai-idx {out}`: indice del FASTA, con ingresso e uscita su file; un nodo `awk` ne ricava la lunghezza dei contig;
2. `seqkit sliding -W {var:win} -s {var:step}` suddivide il genoma in finestre e `seqkit fx2tab -n -i -g` ne calcola il contenuto GC;
3. uno script Python calcola lo z-score del GC di ciascuna finestra e scrive in formato BED quelle che superano `{var:z}`; nei dati sintetici emergono la regione ricca di GC al centro di `chr1` e quella povera all'inizio del plasmide;
4. una Condizione *input vuoto* scrive `results/gc-outliers.bed` solo in presenza di regioni anomale.

### GC di fondo

`gc-fondo.pipe.yaml` stima il contenuto GC di fondo del genoma escludendo le regioni anomale con il *sigma clipping* iterativo:

1. `seqkit sliding` e `seqkit fx2tab` calcolano il GC di ciascuna finestra, che un nodo `awk` converte in formato BED; il nodo `seqkit sliding` ha due tentativi in caso di esaurimento della memoria (codice 137), con limite di memoria raddoppiato a ogni tentativo;
2. un nodo **Ripeti** con corpo `awk` calcola media e deviazione standard del GC sulle finestre rimaste e scarta quelle con |z| oltre `{var:k}`; la condizione *dati invariati* arresta il ciclo quando nessuna finestra viene più scartata;
3. un nodo `awk` riassume il GC di fondo (numero di finestre, media, deviazione standard), e una porta logica di esclusione ricava le finestre scartate, cioè le regioni con GC anomalo.

Rispetto alla soglia calcolata in un solo passaggio (esempio *GC del genoma*), la stima iterativa non è influenzata dalle regioni anomale stesse: nei dati sintetici il GC di fondo risulta prossimo al 42% impostato dal generatore.

### Controllo qualità per campione

`qc-campioni.pipe.yaml` descrive quattro campioni in un samplesheet (`samples.csv`, con le colonne `sample`, `condition`, `fastq` e una descrizione tra virgolette):

1. un **Per ogni** su samplesheet esegue uno script Python per ciascun campione, con `{item}` (il campione), `{col:condition}` e `{col:fastq}` come argomenti, e ne ricava numero di letture, lunghezza media, GC, qualità media e quota di letture sopra la soglia `{var:min_q}`;
2. un secondo **Per ogni**, per gruppi con chiave il secondo campo (la condizione), riassume i risultati di ciascuna condizione con `awk`;
3. le due tabelle, con l'intestazione aggiunta da `sed`, formano il rapporto.

Su un cluster, *Elementi per job* consente di eseguire più campioni in un solo job.

### Proteomica

`proteomica.pipe.yaml` parte da una tabella di PSM (peptide-spectrum match) di due campioni, comprensiva delle decoy, e dal file FASTA delle proteine:

1. filtro FDR con `awk`: q-value non superiore a `{var:fdr}`, con esclusione delle decoy (`DECOY_`);
2. proteine identificate in ciascun campione con almeno `{var:min_psm}` PSM, confrontate tramite le porte logiche (presenti in A e B, solo in A, solo in B) e riassunte da uno script;
3. quantificazione con pandas nell'ambiente conda (`scripts/protein_quant.py`): intensità sommate per proteina e campione e log2 del rapporto B/A; un nodo `awk` seleziona le proteine con variazione superiore a due volte;
4. copertura di sequenza: uno script legge il FASTA su stdin e i PSM come `{in2}`, mappa i peptidi sulle sequenze e conta i peptidi triptici teorici.

### Sviluppi successivi

- **Dati reali**: sostituire i file in `data/` oppure utilizzare `-i` per il primo Input; per i FASTQ compressi, un nodo `seqkit` legge direttamente i file `.gz`.
- **Cluster**: con il **Gestore di code** (capitolo *Esecuzione su cluster*) i nodi vengono sottomessi come job a Slurm o HTCondor direttamente da PipeNode Studio. L'ambiente viene creato sulla macchina di PipeNode Studio e i job lo utilizzano dallo stesso percorso: la variabile `PNS_CONDA_DIR` deve pertanto indicare una cartella del filesystem condiviso. In alternativa, l'export **Snakemake**, **HTCondor DAGMan**, **Nextflow** o **CWL** produce un passo per nodo che crea l'ambiente dal lockfile sulla macchina di esecuzione.
- **Galaxy**: su usegalaxy.it è preferibile utilizzare direttamente i tool seqkit, samtools e bcftools del server; su un server amministrato in proprio i nodi vengono tradotti in tool wrapper.
- **Pipeline e workflow esistenti**: un nodo **nf-core** (per esempio nf-core/rnaseq) o un nodo **Galaxy** con un workflow dell'Intergalactic Workflow Commission può sostituire una parte degli esempi, ricevendo il samplesheet o i file da un nodo a monte e passando l'elenco dei risultati ai nodi a valle.
- **Riproducibilità**: lockfile sotto controllo di versione, `pipenode lock` a ogni aggiornamento degli strumenti, ed export RO-Crate del run da allegare a una pubblicazione o da depositare su WorkflowHub o Zenodo.

## Scorciatoie da tastiera

| Tasti | Azione |
| --- | --- |
| Ctrl+S / Ctrl+O | Salva / Apri |
| Ctrl+Z, Ctrl+Maiusc+Z o Ctrl+Y | Annulla, Ripeti |
| Ctrl+X, Ctrl+C, Ctrl+V, Ctrl+D | Taglia, copia, incolla, duplica i nodi |
| Clic destro su un nodo o sullo sfondo | Menu contestuale |
| Ctrl+G, Ctrl+Maiusc+G | Raggruppa i nodi selezionati, separa il gruppo |
| Doppio clic sulla testata di un gruppo | Comprime o espande il gruppo |
| F4 | Mostra o nasconde l'ispettore |
| Ctrl+A | Seleziona tutti i nodi |
| Maiusc+clic, Maiusc+trascinamento | Aggiunge alla selezione, seleziona un'area |
| Canc | Elimina il nodo o l'arco selezionato |
| Ctrl+F | Cerca un nodo |
| Ctrl+R / Ctrl+. | Run completo / Stop |
| F1 | Manuale d'uso |
| Maiusc+F1 | Tutorial interattivo |
| Pagina giù / Pagina su | Seleziona il nodo successivo o precedente (da sinistra a destra) |
| Frecce | Spostano i nodi selezionati (nel browser, con Maiusc, di 50 px) |
| + / − / 0 | Ingrandisce, riduce, adatta il canvas |
| Esc | Annulla la selezione e l'evidenziazione del confronto |

Su macOS si utilizza Cmd al posto di Ctrl.

### Accessibilità

- **Dimensione dell'interfaccia** (90–150%) e **Alto contrasto**, nelle impostazioni della pipeline, sezione *Accessibilità*: le modifiche si applicano dal successivo avvio; il canvas dispone inoltre di un proprio zoom.
- **Collega a**, nell'ispettore di ogni nodo dotato di uscita, collega un'uscita a un ingresso libero di un altro nodo selezionato da un elenco: è così possibile costruire un'intera pipeline senza operazioni di trascinamento.
- Nell'editor nel browser i nodi sono raggiungibili con il tasto Tab e selezionabili con Invio o barra spaziatrice; per i lettori di schermo dispongono di un'etichetta con tipo, nome, stato e configurazione, e la barra di stato annuncia gli esiti dei run. Il browser applica le preferenze di sistema relative al contrasto elevato e alla riduzione del movimento.
- Lo stato dei nodi è sempre indicato anche in forma testuale (*ok*, *errore*, *in attesa*…), e non soltanto tramite il colore.

## Lingua

L'interfaccia adotta la lingua del sistema: italiano su un sistema in lingua italiana, inglese negli altri casi. La lingua si imposta nelle impostazioni della pipeline → **Lingua** (applicata dal successivo avvio), oppure tramite la variabile `PNS_LANG=it` o `PNS_LANG=en`. L'editor nel browser adotta la lingua del browser.

## Problemi frequenti

- **"programma non trovato"**: il programma non è presente nel PATH. Indicare il percorso completo, oppure eseguire una verifica con **Controlla**.
- **Un nodo è "parziale"**: il nodo richiede l'input completo e l'anteprima opera su un campione. Il run completo restituisce il risultato effettivo.
- **grep termina con errore in assenza di corrispondenze**: aggiungere il codice 1 ai codici accettati (`0, 1`); il pulsante **Accetta il codice 1** nell'anteprima applica automaticamente la correzione.
- **Dopo l'apertura di un file non viene eseguito alcun nodo**: la pipeline non è ancora stata autorizzata; attivare **Live**.
- **Un nodo SSH termina con codice 255**: la connessione non è riuscita. Verificare con `ssh -o BatchMode=yes host true` da un terminale; è richiesta l'autenticazione a chiave.
- **L'output risulta troncato**: nell'anteprima degli output di grandi dimensioni viene conservata solo la parte iniziale; il run completo conserva l'output integrale.
- **Su Linux la finestra non si apre**: mancano le librerie OpenGL, X11 o Wayland; si vedano le note Linux nel README.

## Licenza ed esclusione di responsabilità

PipeNode Studio è software libero, distribuito con la GNU Affero General Public License v3.0 o successiva (`AGPL-3.0-or-later`): può essere utilizzato, studiato, modificato e ridistribuito; le versioni modificate, anche quelle offerte agli utenti in rete, devono rendere disponibile il loro codice sorgente con la stessa licenza.

PipeNode Studio è fornito «così com'è», senza garanzie di alcun tipo, esplicite o implicite, comprese le garanzie di commerciabilità, di idoneità a uno scopo particolare e di non violazione di diritti di terzi (sezioni 15 e 16 della licenza). L'autore non risponde di danni diretti o indiretti, perdite di dati, interruzioni di servizio, risultati errati o altre conseguenze derivanti dall'uso del programma, delle pipeline, degli export e degli esempi.

Spetta all'utente verificare i risultati e autorizzare soltanto pipeline di provenienza affidabile, in particolare quelle ricevute da terzi o eseguite su host remoti, in container e su cluster, nel rispetto delle politiche dei sistemi utilizzati. I risultati delle analisi bioinformatiche ottenuti con PipeNode Studio non sono destinati alla diagnosi né a decisioni cliniche. Gli esempi utilizzano dati sintetici e hanno scopo esclusivamente illustrativo.
