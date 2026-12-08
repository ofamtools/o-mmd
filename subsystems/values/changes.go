package values

import (
	"maps"
	"slices"
)

// Revision identifies a publication independently of undo and redo position.
type Revision struct {
	id uint64
}

func NewRevision(id uint64) Revision { return Revision{id: id} }
func (r Revision) ID() uint64        { return r.id }

// Change is an atomic intent and its optional edited properties.
type Change struct {
	verb       string
	target     Ref
	properties []Property
}

func NewChange(verb string, target Ref, properties []Property) Change {
	return Change{verb: verb, target: target, properties: slices.Clone(properties)}
}

func (c Change) Verb() string           { return c.verb }
func (c Change) Target() Ref            { return c.target }
func (c Change) Properties() []Property { return slices.Clone(c.properties) }

// Lineage holds flat outgoing relations grouped by depth, with direct
// relations at depth zero. Each ref appears at its closest depth.
type Lineage struct {
	outgoing map[int][]Ref
}

func NewLineage(outgoing map[int][]Ref) Lineage {
	if len(outgoing) == 0 {
		return Lineage{}
	}
	owned := make(map[int][]Ref, len(outgoing))
	seen := make(map[Ref]struct{})
	for _, depth := range slices.Sorted(maps.Keys(outgoing)) {
		for _, ref := range outgoing[depth] {
			if _, exists := seen[ref]; exists {
				continue
			}
			seen[ref] = struct{}{}
			owned[depth] = append(owned[depth], ref)
		}
	}
	return Lineage{outgoing: owned}
}

func (l Lineage) Immediate() []Ref { return slices.Clone(l.outgoing[0]) }

// Outgoing returns every retained relation, including same-depth ties.
func (l Lineage) Outgoing() map[int][]Ref {
	outgoing := maps.Clone(l.outgoing)
	for depth, refs := range outgoing {
		outgoing[depth] = slices.Clone(refs)
	}
	return outgoing
}

// Nearest returns the sole closest ref of kind. A tie is ambiguous.
func (l Lineage) Nearest(kind string) (Ref, bool) {
	var nearest Ref
	var closest, count int
	for depth, refs := range l.outgoing {
		if count > 0 && depth > closest {
			continue
		}
		for _, ref := range refs {
			if ref.Kind() != kind {
				continue
			}
			if count == 0 || depth < closest {
				nearest, closest, count = ref, depth, 0
			}
			count++
		}
	}
	if count != 1 {
		return Ref{}, false
	}
	return nearest, true
}
