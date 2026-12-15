package formats

import (
	"fmt"
	"slices"
	"strings"
)

func dialectHeader(dialect string, reg mermaidGrammar) string {
	if dialect != "" {
		if spec, ok := reg.Dialect(dialect); ok && spec.keyword() != "" {
			return spec.keyword()
		}
	}
	if spec, ok := reg.Dialect("flowchart"); ok && spec.keyword() != "" {
		return spec.keyword()
	}
	return "flowchart"
}

func (nd nodeWire) formatLine(indent string, reg mermaidGrammar) string {
	spec, ok := reg.Shape(nd.shape)
	if !ok {
		spec, ok = reg.Shape("rect")
		if !ok {
			spec = newShape("rect", "[", "]")
		}
	}
	label := nd.label
	if label == "" {
		label = nd.id
	}
	var b strings.Builder
	b.WriteString(indent)
	b.WriteString(nd.id)
	b.WriteString(spec.opening())
	b.WriteString(formatMermaidLabel(label))
	b.WriteString(spec.closing())
	if nd.class != "" {
		b.WriteString(":::")
		b.WriteString(nd.class)
	}
	return b.String()
}

func (e edgeWire) formatLine(indent string, reg mermaidGrammar) string {
	spec, ok := reg.EdgeKind(e.kind)
	if !ok {
		spec, ok = reg.EdgeKind("arrow")
		if !ok {
			spec = newEdge("arrow", "-->", nil)
		}
	}
	line, arrows := textValue(e.props, "lineStyle"), textValue(e.props, "arrows")
	if line == "" {
		line = spec.style()
	}
	if arrows == "" {
		arrows = spec.arrowPlacement()
	}
	from, to := e.from, e.to
	if arrows == "start" {
		from, to = to, from
		arrows = "end"
	}
	if appearance, found := reg.EdgeAppearance(line, arrows); found && (line != spec.style() || arrows != spec.arrowPlacement()) {
		spec = appearance
	}
	if e.label == "" {
		return fmt.Sprintf("%s%s %s %s", indent, from, spec.operator(), to)
	}
	prefix, suffix := spec.pipe()
	return fmt.Sprintf("%s%s %s%s%s %s", indent, from, prefix, formatEdgeLabel(e.label), suffix, to)
}

func writeClassDefs(b *strings.Builder, classes map[string]classWire) {
	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		attrs := classes[name].stylePairs()
		if len(attrs) == 0 {
			continue
		}
		fmt.Fprintf(b, "  classDef %s %s\n", name, strings.Join(attrs, ","))
	}
}

func (c classWire) stylePairs() []string {
	order := []string{"fill", "stroke", "stroke-width", "stroke-dasharray", "color"}
	values := []string{c.fill, c.stroke, c.strokeWidth, c.dashArray, c.color}
	attrs := make([]string, 0, len(order))
	for i, key := range order {
		if values[i] != "" {
			attrs = append(attrs, key+":"+values[i])
		}
	}
	keys := make([]string, 0, len(c.extra))
	for key, value := range c.extra {
		if _, ok := value.(string); ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		attrs = append(attrs, key+":"+c.extra[key].(string))
	}
	return attrs
}

func formatPropLine(id string, props map[string]any, leading ...string) string {
	keys := make([]string, 0, len(props))
	for k := range props {
		if !slices.Contains(leading, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for i := len(leading) - 1; i >= 0; i-- {
		if _, exists := props[leading[i]]; exists {
			keys = append([]string{leading[i]}, keys...)
		}
	}
	var b strings.Builder
	if parsed, rest := scanIdentifier(id, 0); parsed == "" || rest != len(id) {
		id = quoteMermaidString(id)
	}
	fmt.Fprintf(&b, "%%%% @prop %s", id)
	for _, k := range keys {
		b.WriteByte(' ')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(formatPropValue(fmt.Sprint(props[k])))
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
