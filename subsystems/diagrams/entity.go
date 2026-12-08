package diagrams

import (
	"slices"
	"strconv"

	"ofam.dev/o-mmd/subsystems/values"
)

// Entity is the same property scope for every graph record.
type Entity struct {
	ref        values.Ref
	properties cells
	child      *Level
	lineage    values.Lineage
	level      *Level
}

func NewEntity(ref values.Ref, properties []values.Property, child *Level, lineage values.Lineage) Entity {
	if child != nil {
		snapshot := child.unbound()
		child = &snapshot
	}
	return Entity{ref: ref, properties: slices.Clone(properties), child: child, lineage: lineage}
}

func (e Entity) Ref() values.Ref {
	if e.level == nil {
		return e.ref
	}
	return values.NewRef(e.ref.Kind(), e.ref.ID(), e.level.Path())
}

func (e Entity) ID() string   { return e.Ref().ID() }
func (e Entity) Kind() string { return e.Ref().Kind() }

// StoredProperties returns supplied values before defaults or relation projection.
func (e Entity) StoredProperties() []values.Property { return slices.Clone(e.properties) }

// StoredLineage returns only the explicitly supplied outgoing relations.
func (e Entity) StoredLineage() values.Lineage { return suppliedLineage(e.properties, e.lineage) }

func (e Entity) raw() cells                    { return e.properties }
func (e Entity) storedLineage() values.Lineage { return suppliedLineage(e.properties, e.lineage) }
func (e Entity) childStorage() *Level          { return e.child }
func (e Entity) bound(l Level) Entity          { e.level = &l; return e }

func (e Entity) withChild(child Level) Entity              { child = child.unbound(); e.child = &child; return e }
func (e Entity) withProperties(props cells) Entity         { e.properties = props; return e }
func (e Entity) withLineage(lineage values.Lineage) Entity { e.lineage = lineage; return e }
func (e Entity) reidentify(id string) Entity {
	e.ref = values.NewRef(e.ref.Kind(), id, e.ref.Path())
	return e
}

func (e Entity) Properties() []values.Property {
	props := e.project()
	if e.level != nil {
		return e.level.schema().properties(e.Kind(), props)
	}
	return props
}

func (e Entity) Property(key string) (values.Property, bool) {
	return cells(e.Properties()).property(key)
}

func (e Entity) ChildLevel() (Level, bool) {
	if !e.HasChildren() {
		return Level{}, false
	}
	if e.level == nil {
		return *e.child, true
	}
	return e.child.boundChild(*e.level, e.ID()), true
}

func (e Entity) HasChildren() bool      { return e.child != nil }
func (e Entity) ChildLink() string      { return e.properties.text("childLink") }
func (e Entity) IsLinked() bool         { return e.ChildLink() != "" }
func (e Entity) CanZoomIn() bool        { return e.HasChildren() || e.IsLinked() }
func (e Entity) ChildPath() values.Path { return ChildPath(e.Ref().Path(), e.ID()) }

func (e Entity) Label() string     { return e.properties.text("label") }
func (e Entity) FromID() string    { return e.properties.text("from") }
func (e Entity) ToID() string      { return e.properties.text("to") }
func (e Entity) Class() string     { return e.properties.text("class") }
func (e Entity) Members() []string { return e.properties.ids("nodeIDs") }

func (e Entity) Shape() string {
	if shape := e.properties.text("shape"); shape != "" || e.level == nil {
		return shape
	}
	return e.level.shape(e.Class())
}

func (e Entity) EdgeKind() string {
	if kind := e.properties.text("kind"); kind != "" || e.level == nil {
		return kind
	}
	schema := e.level.schema()
	if kind := schema.defaultText(KindEdge, "kind"); kind != "" {
		return kind
	}
	return schema.first("edge-kind").Ref().ID()
}

func (e Entity) Offset() (int, int) {
	return propertyInt(e.properties.value("offsetX")), propertyInt(e.properties.value("offsetY"))
}

func propertyInt(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case float64:
		return int(number)
	case string:
		n, _ := strconv.Atoi(number)
		return n
	default:
		return 0
	}
}

func (e Entity) project() cells {
	props := withLineage(slices.Clone(e.properties), e.lineage)
	if _, present := props.property("id"); !present {
		props = append([]values.Property{cell("id", e.ID())}, props...)
	}
	if e.level == nil {
		return props
	}
	switch e.Kind() {
	case KindNode:
		return props.merge([]values.Property{cell("shape", e.Shape()), cell("class", localRef(KindStyle, e.Class()))})
	case KindEdge:
		return props.merge([]values.Property{
			cell("kind", e.EdgeKind()),
			cell("from", e.endpoint("from", PortIn)),
			cell("to", e.endpoint("to", PortOut)),
		})
	case KindGroup:
		return props.merge([]values.Property{cell("nodeIDs", e.memberRefs())})
	default:
		return props
	}
}

func (e Entity) endpoint(key string, side PortSide) values.Ref {
	if ref, ok := e.properties.value(key).(values.Ref); ok {
		return ref
	}
	return e.level.endpointRef(e.properties.text(key), side)
}

func (e Entity) memberRefs() []values.Ref {
	if refs, ok := e.properties.value("nodeIDs").([]values.Ref); ok {
		return refs
	}
	var members []values.Ref
	for _, id := range e.Members() {
		members = append(members, values.NewRef(KindNode, id, e.Ref().Path()))
	}
	return members
}

func (e Entity) Lineage() values.Lineage {
	out := e.StoredLineage().Outgoing()
	if out == nil {
		out = make(map[int][]values.Ref)
	}
	out[0] = append(out[0], refsOf(e.project())...)
	if e.level != nil {
		e.level.inherit(out)
	}
	return values.NewLineage(out)
}

func refsOf(props cells) []values.Ref {
	var refs []values.Ref
	for _, p := range props {
		refs = append(refs, propertyRefs(p.Value())...)
	}
	return refs
}

func propertyRefs(value any) []values.Ref {
	switch relation := value.(type) {
	case values.Ref:
		if relation.ID() != "" || relation.Kind() == KindLevel || relation.Kind() == KindDiagram {
			return []values.Ref{relation}
		}
	case []values.Ref:
		return relation
	}
	return nil
}

func (e Entity) IsDangling() bool {
	return e.level != nil && e.Kind() == KindEdge &&
		(e.level.checkEndpoint(e.properties.value("from"), PortIn) != nil || e.level.checkEndpoint(e.properties.value("to"), PortOut) != nil)
}

func (e Entity) unbound() Entity { e.level = nil; return e }

func (e Entity) withProperty(key string, value any) Entity {
	prop, _ := e.properties.property(key)
	return e.withProperties(e.properties.merge([]values.Property{values.NewProperty(key, value, prop.Editor())}))
}

// Incoming lists local edges directed into this node.
func (e Entity) Incoming() []Entity {
	if e.level == nil {
		return nil
	}
	return e.level.incoming(e.ID())
}

// Outgoing lists local edges originating at this node.
func (e Entity) Outgoing() []Entity {
	if e.level == nil {
		return nil
	}
	return e.level.outgoing(e.ID())
}
