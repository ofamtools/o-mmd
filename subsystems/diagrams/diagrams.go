// Package diagrams owns immutable hierarchical graphs and their atomic edits.
package diagrams

import "ofam.dev/o-mmd/subsystems/values"

type Diagrams struct{}

func New() Diagrams { return Diagrams{} }

func (Diagrams) Inspect(graph Diagram, ref values.Ref) (Entity, bool) {
	return NewInspector(graph).Resolve(ref)
}

func (Diagrams) Apply(graph Diagram, change values.Change) (Diagram, error) {
	return NewTransaction(graph).Commit(change)
}

func (Diagrams) Validate(graph Diagram) []values.Diagnostic {
	return NewInspector(graph).Diagnostics()
}

func Inspect(graph Diagram, ref values.Ref) (Entity, bool) {
	return NewInspector(graph).Resolve(ref)
}

func Apply(graph Diagram, change values.Change) (Diagram, error) {
	return NewTransaction(graph).Commit(change)
}

func Validate(graph Diagram) []values.Diagnostic {
	return NewInspector(graph).Diagnostics()
}
