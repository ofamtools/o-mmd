package canvas

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Route owns an orthogonal polyline and its optional label.
type Route struct {
	points []values.Point
	label  values.Point
	glyph  string
	arrows string
	ref    values.Ref
	text   string
}

func newRoute(points []values.Point, style, arrows string, details values.Definition) Route {
	return Route{points: points, glyph: style, arrows: arrows, ref: details.Ref(), text: stringProp(details, "label")}
}

func (r Route) Points() []values.Point { return slices.Clone(r.points) }
func (r Route) Label() values.Point    { return r.label }
func (r Route) Glyph() string          { return r.glyph }
func (r Route) Arrows() string         { return r.arrows }
func (r Route) Ref() values.Ref        { return r.ref }
func (r Route) Text() string           { return r.text }

func (r Route) hasPoints() bool { return len(r.points) > 0 }
func (r Route) hasLabel() bool  { return r.text != "" && r.hasPoints() }

func (r Route) ends() []values.Point {
	if len(r.points) == 0 {
		return nil
	}
	return []values.Point{r.points[0], r.points[len(r.points)-1]}
}

func (r Route) anchor(at values.Point) Route {
	r.label = at
	return r
}

func (r Route) bounds(text values.TextMetrics) values.Rect {
	var bounds values.Rect
	for _, point := range r.points {
		bounds = union(bounds, cellRect(point))
	}
	if r.hasLabel() {
		bounds = union(bounds, values.NewRect(r.label, textSize(text, r.text)))
	}
	return bounds
}

func (r Route) moved(delta values.Point) Route {
	r.points = slices.Clone(r.points)
	for i, point := range r.points {
		r.points[i] = add(point, delta)
	}
	r.label = add(r.label, delta)
	return r
}

func translateRoutes(routes []Route, delta values.Point) []Route {
	out := make([]Route, 0, len(routes))
	for _, route := range routes {
		out = append(out, route.moved(delta))
	}
	return out
}
