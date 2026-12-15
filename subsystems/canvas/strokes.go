package canvas

import "ofam.dev/o-mmd/subsystems/values"

const (
	northBit = 1 << iota
	eastBit
	southBit
	westBit
)

type stroke struct {
	mask   int
	glyphs linkGlyphs
}

func (s stroke) join(mask int, glyphs linkGlyphs) stroke {
	return stroke{mask: s.mask | mask, glyphs: glyphs}
}

func (s stroke) glyph(defs glyphCatalog) string {
	switch s.mask {
	case northBit, southBit, northBit | southBit:
		return s.glyphs.vertical()
	case eastBit, westBit, eastBit | westBit:
		return s.glyphs.horizontal()
	default:
		return defs.junction(s.mask)
	}
}

type strokeGrid struct {
	view    values.Rect
	strokes map[values.Point]stroke
}

func newStrokeGrid(view values.Rect) strokeGrid {
	return strokeGrid{view: view, strokes: make(map[values.Point]stroke)}
}

func (g strokeGrid) route(points []values.Point, glyphs linkGlyphs) {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if a.Y == b.Y {
			g.horizontal(a, b, glyphs)
		} else {
			g.vertical(a, b, glyphs)
		}
	}
}

func (g strokeGrid) horizontal(a, b values.Point, glyphs linkGlyphs) {
	o, size := g.view.Origin(), g.view.Size()
	if a.Y < o.Y || a.Y >= o.Y+size.Height {
		return
	}
	lo, hi := min(a.X, b.X), max(a.X, b.X)
	for x := max(lo, o.X); x <= min(hi, o.X+size.Width-1); x++ {
		at := values.Point{X: x, Y: a.Y}
		g.strokes[at] = g.strokes[at].join(strokeMask(x, lo, hi, westBit, eastBit), glyphs)
	}
}

func (g strokeGrid) vertical(a, b values.Point, glyphs linkGlyphs) {
	o, size := g.view.Origin(), g.view.Size()
	if a.X < o.X || a.X >= o.X+size.Width {
		return
	}
	lo, hi := min(a.Y, b.Y), max(a.Y, b.Y)
	for y := max(lo, o.Y); y <= min(hi, o.Y+size.Height-1); y++ {
		at := values.Point{X: a.X, Y: y}
		g.strokes[at] = g.strokes[at].join(strokeMask(y, lo, hi, northBit, southBit), glyphs)
	}
}

func strokeMask(n, lo, hi, before, after int) int {
	mask := 0
	if n > lo {
		mask |= before
	}
	if n < hi {
		mask |= after
	}
	return mask
}

func (g strokeGrid) paint(s *surface, defs glyphCatalog, style string) {
	o, size := g.view.Origin(), g.view.Size()
	for y := o.Y; y < o.Y+size.Height; y++ {
		for x := o.X; x < o.X+size.Width; x++ {
			at := values.Point{X: x, Y: y}
			if c, ok := g.strokes[at]; ok {
				s.text(at, c.glyph(defs), style)
			}
		}
	}
}

func (s *surface) links(routes []Route, defs glyphCatalog, style string, dir values.Direction) {
	grid := newStrokeGrid(s.view)
	for _, route := range routes {
		grid.route(route.Points(), defs.link(route.Glyph()))
	}
	grid.paint(s, defs, style)
	for _, route := range routes {
		s.arrows(route.Points(), defs.link(route.Glyph()), route.Arrows(), style, dir)
	}
}

func (s *surface) arrows(points []values.Point, glyph linkGlyphs, placement, style string, dir values.Direction) {
	if len(points) == 0 {
		return
	}
	drawStart, drawEnd := placement == "start" || placement == "both", placement == "end" || placement == "both"
	if placement == "" {
		drawStart, drawEnd = glyph.bidirectional(), !glyph.openEnded()
	}
	last := len(points) - 1
	if drawEnd {
		end, previous := points[last], points[max(0, last-1)]
		s.text(end, glyph.arrow(pointDirection(previous, end, dir)), style)
	}
	if drawStart {
		start, next := points[0], points[min(1, last)]
		s.text(start, glyph.arrow(pointDirection(next, start, reverse(dir))), style)
	}
}

func pointDirection(from, to values.Point, fallback values.Direction) values.Direction {
	switch {
	case to.X > from.X:
		return right
	case to.X < from.X:
		return left
	case to.Y > from.Y:
		return down
	case to.Y < from.Y:
		return up
	default:
		return fallback
	}
}
