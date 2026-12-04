package codec

import (
	"bytes"
	"slices"

	"ofam.dev/o-mmd/domain"
)

func newParseResult(diagram domain.Diagram, source []byte, format string, diagnostics []Diagnostic) ParseResult {
	return ParseResult{
		diagram:     diagram,
		source:      bytes.Clone(source),
		format:      format,
		diagnostics: slices.Clone(diagnostics),
	}
}

// Diagram returns the parsed immutable Diagram snapshot.
func (r ParseResult) Diagram() domain.Diagram {
	return r.diagram
}

// Source returns a defensive copy of the raw input bytes.
func (r ParseResult) Source() []byte {
	return bytes.Clone(r.source)
}

// Format returns the codec format identifier (e.g. "mmd" or "ommd").
func (r ParseResult) Format() string {
	return r.format
}

// Diagnostics returns a defensive copy of all parse diagnostics.
func (r ParseResult) Diagnostics() []Diagnostic {
	return slices.Clone(r.diagnostics)
}

// Errors returns only error-severity diagnostics.
func (r ParseResult) Errors() []Diagnostic {
	var errs []Diagnostic
	for _, d := range r.diagnostics {
		if d.Severity == domain.SeverityError {
			errs = append(errs, d)
		}
	}
	return errs
}

// OK reports whether parsing completed with zero error-severity diagnostics.
func (r ParseResult) OK() bool {
	for _, d := range r.diagnostics {
		if d.Severity == domain.SeverityError {
			return false
		}
	}
	return true
}
