package diagrams

import (
	"fmt"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

func (l Level) apply(change values.Change, transfer *Transfer) (Level, error) {
	switch change.Verb() {
	case "edit":
		return l.edit(change, transfer)
	case "add":
		return l.add(change, transfer)
	case "remove":
		return l.remove(change.Target(), transfer)
	case "open-child-graph":
		return l.openChild(change.Target())
	case "nest-into":
		props := cells(change.Properties())
		if err := l.checkMembers(props.value("nodes")); err != nil {
			return l, err
		}
		return l.nest(change.Target(), props.ids("nodes"), transfer)
	case "promote-out":
		return l.promote(change.Target(), transfer)
	default:
		return l, fmt.Errorf("unknown diagram change %q", change.Verb())
	}
}

func (l Level) edit(change values.Change, transfer *Transfer) (Level, error) {
	target := change.Target()
	if target == l.Ref() {
		props := l.raw().merge(change.Properties())
		if err := textCells(props, "id", "direction"); err != nil {
			return l, err
		}
		next := l.withProperties(props).ordered()
		transfer.move(target, next.Ref())
		return next, nil
	}
	entity, found := l.lookup(target.Kind(), target.ID())
	if !found {
		return l, fmt.Errorf("%s %q does not exist", target.Kind(), target.ID())
	}
	next, err := l.editedEntity(entity, change.Properties())
	if err != nil {
		return l, err
	}
	result := l.replace(entity, next)
	transfer.move(entity.Ref(), next.Ref())
	switch entity.Kind() {
	case KindNode:
		return result.rewireNode(entity.ID(), next.ID()), nil
	case KindEdge:
		return result.updateChildPorts(entity, next, transfer), nil
	default:
		return result, nil
	}
}

func (l Level) editedEntity(entity Entity, changes []values.Property) (Entity, error) {
	id, err := editedID(entity.ID(), changes, "id")
	if err != nil && (id != entity.ID() || entity.Kind() != KindEdge) {
		return Entity{}, fmt.Errorf("%s ID is empty", entity.Kind())
	}
	if _, exists := l.entityIndex(entity.Kind(), id); id != entity.ID() && exists {
		return Entity{}, fmt.Errorf("%s %q already exists", entity.Kind(), id)
	}
	props := entity.raw().merge(changes)
	if entity.Kind() == KindEdge {
		props = l.schema().editEdgeAppearance(props, changes)
	}
	next := entity.reidentify(id).withProperties(props)
	return next, l.validateEdit(next)
}

func (l Level) add(change values.Change, transfer *Transfer) (Level, error) {
	ref := change.Target()
	kind := ref.Kind()
	switch kind {
	case KindNode, KindEdge, KindGroup, KindRelation:
	default:
		return l, fmt.Errorf("cannot add %q at a level", kind)
	}
	props := cells(change.Properties())
	id := ref.ID()
	if kind == KindEdge && id == "" {
		id = nextID("e", func(id string) bool { _, found := l.Edge(id); return found })
	}
	id, err := editedID(id, props, "id")
	if err != nil {
		return l, fmt.Errorf("%s ID is empty", kind)
	}
	if _, exists := l.entityIndex(kind, id); exists {
		return l, fmt.Errorf("%s %q already exists", kind, id)
	}
	if kind == KindEdge {
		props = l.schema().editEdgeAppearance(props, props)
	}
	entity := NewEntity(values.NewRef(kind, id, l.Path()), props, nil, values.Lineage{})
	if err := l.validateEdit(entity); err != nil {
		return l, err
	}
	transfer.created(ref, entity.Ref())
	next := l.withEntities(append(l.storedEntities(), entity))
	return next.refreshOrder(kind == KindNode), nil
}

func (l Level) validateEdit(entity Entity) error {
	props := entity.raw()
	switch entity.Kind() {
	case KindNode:
		return textCells(props, "id", "label", "shape", "childLink")
	case KindEdge:
		if err := l.checkEndpoint(props.value("from"), PortIn); err != nil {
			return err
		}
		if err := l.checkEndpoint(props.value("to"), PortOut); err != nil {
			return err
		}
		return textCells(props, "id", "label", "kind", "lineStyle", "arrows", "fromSide", "toSide")
	case KindGroup:
		if err := l.checkMembers(props.value("nodeIDs")); err != nil {
			return err
		}
		return textCells(props, "id", "label", "direction")
	default:
		return nil
	}
}

func (l Level) checkEndpoint(value any, side PortSide) error {
	switch endpoint := value.(type) {
	case string:
		if l.hasEndpoint(endpoint, side) {
			return nil
		}
	case values.Ref:
		if l.hasEndpoint(endpoint.ID(), side) && l.endpointRef(endpoint.ID(), side) == endpoint {
			return nil
		}
	}
	return fmt.Errorf("node or %s port %v does not exist at %s", side, value, PathString(l.Path()))
}

func (l Level) checkMembers(value any) error {
	switch members := value.(type) {
	case nil:
	case []string:
		for _, id := range members {
			if _, ok := l.Node(id); !ok {
				return fmt.Errorf("group member %q does not exist", id)
			}
		}
	case []values.Ref:
		for _, ref := range members {
			if ref.Kind() != KindNode {
				return fmt.Errorf("group member %q is not a node", ref.ID())
			}
			if _, ok := l.Entity(ref); !ok {
				return fmt.Errorf("group member %q does not exist at %s", ref.ID(), PathString(l.Path()))
			}
		}
	default:
		return fmt.Errorf("group members need node refs or IDs")
	}
	return nil
}

func (l Level) replace(previous, next Entity) Level {
	i, _ := l.entityIndex(previous.Kind(), previous.ID())
	entities := l.storedEntities()
	entities[i] = next
	return l.withEntities(entities)
}

func (l Level) remove(ref values.Ref, transfer *Transfer) (Level, error) {
	i, ok := l.entityIndex(ref.Kind(), ref.ID())
	if !ok {
		return l, fmt.Errorf("%s %q does not exist", ref.Kind(), ref.ID())
	}
	entity := l.Entities()[i]
	entities := l.storedEntities()
	next := l.withEntities(slices.Delete(entities, i, i+1))
	switch ref.Kind() {
	case KindNode:
		return next.removeNodeWires(ref.ID(), transfer).refreshOrder(true), nil
	case KindEdge:
		return next.updateChildPorts(entity, Entity{}, transfer), nil
	default:
		return next, nil
	}
}

func (l Level) openChild(ref values.Ref) (Level, error) {
	node, ok := l.Node(ref.ID())
	if !ok || ref.Kind() != KindNode {
		return l, fmt.Errorf("not a node at %s: %q", PathString(l.Path()), ref.ID())
	}
	if node.HasChildren() {
		return l, nil
	}
	return l.replace(node, node.withChild(NewLevel(node.ChildPath(), nil))), nil
}

func (l Level) refreshOrder(refresh bool) Level {
	if !refresh {
		return l
	}
	var order []string
	for _, node := range l.Nodes() {
		order = append(order, node.ID())
	}
	return l.withProperties(l.properties.merge([]values.Property{cell("order", order)}))
}
