package formats

import (
	"fmt"
	"strings"
	"unicode"

	"ofam.dev/o-mmd/subsystems/values"
)

type zoomBlock struct {
	node  string
	start values.Span
	lines []values.Token
	depth int
}

func (z *zoomBlock) opening() (string, values.Span) { return z.node, z.start }
func (z *zoomBlock) body() []values.Token           { return z.lines }
func (z *zoomBlock) add(token values.Token)         { z.lines = append(z.lines, token) }

func (z *zoomBlock) closes(handler string) bool {
	switch handler {
	case "zoom-begin":
		z.depth++
	case "zoom-end":
		if z.depth == 0 {
			return true
		}
		z.depth--
	}
	return false
}

func (f *mermaidLevel) zooming() bool { return f.zoom != nil }

func (f *mermaidLevel) directive(r *mermaidReduction, span values.Span, text string) {
	handler, args := r.syntax().directive(text)
	switch handler {
	case "zoom-begin":
		fields := strings.Fields(args)
		if len(fields) == 0 {
			r.add("error", span, "@zoom-begin requires a node ID")
			return
		}
		f.zoom = newZoomBlock(fields[0], span)
	case "zoom-end":
		r.add("error", span, "unexpected @zoom-end without matching @zoom-begin")
	case "zoom-file":
		f.zoomFile(r, span, args)
	case "prop":
		f.properties(r, span, args)
	}
}

func (f *mermaidLevel) collectZoom(r *mermaidReduction, token values.Token, text string) {
	id, _ := f.zoom.opening()
	switch {
	case text == "":
		f.zoom.add(token)
	case strings.HasPrefix(text, "%%"):
		unindented := strings.TrimLeftFunc(token.Text(), unicode.IsSpace)
		body := strings.TrimPrefix(strings.TrimPrefix(unindented, "%%"), " ")
		handler, endID := r.syntax().directive(strings.TrimSpace(body))
		if f.zoom.closes(handler) {
			if endID != "" && endID != id {
				r.add("error", token.Span(), fmt.Sprintf("@zoom-end %q does not match open @zoom-begin %q", endID, id))
			}
			f.attachZoom(r)
			return
		}
		f.zoom.add(zoomLine(token, body, len(token.Text())-len(body)))
	default:
		r.add("warning", token.Span(), fmt.Sprintf("non-comment line inside @zoom-begin %q", id))
		f.zoom.add(token)
	}
}

func (f *mermaidLevel) attachZoom(r *mermaidReduction) {
	id, span := f.zoom.opening()
	body := f.zoom.body()
	if len(body) == 0 {
		body = []values.Token{values.NewToken("line", "", span)}
	}
	child, _ := r.level(body, f.graph.directionValue(), false)
	f.mention(id)
	f.graph.attachZoom(id, &child)
	f.zoom = nil
}

func (f *mermaidLevel) zoomFile(r *mermaidReduction, span values.Span, text string) {
	id, link, err := parseZoomFileDirective(text)
	if err != nil {
		r.invalid(span, err)
		return
	}
	f.mention(id)
	child := r.loadZoom(values.NewInclude(link, span))
	f.graph.linkZoom(id, link, child)
}

func (f *mermaidLevel) properties(r *mermaidReduction, span values.Span, text string) {
	id, props, err := parsePropDirective(text)
	if err != nil {
		r.invalid(span, err)
		return
	}
	if f.graph.applyEdgeProperties(id, props, f.previousEdge) {
		return
	}
	f.mention(id)
	f.graph.addProperties(id, props)
}

func newZoomBlock(id string, start values.Span) *zoomBlock {
	return &zoomBlock{node: id, start: start}
}
