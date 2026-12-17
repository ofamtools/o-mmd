package presentation

import (
	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// Page composes catalog-loaded ViewNodes using one immutable Snapshot.
type Page struct{ snapshot Snapshot }

func NewPage(snapshot Snapshot) Page { return Page{snapshot: snapshot} }

func (p Page) View() ui.ViewNode {
	ref := p.snapshot.Page().Layout()
	if ref.Kind() == "" {
		ref = localRef("page", "workspace")
	}
	root, err := p.snapshot.Definitions().View(ref)
	if err != nil {
		return ui.ViewNode{}
	}
	facts := p.Facts()
	if contextual, _ := root.Props["propertySurface"].(bool); contextual {
		target, ok := p.snapshot.Selection().Entity()
		if !ok {
			target = p.snapshot.Graph().Ref()
		}
		root = p.propertiesNode(target)
	}
	p.fill(&root, facts)
	p.mountTrail(&root)
	if overlay := p.overlay(facts); overlay.Kind != "" {
		root.Children = append(root.Children, overlay)
	}
	p.chrome(&root, facts)
	root.Facts = mergeFacts(root.Facts, facts)
	return withCollectionTraits(root)
}

// Facts supplies the app context for native binding resolution even when a
// trapping overlay isolates the background regions.
func (p Page) Facts() map[string]any {
	facts := p.snapshot.Native().Facts()
	selection := p.snapshot.Selection()
	ref, hasSelection := selection.Entity()
	selected, _ := p.snapshot.ActiveLevel().Entity(ref)
	facts["hasSelection"] = hasSelection
	facts["selectedKind"] = ref.Kind()
	facts["canZoomIn"] = selected.CanZoomIn()
	facts["canZoomOut"] = !selection.Path().IsRoot()
	facts["zoomDepth"] = len(selection.Path().Segments())
	facts["parseError"] = len(p.snapshot.Diagnostics()) > 0
	for _, key := range [...]string{"splitView", "showOutline", "showProperties"} {
		facts[key] = preference(facts, p.snapshot.Definitions(), key)
	}
	if _, captured := facts["canUndo"]; !captured {
		facts["canUndo"] = factInt(facts, "undoCount") > 0
	}
	if _, captured := facts["canRedo"]; !captured {
		facts["canRedo"] = factInt(facts, "redoCount") > 0
	}
	facts["focusedId"] = p.snapshot.Page().Focused().ID()
	facts["path"] = selection.Path()
	if hasSelection {
		facts["ref"] = ref
	}
	commands := p.snapshot.Definitions().Commands()
	ids := make([]string, 0, len(commands))
	for _, command := range commands {
		ids = append(ids, command.ID)
	}
	facts["paletteEntries"] = ids
	return facts
}

func (p Page) fill(root *ui.ViewNode, facts map[string]any) {
	if body := root.ByID("body"); body != nil && len(body.Children) == 0 {
		body.Children = []ui.ViewNode{p.body(facts)}
	}
	focus := p.snapshot.Page().Focused().ID()
	for _, id := range [...]string{"canvas", "raw", "outline", "properties"} {
		if node := root.ByID(id); node != nil {
			*node = composeWidget(*node, p.pane(id, focus, facts))
		}
	}
}

func (p Page) body(facts map[string]any) ui.ViewNode {
	definitions := p.snapshot.Definitions()
	center := p.template("canvas")
	if preference(facts, definitions, "splitView") {
		center = p.split("workspace.split", "splitRatio", center, p.template("raw"))
	} else if mode, ok := definitions.Lookup(localRef("mode", stringValue(facts["mode"]))); ok {
		// A mode that works in one pane shows that pane alone.
		if pane := propertyDefinitionText(mode, "pane"); pane != "" {
			center = p.template(pane)
		}
	}
	if preference(facts, definitions, "showProperties") {
		center = p.split("properties.split", "propertiesRatio", center, p.template("properties"))
	}
	if preference(facts, definitions, "showOutline") {
		center = p.split("main.split", "outlineRatio", p.template("outline"), center)
	}
	return center
}

func (p Page) pane(id, focus string, facts map[string]any) ui.ViewNode {
	switch id {
	case "canvas":
		return p.canvasNode(id == focus)
	case "outline":
		return p.outlineNode(id == focus)
	case "properties":
		return p.dockedProperties()
	default:
		return p.rawNode(facts)
	}
}

func (p Page) template(id string) ui.ViewNode {
	node, _ := p.snapshot.Definitions().View(localRef("page", id))
	return node
}

func (p Page) split(id, ratioKey string, children ...ui.ViewNode) ui.ViewNode {
	node := p.template(id)
	ratio := p.snapshot.Definitions().Settings().Float(ratioKey, node.Ratio)
	if ratio > 0 && ratio < 1 {
		if trailing, _ := node.Props["trailingRatio"].(bool); trailing {
			ratio = 1 - ratio
		}
		node.Ratio = ratio
	}
	node.Children = children
	return node
}

func (p Page) propertiesNode(ref values.Ref) ui.ViewNode {
	layout, _ := p.snapshot.Definitions().Lookup(p.snapshot.Page().Layout())
	return NewProperties(p.snapshot, ref).View(layout)
}

func settingValue(definitions catalog.Definitions, key string) any {
	row, _ := definitions.Lookup(localRef("setting", key))
	return propertyDefinitionValue(row, "value")
}

func preference(facts map[string]any, definitions catalog.Definitions, key string) bool {
	if value, ok := facts[key].(bool); ok {
		return value
	}
	return definitions.Settings().Bool(key, false)
}
