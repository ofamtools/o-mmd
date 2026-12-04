package codec

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-mmd/domain"
)

func (mermaidCodec) Encode(d domain.Diagram, opts EncodeOptions) ([]byte, error) {
	data := d.Data()
	reg := domain.DefaultRegistry()
	out := formatMermaidGraph(data.Dialect, data.Direction, data.Root, data.Classes, opts, reg)
	return []byte(out), nil
}

func formatMermaidGraph(
	dialect string,
	dir domain.Direction,
	g domain.GraphData,
	classes map[string]domain.StyleClass,
	opts EncodeOptions,
	reg domain.Registry,
) string {
	header := dialectHeader(dialect, reg)
	if dir == "" {
		dir = g.Direction
	}
	if dir == "" {
		dir = domain.DirTD
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", header, dir)

	// Map each node to its first enclosing group so subgraphs preserve order.
	nodeGroup := make(map[string]int)
	for gi, grp := range g.Groups {
		for _, nid := range grp.NodeIDs {
			if _, exists := nodeGroup[nid]; !exists {
				nodeGroup[nid] = gi
			}
		}
	}

	emittedNode := make(map[string]bool, len(g.Nodes))
	emittedGroup := make(map[int]bool, len(g.Groups))
	ids := orderedNodeIDs(g)

	emitGroup := func(gi int) {
		if emittedGroup[gi] {
			return
		}
		emittedGroup[gi] = true
		grp := g.Groups[gi]
		if grp.Label != "" && grp.Label != grp.ID {
			fmt.Fprintf(&b, "  subgraph %s [%s]\n", grp.ID, formatMermaidLabel(grp.Label))
		} else {
			fmt.Fprintf(&b, "  subgraph %s\n", grp.ID)
		}
		if grp.Direction != "" {
			fmt.Fprintf(&b, "    direction %s\n", grp.Direction)
		}
		for _, nid := range grp.NodeIDs {
			if emittedNode[nid] {
				continue
			}
			if nd, ok := g.Nodes[nid]; ok {
				emittedNode[nid] = true
				b.WriteString(formatNodeLine("    ", nd, reg))
				b.WriteByte('\n')
			}
		}
		b.WriteString("  end\n")
	}

	for _, id := range ids {
		if emittedNode[id] {
			continue
		}
		if gi, inGroup := nodeGroup[id]; inGroup && !emittedGroup[gi] {
			emitGroup(gi)
			if emittedNode[id] {
				continue
			}
		}
		nd := g.Nodes[id]
		emittedNode[id] = true
		b.WriteString(formatNodeLine("  ", nd, reg))
		b.WriteByte('\n')
	}

	// Emit any empty groups not triggered by member nodes.
	for gi := range g.Groups {
		if !emittedGroup[gi] {
			emitGroup(gi)
		}
	}

	// Edges in deterministic order.
	for _, e := range g.Edges {
		b.WriteString(formatEdgeLine("  ", e, reg))
		b.WriteByte('\n')
	}

	// Style class definitions (root level only when IncludeClassDefs is true).
	if opts.IncludeClassDefs && len(classes) > 0 {
		writeClassDefs(&b, classes)
	}

	// Custom properties and C4 zoom directives (100% valid Mermaid comments).
	if opts.IncludeZoomDirectives {
		for _, id := range ids {
			nd := g.Nodes[id]
			if len(nd.Props) > 0 {
				b.WriteString(formatPropLine(nd.ID, nd.Props))
				b.WriteByte('\n')
			}
		}
		for _, id := range ids {
			nd := g.Nodes[id]
			if nd.ChildLink != "" {
				fmt.Fprintf(&b, "%%%% @zoom-file %s %s\n", nd.ID, formatPropValue(nd.ChildLink))
				continue
			}
			if nd.Children != nil {
				childDir := nd.Children.Direction
				if childDir == "" {
					childDir = dir
				}
				fmt.Fprintf(&b, "%%%% @zoom-begin %s\n", nd.ID)
				childText := formatMermaidGraph(
					dialect,
					childDir,
					*nd.Children,
					nil,
					EncodeOptions{IncludeZoomDirectives: true, IncludeClassDefs: false},
					reg,
				)
				for _, line := range strings.Split(strings.TrimSuffix(childText, "\n"), "\n") {
					if line == "" {
						b.WriteString("%%\n")
					} else {
						b.WriteString("%% ")
						b.WriteString(line)
						b.WriteByte('\n')
					}
				}
				fmt.Fprintf(&b, "%%%% @zoom-end %s\n", nd.ID)
			}
		}
	}

	return b.String()
}

func dialectHeader(dialect string, reg domain.Registry) string {
	if dialect != "" {
		if spec, ok := reg.Dialect(dialect); ok && spec.Header != "" {
			return spec.Header
		}
	}
	if spec, ok := reg.Dialect("flowchart"); ok && spec.Header != "" {
		return spec.Header
	}
	return "flowchart"
}

func formatNodeLine(indent string, nd domain.NodeData, reg domain.Registry) string {
	spec, ok := reg.Shape(nd.Shape)
	if !ok {
		spec, ok = reg.Shape("rect")
		if !ok {
			spec = domain.ShapeSpec{Open: "[", Close: "]"}
		}
	}
	label := nd.Label
	if label == "" {
		label = nd.ID
	}
	var b strings.Builder
	b.WriteString(indent)
	b.WriteString(nd.ID)
	b.WriteString(spec.Open)
	b.WriteString(formatMermaidLabel(label))
	b.WriteString(spec.Close)
	if nd.Class != "" {
		b.WriteString(":::")
		b.WriteString(nd.Class)
	}
	return b.String()
}

func formatEdgeLine(indent string, e domain.EdgeData, reg domain.Registry) string {
	spec, ok := reg.EdgeKind(e.Kind)
	if !ok {
		spec, ok = reg.EdgeKind("arrow")
		if !ok {
			spec = domain.EdgeSpec{Token: "-->", LabeledPrefix: "-->|", LabeledSuffix: "|"}
		}
	}
	if e.Label == "" {
		return fmt.Sprintf("%s%s %s %s", indent, e.From, spec.Token, e.To)
	}
	prefix := spec.LabeledPrefix
	if prefix == "" {
		prefix = spec.Token + "|"
	}
	suffix := spec.LabeledSuffix
	if suffix == "" {
		suffix = "|"
	}
	return fmt.Sprintf("%s%s %s%s%s %s", indent, e.From, prefix, formatEdgeLabel(e.Label), suffix, e.To)
}

func writeClassDefs(b *strings.Builder, classes map[string]domain.StyleClass) {
	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		cls := classes[name]
		var attrs []string
		if cls.Fill != "" {
			attrs = append(attrs, "fill:"+cls.Fill)
		}
		if cls.Stroke != "" {
			attrs = append(attrs, "stroke:"+cls.Stroke)
		}
		if cls.StrokeWidth != "" {
			attrs = append(attrs, "stroke-width:"+cls.StrokeWidth)
		}
		if cls.DashArray != "" {
			attrs = append(attrs, "stroke-dasharray:"+cls.DashArray)
		}
		if cls.Color != "" {
			attrs = append(attrs, "color:"+cls.Color)
		}
		if len(attrs) == 0 {
			continue
		}
		fmt.Fprintf(b, "  classDef %s %s\n", name, strings.Join(attrs, ","))
	}
}

func formatPropLine(nodeID string, props map[string]string) string {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "%%%% @prop %s", nodeID)
	for _, k := range keys {
		b.WriteByte(' ')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(formatPropValue(props[k]))
	}
	return b.String()
}

func formatMermaidLabel(label string) string {
	if !needsMermaidQuotes(label) {
		return label
	}
	return quoteMermaidString(label)
}

func formatEdgeLabel(label string) string {
	if strings.ContainsAny(label, "|\"\\\n\t") || strings.TrimSpace(label) != label {
		return quoteMermaidString(label)
	}
	return label
}

func formatPropValue(v string) string {
	if v == "" || strings.ContainsAny(v, " \t\"=\\\n") {
		return quoteMermaidString(v)
	}
	return v
}

func needsMermaidQuotes(s string) bool {
	if s == "" {
		return true
	}
	switch strings.ToLower(s) {
	case "end", "subgraph", "graph", "flowchart", "direction", "classdef", "class", "style":
		return true
	}
	for _, r := range s {
		isSimple := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '_' || r == '-'
		if !isSimple {
			return true
		}
	}
	return false
}

func quoteMermaidString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}
