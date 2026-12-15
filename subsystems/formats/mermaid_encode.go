package formats

import (
	"fmt"
	"strings"
)

func (wire diagramWire) mermaid(grammar mermaidGrammar, zoom bool) string {
	dir := resolvedDirection(wire.direction, wire.root.directionValue())
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\n", dialectHeader(wire.dialect, grammar), dir)
	wire.root.writeMermaid(&out, grammar, zoom)
	writeClassDefs(&out, wire.classes)
	if zoom {
		wire.root.writeZoomDirectives(&out, wire.dialect, dir, grammar)
	}
	return out.String()
}

func resolvedDirection(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	if fallback != "" {
		return fallback
	}
	return "TD"
}

func (level levelWire) writeMermaid(out *strings.Builder, grammar mermaidGrammar, preserve bool) {
	level.writeMembers(out, "  ", func(indent string, node nodeWire) {
		fmt.Fprintln(out, node.formatLine(indent, grammar))
	}, func(id string) string { return id })
	if preserve {
		for _, id := range level.nodeIDs() {
			if node := level.nodes[id]; len(node.propsValue()) > 0 {
				fmt.Fprintln(out, formatPropLine(id, node.propsValue()))
			}
		}
	}
	for i, edge := range level.edges {
		fmt.Fprintln(out, edge.formatLine("  ", grammar))
		if preserve {
			if props := edge.mermaidProperties(i); len(props) > 0 {
				fmt.Fprintln(out, formatPropLine(edge.idValue(), props, "arrows", "from", "to"))
			}
		}
	}
}

// Group and node ordering is shared by plain and flattened Mermaid output.
func (level levelWire) writeMembers(out *strings.Builder, indent string, writeNode func(string, nodeWire), groupID func(string) string) {
	firstGroup := primaryGroups(level.groups)
	emittedNodes := make(map[string]bool, len(level.nodes))
	emittedGroups := make(map[int]bool, len(level.groups))
	emitNode := func(indent, id string) {
		if node, ok := level.nodes[id]; ok && !emittedNodes[id] {
			emittedNodes[id] = true
			writeNode(indent, node)
		}
	}
	emitGroup := func(index int) {
		if emittedGroups[index] {
			return
		}
		emittedGroups[index] = true
		group := level.groups[index]
		writeSubgraph(out, indent, groupID(group.idValue()), group.labelValue(), group.directionValue())
		for _, member := range group.nodeIDsValue() {
			emitNode(indent+"  ", member)
		}
		fmt.Fprintf(out, "%send\n", indent)
	}
	for _, id := range level.nodeIDs() {
		if i, grouped := firstGroup[id]; grouped && !emittedNodes[id] {
			emitGroup(i)
		}
		emitNode(indent, id)
	}
	for i := range level.groups {
		emitGroup(i)
	}
}

func primaryGroups(groups []groupWire) map[string]int {
	index := make(map[string]int)
	for i, group := range groups {
		for _, node := range group.nodeIDsValue() {
			if _, exists := index[node]; !exists {
				index[node] = i
			}
		}
	}
	return index
}

func writeSubgraph(out *strings.Builder, indent, id, label, direction string) {
	if label == "" || label == id {
		fmt.Fprintf(out, "%ssubgraph %s\n", indent, id)
	} else {
		fmt.Fprintf(out, "%ssubgraph %s [%s]\n", indent, id, formatMermaidLabel(label))
	}
	if direction != "" {
		fmt.Fprintf(out, "%s  direction %s\n", indent, direction)
	}
}

func (level levelWire) writeZoomDirectives(out *strings.Builder, dialect, direction string, grammar mermaidGrammar) {
	for _, id := range level.nodeIDs() {
		node := level.nodes[id]
		switch {
		case node.childLinkValue() != "":
			fmt.Fprintf(out, "%%%% @zoom-file %s %s\n", id, formatPropValue(node.childLinkValue()))
		case node.childrenValue() != nil:
			writeZoomBody(out, id, *node.childrenValue(), dialect, direction, grammar)
		}
	}
}

func writeZoomBody(out *strings.Builder, id string, child levelWire, dialect, parentDirection string, grammar mermaidGrammar) {
	direction := resolvedDirection(child.directionValue(), parentDirection)
	fmt.Fprintf(out, "%%%% @zoom-begin %s\n", id)
	body := newDiagramWire("", dialect, direction, child, nil, nil, nil).mermaid(grammar, true)
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		fmt.Fprintf(out, "%%%% %s\n", line)
	}
	fmt.Fprintf(out, "%%%% @zoom-end %s\n", id)
}
