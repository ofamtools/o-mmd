package workspace

import (
	"fmt"
	"maps"
	"slices"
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
	target := s.scopedTarget(a)
	if kind := a.text("targetKind"); kind != "" && target.Kind() != kind {
		return fmt.Errorf("%s needs a selected %s", a.rawEvent().Verb(), kind)
	}
	if target.Kind() == "" {
		return nil
	}
	properties := a.rawEvent().Arguments()
	return s.commit(values.NewChange(a.text("verb"), target, properties))
}

func (s Session) motionDelta(a invocation) values.Point {
	scale := 1
	if key := a.text("stepSetting"); key != "" {
		scale = s.definitions.Settings().Int(key, scale)
	}
	return values.Point{X: a.int("dx") * scale, Y: a.int("dy") * scale}
}

func (s *Session) adjustProperties(a invocation) error {
	ref := s.target(a)
	entity, ok := diagrams.Inspect(s.revision.Diagram(), ref)
	if !ok {
		return nil
	}
	var edit []values.Property
	delta := s.motionDelta(a)
	for i, shift := range [...]int{delta.X, delta.Y} {
		axis := [...]string{"x", "y"}[i]
		if shift == 0 {
			continue
		}
		keys := a.strings(axis)
		if key, ok := a.argument(axis).(string); ok {
			keys = []string{key}
		}
		for _, key := range keys {
			if before, present := entity.Property(key); present {
				edit = append(edit, values.NewProperty(key, number(before.Value())+shift, before.Editor()))
			}
		}
	}
	if len(edit) == 0 {
		return nil
	}
	return s.commit(values.NewChange("edit", ref, edit))
}

func (s *Session) resetProperties(a invocation) error {
	entity, ok := diagrams.Inspect(s.revision.Diagram(), s.target(a))
	if !ok {
		return nil
	}
	var edits []values.Property
	defaults, _ := a.argument("values").(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		before, present := entity.Property(key)
		after := defaults[key]
		if present && text(before.Value()) != text(after) {
			edits = append(edits, values.NewProperty(key, after, before.Editor()))
		}
	}
	if len(edits) == 0 {
		return nil
	}
	return s.commit(values.NewChange("edit", entity.Ref(), edits))
}

func (s Session) scopedTarget(a invocation) values.Ref {
	target := s.target(a)
	switch a.text("scope") {
	case "level":
		return s.pair.ActiveLevel().Ref()
	case "active-edge":
		return s.workingEdge(target)
	default:
		return target
	}
}

func (s *Session) cycleProperty(a invocation) error {
	ref := s.scopedTarget(a)
	entity, ok := diagrams.Inspect(s.revision.Diagram(), ref)
	if !ok {
		return nil
	}
	key := a.text("key")
	if incoming := a.text("incomingKey"); incoming != "" && entity.FromID() != s.target(a).ID() {
		key = incoming
	}
	before, _ := entity.Property(key)
	next := nextChoice(choiceID(before), s.choices(a))
	if next == "" {
		return nil
	}
	return s.commit(values.NewChange("edit", ref, []values.Property{values.NewProperty(key, next, before.Editor())}))
}

// choiceID names a property's value the way its choices do: a reference such as
// a node's class is listed by ID.
func choiceID(property values.Property) string {
	if ref, ok := property.Value().(values.Ref); ok {
		return ref.ID()
	}
	return text(property.Value())
}

func (s *Session) insertEntity(a invocation) error {
	level := s.pair.ActiveLevel()
	target, serial := availableRef(level, a.text("kind"), a.text("prefix"))
	label := a.text("labelPrefix") + strconv.Itoa(serial)
	if id := a.text("id"); id != "" {
		target, label = values.NewRef(a.text("kind"), id, level.Path()), id
	}
	data := map[string]any{"label": label}
	defaults, _ := a.argument("properties").(map[string]any)
	maps.Copy(data, defaults)
	for _, arg := range a.argsExcept("id", "kind", "prefix", "labelPrefix", "properties", "link", "count") {
		data[arg.Key()] = arg.Value()
	}
	var props []values.Property
	for _, key := range slices.Sorted(maps.Keys(data)) {
		props = append(props, values.NewProperty(key, data[key], ""))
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
