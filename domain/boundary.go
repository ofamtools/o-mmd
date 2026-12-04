package domain

import "slices"

func (p BoundaryPort) ID() string         { return p.id }
func (p BoundaryPort) Side() PortSide     { return p.side }
func (p BoundaryPort) ExternalNode() Node { return p.externalNode }
func (p BoundaryPort) Edge() Edge         { return p.edge }

func (p BoundaryPort) Label() string {
	if p.edge.Label() != "" {
		return p.edge.Label()
	}
	if p.externalNode.Label() != "" {
		return p.externalNode.Label()
	}
	id, _ := p.peerEndpoint()
	return id
}

func (p BoundaryPort) peerEndpoint() (string, PortSide) {
	if p.side == PortIn {
		return p.edge.FromID(), PortIn
	}
	return p.edge.ToID(), PortOut
}

// updateChildPorts keeps explicit port references in inline graphs aligned
// with the parent edge that defines them.
func (g *GraphData) updateChildPorts(before, after EdgeData) {
	if before.ID == "" {
		return
	}
	g.updateChildPort(before.From, after.From, before.ID, after.ID, PortOut, nil)
	g.updateChildPort(before.To, after.To, before.ID, after.ID, PortIn, nil)
}

func (g *GraphData) updateChildPort(nodeID, nextNodeID, edgeID, nextEdgeID string, side PortSide, active map[*GraphData]bool) {
	if nodeID == nextNodeID && edgeID == nextEdgeID {
		return
	}
	node, ok := g.Nodes[nodeID]
	if !ok || node.Children == nil || active[node.Children] {
		return
	}
	previous := portID(side, edgeID)
	if _, isNode := node.Children.Nodes[previous]; isNode {
		return
	}
	matches := func(edge EdgeData) bool {
		if side == PortIn {
			return edge.From == previous
		}
		return edge.To == previous
	}
	if !slices.ContainsFunc(node.Children.Edges, matches) {
		return
	}
	child := node.Children.editable()
	if nodeID != nextNodeID || nextEdgeID == "" {
		if active == nil {
			active = make(map[*GraphData]bool)
		}
		active[node.Children] = true
		child.Edges = slices.DeleteFunc(child.Edges, func(edge EdgeData) bool {
			if !matches(edge) {
				return false
			}
			if edge.ID != "" {
				child.updateChildPort(edge.From, "", edge.ID, "", PortOut, active)
				child.updateChildPort(edge.To, "", edge.ID, "", PortIn, active)
			}
			return true
		})
		delete(active, node.Children)
	} else {
		next := portID(side, nextEdgeID)
		for i, edge := range child.Edges {
			if matches(edge) {
				if side == PortIn {
					child.Edges[i].From = next
				} else {
					child.Edges[i].To = next
				}
			}
		}
	}
	node.Children = &child
	g.Nodes[nodeID] = node
}

func portID(side PortSide, edgeID string) string { return string(side) + ":" + edgeID }

func (l Level) IncomingPorts() []BoundaryPort { return l.ports(PortIn) }
func (l Level) OutgoingPorts() []BoundaryPort { return l.ports(PortOut) }

func (l Level) ports(side PortSide) []BoundaryPort {
	return slices.DeleteFunc(l.BoundaryPorts(), func(port BoundaryPort) bool { return port.Side() != side })
}
