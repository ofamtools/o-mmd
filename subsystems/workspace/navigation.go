package workspace

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func (s *Session) selectNeighbor(a invocation) error {
	from, _ := s.pair.Location().Entity()
	next, ok := s.scene.Neighbor(from, values.Direction(a.text("dir")))
	if _, exists := selectionBounds(s.pair.Location(), s.scene); !exists {
		next, ok = s.scene.FirstID()
	}
	if ok {
		s.pair = s.pair.FromCanvas(next)
	}
	return nil
}

func (s *Session) selectLocation(a invocation) error {
	ref := a.scope()
	if id := a.text("id"); id != "" {
		ref = values.NewRef(a.text("kind"), id, s.pair.ActiveLevel().Path())
		if _, ok := s.pair.ActiveLevel().Entity(ref); !ok {
			return fmt.Errorf("%s %q does not exist", ref.Kind(), id)
		}
	}
	if ref == (values.Ref{}) {
		return fmt.Errorf("selection needs an entity reference")
	}
	previous := s.pair.Location()
	if s.focus.Is(pane("outline")) {
		s.pair = s.pair.FromOutline(ref)
	} else {
		s.pair = s.pair.FromCanvas(ref)
	}
	if s.pair.Location() == previous {
		s.viewport = s.viewport.Reveal(previous, s.scene)
	}
	return nil
}

func (s *Session) enterLevel(a invocation) error {
	ref := s.target(a)
	node, ok := diagrams.Inspect(s.buffer.Snapshot().Diagram(), ref)
	if !ok || node.Kind() != diagrams.KindNode {
		return nil
	}
	if !node.HasChildren() && a.bool("create") {
		if err := s.commit(values.NewChange("open-child-graph", ref, nil)); err != nil {
			return err
		}
	}
	s.pair = s.pair.Enter(node.ChildPath())
	s.viewport = s.viewport.Center()
	return nil
}

func (s *Session) exitLevel(invocation) error {
	s.pair = s.pair.Exit()
	s.viewport = s.viewport.Center()
	return nil
}

func (s *Session) rootLevel(invocation) error {
	s.pair = s.pair.Enter(values.Path{})
	s.viewport = s.viewport.Center()
	return nil
}

func (s *Session) jumpOutline(a invocation) error {
	if path, ok := a.argument("path").(values.Path); ok {
		s.pair = s.pair.Enter(path)
		s.viewport = s.viewport.Center()
		return nil
	}
	ref, ok := s.page.outlineSelection()
	if !ok {
		return nil
	}
	node, found := diagrams.Inspect(s.revision.Diagram(), ref)
	if found && node.Kind() == diagrams.KindNode && node.HasChildren() {
		s.pair = s.pair.Enter(node.ChildPath())
	} else if ref == s.revision.Diagram().Root().Ref() {
		s.pair = s.pair.Enter(values.Path{})
	} else {
		s.pair = s.pair.FromOutline(ref)
	}
	s.viewport = s.viewport.Center()
	return nil
}

func (s *Session) panViewport(a invocation) error {
	s.viewport = s.viewport.PanBy(s.motionDelta(a))
	return nil
}

func (s *Session) centerViewport(invocation) error {
	s.viewport = s.viewport.Center()
	s.page = s.page.withStatus("Centered viewport", "muted")
	return nil
}

func (s *Session) centerSelection(invocation) error {
	if _, ok := selectionBounds(s.pair.Location(), s.scene); ok {
		s.viewport = s.viewport.CenterSelection()
		s.page = s.page.withStatus("Centered selection", "muted")
	}
	return nil
}
