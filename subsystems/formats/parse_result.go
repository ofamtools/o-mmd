package formats

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

type ParseResult struct {
	graph       diagrams.Diagram
	source      values.Source
	diagnostics []values.Diagnostic
	origins     map[values.Path]values.Location
}

func (r ParseResult) Diagram() diagrams.Diagram        { return r.graph }
func (r ParseResult) Source() values.Source            { return r.source }
func (r ParseResult) Diagnostics() []values.Diagnostic { return slices.Clone(r.diagnostics) }

func (r ParseResult) OK() bool {
	return !slices.ContainsFunc(r.diagnostics, func(d values.Diagnostic) bool { return d.Severity() == "error" })
}

// Origin finds the canonical file for the level that owns ref.
func (r ParseResult) Origin(ref values.Ref) (values.Location, bool) {
	for path := ref.Path(); ; path = path.Parent() {
		if origin, ok := r.origins[path]; ok {
			return origin, true
		}
		if path.IsRoot() {
			return values.Location{}, false
		}
	}
}
