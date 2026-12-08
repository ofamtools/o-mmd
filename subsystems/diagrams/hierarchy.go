package diagrams

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

	"ofam.dev/o-mmd/subsystems/values"
)

func (l Level) nest(ref values.Ref, ids []string, transfer *Transfer) (Level, error) {
	container, ok := l.Node(ref.ID())
	if !ok || ref.Kind() != KindNode {
		return l, fmt.Errorf("missing container %q at %s", ref.ID(), PathString(l.Path()))
	}
	if len(ids) == 0 {
		return l, nil
	}
	child, present := container.ChildLevel()
	if !present {
		child = NewLevel(container.ChildPath(), nil).boundChild(l, container.ID())
	}
	moved, err := l.nestingNodes(child, container.ID(), ids)
	if err != nil {
		return l, err
	}
	updated, inside := l.nestEdges(container.ID(), moved, transfer)
	container, _ = updated.Node(container.ID())
	if current, ok := container.ChildLevel(); ok {
		child = current
	}
	updated, child = moveSelection(updated, child, moved, transfer)
	child = child.appendMovedEdges(inside, moved, transfer)
	return updated.replace(container, container.withChild(child)), nil
}

func (l Level) nestingNodes(child Level, container string, ids []string) (map[string]bool, error) {
	moved := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == container {
			return nil, fmt.Errorf("cannot nest node %q inside itself", id)
		}
		if _, ok := l.Node(id); !ok {
			return nil, fmt.Errorf("node %q does not exist at %s", id, PathString(l.Path()))
		}
		if _, exists := child.Node(id); exists {
			return nil, fmt.Errorf("node %q already exists at %s", id, PathString(child.Path()))
		}
		moved[id] = true
	}
	return moved, nil
}

func (l Level) nestEdges(container string, moved map[string]bool, transfer *Transfer) (Level, []Entity) {
	edges := l.Edges()
	candidates := slices.DeleteFunc(slices.Clone(edges), func(edge Entity) bool {
		return moved[edge.FromID()] || moved[edge.ToID()]
	})
	var inside, kept []Entity
	for _, edge := range edges {
		from, to := moved[edge.FromID()], moved[edge.ToID()]
		switch {
		case from && to:
			inside = append(inside, edge)
		case from || to:
			rewired := edge.withProperty("to", container)
			if from {
				rewired = edge.withProperty("from", container)
			}
			next, add := nestWire(rewired, candidates)
			l = l.updateChildPorts(edge, next, transfer)
			if add {
				candidates = append(candidates, next)
				kept = append(kept, next)
			} else if next.ID() != "" {
				transfer.move(edge.Ref(), next.Ref())
			}
		default:
			kept = append(kept, edge)
		}
	}
	return l.replaceEdges(kept), inside
}

func nestWire(edge Entity, existing []Entity) (Entity, bool) {
	if edge.FromID() == edge.ToID() {
		return Entity{}, false
	}
	for _, candidate := range existing {
		if sameWire(candidate, edge) {
			return candidate, false
		}
	}
	return edge, true
}

func sameWire(a, b Entity) bool {
	return a.FromID() == b.FromID() && a.ToID() == b.ToID() && a.EdgeKind() == b.EdgeKind() &&
		a.Label() == b.Label() && reflect.DeepEqual(edgeExtras(a), edgeExtras(b))
}

func edgeExtras(edge Entity) map[string]any {
	extras := make(map[string]any)
	for _, p := range edge.raw() {
		switch p.Key() {
		case "id", "from", "to", "label", "kind":
		default:
			extras[p.Key()] = p.Value()
		}
	}
	return extras
}

func (l Level) promote(ref values.Ref, transfer *Transfer) (Level, error) {
	segments := ref.Path().Segments()
	segment := segments[len(segments)-1]
	containerID := segment.Ref().ID()
	child, ok := l.Child(segment)
	if !ok {
		return l, fmt.Errorf("node %q has no child level", containerID)
	}
	if _, exists := l.Node(ref.ID()); exists {
		return l, fmt.Errorf("node %q already exists at %s", ref.ID(), PathString(l.Path()))
	}
	if _, exists := child.Node(ref.ID()); !exists {
		return l, fmt.Errorf("node %q does not exist at %s", ref.ID(), PathString(ref.Path()))
	}
	child, lifted := child.promoteEdges(ref.ID(), containerID, transfer)
	moved := map[string]bool{ref.ID(): true}
	child, parent := moveSelection(child, l, moved, transfer)
	parent = parent.appendMovedEdges(lifted, moved, transfer)
	container, _ := parent.Node(containerID)
	return parent.replace(container, container.withChild(child)), nil
}

func (l Level) promoteEdges(id, container string, transfer *Transfer) (Level, []Entity) {
	var lifted, kept []Entity
	for _, edge := range l.Edges() {
		next, lift := l.liftedWire(edge, id, container)
		if !lift {
			kept = append(kept, edge)
			continue
		}
		l = l.updateChildPorts(edge, next, transfer)
		lifted = append(lifted, next)
	}
	return l.replaceEdges(kept), lifted
}

func (l Level) liftedWire(edge Entity, node, container string) (Entity, bool) {
	switch {
	case edge.FromID() == node && edge.ToID() == node:
		return edge, true
	case edge.FromID() == node:
		return edge.withProperty("to", l.promotedPeer(edge.ToID(), container, PortOut)), true
	case edge.ToID() == node:
		return edge.withProperty("from", l.promotedPeer(edge.FromID(), container, PortIn)), true
	default:
		return edge, false
	}
}

func (l Level) promotedPeer(id, container string, side PortSide) string {
	if _, ok := l.Node(id); !ok {
		if port, found := l.port(id, side); found {
			return port.raw().text("endpoint")
		}
	}
	return container
}

func moveSelection(from, to Level, moved map[string]bool, transfer *Transfer) (Level, Level) {
	source := from.storedEntities()
	destination := to.storedEntities()
	var kept []Entity
	for _, entity := range source {
		switch {
		case entity.Kind() == KindNode && moved[entity.ID()]:
			transfer.move(values.NewRef(KindNode, entity.ID(), from.Path()), values.NewRef(KindNode, entity.ID(), to.Path()))
			destination = append(destination, entity)
		case entity.Kind() == KindGroup:
			kept, destination = moveGroup(entity, kept, destination, from.Path(), to.Path(), moved, transfer)
		default:
			kept = append(kept, entity)
		}
	}
	return from.withEntities(kept).refreshOrder(true), to.withEntities(destination).refreshOrder(true)
}

func moveGroup(group Entity, source, destination []Entity, from, to values.Path, moved map[string]bool, transfer *Transfer) ([]Entity, []Entity) {
	members := group.Members()
	if len(members) == 0 || slices.ContainsFunc(members, func(id string) bool { return !moved[id] }) {
		return append(source, trimMembers(group, moved)), destination
	}
	id := group.ID()
	exists := func(id string) bool {
		return slices.ContainsFunc(destination, func(entity Entity) bool { return entity.Kind() == KindGroup && entity.ID() == id })
	}
	if exists(id) {
		id = nextID(id+"-", exists)
	}
	transfer.move(values.NewRef(KindGroup, group.ID(), from), values.NewRef(KindGroup, id, to))
	return source, append(destination, group.reidentify(id).withProperty("id", id))
}

func (l Level) replaceEdges(edges []Entity) Level {
	entities := slices.DeleteFunc(l.storedEntities(), func(entity Entity) bool { return entity.Kind() == KindEdge })
	return l.withEntities(append(entities, edges...))
}

func (l Level) appendMovedEdges(edges []Entity, moved map[string]bool, transfer *Transfer) Level {
	used := make(map[string]bool)
	for _, edge := range l.Edges() {
		used[edge.ID()] = true
	}
	reserved := make(map[string]bool)
	for _, edge := range edges {
		reserved[edge.ID()] = true
	}
	var lifted []Entity
	for _, edge := range edges {
		next := edge
		if edge.ID() == "" || used[edge.ID()] {
			id := nextID("e", func(id string) bool { return used[id] || reserved[id] })
			next = edge.reidentify(id).withProperty("id", id)
			l = l.rewireMovedEdge(edge, next, moved, transfer)
		}
		used[next.ID()] = true
		transfer.move(edge.Ref(), values.NewRef(KindEdge, next.ID(), l.Path()))
		lifted = append(lifted, next)
	}
	return l.withEntities(append(l.storedEntities(), lifted...))
}

func (l Level) rewireMovedEdge(before, next Entity, moved map[string]bool, transfer *Transfer) Level {
	if before.ID() == "" {
		return l
	}
	if id := next.FromID(); moved[id] {
		l = l.updateChildPort(id, id, before.ID(), next.ID(), PortOut, transfer)
	}
	if id := next.ToID(); moved[id] {
		l = l.updateChildPort(id, id, before.ID(), next.ID(), PortIn, transfer)
	}
	return l
}

func nextID(prefix string, used func(string) bool) string {
	for number := 1; ; number++ {
		id := prefix + strconv.Itoa(number)
		if !used(id) {
			return id
		}
	}
}
