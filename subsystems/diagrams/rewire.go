package diagrams

import (
	"reflect"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

func (l Level) rewireNode(id, nextID string) Level {
	if id == nextID {
		return l
	}
	entities := l.storedEntities()
	for i, entity := range entities {
		switch entity.Kind() {
		case KindEdge:
			entity = renameStringRelation(entity, "from", id, nextID)
			entity = renameStringRelation(entity, "to", id, nextID)
		case KindGroup:
			entity = renameMember(entity, id, nextID)
		}
		entities[i] = entity
	}
	return l.withEntities(entities).refreshOrder(true)
}

func renameStringRelation(entity Entity, key, id, next string) Entity {
	if value, ok := entity.raw().value(key).(string); ok && value == id {
		return entity.withProperty(key, next)
	}
	return entity
}

func renameMember(group Entity, id, next string) Entity {
	if members, ok := group.raw().value("nodeIDs").([]string); ok && slices.Contains(members, id) {
		for i, member := range members {
			if member == id {
				members[i] = next
			}
		}
		return group.withProperty("nodeIDs", members)
	}
	return group
}

func (l Level) removeNodeWires(id string, transfer *Transfer) Level {
	entities := l.storedEntities()
	kept := make([]Entity, 0, len(entities))
	for _, entity := range entities {
		if entity.Kind() == KindEdge && (entity.FromID() == id || entity.ToID() == id) {
			continue
		}
		if entity.Kind() == KindGroup {
			entity = trimMembers(entity, map[string]bool{id: true})
		}
		kept = append(kept, entity)
	}
	next := l.withEntities(kept)
	for _, edge := range l.Edges() {
		if edge.FromID() == id || edge.ToID() == id {
			next = next.updateChildPorts(edge, Entity{}, transfer)
		}
	}
	return next
}

func trimMembers(group Entity, removed map[string]bool) Entity {
	switch members := group.raw().value("nodeIDs").(type) {
	case []string:
		return group.withProperty("nodeIDs", slices.DeleteFunc(members, func(id string) bool { return removed[id] }))
	case []values.Ref:
		return group.withProperty("nodeIDs", slices.DeleteFunc(members, func(ref values.Ref) bool { return removed[ref.ID()] }))
	default:
		return group
	}
}

func (d Diagram) rewriteRelations(transfer Transfer) Diagram {
	if transfer.Empty() {
		return d
	}
	root := d.Root().rewriteRelations(transfer)
	styles := d.styleEntities()
	for i, style := range styles {
		styles[i] = style.rewriteRelations(transfer)
	}
	return d.withRoot(root.unbound()).withProperties(transfer.properties(d.raw())).
		withClasses(styles).withLineage(transfer.lineage(d.lineage))
}

func (l Level) rewriteRelations(transfer Transfer) Level {
	var updated []Entity
	for i, entity := range l.Entities() {
		next := entity.rewriteRelations(transfer)
		if child, ok := entity.ChildLevel(); ok {
			rebased := child.rewriteRelations(transfer)
			if !rebased.sameStorage(child) {
				next = next.withChild(rebased)
			}
		}
		if !next.sameStorage(entity) {
			if updated == nil {
				updated = l.storedEntities()
			}
			updated[i] = next
		}
	}
	if updated != nil {
		l = l.withEntities(updated)
	}
	props := transfer.properties(l.raw())
	lineage := transfer.lineage(l.lineage)
	return l.withProperties(props).withLineage(lineage)
}

func (e Entity) rewriteRelations(transfer Transfer) Entity {
	return e.withProperties(transfer.properties(e.raw())).withLineage(transfer.lineage(e.lineage))
}

func (e Entity) sameStorage(other Entity) bool {
	return e.child == other.child && reflect.DeepEqual(e.properties, other.properties) && reflect.DeepEqual(e.lineage, other.lineage)
}

func (l Level) sameStorage(other Level) bool {
	return slices.EqualFunc(l.entities, other.entities, Entity.sameStorage) &&
		reflect.DeepEqual(l.properties, other.properties) && reflect.DeepEqual(l.lineage, other.lineage)
}

func rewriteStyleName(level Level, previous, next string) Level {
	var updated []Entity
	for i, old := range level.Entities() {
		entity := old
		if old.Kind() == KindNode {
			entity = renameStringRelation(entity, "class", previous, next)
			if child, ok := old.ChildLevel(); ok {
				rebased := rewriteStyleName(child, previous, next)
				if !rebased.sameStorage(child) {
					entity = entity.withChild(rebased)
				}
			}
		}
		if !entity.sameStorage(old) {
			if updated == nil {
				updated = level.storedEntities()
			}
			updated[i] = entity
		}
	}
	if updated != nil {
		return level.withEntities(updated)
	}
	return level
}
