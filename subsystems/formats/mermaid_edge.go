package formats

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
)

func parsedEdgeID(index int) string { return fmt.Sprintf("e%d", index+1) }

// Extended operators specify both appearance dimensions in the source. Base
// operators use the existing canonical kind presets.
func (spec edgeSyntax) wire(from, to, label string) edgeWire {
	var props map[string]any
	if spec.id != spec.kind {
		props = map[string]any{"lineStyle": spec.lineStyle, "arrows": spec.arrows}
	}
	return newEdgeWire("", from, to, label, spec.kind, props, nil)
}

// Attach metadata immediately after a declaration so parallel links and
// edited edge IDs remain distinguishable. The endpoints identify the
// preceding relationship even when a node uses the same name.
func (e edgeWire) mermaidProperties(index int) map[string]any {
	props := maps.Clone(e.props)
	if props == nil {
		props = make(map[string]any)
	}
	for _, key := range []string{"fromSide", "toSide"} {
		if value := textValue(props, key); value == "" || value == "auto" {
			delete(props, key)
		}
	}
	for _, key := range []string{"fromOffset", "toOffset", "bendOffset"} {
		if value, err := strconv.Atoi(fmt.Sprint(props[key])); err == nil && value == 0 {
			delete(props, key)
		}
	}
	if len(props) == 0 && (e.id == "" || e.id == parsedEdgeID(index)) {
		return nil
	}
	props["from"], props["to"] = e.from, e.to
	return props
}

func (w *levelWire) applyEdgeProperties(id string, props map[string]any, followsEdge bool) bool {
	index := -1
	if followsEdge && len(w.edges) > 0 {
		i := len(w.edges) - 1
		if w.edges[i].matchesEndpoints(props) {
			index = i
		}
	}
	if index < 0 {
		if _, isNode := w.nodes[id]; !isNode {
			index = slices.IndexFunc(w.edges, func(edge edgeWire) bool { return edge.idValue() == id })
		}
	}
	if index < 0 {
		return false
	}
	w.edges[index].applyMermaidProperties(id, props)
	return true
}

func (e edgeWire) matchesEndpoints(props map[string]any) bool {
	from, to := textValue(props, "from"), textValue(props, "to")
	if textValue(props, "arrows") == "start" {
		from, to = to, from
	}
	return from == e.from && to == e.to
}

func (e *edgeWire) applyMermaidProperties(id string, props map[string]any) {
	e.id = id
	if from, present := props["from"]; present {
		e.from, _ = from.(string)
		delete(props, "from")
	}
	if to, present := props["to"]; present {
		e.to, _ = to.(string)
		delete(props, "to")
	}
	for _, key := range []string{"fromOffset", "toOffset", "bendOffset"} {
		if value, err := strconv.Atoi(textValue(props, key)); err == nil {
			props[key] = value
		}
	}
	if e.props == nil {
		e.props = props
	} else {
		maps.Copy(e.props, props)
	}
}
