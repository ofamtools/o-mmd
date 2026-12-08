package diagrams

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

type Level struct {
	path       values.Path
	entities   []Entity
	index      map[values.Ref]int
	properties cells
	lineage    values.Lineage
	parent     *Level
	diagram    *Diagram
	container  string
}

func NewLevel(path values.Path, entities []Entity) Level {
	return Level{path: path}.withEntities(entities)
}

func (l Level) withEntities(entities []Entity) Level {
	l.entities = slices.Clone(entities)
	l.index = make(map[values.Ref]int, len(entities))
	for i, entity := range entities {
		l.entities[i] = entity.unbound()
		key := localRef(entity.Kind(), entity.ID())
		if _, exists := l.index[key]; !exists {
			l.index[key] = i
		}
	}
	return l
}

func (l Level) withProperties(props cells) Level         { l.properties = props; return l }
func (l Level) withLineage(lineage values.Lineage) Level { l.lineage = lineage; return l }
func (l Level) storedLineage() values.Lineage            { return suppliedLineage(l.properties, l.lineage) }

// WithProperties supplies level metadata alongside the immutable entities.
func (l Level) WithProperties(props []values.Property) Level {
	return l.withProperties(slices.Clone(props)).ordered()
}

// StoredProperties returns supplied values including the raw direction override.
func (l Level) StoredProperties() []values.Property { return slices.Clone(l.properties) }

func (l Level) ordered() Level {
	order := l.properties.ids("order")
	if len(order) == 0 {
		return l
	}
	ranks := make(map[string]int, len(order))
	for i, id := range order {
		if _, present := ranks[id]; !present {
			ranks[id] = i + 1
		}
	}
	rank := func(e Entity) int {
		if e.Kind() != KindNode {
			return len(order) + 2
		}
		if index := ranks[e.ID()]; index > 0 {
			return index
		}
		return len(order) + 1
	}
	entities := l.storedEntities()
	slices.SortStableFunc(entities, func(a, b Entity) int { return rank(a) - rank(b) })
	return l.withEntities(entities)
}

func (l Level) raw() cells               { return l.properties }
func (l Level) storedEntities() []Entity { return slices.Clone(l.entities) }

func (l Level) boundRoot(diagram Diagram) Level {
	l.path, l.parent, l.diagram = values.Path{}, nil, &diagram
	return l
}

func (l Level) boundChild(parent Level, container string) Level {
	l.path, l.parent, l.diagram = ChildPath(parent.Path(), container), &parent, parent.diagram
	l.container = container
	return l
}

func (l Level) Path() values.Path { return l.path }
func (l Level) Ref() values.Ref {
	return values.NewRef(KindLevel, l.properties.text("id"), l.path)
}
func (l Level) Properties() []values.Property {
	props := l.properties
	if _, present := props.property("id"); !present {
		props = append(slices.Clone(props), cell("id", l.Ref().ID()))
	}
	props = props.merge([]values.Property{cell("direction", string(l.Direction()))})
	return l.schema().properties(KindLevel, withLineage(props, l.lineage))
}

func (l Level) scope() Entity {
	return NewEntity(l.Ref(), l.Properties(), nil, l.storedLineage())
}

func (l Level) schema() schema {
	if l.diagram != nil {
		return l.diagram.schema()
	}
	return schema{}
}

func (l Level) shape(class string) string {
	if l.diagram != nil {
		if style, ok := l.diagram.Class(class); ok {
			if shape := cells(style.Properties()).text("defaultShape"); shape != "" {
				return shape
			}
		}
	}
	if shape := l.schema().defaultText(KindNode, "shape"); shape != "" {
		return shape
	}
	return l.schema().first("shape").Ref().ID()
}

func (l Level) Direction() Direction {
	if current := l.properties.text("direction"); current != "" {
		return Direction(current)
	}
	if l.parent != nil {
		return l.parent.Direction()
	}
	if l.diagram != nil {
		return l.diagram.Direction()
	}
	return ""
}

func (l Level) Parent() (Level, bool) {
	if l.parent == nil {
		return Level{}, false
	}
	return *l.parent, true
}

func (l Level) ParentNode() (Entity, bool) {
	if parent, ok := l.Parent(); ok {
		return parent.Node(l.container)
	}
	return Entity{}, false
}

func (l Level) inherit(out map[int][]values.Ref) {
	for current, depth := l, 1; ; depth += 2 {
		for declared, refs := range current.storedLineage().Outgoing() {
			out[depth+declared] = append(out[depth+declared], refs...)
		}
		out[depth] = append(out[depth], refsOf(current.raw())...)
		parentNode, ok := current.ParentNode()
		if !ok {
			current.inheritDiagram(out, depth+1)
			break
		}
		for declared, refs := range parentNode.storedLineage().Outgoing() {
			out[depth+1+declared] = append(out[depth+1+declared], refs...)
		}
		out[depth+1] = append(out[depth+1], refsOf(parentNode.project())...)
		current, _ = current.Parent()
	}
}

func (l Level) Entities() []Entity {
	out := l.storedEntities()
	for i, entity := range out {
		out[i] = entity.bound(l)
	}
	return out
}

func (l Level) entityIndex(kind, id string) (int, bool) {
	i, ok := l.index[localRef(kind, id)]
	return i, ok
}

func (l Level) lookup(kind, id string) (Entity, bool) {
	if i, ok := l.entityIndex(kind, id); ok {
		return l.entities[i].bound(l), true
	}
	return Entity{}, false
}

func (l Level) Entity(ref values.Ref) (Entity, bool) {
	if ref.Path() != l.path {
		return Entity{}, false
	}
	if ref == l.Ref() {
		return l.scope(), true
	}
	if ref.Kind() == KindBoundary {
		for _, port := range l.BoundaryPorts() {
			if port.Ref() == ref {
				return port, true
			}
		}
		return Entity{}, false
	}
	return l.lookup(ref.Kind(), ref.ID())
}

func (l Level) Child(segment values.Segment) (Level, bool) {
	entity, ok := l.Entity(segment.Ref())
	if !ok || entity.Kind() != KindNode {
		return Level{}, false
	}
	return entity.ChildLevel()
}

func (l Level) collection(kind string) []Entity {
	var out []Entity
	for _, entity := range l.entities {
		if entity.Kind() == kind {
			out = append(out, entity.bound(l))
		}
	}
	return out
}

func (l Level) Node(id string) (Entity, bool)  { return l.lookup(KindNode, id) }
func (l Level) Edge(id string) (Entity, bool)  { return l.lookup(KindEdge, id) }
func (l Level) Group(id string) (Entity, bool) { return l.lookup(KindGroup, id) }
func (l Level) Nodes() []Entity                { return l.collection(KindNode) }
func (l Level) Edges() []Entity                { return l.collection(KindEdge) }

// Relations returns graph-scoped relationship records in data order.
func (l Level) Relations() []Entity { return l.collection(KindRelation) }

func (l Level) Groups() []Entity { return l.collection(KindGroup) }
func (l Level) Empty() bool      { return len(l.entities) == 0 }

func (l Level) incoming(id string) []Entity {
	return slices.DeleteFunc(l.Edges(), func(edge Entity) bool { return edge.ToID() != id })
}

func (l Level) outgoing(id string) []Entity {
	return slices.DeleteFunc(l.Edges(), func(edge Entity) bool { return edge.FromID() != id })
}

func (l Level) unbound() Level {
	l.parent, l.diagram = nil, nil
	l.container = ""
	return l
}

// Class resolves a local style definition before falling back to the catalog.
func (l Level) Class(id string) (values.Definition, bool) {
	if l.diagram == nil {
		return values.Definition{}, false
	}
	return l.diagram.Class(id)
}

func (l Level) inheritDiagram(out map[int][]values.Ref, depth int) {
	if l.diagram == nil {
		return
	}
	diagram := l.diagram.scope()
	for declared, refs := range diagram.Lineage().Outgoing() {
		out[depth+declared] = append(out[depth+declared], refs...)
	}
}
