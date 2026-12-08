package workspace

import (
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// LocationPair resolves one typed position shared by Canvas and Outline.
type LocationPair struct {
	location values.Selection
	level    diagrams.Level
	origin   values.Ref
}

func (p LocationPair) Location() values.Selection  { return p.location }
func (p LocationPair) ActiveLevel() diagrams.Level { return p.level }
func (p LocationPair) Origin() values.Ref          { return p.origin }

func (p LocationPair) FromCanvas(ref values.Ref) LocationPair {
	return p.selectFrom(ref, pane("canvas"))
}

func (p LocationPair) FromOutline(ref values.Ref) LocationPair {
	return p.selectFrom(ref, pane("outline"))
}

func (p LocationPair) selectFrom(ref, origin values.Ref) LocationPair {
	p.location = values.NewSelection(ref.Path(), &ref)
	p.origin = origin
	return p
}

func (p LocationPair) Reconcile(graph diagrams.Diagram) LocationPair {
	path := p.location.Path()
	p.level = graph.ClosestLevel(path)
	actual := p.level.Path()
	selected, present := p.location.Entity()
	if present && path == actual {
		if _, ok := p.level.Entity(selected); ok {
			return p
		}
		if selected == graph.Ref() || selected == p.level.Ref() {
			return p
		}
		if selected.Kind() == diagrams.KindStyle && actual.IsRoot() {
			if _, ok := graph.Class(selected.ID()); ok {
				return p
			}
		}
	}
	// If a level was removed, prefer its container in the closest surviving
	// ancestor when the container itself still exists.
	if path != actual {
		segments := path.Segments()
		if container, ok := p.level.Entity(segments[len(actual.Segments())].Ref()); ok {
			selected = container.Ref()
			p.location = values.NewSelection(actual, &selected)
			return p
		}
	}
	nodes := p.level.Nodes()
	if len(nodes) == 0 {
		p.location = values.NewSelection(actual, nil)
		return p
	}
	selected = nodes[0].Ref()
	p.location = values.NewSelection(actual, &selected)
	return p
}

func (p LocationPair) Transfer(transfer diagrams.Transfer) LocationPair {
	p.location = transfer.Selection(p.location)
	return p
}

func (p LocationPair) Enter(path values.Path) LocationPair {
	p.location = values.NewSelection(path, nil)
	return p
}

func (p LocationPair) Exit() LocationPair {
	segments := p.location.Path().Segments()
	if len(segments) == 0 {
		return p
	}
	return p.selectFrom(segments[len(segments)-1].Ref(), pane("canvas"))
}

func (p LocationPair) AtRoot() bool { return p.location.Path().IsRoot() }
func (p LocationPair) Empty() bool {
	_, ok := p.location.Entity()
	return !ok
}

func pane(id string) values.Ref { return values.NewRef("pane", id, values.Path{}) }
