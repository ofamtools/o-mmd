package canvas

import "ofam.dev/o-mmd/subsystems/values"

// Placement ranks and positions an immutable graph.
type Placement struct{ graph Graph }

func NewPlacement(graph Graph) Placement { return Placement{graph: graph} }

func (p Placement) Build() Scene {
	layout := layoutFrom(p.graph.Definitions())
	scene := p.place(p.rank(), layout)
	routes := NewRouting(scene).routes(p.graph.Links(), p.graph.decorations().allLinks())
	return scene.normalized(routes, layout.padding())
}

func (p Placement) place(layers [][]int, layout layoutSpacing) Scene {
	dir, text := direction(p.graph.Direction()), p.graph.textMetrics()
	defs, details := p.graph.Definitions(), p.graph.decorations()
	items := p.placeItems(layers, dir, layout)
	clusters := placeClusters(items, p.graph.Clusters(), details, text)
	ports := placePorts(details.allPorts(), union(extent(items), extent(clusters)), dir, layout, text)
	return newScene(dir, items, clusters, ports, defs, text)
}

func (p Placement) placeItems(layers [][]int, dir values.Direction, layout layoutSpacing) []placedShape {
	items, details, text := p.graph.Items(), p.graph.decorations(), p.graph.textMetrics()
	shapes := make([]placedShape, len(items))
	for i, item := range items {
		shape := newShape(item.Ref(), values.Rect{}, item.Label(), item.Style(), details.item(item.Ref()))
		size := itemSize(shape, text, layout)
		shapes[i] = shape.moved(values.NewRect(values.Point{}, size))
	}
	placeLayers(shapes, layers, dir, layout)
	for i, shape := range shapes {
		shapes[i] = shape.moved(translated(shape.bounds(), p.graph.offset(shape.ref())))
	}
	return shapes
}

func itemSize(shape placedShape, text values.TextMetrics, layout layoutSpacing) values.Size {
	label := textSize(text, shape.title()).Width
	badge := textSize(text, shape.detail("badge")).Width
	width := layout.boxWidth(max(label, badge) + 4)
	height := len(wrappedLines(text, shape.title(), width-4)) + 2
	if badgeText := shape.detail("badge"); badgeText != "" {
		height += len(wrappedLines(text, badgeText, width-4))
	}
	return values.Size{Width: width, Height: height}
}

func placeClusters(items []placedShape, clusters []values.Cluster, details Annotations, text values.TextMetrics) []placedShape {
	boxes := make(map[values.Ref]values.Rect, len(items))
	for _, item := range items {
		boxes[item.ref()] = item.bounds()
	}
	out := make([]placedShape, 0, len(clusters))
	for i, cluster := range clusters {
		var bounds values.Rect
		for _, member := range cluster.Members() {
			bounds = union(bounds, boxes[member])
		}
		if bounds.Size().Width > 0 {
			out = append(out, clusterShape(bounds, cluster.Style(), details.cluster(i), text))
		}
	}
	return out
}

func clusterShape(bounds values.Rect, style string, details values.Definition, text values.TextMetrics) placedShape {
	label := stringProp(details, "label")
	labelSize := textSize(text, label)
	origin, size := bounds.Origin(), bounds.Size()
	r := rect(origin.X-2, origin.Y-labelSize.Height-2, max(size.Width, labelSize.Width)+4, size.Height+labelSize.Height+4)
	return newShape(details.Ref(), r, label, style, details)
}

func placePorts(defs []values.Definition, bounds values.Rect, dir values.Direction, layout layoutSpacing, text values.TextMetrics) []placedShape {
	if bounds.Size().Width == 0 {
		bounds = rect(0, 0, layout.boxWidth(0), 3)
	}
	used := map[values.Direction]int{}
	ports := make([]placedShape, 0, len(defs))
	for _, def := range defs {
		label, detail := stringProp(def, "label"), stringProp(def, "detail")
		a, b := textSize(text, label), textSize(text, detail)
		size := values.Size{Width: max(5, max(a.Width, b.Width)+2), Height: a.Height + b.Height + 1}
		side := portSide(dir, stringProp(def, "side"))
		r := portBounds(bounds, size, layout.gap(), side, used[side])
		used[side] += portStride(size, layout.gap(), side)
		ports = append(ports, newShape(def.Ref(), r, label, stringProp(def, "style"), def))
	}
	return ports
}

func portSide(dir values.Direction, side string) values.Direction {
	if side == "in" {
		return reverse(dir)
	}
	return dir
}

func portStride(size values.Size, gap values.Point, side values.Direction) int {
	if horizontal(side) {
		return size.Height + gap.Y
	}
	return size.Width + gap.X
}

func portBounds(bounds values.Rect, size values.Size, gap values.Point, side values.Direction, used int) values.Rect {
	o, b := bounds.Origin(), bounds.Size()
	switch side {
	case down:
		o = add(o, values.Point{X: used, Y: b.Height + gap.Y})
	case up:
		o = add(o, values.Point{X: used, Y: -gap.Y - size.Height})
	case right:
		o = add(o, values.Point{X: b.Width + gap.X, Y: used})
	case left:
		o = add(o, values.Point{X: -gap.X - size.Width, Y: used})
	}
	return values.NewRect(o, size)
}
