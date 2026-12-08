package formats

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

type Encoding struct {
	graph diagrams.Diagram
}

func NewEncoding(graph diagrams.Diagram) Encoding { return Encoding{graph: graph} }

func (e Encoding) Bytes(target values.Format) ([]byte, error) {
	switch codecKey(target) {
	case "ommd":
		return encodeOMMD(diagramToWire(e.graph, true))
	case "mmd":
		grammar := newMermaidGrammar(formatGrammar(target))
		return []byte(diagramToWire(e.graph, true).mermaid(grammar, true)), nil
	default:
		return nil, fmt.Errorf("unsupported diagram format %q", target.Key())
	}
}

func formatGrammar(target values.Format) values.Definitions {
	return suppliedGrammar(propertiesByKey(target.Definition().Properties()))
}

func suppliedGrammar(props map[string]any) values.Definitions {
	grammar, _ := props["grammar"].(values.Definitions)
	return grammar
}
