package formats

import (
	"fmt"
	"strings"
)

func (p Projection) flatten(depth int, grammar mermaidGrammar) []byte {
	data := diagramToWire(p.graph, true)
	dir := resolvedDirection(data.directionValue(), data.rootValue().directionValue())
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\n", dialectHeader(data.dialectValue(), grammar), dir)
	view := newFlattening(grammar, depth)
	view.write(&out, data.rootValue(), newFlatScope("  ", "", dir, 0))
	for _, class := range view.classLines() {
		fmt.Fprintln(&out, class)
	}
	writeClassDefs(&out, data.classesValue())
	return []byte(out.String())
}

type flattening struct {
	grammar mermaidGrammar
	depth   int
	used    map[string]bool
	classes []string
}

func newFlattening(grammar mermaidGrammar, depth int) flattening {
	return flattening{grammar: grammar, depth: depth, used: make(map[string]bool)}
}

func (f flattening) classLines() []string { return f.classes }

type flatScope struct {
	indent    string
	prefix    string
	direction string
	depth     int
}

func newFlatScope(indent, prefix, direction string, depth int) flatScope {
	return flatScope{indent: indent, prefix: prefix, direction: direction, depth: depth}
}

func (s flatScope) indentText() string    { return s.indent }
func (s flatScope) prefixText() string    { return s.prefix }
func (s flatScope) directionText() string { return s.direction }
func (s flatScope) depthValue() int       { return s.depth }

func (s flatScope) withIndent(indent string) flatScope {
	s.indent = indent
	return s
}

func (s flatScope) descend(prefix, direction string) flatScope {
	return flatScope{indent: s.indent + "  ", prefix: prefix, direction: direction, depth: s.depth + 1}
}

func (f *flattening) write(out *strings.Builder, level levelWire, scope flatScope) {
	ids := make(map[string]string, len(level.nodesValue()))
	for _, id := range level.nodeIDs() {
		ids[id] = allocateFlatID(scope.prefixText(), id, f.used)
	}
	level.writeMembers(out, scope.indentText(), func(indent string, node nodeWire) {
		node = node.withID(ids[node.idValue()])
		f.node(out, node, scope.withIndent(indent))
	}, func(id string) string { return allocateFlatID(scope.prefixText(), id, f.used) })
	for _, edge := range level.edgesValue() {
		fmt.Fprintln(out, edge.remap(ids).formatLine(scope.indentText(), f.grammar))
	}
}

func (f *flattening) node(out *strings.Builder, node nodeWire, scope flatScope) {
	child := node.childrenValue()
	if child == nil || len(child.nodesValue()) == 0 || (f.depth > 0 && scope.depthValue() >= f.depth) {
		fmt.Fprintln(out, node.formatLine(scope.indentText(), f.grammar))
		return
	}
	direction := resolvedDirection(child.directionValue(), scope.directionText())
	writeSubgraph(out, scope.indentText(), node.idValue(), node.labelValue(), direction)
	f.write(out, *child, scope.descend(node.idValue(), direction))
	fmt.Fprintf(out, "%send\n", scope.indentText())
	if node.classValue() != "" {
		f.classes = append(f.classes, fmt.Sprintf("  class %s %s", node.idValue(), node.classValue()))
	}
}

func (e edgeWire) remap(ids map[string]string) edgeWire {
	if id, ok := ids[e.from]; ok {
		e.from = id
	}
	if id, ok := ids[e.to]; ok {
		e.to = id
	}
	return e
}

func allocateFlatID(prefix, id string, used map[string]bool) string {
	if !used[id] {
		used[id] = true
		return id
	}
	base := id
	if prefix != "" {
		base = prefix + "_" + id
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s_%d", base, n)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}
