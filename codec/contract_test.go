package codec_test

import (
	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
)

// Compile-time blackbox API contract for package codec.
// Do NOT alter these signatures without architect sign-off.
var (
	// Codec constructors & lookup
	_ func() codec.Codec               = codec.Mermaid
	_ func() codec.Codec               = codec.OMMD
	_ func(string) codec.Codec         = codec.ForPath
	_ func(string) (codec.Codec, bool) = codec.ForFormat
	_ func() codec.EncodeOptions       = codec.DefaultEncodeOptions

	// ParseResult queries (preserves provenance as a unit)
	_ func(codec.ParseResult) domain.Diagram     = codec.ParseResult.Diagram
	_ func(codec.ParseResult) []byte             = codec.ParseResult.Source
	_ func(codec.ParseResult) string             = codec.ParseResult.Format
	_ func(codec.ParseResult) []codec.Diagnostic = codec.ParseResult.Diagnostics
	_ func(codec.ParseResult) []codec.Diagnostic = codec.ParseResult.Errors
	_ func(codec.ParseResult) bool               = codec.ParseResult.OK

	// Pure export projections
	_ func(domain.Diagram, domain.ZoomPath) ([]byte, error)         = codec.ExportLevel
	_ func(domain.Diagram, int) ([]byte, error)                     = codec.ExportFlattened
	_ func(domain.Diagram) ([]byte, error)                          = codec.ExportMarkdownBundle
	_ func([]byte, codec.ExportOptions) (codec.ExportResult, error) = codec.ExportViaOMermaid
)
