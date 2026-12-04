package canvas

import "sort"

// DefaultLayoutConfig gives labels room and leaves channels between ranks.
func DefaultLayoutConfig() LayoutConfig {
	return LayoutConfig{MinBoxW: 10, MaxBoxW: 36, GapX: 6, GapY: 4, PadX: 2, PadY: 1}
}

// Layout projects a graph into an immutable spatial scene. Only DFS back edges
// are removed from the ranking graph; every valid link remains in the scene.
func Layout(g Graph, cfg LayoutConfig) Scene {
	cfg = layoutConfig(cfg)
	s := Scene{direction: g.Direction, boxIndex: map[string]int{}, routeIdx: map[string]int{}}
	switch s.direction {
	case "TD", "LR", "BT", "RL":
	default:
		s.direction = "TD"
	}
	for _, item := range g.Items {
		w, _ := textSize(item.Label)
		bw, _ := textSize(item.Badge)
		w = max(cfg.MinBoxW, min(cfg.MaxBoxW, max(w, bw)+4))
		s.boxIndex[item.ID] = len(s.boxes)
		s.boxes = append(s.boxes, Box{Item: item, Rect: Rect{W: w, H: len(itemLines(item, w-4, true)) + 2}})
	}
	layers := rankedLayers(s.boxes, g.Links, s.boxIndex)
	placeLayers(s.boxes, layers, s.direction, cfg)
	for i := range s.boxes {
		s.boxes[i].Rect.X += s.boxes[i].Item.OffsetX
		s.boxes[i].Rect.Y += s.boxes[i].Item.OffsetY
	}
	for _, c := range g.Clusters {
		var r Rect
		for _, id := range c.ItemIDs {
			if b, ok := s.Box(id); ok {
				r = union(r, b.Rect)
			}
		}
		if r.W == 0 {
			continue
		}
		w, h := textSize(c.Label)
		r.X -= 2
		r.Y -= h + 2
		r.W = max(r.W+4, w+4)
		r.H += h + 4
		c.ItemIDs = append([]string(nil), c.ItemIDs...)
		s.clusters = append(s.clusters, ClusterBox{Cluster: c, Rect: r})
	}
	s.placePorts(g.Ports, cfg)
	s.routeLinks(g.Links)
	s.normalize(cfg)
	return s
}

func layoutConfig(c LayoutConfig) LayoutConfig {
	d := DefaultLayoutConfig()
	if c == (LayoutConfig{}) {
		return d
	}
	if c.MinBoxW <= 0 {
		c.MinBoxW = d.MinBoxW
	}
	c.MinBoxW = max(6, c.MinBoxW)
	if c.MaxBoxW <= 0 {
		c.MaxBoxW = d.MaxBoxW
	}
	c.MaxBoxW = max(c.MinBoxW, c.MaxBoxW)
	if c.GapX <= 0 {
		c.GapX = d.GapX
	}
	if c.GapY <= 0 {
		c.GapY = d.GapY
	}
	c.PadX, c.PadY = max(0, c.PadX), max(0, c.PadY)
	return c
}

func rankedLayers(boxes []Box, links []Link, index map[string]int) [][]int {
	if len(boxes) == 0 {
		return nil
	}
	adj := make([][]int, len(boxes))
	for _, l := range links {
		a, okA := index[l.From]
		b, okB := index[l.To]
		if okA && okB {
			adj[a] = append(adj[a], b)
		}
	}
	color := make([]uint8, len(boxes))
	dag, incoming := make([][]int, len(boxes)), make([][]int, len(boxes))
	var visit func(int)
	visit = func(a int) {
		color[a] = 1
		for _, b := range adj[a] {
			if color[b] == 1 {
				continue
			}
			if color[b] == 0 {
				visit(b)
			}
			dag[a] = append(dag[a], b)
			incoming[b] = append(incoming[b], a)
		}
		color[a] = 2
	}
	for i := range boxes {
		if color[i] == 0 {
			visit(i)
		}
	}
	indegree := make([]int, len(boxes))
	var queue []int
	for i := range boxes {
		indegree[i] = len(incoming[i])
		if indegree[i] == 0 {
			queue = append(queue, i)
		}
	}
	maxRank := 0
	for head := 0; head < len(queue); head++ {
		a := queue[head]
		for _, b := range dag[a] {
			boxes[b].Rank = max(boxes[b].Rank, boxes[a].Rank+1)
			maxRank = max(maxRank, boxes[b].Rank)
			indegree[b]--
			if indegree[b] == 0 {
				queue = append(queue, b)
			}
		}
	}
	layers := make([][]int, maxRank+1)
	for i, b := range boxes {
		layers[b.Rank] = append(layers[b.Rank], i)
	}
	positions := make([]float64, len(boxes))
	for pass := 0; pass < 4; pass++ {
		for _, layer := range layers {
			for pos, i := range layer {
				positions[i] = float64(pos)
			}
		}
		for step := 0; step < len(layers); step++ {
			r := step
			neighbors := incoming
			if pass%2 == 1 {
				r = len(layers) - 1 - step
				neighbors = dag
			}
			bary := make(map[int]float64, len(layers[r]))
			for _, i := range layers[r] {
				total := 0.0
				for _, j := range neighbors[i] {
					total += positions[j]
				}
				bary[i] = positions[i]
				if len(neighbors[i]) > 0 {
					bary[i] = total / float64(len(neighbors[i]))
				}
			}
			sort.SliceStable(layers[r], func(i, j int) bool { return bary[layers[r][i]] < bary[layers[r][j]] })
			for pos, i := range layers[r] {
				positions[i] = float64(pos)
			}
		}
	}
	return layers
}

func placeLayers(boxes []Box, layers [][]int, dir string, cfg LayoutConfig) {
	horizontal := dir == "LR" || dir == "RL"
	cross, depth := make([]int, len(layers)), make([]int, len(layers))
	maxCross := 0
	for r, layer := range layers {
		for _, i := range layer {
			b := boxes[i].Rect
			if horizontal {
				cross[r] += b.H + cfg.GapY
				depth[r] = max(depth[r], b.W)
			} else {
				cross[r] += b.W + cfg.GapX
				depth[r] = max(depth[r], b.H)
			}
		}
		if horizontal {
			cross[r] -= cfg.GapY
		} else {
			cross[r] -= cfg.GapX
		}
		maxCross = max(maxCross, cross[r])
	}
	primary := 0
	for r, layer := range layers {
		secondary := (maxCross - cross[r]) / 2
		for _, i := range layer {
			b := &boxes[i].Rect
			if horizontal {
				b.X, b.Y = primary+(depth[r]-b.W)/2, secondary
				secondary += b.H + cfg.GapY
			} else {
				b.X, b.Y = secondary, primary+(depth[r]-b.H)/2
				secondary += b.W + cfg.GapX
			}
		}
		primary += depth[r]
		if horizontal {
			primary += cfg.GapX
		} else {
			primary += cfg.GapY
		}
	}
	var extent Rect
	for _, b := range boxes {
		extent = union(extent, b.Rect)
	}
	for i := range boxes {
		b := &boxes[i].Rect
		if dir == "BT" {
			b.Y = extent.H - b.Y - b.H
		}
		if dir == "RL" {
			b.X = extent.W - b.X - b.W
		}
	}
}

func (s *Scene) placePorts(ports []Port, cfg LayoutConfig) {
	var extent Rect
	for _, b := range s.boxes {
		extent = union(extent, b.Rect)
	}
	for _, c := range s.clusters {
		extent = union(extent, c.Rect)
	}
	if extent.W == 0 {
		extent = Rect{W: cfg.MinBoxW, H: 3}
	}
	used := map[string]int{}
	for _, p := range ports {
		w1, h1 := textSize(p.PeerLabel)
		w2, h2 := textSize(p.EdgeLabel)
		r := Rect{W: max(5, max(w1, w2)+2), H: h1 + h2 + 1}
		side := s.direction
		if p.Side == "in" {
			side = reverseDirection(side)
		}
		switch side {
		case "TD":
			r.X, r.Y = extent.X+used[side], extent.Y+extent.H+cfg.GapY
		case "BT":
			r.X, r.Y = extent.X+used[side], extent.Y-cfg.GapY-r.H
		case "LR":
			r.X, r.Y = extent.X+extent.W+cfg.GapX, extent.Y+used[side]
		case "RL":
			r.X, r.Y = extent.X-cfg.GapX-r.W, extent.Y+used[side]
		}
		if side == "TD" || side == "BT" {
			used[side] += r.W + cfg.GapX
		} else {
			used[side] += r.H + cfg.GapY
		}
		s.ports = append(s.ports, PortBox{Port: p, Rect: r})
	}
}

func reverseDirection(dir string) string {
	switch dir {
	case "TD":
		return "BT"
	case "BT":
		return "TD"
	case "LR":
		return "RL"
	default:
		return "LR"
	}
}

func (s *Scene) normalize(cfg LayoutConfig) {
	var extent Rect
	for _, b := range s.boxes {
		extent = union(extent, b.Rect)
	}
	for _, c := range s.clusters {
		extent = union(extent, c.Rect)
	}
	for _, p := range s.ports {
		extent = union(extent, p.Rect)
	}
	for _, r := range s.routes {
		for _, p := range r.Points {
			extent = union(extent, Rect{p.X, p.Y, 1, 1})
		}
		if r.HasLabel {
			w, h := textSize(r.Link.Label)
			extent = union(extent, Rect{r.LabelPos.X, r.LabelPos.Y, w, h})
		}
	}
	if extent.W == 0 {
		s.bounds = Rect{W: 2 * cfg.PadX, H: 2 * cfg.PadY}
		return
	}
	dx, dy := cfg.PadX-extent.X, cfg.PadY-extent.Y
	for i := range s.boxes {
		s.boxes[i].Rect.X += dx
		s.boxes[i].Rect.Y += dy
	}
	for i := range s.clusters {
		s.clusters[i].Rect.X += dx
		s.clusters[i].Rect.Y += dy
	}
	for i := range s.ports {
		s.ports[i].Rect.X += dx
		s.ports[i].Rect.Y += dy
	}
	for i := range s.routes {
		for j := range s.routes[i].Points {
			s.routes[i].Points[j].X += dx
			s.routes[i].Points[j].Y += dy
		}
		s.routes[i].LabelPos.X += dx
		s.routes[i].LabelPos.Y += dy
	}
	s.bounds = Rect{W: extent.W + 2*cfg.PadX, H: extent.H + 2*cfg.PadY}
}
