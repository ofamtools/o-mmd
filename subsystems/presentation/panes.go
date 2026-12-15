package presentation

import (
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

func (p Page) canvasNode(focused bool) ui.ViewNode {
	level := p.snapshot.ActiveLevel()
	geometry := p.snapshot.Geometry()
	ref := localRef("pane", "canvas")
	size, _ := geometry.Bounds(ref)
	offset, _ := geometry.Offset(ref)
	selection := p.snapshot.Selection()
	selected, hasSelection := selection.Entity()
	facts := p.snapshot.Native().Facts()
	connectFrom, _ := facts["connectFrom"].(values.Ref)
	theme := p.snapshot.Native().Theme()
	frame := CanvasFrame(level, p.snapshot.Definitions(), values.NewRect(offset, size.Size()), selected, connectFrom, theme, focused)
	node := ui.ViewNode{
		Kind: ui.KindRaw, Focusable: true, Badges: canvasBadges(level, connectFrom),
		Facts: map[string]any{"path": level.Path(), "focused": focused},
		Props: map[string]any{"lines": frame.Lines()},
	}
	if hasSelection {
		node.Ref = uiRef(selected)
		node.Facts["ref"] = selected
	}
	return node
}

func canvasBadges(level diagrams.Level, connectFrom values.Ref) []ui.Badge {
	badges := []ui.Badge{{Text: fmt.Sprintf("%d nodes", len(level.Nodes())), Tone: "muted"}}
	if count := len(level.Edges()); count > 0 {
		badges = append(badges, ui.Badge{Text: fmt.Sprintf("%d edges", count), Tone: "muted"})
	}
	if depth := len(level.Path().Segments()); depth > 0 {
		badges = append(badges, ui.Badge{Text: fmt.Sprintf("L%d", depth+1), Tone: "accent"})
	}
	if from := connectFrom.ID(); from != "" {
		badges = append(badges, ui.Badge{Text: "link from " + from, Tone: "canvas.connect"})
	}
	return badges
}

func (p Page) rawNode(facts map[string]any) ui.ViewNode {
	source := p.snapshot.Source()
	content := string(source.Bytes())
	mode := strings.ToUpper(firstText(stringValue(facts["rawMode"]), "normal"))
	format := firstText(source.Format().Key(), "mmd")
	node, ok := p.snapshot.Native().Widget("raw")
	if !ok {
		node = ui.ViewNode{
			Kind: ui.KindInput, Focusable: true,
			Props: map[string]any{"value": content, "multiline": true},
		}
	}
	node.Title = fmt.Sprintf("Raw Source (.%s) · %s", format, mode)
	node.Badges = []ui.Badge{{Text: fmt.Sprintf("%dL", strings.Count(content, "\n")+1), Tone: "muted"}}
	if errors := len(p.snapshot.Diagnostics()); errors > 0 {
		node.Badges = append(node.Badges, ui.Badge{Text: fmt.Sprintf("%d err", errors), Tone: "error"})
	} else {
		node.Badges = append(node.Badges, ui.Badge{Text: "synced", Tone: "class.dat"})
	}
	return node
}

func (p Page) dockedProperties() ui.ViewNode {
	target := p.snapshot.PropertyTarget()
	node := NewProperties(p.snapshot, target).Compose(ui.ViewNode{Kind: ui.KindForm})
	if widget, ok := p.snapshot.Native().Widget("properties"); ok {
		widget.Ref = node.Ref
		node = composeWidget(node, widget)
	}
	title := p.template("properties").Title
	if kind := target.Kind(); kind != "" {
		title += " · " + strings.ToUpper(kind[:1]) + kind[1:] + " " + target.ID()
	}
	node.Title = title
	return node
}
