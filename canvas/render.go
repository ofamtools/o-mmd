package canvas

import (
	"fmt"
	"strconv"
	"strings"

	"ofam.dev/ochazuke/buffer"
	"ofam.dev/ochazuke/ui"
)

type surface struct {
	cells      *buffer.Buffer
	view       Rect
	background string
}

// Render paints one clipped terminal frame. Nonpositive dimensions use the
// remaining scene extent; explicit positive dimensions are padded exactly.
func (s Scene) Render(opts RenderOptions) Frame {
	w, h := opts.Width, opts.Height
	if w <= 0 {
		w = max(0, s.bounds.W-opts.ViewportX)
	}
	if h <= 0 {
		h = max(0, s.bounds.H-opts.ViewportY)
	}
	v := Rect{opts.ViewportX, opts.ViewportY, w, h}
	p := surface{cells: buffer.New(w, h), view: v, background: toneSGR(ui.ToneStyle{Bg: opts.Theme.Tone("canvas").Bg})}
	base := toneSGR(opts.Theme.Tone("canvas"))
	if base != "" {
		for y := v.Y; y < v.Y+h; y++ {
			p.text(v.X, y, strings.Repeat(" ", w), base)
		}
	}
	clusterTone := toneSGR(firstTone(opts.Theme, ui.ToneStyle{Dim: true}, "canvas.cluster", "muted"))
	for _, c := range s.clusters {
		p.border(c.Rect, frameStyle("rounded"), clusterTone)
		p.lines(c.Rect.X+2, c.Rect.Y+1, strings.Split(plainText(c.Cluster.Label), "\n"), clusterTone)
	}
	edgeTone := toneSGR(firstTone(opts.Theme, ui.ToneStyle{}, "canvas.edge", "muted"))
	p.links(s.routes, edgeTone, s.Direction())
	for _, r := range s.routes {
		if r.HasLabel {
			p.lines(r.LabelPos.X, r.LabelPos.Y, strings.Split(plainText(r.Link.Label), "\n"), edgeTone)
		}
	}
	if opts.ShowPorts {
		style := toneSGR(firstTone(opts.Theme, ui.ToneStyle{Dim: true}, "canvas.port", "muted"))
		for _, port := range s.ports {
			p.port(port, s.Direction(), style)
		}
	}
	for _, box := range s.boxes {
		style := firstTone(opts.Theme, ui.ToneStyle{}, box.Item.Accent, "text")
		if box.Item.ID == opts.ConnectFromID && opts.ConnectFromID != "" {
			style = firstTone(opts.Theme, ui.ToneStyle{Bold: true}, "accent")
		}
		if box.Item.ID == opts.SelectedID && opts.SelectedID != "" {
			style = opts.Theme.Tone("selected")
			if style == (ui.ToneStyle{}) {
				style = opts.Theme.Tone("focus.fg")
				bg := opts.Theme.Tone("focus.bg")
				style.Bg = bg.Bg
				if style.Bg == "" {
					style.Bg = bg.Fg
				}
				if style == (ui.ToneStyle{}) {
					style = ui.ToneStyle{Reverse: true, Bold: true}
				}
			}
		}
		p.box(box, opts.ShowBadges, toneSGR(style))
	}
	lines := make([]string, h)
	if w > 0 && h > 0 {
		lines = strings.Split(p.cells.String(), "\n")
	}
	return Frame{Lines: lines, Bounds: s.bounds, Viewport: v}
}

func (p surface) text(x, y int, text, style string) {
	if y < p.view.Y || y >= p.view.Y+p.view.H || text == "" {
		return
	}
	width := lineWidth(text)
	if x+width <= p.view.X || x >= p.view.X+p.view.W {
		return
	}
	row := buffer.New(width, 1)
	if style != "" || p.background != "" {
		text = p.background + style + text + "\x1b[0m"
	}
	row.SetLine(0, text)
	p.cells.Blit(row, struct{ X, Y, W, H int }{x - p.view.X, y - p.view.Y, width, 1})
}
func (p surface) lines(x, y int, lines []string, style string) {
	for i, line := range lines {
		p.text(x, y+i, line, style)
	}
}
func (p surface) horizontal(x, y, width int, glyph, style string) {
	left, right := max(x, p.view.X), min(x+width, p.view.X+p.view.W)
	if right > left {
		p.text(left, y, strings.Repeat(glyph, right-left), style)
	}
}
func (p surface) border(r Rect, f frameGlyphs, style string) {
	p.horizontal(r.X+1, r.Y, r.W-2, f.T, style)
	p.horizontal(r.X+1, r.Y+r.H-1, r.W-2, f.B, style)
	for y := max(r.Y+1, p.view.Y); y < min(r.Y+r.H-1, p.view.Y+p.view.H); y++ {
		p.text(r.X, y, f.L, style)
		p.text(r.X+r.W-1, y, f.R, style)
	}
	p.text(r.X, r.Y, f.TL, style)
	p.text(r.X+r.W-1, r.Y, f.TR, style)
	p.text(r.X, r.Y+r.H-1, f.BL, style)
	p.text(r.X+r.W-1, r.Y+r.H-1, f.BR, style)
}
func (p surface) box(box Box, badges bool, style string) {
	r := box.Rect
	for y := max(r.Y, p.view.Y); y < min(r.Y+r.H, p.view.Y+p.view.H); y++ {
		p.horizontal(r.X, y, r.W, " ", style)
	}
	name := box.Item.Frame
	if box.Item.Nested {
		name = "double"
	}
	p.border(r, frameStyle(name), style)
	for i, line := range itemLines(box.Item, r.W-4, badges) {
		p.text(r.X+(r.W-lineWidth(line))/2, r.Y+1+i, line, style)
	}
}

func (p surface) port(port PortBox, dir, style string) {
	r := port.Rect
	peer := strings.Split(plainText(port.Port.PeerLabel), "\n")
	edge := strings.Split(plainText(port.Port.EdgeLabel), "\n")
	p.lines(r.X+1, r.Y, peer, style)
	y := r.Y + len(peer)
	f := linkStyle("solid")
	if dir == "LR" || dir == "RL" {
		p.horizontal(r.X, y, r.W, f.H, style)
		if dir == "LR" {
			p.text(r.X+r.W-1, y, f.Right, style)
		} else {
			p.text(r.X, y, f.Left, style)
		}
	} else {
		arrow := f.Down
		if dir == "BT" {
			arrow = f.Up
		}
		p.text(r.Center().X, y, arrow, style)
	}
	p.lines(r.X+1, y+1, edge, style)
}

type stroke struct {
	mask   int
	glyphs linkGlyphs
}

func (p surface) links(routes []Route, style, dir string) {
	strokes := map[Point]stroke{}
	for _, r := range routes {
		f := linkStyle(r.Link.Style)
		for i := 1; i < len(r.Points); i++ {
			a, b := r.Points[i-1], r.Points[i]
			if a.Y == b.Y {
				for x := max(min(a.X, b.X), p.view.X); x <= min(max(a.X, b.X), p.view.X+p.view.W-1); x++ {
					q := Point{x, a.Y}
					if !inside(q, p.view) {
						continue
					}
					c := strokes[q]
					c.glyphs = f
					if x > min(a.X, b.X) {
						c.mask |= 8
					}
					if x < max(a.X, b.X) {
						c.mask |= 2
					}
					strokes[q] = c
				}
			} else {
				for y := max(min(a.Y, b.Y), p.view.Y); y <= min(max(a.Y, b.Y), p.view.Y+p.view.H-1); y++ {
					q := Point{a.X, y}
					if !inside(q, p.view) {
						continue
					}
					c := strokes[q]
					c.glyphs = f
					if y > min(a.Y, b.Y) {
						c.mask |= 1
					}
					if y < max(a.Y, b.Y) {
						c.mask |= 4
					}
					strokes[q] = c
				}
			}
		}
	}
	// Grid iteration makes paint order deterministic even though lookup is sparse.
	for y := p.view.Y; y < p.view.Y+p.view.H; y++ {
		for x := p.view.X; x < p.view.X+p.view.W; x++ {
			q := Point{x, y}
			c, ok := strokes[q]
			if !ok {
				continue
			}
			glyph := glyphs.Junctions[c.mask]
			if c.mask == 1 || c.mask == 4 || c.mask == 5 {
				glyph = c.glyphs.V
			}
			if c.mask == 2 || c.mask == 8 || c.mask == 10 {
				glyph = c.glyphs.H
			}
			p.text(x, y, glyph, style)
		}
	}
	for _, r := range routes {
		if len(r.Points) == 0 {
			continue
		}
		f := linkStyle(r.Link.Style)
		if f.Open {
			continue
		}
		end := r.Points[len(r.Points)-1]
		previous := end
		if len(r.Points) > 1 {
			previous = r.Points[len(r.Points)-2]
		}
		p.text(end.X, end.Y, arrowGlyph(previous, end, dir, f), style)
		if f.Bi {
			start, next := r.Points[0], r.Points[0]
			if len(r.Points) > 1 {
				next = r.Points[1]
			}
			p.text(start.X, start.Y, arrowGlyph(next, start, reverseDirection(dir), f), style)
		}
	}
}
func arrowGlyph(from, to Point, dir string, f linkGlyphs) string {
	if to.X > from.X {
		return f.Right
	}
	if to.X < from.X {
		return f.Left
	}
	if to.Y > from.Y {
		return f.Down
	}
	if to.Y < from.Y {
		return f.Up
	}
	switch dir {
	case "LR":
		return f.Right
	case "RL":
		return f.Left
	case "BT":
		return f.Up
	default:
		return f.Down
	}
}
func firstTone(theme ui.Theme, fallback ui.ToneStyle, names ...string) ui.ToneStyle {
	for _, name := range names {
		if tone := theme.Tone(name); tone != (ui.ToneStyle{}) {
			return tone
		}
	}
	return fallback
}
func toneSGR(t ui.ToneStyle) string {
	var codes []string
	for _, flag := range []struct {
		set  bool
		code string
	}{{t.Bold, "1"}, {t.Dim, "2"}, {t.Italic, "3"}, {t.Underline, "4"}, {t.Reverse, "7"}, {t.Strikethrough, "9"}} {
		if flag.set {
			codes = append(codes, flag.code)
		}
	}
	for _, c := range []struct{ color, prefix string }{{t.Fg, "38"}, {t.Bg, "48"}} {
		if len(c.color) == 7 && c.color[0] == '#' {
			if rgb, err := strconv.ParseUint(c.color[1:], 16, 24); err == nil {
				codes = append(codes, fmt.Sprintf("%s;2;%d;%d;%d", c.prefix, rgb>>16, (rgb>>8)&255, rgb&255))
			}
		} else if index, err := strconv.Atoi(c.color); err == nil && index >= 0 && index <= 255 {
			codes = append(codes, c.prefix+";5;"+strconv.Itoa(index))
		}
	}
	if len(codes) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(codes, ";") + "m"
}
