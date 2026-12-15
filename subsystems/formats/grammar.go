package formats

import (
	"cmp"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

// These are local grammar descriptors projected from catalog rows.
type shapeSyntax struct{ id, open, close string }
type edgeSyntax struct {
	id, kind, token, labeledPrefix, labeledSuffix, inlinePrefix, inlineSuffix string
	lineStyle, arrows                                                         string
}
type dialectSyntax struct {
	id, header, defaultDirection string
	aliases, directions          []string
}

type mermaidGrammar struct {
	shapes     []shapeSyntax
	edges      []edgeSyntax
	dialects   []dialectSyntax
	presets    map[string]classWire
	directives map[string]string
}

func newMermaidGrammar(defs values.Definitions) mermaidGrammar {
	g := mermaidGrammar{presets: make(map[string]classWire), directives: make(map[string]string)}
	for _, entry := range defs.Entries() {
		g.add(entry)
	}
	g.sort()
	return g
}

func (g *mermaidGrammar) sort() {
	slices.SortFunc(g.shapes, func(a, b shapeSyntax) int {
		return cmp.Or(cmp.Compare(len(b.opening()), len(a.opening())), cmp.Compare(len(b.closing()), len(a.closing())), cmp.Compare(a.key(), b.key()))
	})
	slices.SortFunc(g.edges, func(a, b edgeSyntax) int {
		return cmp.Or(cmp.Compare(len(b.operator()), len(a.operator())), cmp.Compare(a.key(), b.key()))
	})
}

func (g *mermaidGrammar) add(entry values.Definition) {
	ref := entry.Ref()
	id := ref.ID()
	props := propertiesByKey(entry.Properties())
	switch ref.Kind() {
	case "shape":
		g.addShape(id, props)
	case "edge-kind", "mermaid-operator":
		g.addEdge(id, props)
	case "dialect":
		g.dialects = append(g.dialects, newDialect(id, props))
	case "style":
		g.presets[id] = classFromProperties(id, props)
	case "directive":
		g.directives[textValue(props, "token")] = textValue(props, "handler")
	}
}

func (g *mermaidGrammar) addShape(id string, props map[string]any) {
	open, close := textValue(props, "open"), textValue(props, "close")
	if open != "" && close != "" {
		g.shapes = append(g.shapes, newShape(id, open, close))
	}
}

func (g *mermaidGrammar) addEdge(id string, props map[string]any) {
	token := textValue(props, "token")
	if token != "" {
		g.edges = append(g.edges, newEdge(id, token, props))
	}
}

func (g mermaidGrammar) Shape(id string) (shapeSyntax, bool) {
	for _, shape := range g.shapes {
		if shape.key() == id {
			return shape, true
		}
	}
	return shapeSyntax{}, false
}

func (g mermaidGrammar) EdgeKind(id string) (edgeSyntax, bool) {
	for _, edge := range g.edges {
		if edge.key() == id {
			return edge, true
		}
	}
	return edgeSyntax{}, false
}

func (g mermaidGrammar) EdgeAppearance(line, arrows string) (edgeSyntax, bool) {
	for _, edge := range g.edges {
		if edge.style() == line && edge.arrowPlacement() == arrows {
			return edge, true
		}
	}
	return edgeSyntax{}, false
}

func (g mermaidGrammar) Dialect(id string) (dialectSyntax, bool) {
	for _, dialect := range g.dialects {
		if dialect.key() == id {
			return dialect, true
		}
	}
	return dialectSyntax{}, false
}

func (g mermaidGrammar) Preset(id string) (classWire, bool) {
	preset, ok := g.presets[id]
	return preset, ok
}

func (g mermaidGrammar) directive(text string) (handler, args string) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "", ""
	}
	token := fields[0]
	return g.directives[token], strings.TrimSpace(strings.TrimPrefix(text, token))
}

func propertiesByKey(properties []values.Property) map[string]any {
	props := make(map[string]any, len(properties))
	for _, property := range properties {
		props[property.Key()] = property.Value()
	}
	return props
}

func textValue(props map[string]any, key string) string {
	value, _ := props[key].(string)
	return value
}

func stringList(value any) []string {
	switch items := value.(type) {
	case []string:
		return items
	case []any:
		out := make([]string, 0, len(items))
		for _, item := range items {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func codecKey(target values.Format) string {
	if codec := textValue(propertiesByKey(target.Definition().Properties()), "codec"); codec != "" {
		return codec
	}
	return target.Key()
}

func newDialect(id string, props map[string]any) dialectSyntax {
	return dialectSyntax{
		id: id, header: textValue(props, "header"), defaultDirection: textValue(props, "defaultDirection"),
		aliases: stringList(props["aliases"]), directions: stringList(props["directions"]),
	}
}

func (d dialectSyntax) key() string         { return d.id }
func (d dialectSyntax) keyword() string     { return d.header }
func (d dialectSyntax) defaultFlow() string { return d.defaultDirection }

func newShape(id, open, close string) shapeSyntax {
	return shapeSyntax{id: id, open: open, close: close}
}

func (s shapeSyntax) key() string     { return s.id }
func (s shapeSyntax) opening() string { return s.open }
func (s shapeSyntax) closing() string { return s.close }

func newEdge(id, token string, props map[string]any) edgeSyntax {
	kind := textValue(props, "kind")
	if kind == "" {
		kind = id
	}
	return edgeSyntax{
		id: id, kind: kind, token: token, lineStyle: textValue(props, "lineStyle"), arrows: textValue(props, "arrows"), labeledPrefix: textValue(props, "labeledPrefix"), labeledSuffix: textValue(props, "labeledSuffix"),
		inlinePrefix: textValue(props, "inlinePrefix"), inlineSuffix: textValue(props, "inlineSuffix"),
	}
}

func (e edgeSyntax) style() string          { return e.lineStyle }
func (e edgeSyntax) arrowPlacement() string { return e.arrows }

func (e edgeSyntax) key() string              { return e.id }
func (e edgeSyntax) operator() string         { return e.token }
func (e edgeSyntax) inline() (string, string) { return e.inlinePrefix, e.inlineSuffix }

func (e edgeSyntax) pipe() (string, string) {
	prefix, suffix := e.labeledPrefix, e.labeledSuffix
	if prefix == "" {
		prefix = e.token + "|"
	}
	if suffix == "" {
		suffix = "|"
	}
	return prefix, suffix
}

func (g mermaidGrammar) nodeShapes() []shapeSyntax        { return g.shapes }
func (g mermaidGrammar) edgeOperators() []edgeSyntax      { return g.edges }
func (g mermaidGrammar) diagramDialects() []dialectSyntax { return g.dialects }
