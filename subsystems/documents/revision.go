package documents

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// Revision is an immutable publication of the draft and its last valid graph.
type Revision struct {
	id          values.Revision
	location    values.Location
	diagram     diagrams.Diagram
	draft       values.Source
	diagnostics []values.Diagnostic
	canonical   values.Source
	transfer    diagrams.Transfer
}

func newRevision(graph diagrams.Diagram, draft values.Source, canonical []byte, diagnostics []values.Diagnostic) Revision {
	return Revision{
		id: values.NewRevision(1), location: draft.Location(), diagram: graph, draft: draft,
		diagnostics: slices.Clone(diagnostics), canonical: values.NewSource(draft.Location(), draft.Format(), canonical),
	}
}

func (r Revision) ID() values.Revision              { return r.id }
func (r Revision) Diagram() diagrams.Diagram        { return r.diagram }
func (r Revision) Location() values.Location        { return r.location }
func (r Revision) Format() values.Format            { return r.draft.Format() }
func (r Revision) Source() values.Source            { return r.draft }
func (r Revision) Diagnostics() []values.Diagnostic { return slices.Clone(r.diagnostics) }

// Transfer is the identity mapping produced by the visual edit that published this revision.
func (r Revision) Transfer() diagrams.Transfer { return r.transfer }

func (r Revision) Writable() values.Source {
	if len(r.diagnostics) > 0 {
		return r.draft
	}
	return r.canonical
}

func (r Revision) withGraph(graph diagrams.Diagram, content []byte, transfer diagrams.Transfer) Revision {
	source := values.NewSource(r.draft.Location(), r.Format(), content)
	r.id = r.nextID()
	r.diagram = graph
	r.draft = source
	r.canonical = source
	r.diagnostics = nil
	r.transfer = transfer
	return r
}

func (r Revision) withDraft(draft values.Source, diagnostics []values.Diagnostic) Revision {
	r.id = r.nextID()
	r.draft = draft
	r.diagnostics = slices.Clone(diagnostics)
	r.transfer = diagrams.Transfer{}
	return r
}

func (r Revision) withParsedGraph(graph diagrams.Diagram, canonical []byte) Revision {
	r.diagram = graph
	r.canonical = values.NewSource(r.draft.Location(), r.Format(), canonical)
	return r
}

func (r Revision) atDestination(location values.Location) Revision {
	if r.location == location {
		return r
	}
	r.id = r.nextID()
	r.location = location
	r.transfer = diagrams.Transfer{}
	if location.Kind() == "file" {
		r.draft = values.NewSource(location, r.Format(), r.draft.Bytes())
		r.canonical = values.NewSource(location, r.Format(), r.canonical.Bytes())
	}
	return r
}

func (r Revision) canonicalBytes() []byte  { return r.canonical.Bytes() }
func (r Revision) nextID() values.Revision { return values.NewRevision(r.id.ID() + 1) }
