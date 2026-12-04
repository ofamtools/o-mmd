package domain

import (
	"slices"
	"strconv"
)

func (n Node) ID() string        { return n.data.ID }
func (n Node) Label() string     { return n.data.Label }
func (n Node) Class() string     { return n.data.Class }
func (n Node) ChildLink() string { return n.data.ChildLink }

func (n Node) Shape() string {
	if n.data.Shape != "" {
		return n.data.Shape
	}
	if style, ok := n.level.diagram.Class(n.Class()); ok && style.DefaultShape != "" {
		return style.DefaultShape
	}
	return defaultRegistry.shapes[0].ID
}

func (n Node) Prop(key string) (string, bool) {
	switch key {
	case "id":
		return n.ID(), true
	case "label":
		return n.Label(), true
	case "shape":
		return n.Shape(), true
	case "class":
		return n.Class(), true
	case "childLink":
		return n.ChildLink(), true
	default:
		value, ok := n.data.Props[key]
		return value, ok
	}
}

func (n Node) Properties() []Property {
	return withCustomProperties([]Property{
		textProperty("id", "ID", n.ID()),
		textProperty("label", "Label", n.Label()),
		enumProperty("shape", "Shape", n.Shape(), registryIDs(defaultRegistry.shapes, shapeID)),
		enumProperty("class", "Class", n.Class(), n.level.diagram.classChoices()),
		{Key: "childLink", Label: "Child Link", Value: n.ChildLink(), Kind: "path"},
	}, n.data.Props)
}

func (n Node) Offset() (int, int) {
	offset := func(key string) int {
		value, err := strconv.Atoi(n.data.Props[key])
		if err != nil {
			return 0
		}
		return value
	}
	return offset("offsetX"), offset("offsetY")
}

func (n Node) Incoming() []Edge {
	return n.edges(func(edge EdgeData) bool { return edge.To == n.ID() })
}

func (n Node) Outgoing() []Edge {
	return n.edges(func(edge EdgeData) bool { return edge.From == n.ID() })
}

func (n Node) edges(match func(EdgeData) bool) []Edge {
	var edges []Edge
	for _, data := range n.level.graph.Edges {
		if match(data) {
			edges = append(edges, Edge{level: n.level, data: data})
		}
	}
	return edges
}

func (n Node) Neighbors() []Node {
	var neighbors []Node
	seen := map[string]bool{n.ID(): true}
	for _, edge := range n.level.graph.Edges {
		var peer string
		switch n.ID() {
		case edge.From:
			peer = edge.To
		case edge.To:
			peer = edge.From
		default:
			continue
		}
		if node, ok := n.level.Node(peer); ok && !seen[peer] {
			neighbors = append(neighbors, node)
			seen[peer] = true
		}
	}
	return neighbors
}

func (n Node) Group() (Group, bool) {
	for _, data := range n.level.graph.Groups {
		if slices.Contains(data.NodeIDs, n.ID()) {
			return Group{level: n.level, data: data}, true
		}
	}
	return Group{}, false
}

func (n Node) HasChildren() bool { return n.data.Children != nil }
func (n Node) IsLinked() bool    { return n.ChildLink() != "" }
func (n Node) CanZoomIn() bool   { return n.HasChildren() || n.IsLinked() }

func (n Node) ChildCount() int {
	if n.data.Children == nil {
		return 0
	}
	return len(n.data.Children.Nodes)
}

func (n Node) ChildPath() ZoomPath { return n.level.path.Child(n.ID()) }

func (n Node) ChildLevel() (Level, bool) {
	if !n.HasChildren() {
		return Level{}, false
	}
	return Level{diagram: n.level.diagram, path: n.ChildPath(), graph: *n.data.Children}, true
}

func (n Node) ParentLevel() Level { return n.level }

func (n Node) Data() NodeData { return n.data.clone(make(map[*GraphData]*GraphData)) }
