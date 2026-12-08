package canvas

import (
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

const resetSGR = "\x1b[0m"

type cell struct {
	text  string
	style string
	width int
}

func newCell(text, style string, width int) cell {
	return cell{text: text, style: style, width: width}
}

func (c cell) ansi() (string, string) {
	if c.width == 0 {
		return " ", c.style
	}
	return c.text, c.style
}

func (c cell) start(index int) int { return index + min(0, c.width) }
func (c cell) span() int           { return max(1, c.width) }
func (c cell) continuation() bool  { return c.width < 0 }

type surface struct {
	view       values.Rect
	rows       [][]cell
	metrics    values.TextMetrics
	background string
}

func newSurface(view values.Rect, metrics values.TextMetrics, background, base string) *surface {
	size := view.Size()
	rows := make([][]cell, size.Height)
	for i := range rows {
		rows[i] = make([]cell, size.Width)
		for j := range rows[i] {
			rows[i][j] = newCell("", background+base, 0)
		}
	}
	return &surface{view: view, rows: rows, metrics: metrics, background: background}
}

func (s *surface) lines() []string {
	lines := make([]string, len(s.rows))
	for y, row := range s.rows {
		lines[y] = renderRow(row)
	}
	return lines
}

func renderRow(row []cell) string {
	var b strings.Builder
	var style string
	for _, c := range row {
		if c.continuation() {
			continue
		}
		text, next := c.ansi()
		if next != style {
			if style != "" {
				b.WriteString(resetSGR)
			}
			b.WriteString(next)
			style = next
		}
		b.WriteString(text)
	}
	if style != "" {
		b.WriteString(resetSGR)
	}
	return b.String()
}

func (s *surface) text(at values.Point, text, style string) {
	o, size := s.view.Origin(), s.view.Size()
	x, y := at.X-o.X, at.Y-o.Y
	if y < 0 || y >= size.Height || x >= size.Width || text == "" {
		return
	}
	// Wrapping into single-cell runs gives whole graphemes, including any
	// wider than one cell. This also keeps clusters intact when panning.
	row := s.rows[y]
	for _, grapheme := range s.metrics.Wrap(text, 1) {
		w := s.metrics.Width(grapheme)
		if w > 0 {
			blitGrapheme(row, x, grapheme, w, s.background+style)
			x += w
		}
	}
}

func blitGrapheme(row []cell, x int, g string, width int, style string) {
	lo, hi := max(0, x), min(len(row), x+width)
	if lo >= hi {
		return
	}
	for i := lo; i < hi; i++ {
		eraseGrapheme(row, i)
	}
	if lo != x || hi != x+width {
		return
	}
	row[x] = newCell(g, style, width)
	for i := x + 1; i < hi; i++ {
		row[i] = newCell("", "", x-i)
	}
}

func eraseGrapheme(row []cell, index int) {
	start := row[index].start(index)
	end := start + row[start].span()
	for i := start; i < end; i++ {
		row[i] = cell{}
	}
}

func (s *surface) textLines(at values.Point, lines []string, style string) {
	for i, line := range lines {
		s.text(add(at, values.Point{Y: i}), line, style)
	}
}

func (s *surface) repeat(at values.Point, width int, glyph, style string) {
	o, size := s.view.Origin(), s.view.Size()
	y, x := at.Y-o.Y, at.X-o.X
	if y < 0 || y >= size.Height || glyph == "" {
		return
	}
	step := s.metrics.Width(glyph)
	if step <= 0 {
		return
	}
	first := max(0, -x/step)
	row := s.rows[y]
	for pos := x + first*step; pos < size.Width && pos+step <= x+width; pos += step {
		blitGrapheme(row, pos, glyph, step, s.background+style)
	}
}

func (s *surface) border(bounds values.Rect, glyphs values.Definition, style string) {
	o, size := bounds.Origin(), bounds.Size()
	bottom := o.Y + size.Height - 1
	right := o.X + size.Width - 1
	s.repeat(values.Point{X: o.X + 1, Y: o.Y}, size.Width-2, glyphProp(glyphs, "t"), style)
	s.repeat(values.Point{X: o.X + 1, Y: bottom}, size.Width-2, glyphProp(glyphs, "b"), style)
	top, end := s.visibleRows(o.Y+1, bottom)
	leftGlyph, rightGlyph := glyphProp(glyphs, "l"), glyphProp(glyphs, "r")
	for y := top; y < end; y++ {
		s.text(values.Point{X: o.X, Y: y}, leftGlyph, style)
		s.text(values.Point{X: right, Y: y}, rightGlyph, style)
	}
	s.text(o, glyphProp(glyphs, "tl"), style)
	s.text(values.Point{X: right, Y: o.Y}, glyphProp(glyphs, "tr"), style)
	s.text(values.Point{X: o.X, Y: bottom}, glyphProp(glyphs, "bl"), style)
	s.text(values.Point{X: right, Y: bottom}, glyphProp(glyphs, "br"), style)
}

func (s *surface) visibleRows(top, end int) (int, int) {
	y := s.view.Origin().Y
	return max(top, y), min(end, y+s.view.Size().Height)
}

func (s *surface) box(shape placedShape, glyphs values.Definition, border, fill string) {
	bounds := shape.bounds()
	o, size := bounds.Origin(), bounds.Size()
	top, end := s.visibleRows(o.Y, o.Y+size.Height)
	for y := top; y < end; y++ {
		s.repeat(values.Point{X: o.X, Y: y}, size.Width, " ", fill)
	}
	s.border(bounds, glyphs, border)
	for i, line := range shape.itemLines(s.metrics) {
		x := o.X + (size.Width-s.metrics.Width(line))/2
		s.text(values.Point{X: x, Y: o.Y + 1 + i}, line, fill)
	}
}

func (s *surface) port(shape placedShape, glyph linkGlyphs, dir values.Direction, border, fill string) {
	bounds := shape.bounds()
	o, size := bounds.Origin(), bounds.Size()
	peer := plainLines(shape.title())
	s.textLines(add(o, values.Point{X: 1}), peer, fill)
	y := o.Y + len(peer)
	x := bounds.Center().X
	if horizontal(dir) {
		s.repeat(values.Point{X: o.X, Y: y}, size.Width, glyph.horizontal(), border)
		x = o.X
		if dir == right {
			x += size.Width - 1
		}
	}
	s.text(values.Point{X: x, Y: y}, glyph.arrow(dir), border)
	s.textLines(values.Point{X: o.X + 1, Y: y + 1}, plainLines(shape.detail("detail")), fill)
}
