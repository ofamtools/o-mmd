package workspace

import (
	"fmt"
	"strconv"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func (s Session) target(a invocation) values.Ref {
	if target := a.scope(); target != (values.Ref{}) {
		return target
	}
	ref, _ := s.pair.Location().Entity()
	return ref
}

func (s *Session) commit(change values.Change) error {
	_, err := s.buffer.Apply(change)
	return err
}

func (s *Session) mutate(a invocation) error {
	target := s.target(a)
	if target.Kind() == "" {
		return nil
	}
	properties := a.rawEvent().Arguments()
	return s.commit(values.NewChange(a.text("verb"), target, properties))
}

func (s *Session) adjustProperties(a invocation) error {
	ref := s.target(a)
	entity, ok := diagrams.Inspect(s.revision.Diagram(), ref)
	if !ok {
		return nil
	}
	var edit []values.Property
	for _, axis := range []string{"x", "y"} {
		key, delta := a.text(axis), a.int("d"+axis)
		if key != "" && delta != 0 {
			before, _ := entity.Property(key)
			edit = append(edit, values.NewProperty(key, number(before.Value())+delta, before.Editor()))
		}
	}
	if len(edit) == 0 {
		return nil
	}
	return s.commit(values.NewChange("edit", ref, edit))
}

func (s Session) cycleTarget(a invocation) values.Ref {
	level := s.pair.ActiveLevel()
	target := s.target(a)
	switch a.text("scope") {
	case "level":
		return level.Ref()
	case "outgoing":
		for _, edge := range level.Edges() {
			if edge.FromID() == target.ID() {
				return edge.Ref()
			}
		}
		return values.Ref{}
	default:
		return target
	}
}

func (s *Session) cycleProperty(a invocation) error {
	ref := s.cycleTarget(a)
	entity, ok := diagrams.Inspect(s.revision.Diagram(), ref)
	if !ok {
		return nil
	}
	key := a.text("key")
	before, _ := entity.Property(key)
	next := nextChoice(text(before.Value()), s.choices(a))
	if next == "" {
		return nil
	}
	return s.commit(values.NewChange("edit", ref, []values.Property{values.NewProperty(key, next, before.Editor())}))
}

func (s *Session) insertEntity(a invocation) error {
	level := s.pair.ActiveLevel()
	target, serial := availableRef(level, a.text("kind"), a.text("prefix"))
	data, _ := a.argument("properties").(map[string]any)
	props := []values.Property{values.NewProperty("label", a.text("labelPrefix")+strconv.Itoa(serial), "text")}
	for key, value := range data {
		props = append(props, values.NewProperty(key, value, ""))
	}
	change := values.NewChange("add", target, props)
	from := s.target(a)
	if style := a.text("link"); style != "" && from.Kind() == diagrams.KindNode {
		change = values.NewChange("batch", level.Ref(), []values.Property{
			values.NewProperty("changes", []values.Change{change, edgeChange(from, target, style)}, ""),
		})
	}
	if err := s.commit(change); err != nil {
		return err
	}
	s.pair = s.pair.FromCanvas(target)
	return nil
}

func availableRef(level diagrams.Level, kind, prefix string) (values.Ref, int) {
	for num := 1; ; num++ {
		ref := values.NewRef(kind, fmt.Sprintf("%s%d", prefix, num), level.Path())
		if _, found := level.Entity(ref); !found {
			return ref, num
		}
	}
}

func (s *Session) beginConnection(a invocation) error {
	from := s.target(a)
	if from.Kind() != diagrams.KindNode {
		return nil
	}
	s.connection = s.connection.Begin(from)
	s.page = s.page.withStatus("Connect from "+from.ID()+": navigate to target and press Enter", "canvas.connect")
	return nil
}

func (s *Session) completeConnection(a invocation) error {
	from := s.connection.First()
	target := s.target(a)
	change, err := s.connection.Complete(target)
	s.connection = s.connection.Cancel()
	if err != nil {
		return err
	}
	if kind := a.text("kind"); kind != "" {
		change = edgeChange(from, target, kind)
	}
	return s.commit(change)
}

func (s *Session) cancelConnection(invocation) error {
	s.connection = s.connection.Cancel()
	s.page = s.page.withStatus("Connect cancelled", "muted")
	return nil
}

func (s *Session) historyMove(a invocation) error {
	if a.text("direction") == "undo" {
		if _, ok := s.buffer.Undo(); !ok {
			s.page = s.page.withStatus("Nothing to undo", "muted")
		}
	} else if _, ok := s.buffer.Redo(); !ok {
		s.page = s.page.withStatus("Nothing to redo", "muted")
	}
	return nil
}

func (s *Session) saveDocument(a invocation) error {
	destination := s.revision.Location()
	if path := a.text("output"); path != "" {
		destination = values.NewLocation("file", path, "")
	}
	if destination.Kind() != "file" {
		destination = values.NewLocation("file", "diagram."+s.revision.Format().Key(), "")
	}
	if err := s.documents.Save(s.buffer, destination); err != nil {
		return fmt.Errorf("save failed: %w", err)
	}
	revision := s.buffer.Snapshot()
	s.page = s.page.withStatus(fmt.Sprintf("Saved %s (%d bytes)", revision.Location().Key(), len(revision.Writable().Bytes())), "accent")
	return nil
}
