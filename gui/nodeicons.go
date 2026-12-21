//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Icone dei tipi di nodo: disegni vettoriali a tratto (24×24) colorati per
// tipo nella palette e nei menu, scuri sul riquadro colorato nel canvas.
package gui

import (
	"fmt"
	"image/color"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
)

// nodeIconBody sono i disegni; "C" è il colore del tratto.
var nodeIconBody = map[string]string{
	// Documento con freccia entrante: dati che entrano nella pipeline.
	"input": `<path d="M13 4h5a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-5"/><path d="M3 12h11"/><path d="M10 8l4 4-4 4"/>`,
	// Terminale con prompt.
	"command": `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3"/><path d="M12.5 15H17"/>`,
	// Parentesi angolari del codice sorgente.
	"script": `<path d="M8 7l-5 5 5 5"/><path d="M16 7l5 5-5 5"/><path d="M13.5 4l-3 16"/>`,
	// Rombo di decisione con due uscite.
	"condition": `<path d="M12 4l6 6-6 6-6-6z"/><path d="M6 10H3v9"/><path d="M18 10h3v9"/><path d="M1 17l2 2 2-2"/><path d="M19 17l2 2 2-2"/>`,
	// Due flussi che confluiscono in uno.
	"merge": `<path d="M6 3v3c0 4 6 4 6 8v7"/><path d="M18 3v3c0 4-6 4-6 8"/><path d="M8.5 17.5L12 21l3.5-3.5"/>`,
	// Diagramma di Venn: intersezione, unione, differenza.
	"logic": `<circle cx="9" cy="12" r="6"/><circle cx="15" cy="12" r="6"/>`,
	// Freccia verso il vassoio: scrittura su file.
	"output": `<path d="M12 3v12"/><path d="M7 10l5 5 5-5"/><path d="M4 16v4h16v-4"/>`,
	// Elenco di elementi elaborati uno per uno.
	"foreach": `<path d="M10 6h10"/><path d="M10 12h10"/><path d="M10 18h10"/><circle cx="5" cy="6" r="1.6" fill="C" stroke="none"/><circle cx="5" cy="12" r="1.6" fill="C" stroke="none"/><circle cx="5" cy="18" r="1.6" fill="C" stroke="none"/>`,
	// Freccia circolare: ripetizione fino alla condizione.
	"repeat": `<path d="M20 12a8 8 0 1 1-2.35-5.65"/><path d="M20 3.5v4h-4"/>`,
	// Workflow Galaxy: spirale stilizzata (galassia) in un riquadro.
	"galaxy": `<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M12 12c0-1.5 1.5-2.5 3-2 2 .7 2.4 3.6.6 5.3-2.2 2-6 1.6-7.6-1.1-1.8-3 .1-7 3.6-7.7 2.2-.4 4.3.4 5.6 1.9"/><circle cx="12" cy="12" r=".9"/>`,
	// Pipeline esterna: tre processi in fila dentro un riquadro tratteggiato.
	"nfcore": `<rect x="2.5" y="5" width="19" height="14" rx="3" stroke-dasharray="3 2"/><circle cx="7" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="17" cy="12" r="1.8"/><path d="M8.8 12h1.4"/><path d="M13.8 12h1.4"/>`,
	// Riquadro che contiene un piccolo grafo.
	"subpipeline": `<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="2"/><circle cx="15.5" cy="15.5" r="2"/><path d="M10.5 8.5H13a2.5 2.5 0 0 1 2.5 2.5v2.5"/>`,
}

func hexColor(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// nodeIconSVG è l'SVG completo dell'icona di typ con il tratto in col.
func nodeIconSVG(typ string, col color.Color) []byte {
	body, ok := nodeIconBody[typ]
	if !ok {
		body = `<circle cx="12" cy="12" r="3" fill="C"/>`
	}
	h := hexColor(col)
	s := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="` + h +
		`" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`
	// fill="C" segna le parti piene.
	return []byte(strings.ReplaceAll(s, `fill="C"`, `fill="`+h+`"`))
}

var (
	nodeIconMu    sync.Mutex
	nodeIconCache = map[string]fyne.Resource{}
)

// nodeIcon è l'icona di typ nel colore col (risorse condivise: il nome
// distingue tipo e colore, così Fyne ne riusa la rasterizzazione).
func nodeIcon(typ string, col color.Color) fyne.Resource {
	name := "node-" + typ + "-" + hexColor(col)[1:] + ".svg"
	nodeIconMu.Lock()
	defer nodeIconMu.Unlock()
	if r, ok := nodeIconCache[name]; ok {
		return r
	}
	r := fyne.NewStaticResource(name, nodeIconSVG(typ, col))
	nodeIconCache[name] = r
	return r
}

// typeIconRes è l'icona colorata del tipo (palette, menu, ispettore).
func typeIconRes(typ string) fyne.Resource {
	c, ok := typeColors[typ]
	if !ok {
		return nodeIcon(typ, colMuted)
	}
	return nodeIcon(typ, c)
}
