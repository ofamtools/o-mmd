package canvas

import "math"

// Bounds returns the scene extent, whose origin is always (0,0).
func (s Scene) Bounds() Rect { return s.bounds }

// Direction returns the normalized layout direction.
func (s Scene) Direction() string {
	if s.direction == "" {
		return "TD"
	}
	return s.direction
}

// Boxes returns an independent copy in input order.
func (s Scene) Boxes() []Box { return append([]Box(nil), s.boxes...) }

// Box finds an item by its stable identifier.
func (s Scene) Box(id string) (Box, bool) {
	i, ok := s.boxIndex[id]
	if !ok {
		return Box{}, false
	}
	return s.boxes[i], true
}

// Routes returns independently owned polylines in input order.
func (s Scene) Routes() []Route {
	out := append([]Route(nil), s.routes...)
	for i := range out {
		out[i].Points = append([]Point(nil), out[i].Points...)
	}
	return out
}

// Route finds a link and returns an independently owned polyline.
func (s Scene) Route(id string) (Route, bool) {
	i, ok := s.routeIdx[id]
	if !ok {
		return Route{}, false
	}
	r := s.routes[i]
	r.Points = append([]Point(nil), r.Points...)
	return r, true
}

// Clusters returns independent cluster membership lists.
func (s Scene) Clusters() []ClusterBox {
	out := append([]ClusterBox(nil), s.clusters...)
	for i := range out {
		out[i].Cluster.ItemIDs = append([]string(nil), out[i].Cluster.ItemIDs...)
	}
	return out
}

// Ports returns the boundary stub geometry in input order.
func (s Scene) Ports() []PortBox { return append([]PortBox(nil), s.ports...) }

// FirstID is the first input item, or empty for an empty scene.
func (s Scene) FirstID() string {
	if len(s.boxes) == 0 {
		return ""
	}
	return s.boxes[0].Item.ID
}

// Neighbor selects a box in the requested half-plane. Perpendicular distance
// costs more than forward progress, favoring a nearby aligned row or column.
func (s Scene) Neighbor(fromID string, dir NavDir) (string, bool) {
	from, ok := s.Box(fromID)
	if !ok {
		return "", false
	}
	best, score := "", math.Inf(1)
	a := from.Rect.Center()
	for _, b := range s.boxes {
		if b.Item.ID == fromID {
			continue
		}
		p := b.Rect.Center()
		dx, dy := p.X-a.X, p.Y-a.Y
		var forward, sideways int
		switch dir {
		case NavLeft:
			forward, sideways = -dx, abs(dy)
		case NavRight:
			forward, sideways = dx, abs(dy)
		case NavUp:
			forward, sideways = -dy, abs(dx)
		case NavDown:
			forward, sideways = dy, abs(dx)
		default:
			return "", false
		}
		if forward <= 0 {
			continue
		}
		distance := float64(forward) + 2*float64(sideways) + float64(sideways)*float64(sideways)/float64(forward)
		if distance < score {
			best, score = b.Item.ID, distance
		}
	}
	return best, best != ""
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func inside(p Point, r Rect) bool { return p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H }
func intersects(a, b Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
func union(a, b Rect) Rect {
	if a.W == 0 || a.H == 0 {
		return b
	}
	if b.W == 0 || b.H == 0 {
		return a
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return Rect{x, y, max(a.X+a.W, b.X+b.W) - x, max(a.Y+a.H, b.Y+b.H) - y}
}
