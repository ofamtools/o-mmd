package diagrams

import (
	"slices"
	"strconv"

	"ofam.dev/o-mmd/subsystems/values"
)

type PortSide string

const (
	PortIn  PortSide = "in"
	PortOut PortSide = "out"
)

func portID(side PortSide, edgeID string) string { return string(side) + ":" + edgeID }

func (l Level) BoundaryPorts() []Entity {
	parent, ok := l.Parent()
	if !ok {
		return nil
	}
	var ports []Entity
	seen := make(map[string]bool)
	for i, edge := range parent.Edges() {
		if edge.ToID() == l.container {
			ports = append(ports, l.boundaryPort(PortIn, edge, i, seen))
		}
		if edge.FromID() == l.container {
			ports = append(ports, l.boundaryPort(PortOut, edge, i, seen))
		}
	}
	return ports
}

func (l Level) boundaryPort(side PortSide, edge Entity, index int, seen map[string]bool) Entity {
	id := portID(side, edge.ID())
	if edge.ID() == "" || seen[id] {
		id += ":" + strconv.Itoa(index)
		for seen[id] {
			id += ":"
		}
		for seen[id] {
			id += ":"
		}
	}
	seen[id] = true
	peerID := edge.ToID()
	if side == PortIn {
		peerID = edge.FromID()
	}
	parent, _ := l.Parent()
	peer := parent.endpointNode(peerID, side)
	label := edge.Label()
	if label == "" {
		label = peer.Label()
	}
	if label == "" {
		label = peerID
	}
	ref := values.NewRef(KindBoundary, id, l.path)
	return NewEntity(ref, []values.Property{
		cell("id", id), cell("side", string(side)), cell("label", label),
		cell("edge", edge.Ref()), cell("external", peer.Ref()), cell("endpoint", peerID),
	}, nil, values.Lineage{}).bound(l)
}

func (l Level) endpointNode(id string, side PortSide) Entity {
	if node, ok := l.Node(id); ok {
		return node
	}
	port, ok := l.port(id, side)
	if !ok {
		return Entity{}
	}
	if l.diagram != nil {
		ref, _ := port.raw().value("external").(values.Ref)
		resolved, _ := Inspect(*l.diagram, ref)
		return resolved
	}
	return Entity{}
}

func (l Level) port(id string, side PortSide) (Entity, bool) {
	for _, port := range l.BoundaryPorts() {
		if port.ID() == id && port.raw().text("side") == string(side) {
			return port, true
		}
	}
	return Entity{}, false
}

func (l Level) endpointRef(id string, side PortSide) values.Ref {
	if _, ok := l.Node(id); !ok && id != "" {
		if port, exists := l.port(id, side); exists {
			return port.Ref()
		}
	}
	return values.NewRef(KindNode, id, l.path)
}

func (l Level) hasEndpoint(id string, side PortSide) bool {
	if id == "" {
		return false
	}
	if _, ok := l.Node(id); ok {
		return true
	}
	_, ok := l.port(id, side)
	return ok
}

func (l Level) IncomingPorts() []Entity { return l.ports(PortIn) }
func (l Level) OutgoingPorts() []Entity { return l.ports(PortOut) }

func (l Level) ports(side PortSide) []Entity {
	return slices.DeleteFunc(l.BoundaryPorts(), func(port Entity) bool { return port.raw().text("side") != string(side) })
}
