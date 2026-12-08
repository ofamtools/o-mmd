package canvas

import (
	"sort"

	"ofam.dev/o-mmd/subsystems/values"
)

func (p Placement) rank() [][]int {
	items := p.graph.Items()
	if len(items) == 0 {
		return nil
	}
	ranking := rankLinks(items, p.graph.Links())
	layers := ranking.layers()
	ranking.order(layers)
	return layers
}

type ranking struct {
	outgoing [][]int
	incoming [][]int
}

func rankLinks(items []values.Item, links []values.Link) ranking {
	indices := make(map[values.Ref]int, len(items))
	for i, item := range items {
		indices[item.Ref()] = i
	}
	adjacent := make([][]int, len(items))
	for _, link := range links {
		from, to := link.Endpoints()
		a, hasA := indices[from]
		b, hasB := indices[to]
		if hasA && hasB {
			adjacent[a] = append(adjacent[a], b)
		}
	}
	r := ranking{outgoing: make([][]int, len(items)), incoming: make([][]int, len(items))}
	visited := make([]uint8, len(items))
	for i := range items {
		if visited[i] == 0 {
			r.visit(i, adjacent, visited)
		}
	}
	return r
}

// Drop only DFS back edges for ranking. Routing still receives every link.
func (r ranking) visit(a int, adjacent [][]int, visited []uint8) {
	visited[a] = 1
	for _, b := range adjacent[a] {
		if visited[b] == 1 {
			continue
		}
		if visited[b] == 0 {
			r.visit(b, adjacent, visited)
		}
		r.outgoing[a] = append(r.outgoing[a], b)
		r.incoming[b] = append(r.incoming[b], a)
	}
	visited[a] = 2
}

func (r ranking) layers() [][]int {
	ranks := make([]int, len(r.incoming))
	degree := make([]int, len(r.incoming))
	var queue []int
	for i, incoming := range r.incoming {
		degree[i] = len(incoming)
		if degree[i] == 0 {
			queue = append(queue, i)
		}
	}
	maxRank := 0
	for head := 0; head < len(queue); head++ {
		a := queue[head]
		for _, b := range r.outgoing[a] {
			ranks[b] = max(ranks[b], ranks[a]+1)
			maxRank = max(maxRank, ranks[b])
			degree[b]--
			if degree[b] == 0 {
				queue = append(queue, b)
			}
		}
	}
	layers := make([][]int, maxRank+1)
	for i, rank := range ranks {
		layers[rank] = append(layers[rank], i)
	}
	return layers
}

func (r ranking) order(layers [][]int) {
	positions := make([]float64, len(r.incoming))
	for pass := 0; pass < 4; pass++ {
		for _, layer := range layers {
			recordPositions(positions, layer)
		}
		for step := range layers {
			index, neighbors := step, r.incoming
			if pass%2 == 1 {
				index, neighbors = len(layers)-1-step, r.outgoing
			}
			orderLayer(layers[index], neighbors, positions)
		}
	}
}

func recordPositions(positions []float64, layer []int) {
	for pos, item := range layer {
		positions[item] = float64(pos)
	}
}

func orderLayer(layer []int, neighbors [][]int, positions []float64) {
	bary := make(map[int]float64, len(layer))
	for _, i := range layer {
		bary[i] = positions[i]
		if adjacent := neighbors[i]; len(adjacent) > 0 {
			var total float64
			for _, j := range adjacent {
				total += positions[j]
			}
			bary[i] = total / float64(len(adjacent))
		}
	}
	sort.SliceStable(layer, func(i, j int) bool { return bary[layer[i]] < bary[layer[j]] })
	recordPositions(positions, layer)
}

func placeLayers(shapes []placedShape, layers [][]int, dir values.Direction, spacing layoutSpacing) {
	along, across := axes(spacing.gap(), dir)
	cross, depth := make([]int, len(layers)), make([]int, len(layers))
	maxCross := 0
	for i, layer := range layers {
		cross[i], depth[i] = layerSize(shapes, layer, dir, across)
		maxCross = max(maxCross, cross[i])
	}
	primary := 0
	for i, layer := range layers {
		secondary := (maxCross - cross[i]) / 2
		for _, j := range layer {
			size := shapes[j].bounds().Size()
			d, c := axes(values.Point{X: size.Width, Y: size.Height}, dir)
			origin := axisPoint(primary+(depth[i]-d)/2, secondary, dir)
			shapes[j] = shapes[j].moved(values.NewRect(origin, size))
			secondary += c + across
		}
		primary += depth[i] + along
	}
	reflectLayers(shapes, dir)
}

func layerSize(shapes []placedShape, layer []int, dir values.Direction, gap int) (cross, depth int) {
	for _, i := range layer {
		s := shapes[i].bounds().Size()
		d, c := axes(values.Point{X: s.Width, Y: s.Height}, dir)
		cross += c + gap
		depth = max(depth, d)
	}
	return cross - gap, depth
}

func axes(p values.Point, dir values.Direction) (primary, secondary int) {
	if horizontal(dir) {
		return p.X, p.Y
	}
	return p.Y, p.X
}

func axisPoint(primary, secondary int, dir values.Direction) values.Point {
	if horizontal(dir) {
		return values.Point{X: primary, Y: secondary}
	}
	return values.Point{X: secondary, Y: primary}
}

func reflectLayers(shapes []placedShape, dir values.Direction) {
	if dir != up && dir != left {
		return
	}
	b := extent(shapes).Size()
	length, _ := axes(values.Point{X: b.Width, Y: b.Height}, dir)
	for i, shape := range shapes {
		r := shape.bounds()
		d, c := axes(r.Origin(), dir)
		s := r.Size()
		width, _ := axes(values.Point{X: s.Width, Y: s.Height}, dir)
		shapes[i] = shape.moved(values.NewRect(axisPoint(length-d-width, c, dir), s))
	}
}
