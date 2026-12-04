package canvas

import (
	"container/heap"
	"sort"
)

func (s *Scene) routeLinks(links []Link) {
	obstacles := make([]Rect, 0, len(s.boxes)+len(s.ports))
	for _, b := range s.boxes {
		obstacles = append(obstacles, b.Rect)
	}
	for _, p := range s.ports {
		obstacles = append(obstacles, p.Rect)
	}
	for _, c := range s.clusters {
		w, h := textSize(c.Cluster.Label)
		if w > 0 {
			obstacles = append(obstacles, Rect{c.Rect.X + 2, c.Rect.Y + 1, w, h})
		}
	}
	for _, l := range links {
		a, okA := s.Box(l.From)
		b, okB := s.Box(l.To)
		if !okA || !okB {
			continue
		}
		points := routeBetween(a.Rect, b.Rect, s.direction, obstacles, l.From == l.To)
		s.routeIdx[l.ID] = len(s.routes)
		s.routes = append(s.routes, Route{Link: l, Points: points})
	}
	occupied := append([]Rect(nil), obstacles...)
	for _, r := range s.routes {
		if len(r.Points) > 0 {
			for _, p := range []Point{r.Points[0], r.Points[len(r.Points)-1]} {
				occupied = append(occupied, Rect{p.X, p.Y, 1, 1})
			}
		}
	}
	for i := range s.routes {
		r := &s.routes[i]
		if r.Link.Label == "" || len(r.Points) == 0 {
			continue
		}
		w, h := textSize(r.Link.Label)
		r.LabelPos = labelPosition(r.Points, w, h, occupied)
		r.HasLabel = true
		occupied = append(occupied, Rect{r.LabelPos.X, r.LabelPos.Y, w, h})
	}
}

// Route endpoints sit immediately outside border ports so arrows remain visible
// when boxes paint over the connector layer.
func borderPort(r Rect, side int) Point {
	c := r.Center()
	switch side {
	case 0:
		return Point{c.X, r.Y - 1}
	case 1:
		return Point{r.X + r.W, c.Y}
	case 2:
		return Point{c.X, r.Y + r.H}
	default:
		return Point{r.X - 1, c.Y}
	}
}

func routeBetween(a, b Rect, dir string, obstacles []Rect, self bool) []Point {
	out := 2
	switch dir {
	case "LR":
		out = 1
	case "BT":
		out = 0
	case "RL":
		out = 3
	}
	in := (out + 2) % 4
	if self {
		in = (out + 1) % 4
	}
	// Prefer flow-facing ports. Overlapping manual nudges can obstruct one port;
	// all other sides remain available to the same orthogonal search.
	for turnA := 0; turnA < 4; turnA++ {
		for turnB := 0; turnB < 4; turnB++ {
			start, end := borderPort(a, (out+turnA)%4), borderPort(b, (in+turnB)%4)
			if self && start == end {
				continue
			}
			startStep, endStep := outward(start, (out+turnA)%4), outward(end, (in+turnB)%4)
			if !clearSegment(start, startStep, obstacles) || !clearSegment(end, endStep, obstacles) {
				continue
			}
			blocked := append(append([]Rect(nil), obstacles...), Rect{start.X, start.Y, 1, 1}, Rect{end.X, end.Y, 1, 1})
			if path := orthogonalPath(startStep, endStep, blocked); len(path) > 0 {
				return simplifyPath(append(append([]Point{start}, path...), end))
			}
		}
	}
	return nil
}

func outward(p Point, side int) Point {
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

type pathState struct{ index, axis int }
type pathEntry struct {
	state       pathState
	cost, order int
}
type pathQueue []pathEntry

func (q pathQueue) Len() int { return len(q) }
func (q pathQueue) Less(i, j int) bool {
	if q[i].cost != q[j].cost {
		return q[i].cost < q[j].cost
	}
	return q[i].order < q[j].order
}
func (q pathQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *pathQueue) Push(x any)   { *q = append(*q, x.(pathEntry)) }
func (q *pathQueue) Pop() any     { old := *q; x := old[len(old)-1]; *q = old[:len(old)-1]; return x }

// A rectilinear visibility grid uses obstacle sides rather than canvas cells,
// so large manual offsets do not allocate a correspondingly large grid.
func orthogonalPath(start, end Point, obstacles []Rect) []Point {
	xs, ys := []int{start.X, end.X}, []int{start.Y, end.Y}
	for _, r := range obstacles {
		if inside(start, r) || inside(end, r) {
			return nil
		}
		xs = append(xs, r.X-1, r.X+r.W)
		ys = append(ys, r.Y-1, r.Y+r.H)
	}
	xs, ys = uniqueSorted(xs), uniqueSorted(ys)
	nx := len(xs)
	point := func(index int) Point { return Point{xs[index%nx], ys[index/nx]} }
	index := func(p Point) int { return sort.SearchInts(ys, p.Y)*nx + sort.SearchInts(xs, p.X) }
	first := pathState{index(start), 0}
	target := index(end)
	dist := map[pathState]int{first: 0}
	prev := map[pathState]pathState{}
	queue := &pathQueue{{state: first}}
	heap.Init(queue)
	order := 0
	for queue.Len() > 0 {
		entry := heap.Pop(queue).(pathEntry)
		cur := entry.state
		if dist[cur] != entry.cost {
			continue
		}
		if cur.index == target {
			path := []Point{point(cur.index)}
			for cur != first {
				cur = prev[cur]
				path = append(path, point(cur.index))
			}
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
			return simplifyPath(path)
		}
		x, y := cur.index%nx, cur.index/nx
		neighbors := []struct{ x, y, axis int }{{x + 1, y, 1}, {x, y + 1, 2}, {x - 1, y, 1}, {x, y - 1, 2}}
		for _, n := range neighbors {
			if n.x < 0 || n.x >= nx || n.y < 0 || n.y >= len(ys) {
				continue
			}
			next := pathState{n.y*nx + n.x, n.axis}
			a, b := point(cur.index), point(next.index)
			if !clearSegment(a, b, obstacles) {
				continue
			}
			cost := entry.cost + abs(a.X-b.X) + abs(a.Y-b.Y)
			if cur.axis != 0 && cur.axis != n.axis {
				cost += 3
			}
			if old, ok := dist[next]; ok && old <= cost {
				continue
			}
			dist[next] = cost
			prev[next] = cur
			order++
			heap.Push(queue, pathEntry{next, cost, order})
		}
	}
	return nil
}

func uniqueSorted(values []int) []int {
	sort.Ints(values)
	out := values[:0]
	for _, n := range values {
		if len(out) == 0 || out[len(out)-1] != n {
			out = append(out, n)
		}
	}
	return out
}
func clearSegment(a, b Point, obstacles []Rect) bool {
	r := Rect{min(a.X, b.X), min(a.Y, b.Y), abs(a.X-b.X) + 1, abs(a.Y-b.Y) + 1}
	for _, o := range obstacles {
		if intersects(r, o) {
			return false
		}
	}
	return true
}
func simplifyPath(path []Point) []Point {
	var out []Point
	for _, p := range path {
		if len(out) > 1 {
			a, b := out[len(out)-2], out[len(out)-1]
			if (a.X == b.X && b.X == p.X) || (a.Y == b.Y && b.Y == p.Y) {
				out[len(out)-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func labelPosition(points []Point, w, h int, occupied []Rect) Point {
	// Prefer the center of the longest segment, then try the other segments.
	type candidate struct {
		p      Point
		length int
	}
	var candidates []candidate
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		candidates = append(candidates, candidate{Point{(a.X+b.X)/2 - w/2, (a.Y+b.Y)/2 - h/2}, abs(a.X-b.X) + abs(a.Y-b.Y)})
	}
	if len(candidates) == 0 {
		candidates = append(candidates, candidate{points[0], 0})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].length > candidates[j].length })
	var extent Rect
	for _, r := range occupied {
		extent = union(extent, r)
	}
	limit := max(extent.W, extent.H) + w + h + 2
	for distance := 0; distance <= limit; distance++ {
		for _, c := range candidates {
			for _, offset := range []Point{{0, -distance}, {0, distance}, {-distance, 0}, {distance, 0}} {
				p := Point{c.p.X + offset.X, c.p.Y + offset.Y}
				r := Rect{p.X, p.Y, w, h}
				clear := true
				for _, o := range occupied {
					if intersects(r, o) {
						clear = false
						break
					}
				}
				if clear {
					return p
				}
			}
		}
	}
	return Point{extent.X, extent.Y + extent.H + 1}
}
