package formats

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

func decodeOMMD(original, normalized values.Source, include includeResolver) (diagramWire, []values.Diagnostic) {
	raw, clean := original.Bytes(), normalized.Bytes()
	positions := newJSONPositions(original.Location(), string(raw), string(clean))
	root := defaultDiagramWire()
	if err := json.Unmarshal(clean, &root); err != nil {
		return defaultDiagramWire(), []values.Diagnostic{
			values.NewDiagnostic("error", positions.errorSpan(err), fmt.Sprintf("invalid JSONC diagram: %v", err)),
		}
	}
	root.applyDefaults()
	root.resolveIncludes(clean, positions, include)
	return root, nil
}

func (d *diagramWire) resolveIncludes(clean []byte, positions jsonPositions, include includeResolver) {
	if d.classes == nil {
		d.classes = make(map[string]classWire)
	}
	links := jsonChildLinks(clean, positions)
	d.root.resolveIncludes(links, include, d.classes)
}

func (l *levelWire) resolveIncludes(links linkSpans, include includeResolver, classes map[string]classWire) {
	for _, id := range l.nodeIDs() {
		node := l.nodes[id]
		if node.childrenValue() != nil {
			node.childrenValue().resolveIncludes(links.child(id), include, classes)
		} else if strings.TrimSpace(node.childLinkValue()) != "" {
			child, extra := include(values.NewInclude(node.childLinkValue(), links.include(id)))
			node.attach(child)
			mergeClasses(classes, extra)
		}
		l.nodes[id] = node
	}
}

func (d diagramWire) linkedRoot(location values.Location) *levelWire {
	root := d.root
	root.setOrigin(location)
	root.setDirection(resolvedDirection(root.directionValue(), d.direction))
	return &root
}

func (p jsonPositions) errorSpan(err error) values.Span {
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax) && syntax.Offset > 0:
		offset := int(syntax.Offset) - 1
		return p.span(offset, offset+1)
	case errors.As(err, &mismatch) && mismatch.Offset > 0:
		offset := int(mismatch.Offset) - 1
		return p.span(offset, offset+1)
	default:
		return p.span(0, 0)
	}
}
