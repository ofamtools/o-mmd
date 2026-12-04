package domain

import (
	"fmt"
	"slices"
	"strconv"
)

func (l Level) Path() ZoomPath { return l.path }
func (l Level) Depth() int     { return l.path.Depth() }
func (l Level) IsRoot() bool   { return l.path.IsRoot() }

func (l Level) Direction() Direction {
	if l.graph.Direction != "" {
		return l.graph.Direction
	}
	if parent, ok := l.Parent(); ok {
		return parent.Direction()
	}
	return l.diagram.Direction()
}

func (l Level) descend(id string) (Level, error) {
	node, ok := l.graph.Nodes[id]
	if !ok {
		return Level{}, fmt.Errorf("node %q does not exist at %s", id, l.path)
	}
	if node.Children == nil {
		return Level{}, fmt.Errorf("node %q at %s has no inline graph", id, l.path)
	}
	return Level{diagram: l.diagram, path: l.path.Child(id), graph: *node.Children}, nil
}

func (l Level) ParentNode() (Node, bool) {
	parent, ok := l.Parent()
	if !ok {
		return Node{}, false
	}
	return parent.Node(l.path.CurrentID())
}

func (l Level) Parent() (Level, bool) {
	if l.IsRoot() {
		return Level{}, false
	}
	parent, err := l.diagram.Level(l.path.Parent())
	return parent, err == nil
}

func (l Level) Breadcrumbs() []Breadcrumb {
	crumbs := make([]Breadcrumb, 0, l.Depth()+1)
	for current := l; ; {
		node, ok := current.ParentNode()
		if !ok {
			break
		}
		crumbs = append(crumbs, Breadcrumb{NodeID: current.path.CurrentID(), Label: node.Label(), Path: current.path})
		current = node.level
	}
	crumbs = append(crumbs, Breadcrumb{Label: "Root"})
	slices.Reverse(crumbs)
	return crumbs
}

func (l Level) Nodes() []Node {
	nodes := make([]Node, 0, l.NodeCount())
	for _, id := range l.graph.orderedNodeIDs() {
		nodes = append(nodes, Node{level: l, data: l.graph.Nodes[id]})
	}
	return nodes
}

func (l Level) Node(id string) (Node, bool) {
	data, ok := l.graph.Nodes[id]
	if !ok {
		return Node{}, false
	}
	return Node{level: l, data: data}, true
}

func (l Level) NodeCount() int { return len(l.graph.Nodes) }

func (l Level) Edges() []Edge {
	edges := make([]Edge, 0, l.EdgeCount())
	for _, data := range l.graph.Edges {
		edges = append(edges, Edge{level: l, data: data})
	}
	return edges
}

func (l Level) Edge(id string) (Edge, bool) {
	if index := l.graph.edgeIndex(id); index >= 0 {
		return Edge{level: l, data: l.graph.Edges[index]}, true
	}
	return Edge{}, false
}

func (l Level) EdgeCount() int { return len(l.graph.Edges) }

func (l Level) Groups() []Group {
	groups := make([]Group, 0, len(l.graph.Groups))
	for _, data := range l.graph.Groups {
		groups = append(groups, Group{level: l, data: data})
	}
	return groups
}

func (l Level) Group(id string) (Group, bool) {
	if index := l.graph.groupIndex(id); index >= 0 {
		return Group{level: l, data: l.graph.Groups[index]}, true
	}
	return Group{}, false
}

func (l Level) BoundaryPorts() []BoundaryPort {
	ports := l.boundaryPorts()
	for i, port := range ports {
		id, side := port.peerEndpoint()
		ports[i].externalNode = port.edge.level.endpointNode(id, side)
	}
	return ports
}

func (l Level) boundaryPorts() []BoundaryPort {
	parent, ok := l.Parent()
	if !ok {
		return nil
	}
	var ports []BoundaryPort
	seen := make(map[string]bool)
	for i, data := range parent.graph.Edges {
		edge := Edge{level: parent, data: data}
		if edge.ToID() == l.path.CurrentID() {
			ports = append(ports, boundaryPort(PortIn, edge, i, seen))
		}
		if edge.FromID() == l.path.CurrentID() {
			ports = append(ports, boundaryPort(PortOut, edge, i, seen))
		}
	}
	return ports
}

func boundaryPort(side PortSide, edge Edge, index int, seen map[string]bool) BoundaryPort {
	id := portID(side, edge.ID())
	if edge.ID() == "" || seen[id] {
		id += ":" + strconv.Itoa(index)
		for seen[id] {
			id += ":"
		}
	}
	seen[id] = true
	return BoundaryPort{id: id, side: side, edge: edge}
}

func (l Level) hasEndpoint(id string, side PortSide) bool {
	if id == "" {
		return false
	}
	if _, ok := l.graph.Nodes[id]; ok {
		return true
	}
	for _, port := range l.boundaryPorts() {
		if port.id == id && port.side == side {
			return true
		}
	}
	return false
}

func (l Level) endpointNode(id string, side PortSide) Node {
	if node, ok := l.Node(id); ok {
		return node
	}
	for _, port := range l.boundaryPorts() {
		if port.id == id && port.side == side {
			peerID, peerSide := port.peerEndpoint()
			return port.edge.level.endpointNode(peerID, peerSide)
		}
	}
	return Node{}
}
