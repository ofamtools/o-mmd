package domain

import (
	"maps"
	"slices"
)

func (data DiagramData) clone() DiagramData {
	data.Classes = maps.Clone(data.Classes)
	data.Props = maps.Clone(data.Props)
	data.Root = data.Root.clone(make(map[*GraphData]*GraphData))
	return data
}

// clone detaches a serialized graph, including shared child graphs and cycles.
// A back edge remains available for diagnostics after the copy.
func (g GraphData) clone(graphs map[*GraphData]*GraphData) GraphData {
	g = g.editable()
	for id, node := range g.Nodes {
		g.Nodes[id] = node.clone(graphs)
	}
	for i, edge := range g.Edges {
		g.Edges[i].Props = maps.Clone(edge.Props)
	}
	for i, group := range g.Groups {
		g.Groups[i] = group.clone()
	}
	return g
}

func (n NodeData) clone(graphs map[*GraphData]*GraphData) NodeData {
	n.Props = maps.Clone(n.Props)
	if n.Children == nil {
		return n
	}
	child, ok := graphs[n.Children]
	if !ok {
		child = new(GraphData)
		graphs[n.Children] = child
		*child = n.Children.clone(graphs)
	}
	n.Children = child
	return n
}

// editable copies just one level. Its node payloads and children can be shared
// until the operation writes them.
func (g GraphData) editable() GraphData {
	g.Order = slices.Clone(g.Order)
	g.Nodes = maps.Clone(g.Nodes)
	g.Edges = slices.Clone(g.Edges)
	g.Groups = slices.Clone(g.Groups)
	return g
}

func (g GraphData) orderedNodeIDs() []string {
	ids := make([]string, 0, len(g.Nodes))
	seen := make(map[string]bool, len(g.Nodes))
	for _, id := range g.Order {
		if _, exists := g.Nodes[id]; exists && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	var unordered []string
	for id := range g.Nodes {
		if !seen[id] {
			unordered = append(unordered, id)
		}
	}
	slices.Sort(unordered)
	return append(ids, unordered...)
}

// walkLevels visits each distinct path. A graph reused by separate sibling
// nodes is visited at both paths.
func walkLevels(level Level, visitLevel func(Level), visitNode func(Node, bool)) {
	active := make(map[*GraphData]bool)
	var walk func(Level)
	walk = func(level Level) {
		if visitLevel != nil {
			visitLevel(level)
		}
		for _, node := range level.Nodes() {
			graph := node.data.Children
			cyclic := active[graph]
			if visitNode != nil {
				visitNode(node, cyclic)
			}
			if graph == nil || cyclic {
				continue
			}
			child, _ := node.ChildLevel()
			active[graph] = true
			walk(child)
			delete(active, graph)
		}
	}
	walk(level)
}
