package diagrams

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

type Transaction struct {
	base Diagram
}

func NewTransaction(graph Diagram) Transaction { return Transaction{base: graph} }

func (t Transaction) Commit(change values.Change) (Diagram, error) {
	next, _, err := t.CommitWithTransfer(change)
	return next, err
}

// CommitWithTransfer publishes an edit and the matching identity rewrite.
func (t Transaction) CommitWithTransfer(change values.Change) (Diagram, Transfer, error) {
	next, transfer, err := t.apply(change)
	if err == nil {
		err = firstError(Validate(next))
	}
	if err != nil {
		return t.base, Transfer{}, err
	}
	return next, transfer, nil
}

func (t Transaction) apply(change values.Change) (Diagram, Transfer, error) {
	if change.Verb() == "batch" {
		return t.batch(change)
	}
	var transfer Transfer
	next, err := t.rewrite(change, &transfer)
	if err != nil {
		return t.base, Transfer{}, err
	}
	return next.rewriteRelations(transfer.rewrites()), transfer, nil
}

func (t Transaction) batch(change values.Change) (Diagram, Transfer, error) {
	changes, ok := cells(change.Properties()).value("changes").([]values.Change)
	if !ok {
		return t.base, Transfer{}, fmt.Errorf("batch requires a changes property containing graph changes")
	}
	next := t.base
	var transfer Transfer
	for _, step := range changes {
		updated, moved, err := NewTransaction(next).apply(step)
		if err != nil {
			return t.base, Transfer{}, err
		}
		next = updated
		transfer = transfer.then(moved)
	}
	return next, transfer, nil
}

func (t Transaction) rewrite(change values.Change, transfer *Transfer) (Diagram, error) {
	target := change.Target()
	switch target.Kind() {
	case KindDiagram:
		return t.base.editDiagram(change, transfer)
	case KindStyle:
		return t.base.editStyle(change, transfer)
	default:
		return t.editHierarchy(change, transfer)
	}
}

func (t Transaction) editHierarchy(change values.Change, transfer *Transfer) (Diagram, error) {
	target := change.Target()
	path := target.Path()
	if change.Verb() == "promote-out" {
		if path.IsRoot() || target.Kind() != KindNode {
			return t.base, fmt.Errorf("promote-out needs a node in a child level")
		}
		path = path.Parent()
	}
	root, err := editLevel(t.base.Root(), path.Segments(), func(level Level) (Level, error) {
		return level.apply(change, transfer)
	})
	return t.base.withRoot(root.unbound()), err
}

func editLevel(current Level, segments []values.Segment, edit func(Level) (Level, error)) (Level, error) {
	if len(segments) == 0 {
		return edit(current)
	}
	child, ok := current.Child(segments[0])
	if !ok {
		id := segments[0].Ref().ID()
		if _, exists := current.Node(id); !exists {
			return current, fmt.Errorf("node %q does not exist at %s", id, PathString(current.Path()))
		}
		return current, fmt.Errorf("node %q at %s has no inline graph", id, PathString(current.Path()))
	}
	next, err := editLevel(child, segments[1:], edit)
	if err != nil {
		return current, err
	}
	node, _ := current.Node(segments[0].Ref().ID())
	return current.replace(node, node.withChild(next)), nil
}

func (d Diagram) editDiagram(change values.Change, transfer *Transfer) (Diagram, error) {
	if change.Verb() != "edit" || change.Target() != d.Ref() {
		return d, fmt.Errorf("invalid diagram edit %q", change.Verb())
	}
	props := d.props.merge(change.Properties())
	if err := textCells(props, "id", "dialect", "direction"); err != nil {
		return d, err
	}
	next := d.withProperties(props)
	if _, direction := cells(change.Properties()).property("direction"); direction {
		next = next.withRoot(d.root.withProperties(d.root.raw().merge([]values.Property{cell("direction", "")})))
	}
	transfer.move(d.Ref(), next.Ref())
	return next, nil
}

func (d Diagram) editStyle(change values.Change, transfer *Transfer) (Diagram, error) {
	ref := change.Target()
	if !ref.Path().IsRoot() {
		return d, fmt.Errorf("style %q must be at the diagram root", ref.ID())
	}
	styles := d.styleEntities()
	index := slices.IndexFunc(styles, func(style Entity) bool { return style.Ref() == ref })
	if change.Verb() == "remove" {
		if index < 0 {
			return d, fmt.Errorf("diagram class %q does not exist", ref.ID())
		}
		return d.withClasses(slices.Delete(styles, index, index+1)), nil
	}
	return d.putStyle(change, transfer, styles, index)
}

func (d Diagram) putStyle(change values.Change, transfer *Transfer, styles []Entity, index int) (Diagram, error) {
	ref := change.Target()
	var old cells
	switch change.Verb() {
	case "add":
		if index >= 0 {
			return d, fmt.Errorf("style %q already exists", ref.ID())
		}
	case "edit":
		definition, ok := d.Class(ref.ID())
		if !ok {
			return d, fmt.Errorf("style %q does not exist", ref.ID())
		}
		old = cells(definition.Properties())
	default:
		return d, fmt.Errorf("invalid style edit %q", change.Verb())
	}
	return d.saveStyle(ref, old.merge(change.Properties()), change, transfer, styles, index)
}

func (d Diagram) saveStyle(ref values.Ref, props cells, change values.Change, transfer *Transfer, styles []Entity, index int) (Diagram, error) {
	identity := "name"
	if _, present := cells(change.Properties()).property("id"); present {
		identity = "id"
	}
	id, err := editedID(ref.ID(), cells(change.Properties()), identity)
	if err != nil {
		return d, fmt.Errorf("class name is empty")
	}
	if _, exists := d.Class(id); id != ref.ID() && exists {
		return d, fmt.Errorf("style %q already exists", id)
	}
	next := NewEntity(localRef(KindStyle, id), props.merge([]values.Property{cell("name", id), cell("id", id)}), nil, values.Lineage{})
	if index < 0 {
		styles = append(styles, next)
	} else {
		styles[index] = next
	}
	transfer.move(ref, next.Ref())
	updated := d.withClasses(styles)
	if id != ref.ID() {
		updated = updated.withRoot(rewriteStyleName(d.Root(), ref.ID(), id).unbound())
	}
	return updated, nil
}

func editedID(current string, changes cells, key string) (string, error) {
	if prop, present := changes.property(key); present {
		current, _ = prop.Value().(string)
	}
	if strings.TrimSpace(current) == "" {
		return "", fmt.Errorf("identity is empty")
	}
	return current, nil
}

func textCells(props cells, keys ...string) error {
	for _, key := range keys {
		switch props.value(key).(type) {
		case nil, string, Direction:
		default:
			return fmt.Errorf("property %q needs text", key)
		}
	}
	return nil
}
