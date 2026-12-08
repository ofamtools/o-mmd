package diagrams

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Transfer maps old typed identities to their new locations after an edit.
// Formats can rekey source provenance with Ref; workspace can use Selection.
type Transfer struct {
	rules []refTransfer
}

type refTransfer struct {
	from    values.Ref
	to      values.Ref
	created bool
}

func newRefTransfer(from, to values.Ref, created bool) refTransfer {
	return refTransfer{from: from, to: to, created: created}
}

func (t *Transfer) move(from, to values.Ref) {
	if from != to {
		t.rules = append(t.rules, newRefTransfer(from, to, false))
	}
}

func (t *Transfer) created(from, to values.Ref) {
	if from != to {
		t.rules = append(t.rules, newRefTransfer(from, to, true))
	}
}

func (t Transfer) rewrites() Transfer {
	rules := slices.DeleteFunc(slices.Clone(t.rules), refTransfer.creation)
	return Transfer{rules: rules}
}

func (r refTransfer) creation() bool { return r.created }

func (t Transfer) then(next Transfer) Transfer {
	return Transfer{rules: append(slices.Clone(t.rules), next.rules...)}
}

func (t Transfer) Empty() bool { return len(t.rules) == 0 }

func (t Transfer) Ref(ref values.Ref) values.Ref {
	for _, rule := range t.rules {
		ref = rule.ref(ref)
	}
	return ref
}

func (t Transfer) Path(path values.Path) values.Path {
	for _, rule := range t.rules {
		path = rule.path(path)
	}
	return path
}

func (t Transfer) Selection(selection values.Selection) values.Selection {
	path := t.Path(selection.Path())
	ref, ok := selection.Entity()
	if !ok {
		return values.NewSelection(path, nil)
	}
	next := t.Ref(ref)
	if ref.Path() == selection.Path() {
		path = next.Path()
	}
	return values.NewSelection(path, &next)
}

func (r refTransfer) ref(ref values.Ref) values.Ref {
	if ref == r.from {
		return r.to
	}
	return values.NewRef(ref.Kind(), ref.ID(), r.path(ref.Path()))
}

func (r refTransfer) path(path values.Path) values.Path {
	if r.created || r.from.Kind() != KindNode {
		return path
	}
	segments := path.Segments()
	i := slices.IndexFunc(segments, func(segment values.Segment) bool { return segment.Ref() == r.from })
	if i < 0 {
		return path
	}
	path = ChildPath(r.to.Path(), r.to.ID())
	for _, segment := range segments[i+1:] {
		path = ChildPath(path, segment.Ref().ID())
	}
	return path
}

func (t Transfer) lineage(lineage values.Lineage) values.Lineage {
	out := lineage.Outgoing()
	for depth, refs := range out {
		out[depth] = t.refs(refs)
	}
	return values.NewLineage(out)
}

func (t Transfer) refs(refs []values.Ref) []values.Ref {
	out := slices.Clone(refs)
	for i, ref := range out {
		out[i] = t.Ref(ref)
	}
	return out
}

func (t Transfer) properties(props cells) cells {
	out := slices.Clone(props)
	for i, p := range out {
		var value any
		switch arg := p.Value().(type) {
		case values.Ref:
			value = t.Ref(arg)
		case []values.Ref:
			value = t.refs(arg)
		case values.Path:
			value = t.Path(arg)
		case values.Lineage:
			value = t.lineage(arg)
		default:
			continue
		}
		out[i] = values.NewProperty(p.Key(), value, p.Editor())
	}
	return out
}
