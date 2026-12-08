package diagrams

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

func (l Level) updateChildPorts(before, after Entity, transfer *Transfer) Level {
	if before.ID() == "" {
		return l
	}
	l = l.updateChildPort(before.FromID(), after.FromID(), before.ID(), after.ID(), PortOut, transfer)
	return l.updateChildPort(before.ToID(), after.ToID(), before.ID(), after.ID(), PortIn, transfer)
}

func (l Level) updateChildPort(nodeID, nextNodeID, edgeID, nextEdgeID string, side PortSide, transfer *Transfer) Level {
	if nodeID == nextNodeID && edgeID == nextEdgeID {
		return l
	}
	node, ok := l.Node(nodeID)
	if !ok {
		return l
	}
	child, ok := node.ChildLevel()
	if !ok {
		return l
	}
	previous := portID(side, edgeID)
	if _, shadows := child.Node(previous); shadows {
		return l
	}
	if nodeID != nextNodeID || nextEdgeID == "" {
		next := child.removePortWires(previous, side, transfer)
		return l.replace(node, node.withChild(next))
	}
	next := portID(side, nextEdgeID)
	path := child.Path()
	transfer.move(values.NewRef(KindBoundary, previous, path), values.NewRef(KindBoundary, next, path))
	child = child.renamePort(previous, next, side)
	return l.replace(node, node.withChild(child))
}

func portKey(side PortSide) string {
	if side == PortIn {
		return "from"
	}
	return "to"
}

func (l Level) removePortWires(id string, side PortSide, transfer *Transfer) Level {
	key := portKey(side)
	var removed []Entity
	entities := slices.DeleteFunc(l.storedEntities(), func(entity Entity) bool {
		if entity.Kind() != KindEdge || entity.raw().text(key) != id {
			return false
		}
		removed = append(removed, entity)
		return true
	})
	l = l.withEntities(entities)
	for _, edge := range removed {
		l = l.updateChildPorts(edge, Entity{}, transfer)
	}
	return l
}

func (l Level) renamePort(id, next string, side PortSide) Level {
	key := portKey(side)
	entities := l.storedEntities()
	for i, entity := range entities {
		if entity.Kind() == KindEdge {
			entities[i] = renameStringRelation(entity, key, id, next)
		}
	}
	return l.withEntities(entities)
}
