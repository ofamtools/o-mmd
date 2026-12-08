package formats_test

import (
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

var (
	_ func(values.Sources, values.Definitions) formats.ParseResult      = formats.Decode
	_ func(diagrams.Diagram, values.Format) ([]byte, error)             = formats.Encode
	_ func(diagrams.Diagram, values.Export) (formats.ExportPlan, error) = formats.Project
	_ func(formats.Parser, values.Definitions) []values.Include         = formats.Parser.Includes
	_ func(formats.ParseResult) diagrams.Diagram                        = formats.ParseResult.Diagram
	_ func(formats.ParseResult) values.Source                           = formats.ParseResult.Source
	_ func(formats.ParseResult) []values.Diagnostic                     = formats.ParseResult.Diagnostics
	_ func(formats.ParseResult) bool                                    = formats.ParseResult.OK
	_ func(formats.ExportPlan) []byte                                   = formats.ExportPlan.Bytes
	_ func(formats.ExportPlan) string                                   = formats.ExportPlan.Driver
	_ func(formats.ExportPlan) values.Export                            = formats.ExportPlan.Target
)
