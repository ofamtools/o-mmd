package workspace

import (
	"encoding/json"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/tree"
)

type outline struct {
	model *tree.Model
	refs  map[string]values.Ref
}

// replace preserves native fold/filter state while rebuilding typed rows.
func (o *outline) replace(graph diagrams.Diagram) {
	o.refs = make(map[string]values.Ref)
	root := graph.Root()
	top := o.row(root.Ref(), "Root")
	top.Children = o.children(root)
	for _, class := range graph.Classes() {
		top.Children = append(top.Children, o.row(class.Ref(), class.Ref().ID()))
	}
	if o.model == nil {
		o.model = tree.New([]tree.Node{top})
		return
	}
	o.model.SetNodes([]tree.Node{top})
}

func (o *outline) children(level diagrams.Level) []tree.Node {
	rows := make([]tree.Node, 0, len(level.Entities()))
	for _, entity := range level.Entities() {
		label := entity.Label()
		if label == "" {
			label = entity.ID()
		}
		row := o.row(entity.Ref(), label)
		if child, ok := entity.ChildLevel(); ok {
			row.Children = o.children(child)
		}
		rows = append(rows, row)
	}
	return rows
}

func (o *outline) row(ref values.Ref, label string) tree.Node {
	id := outlineID(ref)
	o.refs[id] = ref
	return tree.Node{ID: id, Label: label, Ref: &core.Ref{Kind: ref.Kind(), ID: ref.ID()}}
}

// Encode the path only at the widget boundary. Input resolves through refs,
// so ids containing punctuation never need to be parsed from widget facts.
func outlineID(ref values.Ref) string {
	path := ref.Path().Segments()
	parts := make([]string, 0, len(path)+2)
	parts = append(parts, ref.Kind())
	for _, segment := range path {
		parts = append(parts, segment.Ref().ID())
	}
	parts = append(parts, ref.ID())
	wire, _ := json.Marshal(parts)
	return string(wire)
}

func (o *outline) selected() (values.Ref, bool) {
	row, ok := o.model.Focused()
	if !ok {
		return values.Ref{}, false
	}
	ref, ok := o.refs[row.ID]
	return ref, ok
}

func (o *outline) reveal(selection values.Selection, level diagrams.Level) {
	if ref, ok := selection.Entity(); ok && o.model.Reveal(outlineID(ref)) {
		return
	}
	if container, ok := level.ParentNode(); ok && o.model.Reveal(outlineID(container.Ref())) {
		return
	}
	o.model.Reveal(outlineID(level.Ref()))
}

func (o *outline) resize(height int) { o.model.SetViewportHeight(height) }
func (o *outline) offset() int       { return o.model.Offset }
func (o *outline) view() ui.ViewNode { return o.model.View("outline") }

func (o *outline) handle(cmd core.Command) (values.Ref, bool) {
	before, _ := o.selected()
	if !o.model.HandleCommand(cmd) {
		return values.Ref{}, false
	}
	after, ok := o.selected()
	return after, ok && before != after
}
