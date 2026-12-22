//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// GraphView: canvas a nodi con pan, zoom, trascinamento e collegamento delle porte.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"
	"image/color"
	"math"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

const (
	nodeW = 220
	headH = 30
	sumH  = 22
	snipH = 22
	prowH = 22
)

type hitKind int

const (
	hitNone hitKind = iota
	hitBG
	hitHead
	hitBody
	hitOut
	hitIn
	hitEdge
	hitGroup       // testata o corpo di un gruppo
	hitGroupToggle // triangolo che comprime ed espande il gruppo
)

type hit struct {
	kind  hitKind
	node  string
	port  string
	edge  int
	group string
}

type GraphView struct {
	widget.BaseWidget
	a *App

	offX, offY, k float32

	down     hit
	dragged  bool
	conn     bool
	connFrom string
	connX1   float32
	connY1   float32
	connTo   fyne.Position // in coordinate schermo
	hotIn    string
	detached bool

	// selezione a riquadro (Maiusc + trascinamento sullo sfondo)
	band      bool
	bandA     fyne.Position
	bandB     fyne.Position
	shiftDown bool
}

func newGraph(a *App) *GraphView {
	g := &GraphView{a: a, k: 1, offX: 40, offY: 40}
	g.ExtendBaseWidget(g)
	return g
}

func (g *GraphView) CreateRenderer() fyne.WidgetRenderer {
	r := &graphRenderer{g: g, bg: canvas.NewRectangle(colBg)}
	r.rebuild()
	return r
}

// ------------------------------------------------------------------ geometria

func nodeHeight(n *engine.Node) float32 {
	rows := len(n.InPorts())
	if o := len(n.OutPorts()); o > rows {
		rows = o
	}
	if rows < 1 {
		rows = 1
	}
	return headH + sumH + snipH + float32(rows)*prowH + 6
}

// portPos restituisce la posizione della porta in coordinate del mondo.
func portPos(n *engine.Node, port string, in bool) (float32, float32) {
	list := n.OutPorts()
	if in {
		list = n.InPorts()
	}
	i := 0
	for j, p := range list {
		if p == port {
			i = j
		}
	}
	y := float32(n.Pos[1]) + headH + sumH + snipH + float32(i)*prowH + prowH/2 + 1.5
	x := float32(n.Pos[0]) + nodeW + 1
	if in {
		x = float32(n.Pos[0]) - 1
	}
	return x, y
}

func (g *GraphView) toScreen(x, y float32) fyne.Position {
	return fyne.NewPos(x*g.k+g.offX, y*g.k+g.offY)
}

func (g *GraphView) toWorld(p fyne.Position) (float32, float32) {
	return (p.X - g.offX) / g.k, (p.Y - g.offY) / g.k
}

// edgePoints campiona il percorso di un arco in coordinate del mondo.
func edgePoints(x1, y1, x2, y2 float32, src *engine.Node) [][2]float32 {
	if src != nil && x2 < x1 {
		top := float32(src.Pos[1])
		bottom := top + nodeHeight(src)
		my := bottom + 20
		if y2 < y1 {
			my = top - 20
		}
		a, b := x1+24, x2-24
		return roundedPolyline([][2]float32{{x1, y1}, {a, y1}, {a, my}, {b, my}, {b, y2}, {x2, y2}}, 10)
	}
	dx := float32(math.Max(40, math.Abs(float64(x2-x1))*0.5))
	const steps = 22
	pts := make([][2]float32, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float32(i) / steps
		u := 1 - t
		x := u*u*u*x1 + 3*u*u*t*(x1+dx) + 3*u*t*t*(x2-dx) + t*t*t*x2
		y := u*u*u*y1 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y2
		pts = append(pts, [2]float32{x, y})
	}
	return pts
}

func roundedPolyline(pts [][2]float32, r float32) [][2]float32 {
	out := [][2]float32{pts[0]}
	for i := 1; i < len(pts)-1; i++ {
		p, c, n := pts[i-1], pts[i], pts[i+1]
		l1 := hypot(c[0]-p[0], c[1]-p[1])
		l2 := hypot(n[0]-c[0], n[1]-c[1])
		k := minf(r, minf(l1/2, l2/2))
		if k == 0 {
			out = append(out, c)
			continue
		}
		a := [2]float32{c[0] - (c[0]-p[0])/l1*k, c[1] - (c[1]-p[1])/l1*k}
		b := [2]float32{c[0] + (n[0]-c[0])/l2*k, c[1] + (n[1]-c[1])/l2*k}
		for s := 0; s <= 4; s++ {
			t := float32(s) / 4
			u := 1 - t
			out = append(out, [2]float32{u*u*a[0] + 2*u*t*c[0] + t*t*b[0], u*u*a[1] + 2*u*t*c[1] + t*t*b[1]})
		}
	}
	return append(out, pts[len(pts)-1])
}

func hypot(x, y float32) float32 { return float32(math.Hypot(float64(x), float64(y))) }

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func distSeg(px, py, ax, ay, bx, by float32) float32 {
	dx, dy := bx-ax, by-ay
	l := dx*dx + dy*dy
	t := float32(0)
	if l > 0 {
		t = ((px-ax)*dx + (py-ay)*dy) / l
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	return hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// hitTest individua cosa si trova sotto il punto (coordinate schermo).
func (g *GraphView) hitTest(pos fyne.Position) hit {
	wx, wy := g.toWorld(pos)
	p := g.a.p
	portR := float32(9) / g.k
	if portR < 7 {
		portR = 7
	}
	if h := g.groupPortHit(wx, wy, portR); h.kind != hitNone {
		return h
	}
	for i := len(p.Nodes) - 1; i >= 0; i-- {
		n := p.Nodes[i]
		if g.a.hiddenIn(n.ID) != nil {
			continue
		}
		for _, port := range n.OutPorts() {
			x, y := portPos(n, port, false)
			if hypot(wx-x, wy-y) <= portR {
				return hit{kind: hitOut, node: n.ID, port: port}
			}
		}
		for _, port := range n.InPorts() {
			x, y := portPos(n, port, true)
			if hypot(wx-x, wy-y) <= portR {
				return hit{kind: hitIn, node: n.ID, port: port}
			}
		}
	}
	for i := len(p.Nodes) - 1; i >= 0; i-- {
		n := p.Nodes[i]
		if g.a.hiddenIn(n.ID) != nil {
			continue
		}
		x0, y0 := float32(n.Pos[0]), float32(n.Pos[1])
		if wx >= x0 && wx <= x0+nodeW && wy >= y0 && wy <= y0+nodeHeight(n) {
			if wy <= y0+headH {
				return hit{kind: hitHead, node: n.ID}
			}
			return hit{kind: hitBody, node: n.ID}
		}
	}
	if h := g.hitGroup(wx, wy); h.kind != hitNone {
		return h
	}
	tol := float32(6) / g.k
	for i, e := range p.Edges {
		pts, ok := g.edgeWorld(e)
		if !ok {
			continue
		}
		for j := 1; j < len(pts); j++ {
			if distSeg(wx, wy, pts[j-1][0], pts[j-1][1], pts[j][0], pts[j][1]) <= tol {
				return hit{kind: hitEdge, edge: i}
			}
		}
	}
	return hit{kind: hitBG}
}

func (g *GraphView) edgeWorld(e engine.Edge) ([][2]float32, bool) {
	fn, fp := splitRef(e.From)
	tn, tp := splitRef(e.To)
	a, b := g.a.p.NodeByID(fn), g.a.p.NodeByID(tn)
	if a == nil || b == nil || g.a.edgeHidden(e) {
		return nil, false
	}
	x1, y1 := g.a.portWorld(a, fp, false)
	x2, y2 := g.a.portWorld(b, tp, true)
	if g.a.hiddenIn(fn) != nil {
		a = nil // il percorso non aggira un nodo nascosto
	}
	return edgePoints(x1, y1, x2, y2, a), true
}

func splitRef(r string) (string, string) {
	i := strings.LastIndex(r, ".")
	if i < 0 {
		return r, ""
	}
	return r[:i], r[i+1:]
}

// ------------------------------------------------------------------ eventi

func (g *GraphView) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if c := g.a.win.Canvas(); c != nil {
		c.Focus(g)
	}
	g.dragged = false
	g.detached = false
	g.shiftDown = ev.Modifier&fyne.KeyModifierShift != 0
	g.down = g.hitTest(ev.Position)
	switch g.down.kind {
	case hitHead, hitBody:
		switch {
		case g.shiftDown:
			g.a.toggleSelect(g.down.node)
		case g.a.inSelection(g.down.node):
			// clic su un nodo già selezionato: si mantiene il gruppo (per spostarlo)
			if len(g.a.multi) == 0 && !g.a.isSelected(g.down.node) {
				g.a.selectNode(g.down.node)
			}
		default:
			g.a.selectNode(g.down.node)
		}
	case hitGroup, hitGroupToggle:
		gr := g.a.p.GroupByID(g.down.group)
		switch {
		case gr == nil:
		case g.shiftDown:
			for _, id := range gr.Nodes {
				g.a.toggleSelect(id)
			}
		case g.a.groupSelected(gr) || allIn(g.a, gr.Nodes):
			// già selezionato: si mantiene la selezione (per spostarla)
			if g.a.groupSelected(gr) {
				g.a.selGroup = gr.ID
				g.a.renderInspector()
			}
		default:
			g.a.selectGroup(gr.ID)
		}
	case hitEdge:
		g.a.selectEdge(g.down.edge)
	case hitBG:
		if g.shiftDown {
			g.band, g.bandA, g.bandB = true, ev.Position, ev.Position
		}
	}
}

func (g *GraphView) MouseUp(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if !g.dragged {
		g.band = false
	}
	if !g.dragged && g.down.kind == hitBG && !g.shiftDown {
		g.a.selectNone()
	}
	if !g.dragged && g.down.kind == hitGroupToggle && !g.shiftDown {
		if h := g.hitTest(ev.Position); h.kind == hitGroupToggle && h.group == g.down.group {
			g.a.toggleGroup(h.group)
		}
	}
}

func (g *GraphView) Dragged(ev *fyne.DragEvent) {
	first := !g.dragged
	g.dragged = true
	switch g.down.kind {
	case hitBG:
		if g.band {
			g.bandB = ev.Position
			g.Refresh()
			return
		}
		g.offX += ev.Dragged.DX
		g.offY += ev.Dragged.DY
		g.Refresh()
	case hitHead, hitGroup, hitGroupToggle:
		ids := []string{g.down.node}
		if g.down.kind != hitHead {
			ids = nil
			if gr := g.a.p.GroupByID(g.down.group); gr != nil {
				ids = gr.Nodes
				if allIn(g.a, gr.Nodes) {
					ids = g.a.selectedIDs()
				}
			}
		} else if g.a.inSelection(g.down.node) {
			ids = g.a.selectedIDs()
		}
		for _, id := range ids {
			if n := g.a.p.NodeByID(id); n != nil {
				n.Pos[0] += float64(ev.Dragged.DX / g.k)
				n.Pos[1] += float64(ev.Dragged.DY / g.k)
			}
		}
		g.Refresh()
	case hitOut:
		if first {
			n := g.a.p.NodeByID(g.down.node)
			g.conn = true
			g.connFrom = g.down.node + "." + g.down.port
			g.connX1, g.connY1 = g.a.portWorld(n, g.down.port, false)
		}
		g.connTo = ev.Position
		g.updateHot(ev.Position)
		g.Refresh()
	case hitIn:
		if first {
			// Trascinare da un ingresso collegato stacca l'arco per riagganciarlo altrove.
			ref := g.down.node + "." + g.down.port
			idx := -1
			for i, e := range g.a.p.Edges {
				if e.To == ref {
					idx = i
				}
			}
			if idx < 0 {
				g.down.kind = hitNone
				return
			}
			e := g.a.p.Edges[idx]
			g.a.p.Edges = append(g.a.p.Edges[:idx], g.a.p.Edges[idx+1:]...)
			fn, fp := splitRef(e.From)
			src := g.a.p.NodeByID(fn)
			g.conn, g.detached = true, true
			g.connFrom = e.From
			g.connX1, g.connY1 = g.a.portWorld(src, fp, false)
			g.a.markDirty()
			g.down.kind = hitOut
		}
		g.connTo = ev.Position
		g.updateHot(ev.Position)
		g.Refresh()
	}
}

func (g *GraphView) updateHot(pos fyne.Position) {
	h := g.hitTest(pos)
	g.hotIn = ""
	if h.kind == hitIn {
		g.hotIn = h.node + "." + h.port
	}
}

func (g *GraphView) DragEnd() {
	switch {
	case g.conn:
		g.conn = false
		target := g.hotIn
		g.hotIn = ""
		if target != "" {
			g.a.connect(g.connFrom, target)
		} else if g.detached {
			g.a.afterGraphChange()
		}
		g.Refresh()
	case g.band:
		g.band = false
		x0, y0 := g.toWorld(g.bandA)
		x1, y1 := g.toWorld(g.bandB)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		var ids []string
		for _, n := range g.a.p.Nodes {
			if g.a.hiddenIn(n.ID) != nil {
				continue
			}
			nx, ny := float32(n.Pos[0]), float32(n.Pos[1])
			if nx+nodeW >= x0 && nx <= x1 && ny+nodeHeight(n) >= y0 && ny <= y1 {
				ids = append(ids, n.ID)
			}
		}
		for _, gr := range g.a.p.Groups {
			if gx, gy, gw, gh, ok := g.a.groupRect(gr); ok && gr.Collapsed && gx+gw >= x0 && gx <= x1 && gy+gh >= y0 && gy <= y1 {
				ids = append(ids, gr.Nodes...)
			}
		}
		g.a.selGroup = ""
		g.a.selectMany(ids)
		g.Refresh()
	case (g.down.kind == hitHead || g.down.kind == hitGroup || g.down.kind == hitGroupToggle) && g.dragged:
		ids := append(g.a.selectedIDs(), g.down.node)
		if gr := g.a.p.GroupByID(g.down.group); gr != nil {
			ids = append(ids, gr.Nodes...)
		}
		for _, id := range ids {
			if n := g.a.p.NodeByID(id); n != nil {
				n.Pos[0] = math.Round(n.Pos[0])
				n.Pos[1] = math.Round(n.Pos[1])
			}
		}
		g.a.markDirty()
	}
	g.down = hit{}
}

func (g *GraphView) Scrolled(ev *fyne.ScrollEvent) {
	f := float32(math.Exp(float64(ev.Scrolled.DY) * 0.002))
	g.zoomAt(g.k*f, ev.Position)
}

func (g *GraphView) zoomAt(k float32, pos fyne.Position) {
	if k < 0.3 {
		k = 0.3
	}
	if k > 2 {
		k = 2
	}
	wx, wy := g.toWorld(pos)
	g.k = k
	g.offX = pos.X - wx*k
	g.offY = pos.Y - wy*k
	g.Refresh()
	g.a.updateZoomLabel()
}

func (g *GraphView) zoomCenter(f float32) {
	s := g.Size()
	g.zoomAt(g.k*f, fyne.NewPos(s.Width/2, s.Height/2))
}

func (g *GraphView) fit() {
	p := g.a.p
	s := g.Size()
	if len(p.Nodes) == 0 || s.Width < 10 {
		g.k, g.offX, g.offY = 1, 40, 40
		g.Refresh()
		return
	}
	x0, y0 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, n := range p.Nodes {
		nx, ny := float32(n.Pos[0]), float32(n.Pos[1])
		x0, y0 = minf(x0, nx), minf(y0, ny)
		if nx+nodeW > x1 {
			x1 = nx + nodeW
		}
		if ny+nodeHeight(n) > y1 {
			y1 = ny + nodeHeight(n)
		}
	}
	x0, y0, x1, y1 = x0-30, y0-30, x1+30, y1+30
	k := minf(s.Width/(x1-x0), s.Height/(y1-y0))
	k = minf(1.2, k)
	if k < 0.3 {
		k = 0.3
	}
	g.k = k
	g.offX = (s.Width-(x1-x0)*k)/2 - x0*k
	g.offY = (s.Height-(y1-y0)*k)/2 - y0*k
	g.Refresh()
	g.a.updateZoomLabel()
}

// Focusable: serve per ricevere Canc.
func (g *GraphView) FocusGained() {}
func (g *GraphView) FocusLost()   {}
func (g *GraphView) TypedRune(r rune) {
	switch r {
	case '+', '=':
		g.zoomCenter(1.2)
	case '-':
		g.zoomCenter(1 / 1.2)
	case '0':
		g.fit()
	}
}
func (g *GraphView) TypedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyDelete, fyne.KeyBackspace:
		g.a.deleteSelection()
	case fyne.KeyUp:
		g.a.moveSelection(0, -10)
	case fyne.KeyDown:
		g.a.moveSelection(0, 10)
	case fyne.KeyLeft:
		g.a.moveSelection(-10, 0)
	case fyne.KeyRight:
		g.a.moveSelection(10, 0)
	case fyne.KeyPageDown:
		g.a.cycleNode(1)
	case fyne.KeyPageUp:
		g.a.cycleNode(-1)
	case fyne.KeyEscape:
		if g.a.diffMarks != nil {
			g.a.diffMarks = nil
			g.Refresh()
		}
		g.a.selectNone()
	}
}

// ------------------------------------------------------------------ rendering

type graphRenderer struct {
	// mu serializza i ridisegni: con il driver di test fyne.Do esegue
	// subito, anche da goroutine diverse.
	mu   sync.Mutex
	g    *GraphView
	bg   *canvas.Rectangle
	objs []fyne.CanvasObject
	// icons riusa le immagini delle icone dei nodi tra un ridisegno e
	// l'altro: un oggetto nuovo a ogni ridisegno rifarebbe la texture.
	icons map[string]*canvas.Image
	seen  map[string]bool
}

// icon disegna l'icona del tipo di n nel riquadro (x, y) di lato size.
func (r *graphRenderer) icon(n *engine.Node, x, y, size float32) {
	g := r.g
	if size*g.k < 6 {
		return
	}
	if r.icons == nil {
		r.icons, r.seen = map[string]*canvas.Image{}, map[string]bool{}
	}
	res := nodeIcon(n.Type, colBg)
	img := r.icons[n.ID]
	if img == nil {
		img = canvas.NewImageFromResource(res)
		img.FillMode = canvas.ImageFillContain
		r.icons[n.ID] = img
	} else if img.Resource != res {
		img.Resource = res
		img.Refresh()
	}
	r.seen[n.ID] = true
	img.Move(g.toScreen(x, y))
	img.Resize(fyne.NewSize(size*g.k, size*g.k))
	r.add(img)
}

// pruneIcons scarta le icone dei nodi non più disegnati.
func (r *graphRenderer) pruneIcons() {
	for id := range r.icons {
		if !r.seen[id] {
			delete(r.icons, id)
		}
	}
	for id := range r.seen {
		delete(r.seen, id)
	}
}

func (r *graphRenderer) Layout(s fyne.Size) {
	r.bg.Resize(s)
	r.mu.Lock()
	r.rebuild()
	r.mu.Unlock()
}

func (r *graphRenderer) MinSize() fyne.Size           { return fyne.NewSize(200, 150) }
func (r *graphRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *graphRenderer) Destroy()                     {}
func (r *graphRenderer) Refresh() {
	r.mu.Lock()
	r.rebuild()
	r.mu.Unlock()
	canvas.Refresh(r.g)
}

func (r *graphRenderer) add(o fyne.CanvasObject) { r.objs = append(r.objs, o) }

func (r *graphRenderer) rect(x, y, w, h float32, fill, stroke color.Color, sw, rad float32) *canvas.Rectangle {
	g := r.g
	rc := canvas.NewRectangle(fill)
	rc.StrokeColor = stroke
	rc.StrokeWidth = sw * g.k
	rc.CornerRadius = rad * g.k
	rc.Move(g.toScreen(x, y))
	rc.Resize(fyne.NewSize(w*g.k, h*g.k))
	r.add(rc)
	return rc
}

func (r *graphRenderer) text(s string, x, y, size float32, col color.Color, style fyne.TextStyle, maxW float32, align fyne.TextAlign) {
	g := r.g
	ts := size * g.k
	if ts < 4 {
		return
	}
	s = fitText(s, ts, style, maxW*g.k)
	t := canvas.NewText(s, col)
	t.TextSize = ts
	t.TextStyle = style
	sz := measure(s, ts, style)
	pos := g.toScreen(x, y)
	if align == fyne.TextAlignTrailing {
		pos.X -= sz.Width
	}
	pos.Y -= sz.Height / 2
	t.Move(pos)
	t.Resize(sz)
	r.add(t)
}

// fitText tronca s con un'ellissi per stare in maxW punti.
type fitKey struct {
	s     string
	size  float32
	style fyne.TextStyle
	maxW  float32
}

// fitCache evita di rimisurare gli stessi testi a ogni ridisegno del canvas
// (durante pan, zoom e trascinamento i nodi non cambiano testo).
var (
	fitMu    sync.Mutex
	fitCache = map[fitKey]string{}
)

func fitText(s string, size float32, style fyne.TextStyle, maxW float32) string {
	k := fitKey{s, size, style, maxW}
	fitMu.Lock()
	defer fitMu.Unlock()
	if v, ok := fitCache[k]; ok {
		return v
	}
	if len(fitCache) > 20000 {
		fitCache = map[fitKey]string{}
	}
	v := fitTextNow(s, size, style, maxW)
	fitCache[k] = v
	return v
}

// measureCache memorizza le misure usate per posizionare i testi.
var measureCache = map[fitKey]fyne.Size{}

func measure(s string, size float32, style fyne.TextStyle) fyne.Size {
	k := fitKey{s: s, size: size, style: style}
	fitMu.Lock()
	defer fitMu.Unlock()
	if v, ok := measureCache[k]; ok {
		return v
	}
	if len(measureCache) > 20000 {
		measureCache = map[fitKey]fyne.Size{}
	}
	v := fyne.MeasureText(s, size, style)
	measureCache[k] = v
	return v
}

func fitTextNow(s string, size float32, style fyne.TextStyle, maxW float32) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\t", " "), "\n", " ")
	if maxW <= 0 || fyne.MeasureText(s, size, style).Width <= maxW {
		return s
	}
	rs := []rune(s)
	lo, hi := 0, len(rs)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fyne.MeasureText(string(rs[:mid])+"…", size, style).Width <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(rs[:lo]) + "…"
}

// polyline disegna una spezzata; i punti troppo vicini vengono accorpati e
// ogni segmento si sovrappone al successivo, così la linea resta continua.
func (r *graphRenderer) polyline(pts [][2]float32, col color.Color, w float32) {
	g := r.g
	if len(pts) < 2 {
		return
	}
	scr := make([]fyne.Position, 0, len(pts))
	scr = append(scr, g.toScreen(pts[0][0], pts[0][1]))
	for i := 1; i < len(pts); i++ {
		p := g.toScreen(pts[i][0], pts[i][1])
		last := scr[len(scr)-1]
		if i < len(pts)-1 && hypot(p.X-last.X, p.Y-last.Y) < 6 {
			continue
		}
		scr = append(scr, p)
	}
	// Accorpa i tratti allineati.
	merged := []fyne.Position{scr[0]}
	for i := 1; i < len(scr)-1; i++ {
		a, b, c := merged[len(merged)-1], scr[i], scr[i+1]
		cross := (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
		if cross < 0.5 && cross > -0.5 {
			continue
		}
		merged = append(merged, b)
	}
	merged = append(merged, scr[len(scr)-1])
	sw := w * g.k
	if sw < 1 {
		sw = 1
	}
	for i := 1; i < len(merged); i++ {
		a, b := merged[i-1], merged[i]
		l := hypot(b.X-a.X, b.Y-a.Y)
		if l == 0 {
			continue
		}
		ext := sw / 2
		ux, uy := (b.X-a.X)/l*ext, (b.Y-a.Y)/l*ext
		ln := canvas.NewLine(col)
		ln.StrokeWidth = sw
		ln.Position1 = fyne.NewPos(a.X-ux, a.Y-uy)
		ln.Position2 = fyne.NewPos(b.X+ux, b.Y+uy)
		r.add(ln)
	}
}

func (r *graphRenderer) circle(x, y, rad float32, fill, stroke color.Color) {
	g := r.g
	c := canvas.NewCircle(fill)
	c.StrokeColor = stroke
	c.StrokeWidth = 2 * g.k
	p := g.toScreen(x-rad, y-rad)
	c.Move(p)
	c.Resize(fyne.NewSize(2*rad*g.k, 2*rad*g.k))
	r.add(c)
}

func portLabel(p string) string {
	switch p {
	case "out":
		return "stdout"
	case "err":
		return "stderr"
	case "true":
		return i18n.T("common.true")
	case "false":
		return i18n.T("common.false")
	}
	return p
}

func (r *graphRenderer) rebuild() {
	g := r.g
	a := g.a
	r.objs = r.objs[:0]
	r.add(r.bg)
	defer r.pruneIcons()
	if a.p == nil {
		return
	}
	// Griglia leggera.
	step := 44 * g.k
	if step >= 14 {
		s := g.Size()
		for x := float32(math.Mod(float64(g.offX), float64(step))); x < s.Width; x += step {
			l := canvas.NewLine(colGrid)
			l.StrokeWidth = 1
			l.Position1 = fyne.NewPos(x, 0)
			l.Position2 = fyne.NewPos(x, s.Height)
			r.add(l)
		}
		for y := float32(math.Mod(float64(g.offY), float64(step))); y < s.Height; y += step {
			l := canvas.NewLine(colGrid)
			l.StrokeWidth = 1
			l.Position1 = fyne.NewPos(0, y)
			l.Position2 = fyne.NewPos(s.Width, y)
			r.add(l)
		}
	}

	// Cornici dei gruppi espansi.
	for _, gr := range a.p.Groups {
		if !gr.Collapsed {
			r.groupFrame(gr)
		}
	}

	// Archi.
	for i, e := range a.p.Edges {
		pts, ok := g.edgeWorld(e)
		if !ok {
			continue
		}
		fn, fp := splitRef(e.From)
		col := colEdge
		if res, ok := a.results[fn]; ok && res.Active[fp] {
			col = colEdgeOn
		}
		w := float32(2)
		if a.sel.kind == selEdge && a.sel.edge == i {
			col, w = colAccent, 3
		}
		r.polyline(pts, col, w)
	}
	if g.conn {
		tx, ty := g.toWorld(g.connTo)
		r.polyline(edgePoints(g.connX1, g.connY1, tx, ty, nil), colAccent, 2)
	}

	// Nodi.
	for _, n := range a.p.Nodes {
		if a.hiddenIn(n.ID) == nil {
			r.node(n)
		}
	}
	for _, gr := range a.p.Groups {
		if gr.Collapsed {
			r.groupBox(gr)
		}
	}
	if g.band {
		x0, y0 := minf(g.bandA.X, g.bandB.X), minf(g.bandA.Y, g.bandB.Y)
		bw, bh := g.bandA.X+g.bandB.X-2*x0, g.bandA.Y+g.bandB.Y-2*y0
		if bw < 0 {
			bw = -bw
		}
		if bh < 0 {
			bh = -bh
		}
		b := canvas.NewRectangle(rgba(0x4fd1c5, 0x18))
		b.StrokeColor, b.StrokeWidth = colAccent, 1
		b.Move(fyne.NewPos(x0, y0))
		b.Resize(fyne.NewSize(bw, bh))
		r.add(b)
	}
}

func (a *App) statusColor(st string) color.Color {
	switch st {
	case engine.StRunning:
		return colRun
	case engine.StOK:
		return colOKDim
	case engine.StError, engine.StBlocked:
		return colErr
	case engine.StWaiting:
		return colWarn
	}
	return colNodeBd
}

func (r *graphRenderer) node(n *engine.Node) {
	g := r.g
	a := g.a
	x, y := float32(n.Pos[0]), float32(n.Pos[1])
	h := nodeHeight(n)
	res, hasRes := a.results[n.ID]
	st := ""
	if hasRes {
		st = res.Status
	}
	tc := typeColors[n.Type]
	dim := st == engine.StSkipped
	textCol, mutedCol := color.Color(colText), color.Color(colMuted)
	if dim {
		textCol, mutedCol = colFaint, colFaint
	}
	border := a.statusColor(st)
	if n.Frozen {
		border = rgb(0x7fb2ff)
	}
	sel := a.inSelection(n.ID)
	if sel {
		r.rect(x-3, y-3, nodeW+6, h+6, color.Transparent, colAccent, 2, 11)
	}
	if kind := a.diffMarks[n.ID]; kind != "" {
		mc, label := diffColor(kind), i18n.T("gui.diff.mark."+kind)
		r.rect(x-6, y-6, nodeW+12, h+12, color.Transparent, mc, 2.5, 13)
		r.text(label, x, y-13, 10.5, mc, fyne.TextStyle{Bold: true}, nodeW, fyne.TextAlignLeading)
	}
	r.rect(x, y, nodeW, h, colPanel, border, 1.5, 9)
	// Testata.
	r.rect(x+1.5, y+1.5, 3, headH-3, tc, color.Transparent, 0, 1)
	r.rect(x+10, y+6, 18, 18, tc, color.Transparent, 0, 4)
	r.icon(n, x+11.5, y+7.5, 15)
	stText := ""
	stCol := color.Color(colMuted)
	if hasRes {
		stText = engine.StatusText(st)
		switch st {
		case engine.StOK:
			stCol = colOK
			if res.Cached {
				stText = "cache"
			}
			if res.Resumed {
				stText = i18n.T("gui.node.resumed")
			}
			if res.Partial {
				stText = i18n.T("gui.node.partial")
			}
		case engine.StError, engine.StBlocked:
			stCol = colErr
		case engine.StRunning:
			stCol = colRun
			if res.Queued {
				stText, stCol = i18n.T("gui.node.queued"), colWarn
			}
		case engine.StWaiting:
			stCol = colWarn
		}
	}
	if n.Frozen {
		stText, stCol = i18n.T("gui.node.frozen"), rgb(0x7fb2ff)
	}
	stW := float32(0)
	if stText != "" {
		stW = fyne.MeasureText(stText, 10, fyne.TextStyle{}).Width + 6
		r.text(stText, x+nodeW-9, y+15, 10, stCol, fyne.TextStyle{}, 80, fyne.TextAlignTrailing)
	}
	r.text(nodeTitle(n), x+34, y+15, 12.5, textCol, fyne.TextStyle{Bold: true}, nodeW-44-stW, fyne.TextAlignLeading)
	r.polyline([][2]float32{{x + 1, y + headH}, {x + nodeW - 1, y + headH}}, colBorder, 1)
	// Riassunto e output.
	mono := fyne.TextStyle{Monospace: true}
	sum := summary(n)
	if e := a.p.SwitchesUser(n); e != nil {
		sum = "[" + e.User + "] " + sum // gira come un altro utente
	}
	r.text(sum, x+9, y+headH+sumH/2, 10.5, mutedCol, mono, nodeW-18, fyne.TextAlignLeading)
	r.rect(x+1, y+headH+sumH, nodeW-2, snipH, colInput, color.Transparent, 0, 0)
	snipCol := textCol
	if a.stale[n.ID] {
		snipCol = colFaint
	}
	r.text(a.snippet(n), x+9, y+headH+sumH+snipH/2, 10.5, snipCol, mono, nodeW-18, fyne.TextAlignLeading)
	// Porte.
	base := y + headH + sumH + snipH
	small := fyne.TextStyle{}
	for i, p := range n.InPorts() {
		py := base + float32(i)*prowH + prowH/2 + 1.5
		connected := false
		for _, e := range a.p.Edges {
			if e.To == n.ID+"."+p {
				connected = true
			}
		}
		fill, stroke := color.Color(colPanel2), color.Color(rgba(0x566070, 0x99))
		if connected {
			fill, stroke = colPortOn, colEdgeOn
		}
		if g.hotIn == n.ID+"."+p {
			fill, stroke = colAccent, colAccent
		}
		r.circle(x-1, py, 6, fill, stroke)
		r.text(portLabel(p), x+12, py, 10.5, mutedCol, small, 90, fyne.TextAlignLeading)
	}
	for i, p := range n.OutPorts() {
		py := base + float32(i)*prowH + prowH/2 + 1.5
		fill, stroke := color.Color(colPanel2), color.Color(rgba(0x566070, 0x99))
		if hasRes && res.Active[p] {
			fill, stroke = colPortOn, colEdgeOn
		}
		r.circle(x+nodeW+1, py, 6, fill, stroke)
		r.text(portLabel(p), x+nodeW-12, py, 10.5, mutedCol, small, 90, fyne.TextAlignTrailing)
	}
}

func measureHalf(s string, size float32, st fyne.TextStyle) float32 {
	return fyne.MeasureText(s, size, st).Width / 2
}

// diffColor è il colore dell'evidenziazione di un nodo nel confronto.
func diffColor(kind string) color.Color {
	switch kind {
	case engine.DiffAdded:
		return colOK
	case engine.DiffMoved:
		return rgb(0x7fb2ff)
	}
	return colWarn
}

// allIn: tutti i nodi indicati sono selezionati.
func allIn(a *App, ids []string) bool {
	for _, id := range ids {
		if !a.inSelection(id) {
			return false
		}
	}
	return len(ids) > 0
}

// DoubleTapped: il doppio clic sulla testata di un gruppo lo comprime o lo espande.
func (g *GraphView) DoubleTapped(ev *fyne.PointEvent) {
	if h := g.hitTest(ev.Position); h.kind == hitGroup {
		wx, wy := g.toWorld(ev.Position)
		if x, y, w, _, ok := g.a.groupRect(g.a.p.GroupByID(h.group)); ok && wx >= x && wx <= x+w && wy <= y+headH {
			g.a.toggleGroup(h.group)
		}
	}
}
