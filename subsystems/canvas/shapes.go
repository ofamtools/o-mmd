package canvas

import "ofam.dev/o-mmd/subsystems/values"

type placedShape struct {
	box   values.Box
	label string
	style string
	extra values.Definition
}

func newShape(ref values.Ref, bounds values.Rect, title, style string, details values.Definition) placedShape {
	return placedShape{box: values.NewBox(ref, bounds), label: title, style: style, extra: details}
}

func (s placedShape) geometry() values.Box     { return s.box }
func (s placedShape) bounds() values.Rect      { return s.box.Rect() }
func (s placedShape) ref() values.Ref          { return s.box.Ref() }
func (s placedShape) title() string            { return s.label }
func (s placedShape) glyph() string            { return s.style }
func (s placedShape) detail(key string) string { return stringProp(s.extra, key) }

func (s placedShape) moved(bounds values.Rect) placedShape {
	s.box = values.NewBox(s.ref(), bounds)
	return s
}

func (s placedShape) itemLines(text values.TextMetrics) []string {
	width := max(2, s.bounds().Size().Width-4)
	lines := wrappedLines(text, s.label, width)
	if badge := s.detail("badge"); badge != "" {
		lines = append(lines, wrappedLines(text, badge, width)...)
	}
	return lines
}

func (s placedShape) titleBounds(text values.TextMetrics) values.Rect {
	origin := s.bounds().Origin()
	return values.NewRect(add(origin, values.Point{X: 2, Y: 1}), textSize(text, s.title()))
}

func translateShapes(shapes []placedShape, delta values.Point) []placedShape {
	out := make([]placedShape, 0, len(shapes))
	for _, s := range shapes {
		out = append(out, s.moved(translated(s.bounds(), delta)))
	}
	return out
}
