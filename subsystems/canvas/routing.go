package canvas

import (
	"cmp"
	"slices"
	"sort"

	"ofam.dev/o-mmd/subsystems/values"
)

// Routing synthesizes orthogonal paths over one placed scene.
type Routing struct{ scene Scene }

func NewRouting(scene Scene) Routing { return Routing{scene: scene} }

func (r Routing) Routes(links []values.Link) []Route { return r.routes(links, nil) }

func (r Routing) routes(links []values.Link, labels []values.Definition) []Route {
	obstacles := r.obstacles()
	var routes []Route
	for i, link := range links {
		if route, ok := r.route(link, definitionAt(labels, i), obstacles); ok {
			routes = append(routes, route)
		}
	}
	placeRouteLabels(routes, obstacles, r.scene.textMetrics())
	return routes
}

func (r Routing) obstacles() []values.Rect {
	var obstacles []values.Rect
	for _, shapes := range [][]placedShape{r.scene.itemShapes(), r.scene.portShapes()} {
		for _, shape := range shapes {
			obstacles = append(obstacles, shape.bounds())
		}
	}
	for _, shape := range r.scene.clusterShapes() {
		title := shape.titleBounds(r.scene.textMetrics())
		if title.Size().Width > 0 {
			obstacles = append(obstacles, title)
		}
	}
	return obstacles
}

func (r Routing) route(link values.Link, label values.Definition, obstacles []values.Rect) (Route, bool) {
	from, to := link.Endpoints()
	a, hasA := r.scene.Box(from)
	b, hasB := r.scene.Box(to)
	if !hasA || !hasB {
		return Route{}, false
	}
	routing := link.Routing()
	points := routeBetween(a.Rect(), b.Rect(), r.scene.Direction(), obstacles, from == to, routing)
	return newRoute(points, link.Style(), routing.Arrows(), label), true
}

func placeRouteLabels(routes []Route, obstacles []values.Rect, text values.TextMetrics) {
	occupied := slices.Clone(obstacles)
	for _, route := range routes {
		for _, point := range route.ends() {
			occupied = append(occupied, cellRect(point))
		}
	}
	for i, route := range routes {
		if !route.hasLabel() {
			continue
		}
		size := textSize(text, route.Text())
		anchor := labelPosition(route.Points(), size, occupied)
		routes[i] = route.anchor(anchor)
		occupied = append(occupied, values.NewRect(anchor, size))
	}
}

// Endpoints sit immediately outside the box so their arrows remain visible.
func borderPort(r values.Rect, side, offset int) values.Point {
	c, o, s := r.Center(), r.Origin(), r.Size()
	c.X += min(s.Width-1-s.Width/2, max(-s.Width/2, offset))
	c.Y += min(s.Height-1-s.Height/2, max(-s.Height/2, offset))
	switch side {
	case 0:
		return values.Point{X: c.X, Y: o.Y - 1}
	case 1:
		return values.Point{X: o.X + s.Width, Y: c.Y}
	case 2:
		return values.Point{X: c.X, Y: o.Y + s.Height}
	default:
		return values.Point{X: o.X - 1, Y: c.Y}
	}
}

func sideIndex(dir values.Direction) int {
	switch dir {
	case up:
		return 0
	case right:
		return 1
	case left:
		return 3
	default:
		return 2
	}
}

func preferredSide(side string, fallback int) (int, bool) {
	switch side {
	case "top":
		return 0, true
	case "right":
		return 1, true
	case "bottom":
		return 2, true
	case "left":
		return 3, true
	default:
		return fallback, false
	}
}

func routeBetween(a, b values.Rect, dir values.Direction, obstacles []values.Rect, self bool, route values.LinkRouting) []values.Point {
	out := sideIndex(dir)
	in := (out + 2) % 4
	if self {
		in = (out + 1) % 4
	}
	out, forceOut := preferredSide(route.FromSide(), out)
	in, forceIn := preferredSide(route.ToSide(), in)
	// Spend the fewest explicit attachment overrides possible. Among equal
	// choices, retain the existing flow-facing traversal order.
	for changes := 0; changes <= 2; changes++ {
		for turnA := 0; turnA < 4; turnA++ {
			for turnB := 0; turnB < 4; turnB++ {
				if sideChanges(turnA, forceOut, turnB, forceIn) != changes {
					continue
				}
				start, end := (out+turnA)%4, (in+turnB)%4
				if path := routeThrough(a, b, start, end, obstacles, self, route); len(path) > 0 {
					return path
				}
			}
		}
	}
	return nil
}

func sideChanges(from int, explicitFrom bool, to int, explicitTo bool) int {
	var changes int
	if explicitFrom && from != 0 {
		changes++
	}
	if explicitTo && to != 0 {
		changes++
	}
	return changes
}

func routeThrough(a, b values.Rect, out, in int, obstacles []values.Rect, self bool, route values.LinkRouting) []values.Point {
	start, end := borderPort(a, out, route.FromOffset()), borderPort(b, in, route.ToOffset())
	if self && start == end {
		return nil
	}
	startStep, endStep := outward(start, out), outward(end, in)
	if !clearSegment(start, startStep, obstacles) || !clearSegment(end, endStep, obstacles) {
		return nil
	}
	blocked := append(slices.Clone(obstacles), cellRect(start), cellRect(end))
	path := orthogonalPath(startStep, endStep, blocked)
	if len(path) == 0 {
		return nil
	}
	path = offsetBend(path, route.BendOffset(), blocked)
	return simplifyPath(append(append([]values.Point{start}, path...), end))
}

// Offset the longest available straight run and join it back with two short
// elbows. Endpoint departure/arrival and the existing obstacle rules still
// apply to the shifted route.
func offsetBend(path []values.Point, offset int, obstacles []values.Rect) []values.Point {
	if offset == 0 || len(path) < 2 {
		return path
	}
	var result []values.Point
	longest := 0
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		length := abs(a.X-b.X) + abs(a.Y-b.Y)
		if length <= longest {
			continue
		}
		delta := values.Point{X: offset}
		if a.Y == b.Y {
			delta = values.Point{Y: offset}
		}
		// Leave endpoints of adjoining segments intact, and retain at least
		// one cell of shifted travel even in narrow gaps.
		margin := length / 4
		innerA := a
		innerB := b
		if a.Y == b.Y {
			innerA.X += margin * cmp.Compare(b.X, a.X)
			innerB.X -= margin * cmp.Compare(b.X, a.X)
		} else {
			innerA.Y += margin * cmp.Compare(b.Y, a.Y)
			innerB.Y -= margin * cmp.Compare(b.Y, a.Y)
		}
		shiftedA, shiftedB := add(innerA, delta), add(innerB, delta)
		if clearSegment(innerA, shiftedA, obstacles) && clearSegment(shiftedA, shiftedB, obstacles) &&
			clearSegment(shiftedB, innerB, obstacles) {
			longest = length
			result = slices.Concat(path[:i], []values.Point{innerA, shiftedA, shiftedB, innerB}, path[i:])
		}
	}
	if result == nil {
		return path
	}
	return result
}

func outward(p values.Point, side int) values.Point {
	switch side {
	case 0:
		p.Y--
	case 1:
		p.X++
	case 2:
		p.Y++
	case 3:
		p.X--
	}
	return p
}

func clearSegment(a, b values.Point, obstacles []values.Rect) bool {
	r := rect(min(a.X, b.X), min(a.Y, b.Y), abs(a.X-b.X)+1, abs(a.Y-b.Y)+1)
	return clearRect(r, obstacles)
}

func clearRect(r values.Rect, obstacles []values.Rect) bool {
	for _, obstacle := range obstacles {
		if intersects(r, obstacle) {
			return false
		}
	}
	return true
}

func simplifyPath(path []values.Point) []values.Point {
	var out []values.Point
	for _, p := range path {
		if len(out) > 0 && out[len(out)-1] == p {
			continue
		}
		if len(out) > 1 && collinear(out[len(out)-2], out[len(out)-1], p) {
			out[len(out)-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

func collinear(a, b, c values.Point) bool {
	return (a.X == b.X && b.X == c.X && min(a.Y, c.Y) <= b.Y && b.Y <= max(a.Y, c.Y)) ||
		(a.Y == b.Y && b.Y == c.Y && min(a.X, c.X) <= b.X && b.X <= max(a.X, c.X))
}

func labelPosition(points []values.Point, size values.Size, occupied []values.Rect) values.Point {
	candidates := segmentCenters(points, size)
	var bounds values.Rect
	for _, r := range occupied {
		bounds = union(bounds, r)
	}
	extent := bounds.Size()
	limit := max(extent.Width, extent.Height) + size.Width + size.Height + 2
	for distance := 0; distance <= limit; distance++ {
		for _, center := range candidates {
			if at, ok := labelAnchor(center, distance, size, occupied); ok {
				return at
			}
		}
	}
	return add(bounds.Origin(), values.Point{Y: extent.Height + 1})
}

type segmentCenter struct {
	center values.Point
	length int
}

func segmentCenters(points []values.Point, size values.Size) []values.Point {
	if len(points) == 1 {
		return points
	}
	candidates := make([]segmentCenter, 0, len(points)-1)
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		p := values.Point{X: (a.X+b.X)/2 - size.Width/2, Y: (a.Y+b.Y)/2 - size.Height/2}
		candidates = append(candidates, newSegmentCenter(p, abs(a.X-b.X)+abs(a.Y-b.Y)))
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].longerThan(candidates[j]) })
	centers := make([]values.Point, 0, len(candidates))
	for _, candidate := range candidates {
		centers = append(centers, candidate.point())
	}
	return centers
}

func newSegmentCenter(center values.Point, length int) segmentCenter {
	return segmentCenter{center: center, length: length}
}

func (s segmentCenter) point() values.Point                 { return s.center }
func (s segmentCenter) longerThan(other segmentCenter) bool { return s.length > other.length }

func labelAnchor(center values.Point, distance int, size values.Size, occupied []values.Rect) (values.Point, bool) {
	for _, offset := range []values.Point{{Y: -distance}, {Y: distance}, {X: -distance}, {X: distance}} {
		p := add(center, offset)
		if clearRect(values.NewRect(p, size), occupied) {
			return p, true
		}
	}
	return values.Point{}, false
}
