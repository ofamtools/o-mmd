package domain

import (
	"fmt"
	"slices"
	"strings"
)

func (d Diagram) Diagnostics() []Diagnostic {
	var diagnostics []Diagnostic
	if _, ok := defaultRegistry.dialect(d.Dialect()); !ok {
		diagnostics = append(diagnostics, Diagnostic{
			Severity: SeverityWarning, Code: "unknown-dialect",
			Message: fmt.Sprintf("Dialect %q is outside the registry", d.Dialect()),
		})
	}
	if !slices.Contains(d.dialectSpec().Directions, d.Direction()) {
		diagnostics = append(diagnostics, Diagnostic{
			Severity: SeverityWarning, Code: "unknown-direction",
			Message: fmt.Sprintf("Diagram direction %q is outside the registry", d.Direction()),
		})
	}
	walkLevels(d.Root(), func(level Level) {
		diagnostics = append(diagnostics, level.Diagnostics()...)
	}, func(node Node, cycle bool) {
		if cycle {
			diagnostics = append(diagnostics, Diagnostic{
				Severity: SeverityError, Code: "child-cycle",
				Message: fmt.Sprintf("Node %q links to an ancestor graph", node.ID()),
				Path:    node.ParentLevel().Path(), TargetID: node.ID(),
			})
		}
	})
	return diagnostics
}

func (d Diagram) Valid() bool { return noErrors(d.Diagnostics()) }

func (l Level) Diagnostics() []Diagnostic {
	var diagnostics []Diagnostic
	add := func(severity Severity, code, id, message string) {
		diagnostics = append(diagnostics, Diagnostic{
			Severity: severity, Code: code, Message: message, Path: l.Path(), TargetID: id,
		})
	}
	directions := l.diagram.dialectSpec().Directions
	if direction := l.graph.Direction; direction != "" && !slices.Contains(directions, direction) {
		add(SeverityWarning, "unknown-direction", "", fmt.Sprintf("Level direction %q is outside the registry", direction))
	}
	nodeIDs := make(map[string]bool, len(l.graph.Nodes))
	for _, key := range l.graph.orderedNodeIDs() {
		node := l.graph.Nodes[key]
		if strings.TrimSpace(node.ID) == "" {
			add(SeverityError, "empty-node-id", key, "Node ID is empty")
		}
		if key != node.ID {
			add(SeverityError, "node-id-mismatch", key, fmt.Sprintf("Node key %q differs from its ID %q", key, node.ID))
		}
		if nodeIDs[node.ID] {
			add(SeverityError, "duplicate-node-id", key, fmt.Sprintf("Node ID %q repeats at this level", node.ID))
		}
		nodeIDs[node.ID] = true
		if strings.TrimSpace(node.Label) == "" {
			add(SeverityWarning, "empty-node-label", key, "Node label is empty")
		}
		view := Node{level: l, data: node}
		if _, ok := defaultRegistry.Shape(view.Shape()); !ok {
			add(SeverityWarning, "unknown-shape", key, fmt.Sprintf("Shape %q is outside the registry", view.Shape()))
		}
		if _, ok := l.diagram.Class(node.Class); node.Class != "" && !ok {
			add(SeverityWarning, "unknown-class", key, fmt.Sprintf("Class %q has no definition", node.Class))
		}
	}
	edgeIDs := make(map[string]bool, len(l.graph.Edges))
	for _, edge := range l.Edges() {
		if strings.TrimSpace(edge.ID()) == "" {
			add(SeverityWarning, "empty-edge-id", edge.ID(), "Edge ID is empty")
		} else if edgeIDs[edge.ID()] {
			add(SeverityError, "duplicate-edge-id", edge.ID(), fmt.Sprintf("Edge ID %q repeats at this level", edge.ID()))
		}
		edgeIDs[edge.ID()] = true
		if edge.IsDangling() {
			add(SeverityError, "dangling-edge", edge.ID(), fmt.Sprintf("Edge %q references a missing endpoint (%q to %q)", edge.ID(), edge.FromID(), edge.ToID()))
		}
		if _, ok := defaultRegistry.EdgeKind(edge.Kind()); !ok {
			add(SeverityWarning, "unknown-edge-kind", edge.ID(), fmt.Sprintf("Edge kind %q is outside the registry", edge.Kind()))
		}
	}
	groupIDs := make(map[string]bool, len(l.graph.Groups))
	for _, group := range l.graph.Groups {
		if strings.TrimSpace(group.ID) == "" {
			add(SeverityError, "empty-group-id", group.ID, "Group ID is empty")
		}
		if groupIDs[group.ID] {
			add(SeverityError, "duplicate-group-id", group.ID, fmt.Sprintf("Group ID %q repeats at this level", group.ID))
		}
		groupIDs[group.ID] = true
		if strings.TrimSpace(group.Label) == "" {
			add(SeverityWarning, "empty-group-label", group.ID, "Group label is empty")
		}
		if group.Direction != "" && !slices.Contains(directions, group.Direction) {
			add(SeverityWarning, "unknown-direction", group.ID, fmt.Sprintf("Group direction %q is outside the registry", group.Direction))
		}
		for _, id := range group.NodeIDs {
			if _, ok := l.graph.Nodes[id]; !ok {
				add(SeverityError, "dangling-group-member", group.ID, fmt.Sprintf("Group %q references missing node %q", group.ID, id))
			}
		}
	}
	return diagnostics
}

func (l Level) Valid() bool { return noErrors(l.Diagnostics()) }

func noErrors(diagnostics []Diagnostic) bool {
	return !slices.ContainsFunc(diagnostics, func(diagnostic Diagnostic) bool {
		return diagnostic.Severity == SeverityError
	})
}
