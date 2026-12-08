// Package formats decodes and projects diagrams using supplied source and catalog values.
package formats

import (
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

type Formats struct{}

func New() Formats { return Formats{} }

func (Formats) Decode(sources values.Sources, grammar values.Definitions) ParseResult {
	return NewParser(sources).Decode(grammar)
}

func (Formats) Encode(graph diagrams.Diagram, target values.Format) ([]byte, error) {
	return NewEncoding(graph).Bytes(target)
}

func (Formats) Project(graph diagrams.Diagram, target values.Export) (ExportPlan, error) {
	return NewProjection(graph).Plan(target)
}

func Decode(sources values.Sources, grammar values.Definitions) ParseResult {
	return NewParser(sources).Decode(grammar)
}

func Encode(graph diagrams.Diagram, target values.Format) ([]byte, error) {
	return NewEncoding(graph).Bytes(target)
}

func Project(graph diagrams.Diagram, target values.Export) (ExportPlan, error) {
	return NewProjection(graph).Plan(target)
}
