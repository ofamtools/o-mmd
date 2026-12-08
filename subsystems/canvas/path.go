package canvas

import (
	"container/heap"
	"slices"
	"sort"

	"ofam.dev/o-mmd/subsystems/values"
)

// A visibility grid uses obstacle edges rather than every canvas cell.
// Large manual offsets therefore do not expand the allocation.
type visibilityGrid struct {
	xs        []int
	ys        []int
	obstacles []values.Rect
}

func buildGrid(start, end values.Point, obstacles []values.Rect) (visibilityGrid, bool) {
	xs, ys := []int{start.X, end.X}, []int{start.Y, end.Y}
	for _, obstacle := range obstacles {
		if inside(start, obstacle) || inside(end, obstacle) {
			return visibilityGrid{}, false
		}
		o, s := obstacle.Origin(), obstacle.Size()
		xs = append(xs, o.X-1, o.X+s.Width)
		ys = append(ys, o.Y-1, o.Y+s.Height)
	}
	sort.Ints(xs)
	sort.Ints(ys)
	return visibilityGrid{xs: slices.Compact(xs), ys: slices.Compact(ys), obstacles: obstacles}, true
}

func (g visibilityGrid) point(index int) values.Point {
	nx := len(g.xs)
	return values.Point{X: g.xs[index%nx], Y: g.ys[index/nx]}
}

func (g visibilityGrid) index(p values.Point) int {
	return sort.SearchInts(g.ys, p.Y)*len(g.xs) + sort.SearchInts(g.xs, p.X)
}

func (g visibilityGrid) neighbors(index int) []pathState {
	nx := len(g.xs)
	x, y := index%nx, index/nx
	var next []pathState
	for _, n := range []values.Point{{X: x + 1, Y: y}, {X: x, Y: y + 1}, {X: x - 1, Y: y}, {X: x, Y: y - 1}} {
		if n.X < 0 || n.X >= nx || n.Y < 0 || n.Y >= len(g.ys) {
			continue
		}
		to := n.Y*nx + n.X
		if clearSegment(g.point(index), g.point(to), g.obstacles) {
			axis := 1
			if n.X == x {
				axis = 2
			}
			next = append(next, newPathState(to, axis))
		}
	}
	return next
}

func orthogonalPath(start, end values.Point, obstacles []values.Rect) []values.Point {
	grid, ok := buildGrid(start, end, obstacles)
	if !ok {
		return nil
	}
	return newPathSearch(grid, start).find(end)
}

type pathState struct {
	index, axis int
}

func newPathState(index, axis int) pathState {
	return pathState{index: index, axis: axis}
}

func (s pathState) vertex() int { return s.index }

func (s pathState) distance(to pathState, grid visibilityGrid) int {
	a, b := grid.point(s.index), grid.point(to.index)
	cost := abs(a.X-b.X) + abs(a.Y-b.Y)
	if s.axis != 0 && s.axis != to.axis {
		cost += 3
	}
	return cost
}

type pathEntry struct {
	state       pathState
	cost, order int
}

func newPathEntry(state pathState, cost, order int) pathEntry {
	return pathEntry{state: state, cost: cost, order: order}
}

func (e pathEntry) position() pathState { return e.state }
func (e pathEntry) distance() int       { return e.cost }

func (e pathEntry) before(other pathEntry) bool {
	if e.cost != other.cost {
		return e.cost < other.cost
	}
	return e.order < other.order
}

type pathQueue []pathEntry

func (q pathQueue) Len() int           { return len(q) }
func (q pathQueue) Less(i, j int) bool { return q[i].before(q[j]) }
func (q pathQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *pathQueue) Push(x any)        { *q = append(*q, x.(pathEntry)) }

func (q *pathQueue) Pop() any {
	last := len(*q) - 1
	entry := (*q)[last]
	*q = (*q)[:last]
	return entry
}

type pathSearch struct {
	grid  visibilityGrid
	first pathState
	dist  map[pathState]int
	prev  map[pathState]pathState
	queue pathQueue
	order int
}

func newPathSearch(grid visibilityGrid, start values.Point) *pathSearch {
	first := newPathState(grid.index(start), 0)
	return &pathSearch{grid: grid, first: first, dist: map[pathState]int{first: 0}, prev: make(map[pathState]pathState), queue: pathQueue{newPathEntry(first, 0, 0)}}
}

func (s *pathSearch) find(end values.Point) []values.Point {
	target := s.grid.index(end)
	heap.Init(&s.queue)
	for s.queue.Len() > 0 {
		entry := heap.Pop(&s.queue).(pathEntry)
		cur := entry.position()
		if s.dist[cur] != entry.distance() {
			continue
		}
		if cur.vertex() == target {
			return s.trace(cur)
		}
		for _, next := range s.grid.neighbors(cur.vertex()) {
			s.relax(cur, next)
		}
	}
	return nil
}

func (s *pathSearch) relax(cur, next pathState) {
	cost := s.dist[cur] + cur.distance(next, s.grid)
	if old, ok := s.dist[next]; ok && old <= cost {
		return
	}
	s.dist[next], s.prev[next] = cost, cur
	s.order++
	heap.Push(&s.queue, newPathEntry(next, cost, s.order))
}

func (s *pathSearch) trace(cur pathState) []values.Point {
	path := []values.Point{s.grid.point(cur.vertex())}
	for cur != s.first {
		cur = s.prev[cur]
		path = append(path, s.grid.point(cur.vertex()))
	}
	slices.Reverse(path)
	return simplifyPath(path)
}
