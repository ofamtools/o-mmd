package diagrams

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

type Inspector struct {
	graph Diagram
}

func NewInspector(graph Diagram) Inspector { return Inspector{graph: graph} }

func (i Inspector) Resolve(ref values.Ref) (Entity, bool) {
	if ref == i.graph.Ref() {
		return i.graph.scope(), true
	}
	if ref.Kind() == KindStyle && ref.Path().IsRoot() {
		if style, ok := i.graph.Class(ref.ID()); ok {
			return NewEntity(ref, i.graph.schema().properties(KindStyle, cells(style.Properties())), nil, values.Lineage{}), true
		}
		return Entity{}, false
	}
	level, ok := i.graph.Level(ref.Path())
	if !ok {
		return Entity{}, false
	}
	return level.Entity(ref)
}

func (i Inspector) Diagnostics() []values.Diagnostic {
	var out []values.Diagnostic
	out = append(out, i.graph.dialectDiagnostics()...)
	i.graph.walk(func(l Level) { out = append(out, l.Diagnostics()...) }, func(entity Entity, cycle bool) {
		if cycle {
			out = append(out, diagnostic(SeverityError, "child-cycle", entity.Ref(), fmt.Sprintf("Node %q links to an ancestor graph", entity.ID())))
		}
	})
	return out
}

func diagnostic(severity, code string, ref values.Ref, message string) values.Diagnostic {
	location := values.NewLocation(ref.Kind(), ref.ID(), PathString(ref.Path()))
	return values.NewDiagnostic(severity, values.NewSpan(location, values.Point{}, values.Point{}), code+": "+message)
}

func (d Diagram) dialectDiagnostics() []values.Diagnostic {
	if d.catalog.first("dialect").Ref().ID() == "" {
		return nil
	}
	var out []values.Diagnostic
	if _, ok := d.catalog.matching("dialect", d.Dialect()); !ok {
		out = append(out, diagnostic(SeverityWarning, "unknown-dialect", d.Ref(), fmt.Sprintf("Dialect %q is outside the registry", d.Dialect())))
	}
	if !d.knownDirection(string(d.Direction())) {
		out = append(out, diagnostic(SeverityWarning, "unknown-direction", d.Ref(), fmt.Sprintf("Diagram direction %q is outside the registry", d.Direction())))
	}
	return out
}

func (d Diagram) knownDirection(direction string) bool {
	allowed := cells(d.dialect().Properties()).ids("directions")
	return direction == "" || len(allowed) == 0 || slices.Contains(allowed, direction)
}

func (d Diagram) Valid() bool { return firstError(Validate(d)) == nil }
func (l Level) Valid() bool   { return firstError(l.Diagnostics()) == nil }

func firstError(diagnostics []values.Diagnostic) error {
	for _, finding := range diagnostics {
		if finding.Severity() == SeverityError {
			return fmt.Errorf("%s at %s", finding.Message(), finding.Span().Location().Origin())
		}
	}
	return nil
}

func (l Level) Diagnostics() []values.Diagnostic {
	var out []values.Diagnostic
	if direction := l.properties.text("direction"); l.diagram != nil && !l.diagram.knownDirection(direction) {
		out = append(out, diagnostic(SeverityWarning, "unknown-direction", l.Ref(), fmt.Sprintf("Level direction %q is outside the registry", direction)))
	}
	out = append(out, l.collectionDiagnostics(l.Nodes(), "Node", l.nodeDiagnostics)...)
	out = append(out, l.collectionDiagnostics(l.Edges(), "Edge", l.edgeDiagnostics)...)
	out = append(out, l.collectionDiagnostics(l.Groups(), "Group", l.groupDiagnostics)...)
	out = append(out, l.collectionDiagnostics(l.Relations(), "Relation", l.relationDiagnostics)...)
	return out
}

func (l Level) collectionDiagnostics(entities []Entity, label string, inspect func(Entity) []values.Diagnostic) []values.Diagnostic {
	var out []values.Diagnostic
	seen := make(map[string]bool, len(entities))
	for _, entity := range entities {
		id := entity.ID()
		if entity.Kind() == KindNode {
			if _, present := entity.raw().property("id"); present {
				id = entity.raw().text("id")
			}
		}
		out = append(out, identityDiagnostics(entity, id, label, seen)...)
		out = append(out, inspect(entity)...)
	}
	return out
}

func identityDiagnostics(entity Entity, id, label string, seen map[string]bool) []values.Diagnostic {
	ref := entity.Ref()
	kind := ref.Kind()
	var out []values.Diagnostic
	empty := strings.TrimSpace(id) == ""
	if empty {
		severity := SeverityError
		if kind == KindEdge {
			severity = SeverityWarning
		}
		out = append(out, diagnostic(severity, "empty-"+kind+"-id", ref, label+" ID is empty"))
	}
	if kind == KindNode && id != ref.ID() {
		out = append(out, diagnostic(SeverityError, "node-id-mismatch", ref, fmt.Sprintf("Node key %q differs from its ID %q", ref.ID(), id)))
	}
	if seen[id] && !(kind == KindEdge && empty) {
		out = append(out, diagnostic(SeverityError, "duplicate-"+kind+"-id", ref, fmt.Sprintf("%s ID %q repeats at this level", label, id)))
	}
	seen[id] = true
	return out
}

func (l Level) nodeDiagnostics(node Entity) []values.Diagnostic {
	ref := node.Ref()
	var out []values.Diagnostic
	if strings.TrimSpace(node.Label()) == "" {
		out = append(out, diagnostic(SeverityWarning, "empty-node-label", ref, "Node label is empty"))
	}
	s := l.schema()
	if _, ok := s.matching("shape", node.Shape()); !ok && s.first("shape").Ref().ID() != "" {
		out = append(out, diagnostic(SeverityWarning, "unknown-shape", ref, fmt.Sprintf("Shape %q is outside the registry", node.Shape())))
	}
	if l.diagram != nil && node.Class() != "" {
		if _, ok := l.diagram.Class(node.Class()); !ok {
			out = append(out, diagnostic(SeverityWarning, "unknown-class", ref, fmt.Sprintf("Class %q has no definition", node.Class())))
		}
	}
	return out
}

func (l Level) edgeDiagnostics(edge Entity) []values.Diagnostic {
	ref := edge.Ref()
	var out []values.Diagnostic
	if edge.IsDangling() {
		out = append(out, diagnostic(SeverityError, "dangling-edge", ref, fmt.Sprintf("Edge %q references a missing endpoint (%q to %q)", edge.ID(), edge.FromID(), edge.ToID())))
	}
	s := l.schema()
	if _, ok := s.matching("edge-kind", edge.EdgeKind()); !ok && s.first("edge-kind").Ref().ID() != "" {
		out = append(out, diagnostic(SeverityWarning, "unknown-edge-kind", ref, fmt.Sprintf("Edge kind %q is outside the registry", edge.EdgeKind())))
	}
	return out
}

func (l Level) groupDiagnostics(group Entity) []values.Diagnostic {
	ref := group.Ref()
	var out []values.Diagnostic
	if strings.TrimSpace(group.Label()) == "" {
		out = append(out, diagnostic(SeverityWarning, "empty-group-label", ref, "Group label is empty"))
	}
	if direction := group.raw().text("direction"); l.diagram != nil && !l.diagram.knownDirection(direction) {
		out = append(out, diagnostic(SeverityWarning, "unknown-direction", ref, fmt.Sprintf("Group direction %q is outside the registry", direction)))
	}
	for _, member := range group.memberRefs() {
		if _, ok := l.Entity(member); !ok || member.Kind() != KindNode {
			out = append(out, diagnostic(SeverityError, "dangling-group-member", ref, fmt.Sprintf("Group %q references missing node %q", group.ID(), member.ID())))
		}
	}
	return out
}

func (l Level) relationDiagnostics(entity Entity) []values.Diagnostic {
	if l.diagram == nil {
		return nil
	}
	return NewInspector(*l.diagram).scopedRelationDiagnostics(entity)
}

func (i Inspector) scopedRelationDiagnostics(entity Entity) []values.Diagnostic {
	var out []values.Diagnostic
	for _, key := range []string{"from", "to"} {
		ref, typed := entity.raw().value(key).(values.Ref)
		if typed && i.resolveRelation(ref) {
			continue
		}
		message := fmt.Sprintf("Relation %q references a missing %s scope %q", entity.ID(), key, ref.ID())
		out = append(out, diagnostic(SeverityError, "dangling-relation", entity.Ref(), message))
	}
	return out
}

func (i Inspector) resolveRelation(ref values.Ref) bool {
	switch ref.Kind() {
	case KindDiagram, KindLevel, KindNode, KindEdge, KindGroup, KindStyle, KindRelation, KindBoundary:
		_, found := i.Resolve(ref)
		return found
	default:
		return ref.Kind() != "" && ref.ID() != ""
	}
}
