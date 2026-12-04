// Package codec translates between domain.Diagram value objects and on-disk
// or exported formats (.mmd with %% @zoom directives, .ommd JSONC, flattened
// Mermaid, C4 Markdown bundles, and optional o-mermaid image exports).
package codec

import "ofam.dev/o-mmd/domain"

// Diagnostic describes a parse or encode warning/error with source location.
type Diagnostic struct {
	Severity domain.Severity
	Line     int
	Column   int
	Message  string
}

// DecodeOptions supplies optional context (such as BaseDir for %% @zoom-file links).
type DecodeOptions struct {
	BaseDir  string
	FilePath string
	ReadFile func(path string) ([]byte, error) // optional FS hook for tests/linked files
}

// EncodeOptions controls formatting details when encoding a Diagram.
type EncodeOptions struct {
	IncludeZoomDirectives bool // default true for .mmd; false emits plain current-level Mermaid
	IncludeClassDefs      bool // default true
}

// ParseResult preserves the parsed Diagram alongside raw source provenance and diagnostics.
type ParseResult struct {
	diagram     domain.Diagram
	source      []byte
	format      string
	diagnostics []Diagnostic
}

// Codec encodes and decodes one diagram file format.
type Codec interface {
	Format() string
	Extensions() []string
	Decode(src []byte, opts DecodeOptions) ParseResult
	Encode(d domain.Diagram, opts EncodeOptions) ([]byte, error)
}

// ExportOptions parameterizes image export via o-mermaid.
type ExportOptions struct {
	Format string // "svg", "png", "html"
	Theme  string
	Output string
}

// ExportResult describes a completed external export.
type ExportResult struct {
	Path   string
	Format string
	Bytes  int
}
