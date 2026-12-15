package canvas

import (
	"math"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Scene is an immutable spatial snapshot. Navigation considers graph items;
// cluster frames and boundary annotations remain addressable as geometry.
type Scene struct {
	direction    values.Direction
	bounds       values.Rect
	shapes       []placedShape
	itemCount    int
	clusterCount int
	routes       []Route
	positions    map[values.Ref]int
	definitions  values.Definitions
	text         values.TextMetrics
}

func newScene(dir values.Direction, items, clusters, ports []placedShape, defs values.Definitions, text values.TextMetrics) Scene {
	s := Scene{
		direction: dir, shapes: slices.Concat(items, clusters, ports), itemCount: len(items),
		clusterCount: len(clusters), definitions: defs, text: text,
	}
	return s.indexed()
}

func (s Scene) Bounds() values.Rect         { return s.bounds }
func (s Scene) Direction() values.Direction { return direction(s.direction) }

func (s Scene) Boxes() []values.Box {
	boxes := make([]values.Box, 0, len(s.shapes))
	for _, shape := range s.shapes {
		boxes = append(boxes, shape.geometry())
	}
	return boxes
}

func (s Scene) indexed() Scene {
	s.positions = make(map[values.Ref]int, len(s.shapes))
	for i, shape := range s.shapes {
		if id := shape.ref(); id != (values.Ref{}) {
			s.positions[id] = i
		}
	}
	return s
}

func (s Scene) Box(ref values.Ref) (values.Box, bool) {
	if i, ok := s.positions[ref]; ok {
		return s.shapes[i].geometry(), true
	}
	return values.Box{}, false
}

func (s Scene) Routes() []Route { return slices.Clone(s.routes) }

func (s Scene) Route(ref values.Ref) (Route, bool) {
	for _, route := range s.routes {
		if ref != (values.Ref{}) && route.Ref() == ref {
			return route, true
		}
	}
	return Route{}, false
}

// RouteBounds includes the cells occupied by both the polyline and its label.
func (s Scene) RouteBounds(ref values.Ref) (values.Rect, bool) {
	if route, ok := s.Route(ref); ok && route.hasPoints() {
		return route.bounds(s.textMetrics()), true
	}
	return values.Rect{}, false
}

func (s Scene) FirstID() (values.Ref, bool) {
	if s.itemCount == 0 {
		return values.Ref{}, false
	}
	return s.shapes[0].ref(), true
}

func (s Scene) Neighbor(from values.Ref, dir values.Direction) (values.Ref, bool) {
	bounds, ok := s.RouteBounds(from)
	if box, boxed := s.Box(from); boxed {
		bounds, ok = box.Rect(), true
	}
	if !ok {
		return values.Ref{}, false
	}
	var best values.Ref
	score := math.Inf(1)
	center := bounds.Center()
	for _, candidate := range s.itemShapes() {
		distance := neighborScore(center, candidate.bounds().Center(), dir)
		if distance < score {
			best, score = candidate.ref(), distance
		}
	}
	return best, !math.IsInf(score, 1)
}

func neighborScore(a, b values.Point, dir values.Direction) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	var forward, sideways int
	switch dir {
	case "left", left:
		forward, sideways = -dx, abs(dy)
	case "right", right:
		forward, sideways = dx, abs(dy)
	case "up", up:
		forward, sideways = -dy, abs(dx)
	case "down", down:
		forward, sideways = dy, abs(dx)
	}
	if forward <= 0 {
		return math.Inf(1)
	}
	f, s := float64(forward), float64(sideways)
	return f + 2*s + s*s/f
}

func (s Scene) itemShapes() []placedShape {
	return s.shapes[:s.itemCount]
}

func (s Scene) clusterShapes() []placedShape {
	return s.shapes[s.itemCount : s.itemCount+s.clusterCount]
}

func (s Scene) portShapes() []placedShape {
	return s.shapes[s.itemCount+s.clusterCount:]
}

func (s Scene) glyphDefinitions() values.Definitions { return s.definitions }
func (s Scene) textMetrics() values.TextMetrics      { return metricsOrDefault(s.text) }

func (s Scene) normalized(routes []Route, padding values.Point) Scene {
	bounds := s.contentBounds(routes)
	origin, size := bounds.Origin(), bounds.Size()
	delta := values.Point{X: padding.X - origin.X, Y: padding.Y - origin.Y}
	s.shapes = translateShapes(s.shapes, delta)
	s.routes = translateRoutes(routes, delta)
	s.bounds = rect(0, 0, size.Width+2*padding.X, size.Height+2*padding.Y)
	return s
}

func (s Scene) contentBounds(routes []Route) values.Rect {
	bounds := extent(s.shapes)
	for _, route := range routes {
		bounds = union(bounds, route.bounds(s.textMetrics()))
	}
	return bounds
}
