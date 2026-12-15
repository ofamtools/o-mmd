package formats

import (
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

type parsedNode struct {
	id       string
	label    string
	shape    string
	class    string
	hasShape bool
}

type mermaidReduction struct {
	grammar     mermaidGrammar
	include     includeResolver
	classes     map[string]classWire
	diagnostics []values.Diagnostic
}

func newMermaidReduction(grammar mermaidGrammar, include includeResolver) mermaidReduction {
	return mermaidReduction{grammar: grammar, include: include, classes: make(map[string]classWire)}
}

func (r *mermaidReduction) syntax() mermaidGrammar { return r.grammar }

func decodeMermaid(source values.Source, grammar mermaidGrammar, include includeResolver) (diagramWire, []values.Diagnostic) {
	content := string(source.Bytes())
	lines := mermaidLines(content, newSourceSpans(source.Location(), content))
	reduction := newMermaidReduction(grammar, include)
	level, dialect := reduction.level(lines, "TD", true)
	if dialect == "" {
		dialect = "flowchart"
	}
	return reduction.result(dialect, level)
}

type mermaidLevel struct {
	graph          levelWire
	groupStack     []int
	nodeInGroup    map[string]bool
	dialect        string
	foundHeader    bool
	warnedNoHeader bool
	root           bool
	zoom           *zoomBlock
	previousEdge   bool
}

func newMermaidLevel(direction string, root bool) mermaidLevel {
	return mermaidLevel{
		graph:       newWireLevel("", direction, nil),
		nodeInGroup: make(map[string]bool), root: root,
	}
}

func (f *mermaidLevel) clearPreviousEdge() { f.previousEdge = false }

func (f mermaidLevel) output() (levelWire, string) { return f.graph, f.dialect }

func (r *mermaidReduction) level(lines []values.Token, direction string, root bool) (levelWire, string) {
	frame := newMermaidLevel(direction, root)
	for _, token := range lines {
		r.line(&frame, token)
	}
	frame.finish(r, lines[len(lines)-1].Span())
	return frame.output()
}

func (r *mermaidReduction) line(frame *mermaidLevel, token values.Token) {
	text := strings.TrimSpace(token.Text())
	switch {
	case frame.zooming():
		frame.clearPreviousEdge()
		frame.collectZoom(r, token, text)
	case text == "":
	case strings.HasPrefix(text, "%%"):
		frame.directive(r, token.Span(), strings.TrimSpace(strings.TrimPrefix(text, "%%")))
	case frame.header(r, token.Span(), text):
	case frame.groupStatement(r, token.Span(), text):
	case r.styleStatement(frame, token.Span(), text):
	default:
		frame.statements(r, token.Span(), text)
		return
	}
	frame.clearPreviousEdge()
}

func (r *mermaidReduction) add(severity string, span values.Span, message string) {
	r.diagnostics = append(r.diagnostics, values.NewDiagnostic(severity, span, message))
}

func (r *mermaidReduction) invalid(span values.Span, err error) {
	if err != nil {
		r.add("error", span, err.Error())
	}
}

func (f *mermaidLevel) header(r *mermaidReduction, span values.Span, text string) bool {
	if f.foundHeader {
		return false
	}
	dialect, direction, matched, err := parseHeaderLine(text, r.syntax())
	if matched {
		f.foundHeader, f.dialect = true, dialect
		f.graph.setDirection(direction)
		r.invalid(span, err)
	}
	return matched
}

func (f *mermaidLevel) finish(r *mermaidReduction, last values.Span) {
	if f.zoom != nil {
		id, span := f.zoom.opening()
		r.add("error", span, fmt.Sprintf("unclosed @zoom-begin %q (missing @zoom-end)", id))
		f.attachZoom(r)
	}
	for range f.groupStack {
		r.add("error", last, "unclosed subgraph (missing 'end')")
	}
}

func (f *mermaidLevel) statements(r *mermaidReduction, span values.Span, text string) {
	f.previousEdge = false
	for _, stmt := range splitSemicolonStatements(text) {
		nodes, edges, err := parseNodeOrEdgeStatement(stmt, r.syntax().nodeShapes(), r.syntax().edgeOperators())
		if err != nil {
			r.invalid(span, err)
			continue
		}
		if !f.foundHeader && f.root && !f.warnedNoHeader {
			f.warnedNoHeader = true
			r.add("warning", span, "missing flowchart header; defaulting to flowchart TD")
		}
		for _, pn := range nodes {
			f.upsert(pn, pn.shaped())
		}
		f.previousEdge = len(edges) == 1
		for _, edge := range edges {
			f.graph.addParsedEdge(edge)
		}
	}
}

func (f *mermaidLevel) upsert(pn parsedNode, explicit bool) {
	id := pn.identity()
	exists := f.graph.upsertNode(pn)
	if len(f.groupStack) > 0 && (!exists || (explicit && !f.nodeInGroup[id])) {
		f.groupMember(id)
	}
}

func (node nodeWire) apply(pn parsedNode) nodeWire {
	shape, label, class, explicit := pn.appearance()
	if explicit && shape != "" {
		node.shape = shape
	}
	if explicit && label != "" {
		node.label = label
	}
	if class != "" {
		node.class = class
	}
	return node
}

func (f *mermaidLevel) groupMember(id string) {
	top := f.groupStack[len(f.groupStack)-1]
	if !f.nodeInGroup[id] {
		f.graph.addGroupMember(top, id)
		f.nodeInGroup[id] = true
	}
}

func (f *mermaidLevel) groupStatement(r *mermaidReduction, span values.Span, text string) bool {
	keyword := strings.ToLower(strings.Fields(text)[0])
	switch keyword {
	case "end", "end;":
		if len(f.groupStack) == 0 {
			r.add("error", span, "unexpected 'end' without matching subgraph")
		} else {
			f.groupStack = f.groupStack[:len(f.groupStack)-1]
		}
	case "subgraph":
		group, err := parseSubgraphHeader(text)
		if err != nil {
			r.invalid(span, err)
		} else {
			f.groupStack = append(f.groupStack, f.graph.addGroup(group))
		}
	case "direction":
		f.directionStatement(r, span, text)
	default:
		return false
	}
	return true
}

func (f *mermaidLevel) directionStatement(r *mermaidReduction, span values.Span, text string) {
	arg := strings.TrimSpace(strings.TrimRight(text[len("direction"):], ";"))
	dir, ok := normalizeDirection(arg)
	switch {
	case !ok:
		r.add("error", span, fmt.Sprintf("invalid direction %q", arg))
	case len(f.groupStack) == 0:
		f.graph.setDirection(dir)
	default:
		top := f.groupStack[len(f.groupStack)-1]
		f.graph.setGroupDirection(top, dir)
	}
}

func (r *mermaidReduction) styleStatement(frame *mermaidLevel, span values.Span, text string) bool {
	keyword := strings.Fields(text)[0]
	switch strings.ToLower(keyword) {
	case "classdef":
		class, err := parseClassDefLine(text, r.grammar)
		if err != nil {
			r.invalid(span, err)
		} else {
			r.classes[class.nameValue()] = class
		}
	case "class":
		ids, name, err := parseClassAssignLine(text)
		r.invalid(span, err)
		for _, id := range ids {
			frame.assignClass(id, name)
		}
	case "style", "linkstyle", "click":
		r.add("warning", span, fmt.Sprintf("unsupported Mermaid directive ignored: %s", keyword))
	default:
		return false
	}
	return true
}

func (pn parsedNode) identity() string { return pn.id }
func (pn parsedNode) shaped() bool     { return pn.hasShape }

func (pn parsedNode) appearance() (shape, label, class string, explicit bool) {
	return pn.shape, pn.label, pn.class, pn.hasShape
}

func newParsedNode(id, class string) parsedNode { return parsedNode{id: id, class: class} }

func (f *mermaidLevel) mention(id string) { f.upsert(newParsedNode(id, ""), false) }

func (f *mermaidLevel) assignClass(id, class string) { f.upsert(newParsedNode(id, class), false) }

func (r *mermaidReduction) result(dialect string, level levelWire) (diagramWire, []values.Diagnostic) {
	return newDiagramWire("", dialect, level.directionValue(), level, r.classes, nil, nil), r.diagnostics
}

func (r *mermaidReduction) loadZoom(include values.Include) *levelWire {
	child, classes := r.include(include)
	mergeClasses(r.classes, classes)
	return child
}
