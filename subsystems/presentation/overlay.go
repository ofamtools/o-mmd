package presentation

import (
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

func (p Page) overlay(facts map[string]any) ui.ViewNode {
	ref := p.snapshot.Page().Overlay()
	if ref.Kind() == "" {
		return ui.ViewNode{}
	}
	definitions := p.snapshot.Definitions()
	node, err := definitions.Overlay(ref)
	if err != nil {
		return ui.ViewNode{}
	}
	target := p.overlayTarget(facts)
	node.Title = scopedTitle(node.Title, target)
	for i, child := range node.Children {
		node.Children[i] = p.overlayChild(child, ref, target, facts)
	}
	if notice := stringValue(facts["modalNotice"]); notice != "" {
		child, _ := definitions.View(localRef("overlay-part", "notice"))
		setChromeText(&child, " "+notice, child.Tone)
		if child.Kind != "" {
			node.Children = append(node.Children, child)
		}
	}
	node.Facts = mergeFacts(node.Facts, map[string]any{"editing": facts["editing"]})
	if target.Kind() != "" {
		node.Ref = uiRef(target)
		node.Facts["ref"], node.Facts["path"] = target, target.Path()
	}
	return node
}

func (p Page) overlayTarget(facts map[string]any) values.Ref {
	if target, ok := facts["modalTarget"].(values.Ref); ok {
		return target
	}
	selected, _ := p.snapshot.Selection().Entity()
	return selected
}

func (p Page) overlayChild(template ui.ViewNode, overlay, target values.Ref, facts map[string]any) ui.ViewNode {
	node := template
	if widget, ok := p.snapshot.Native().Widget(template.ID); ok {
		node = composeWidget(template, widget)
	} else if template.Kind == ui.KindForm {
		node = p.formNode(template, localRef("form", overlay.ID()), target)
	} else {
		for i, child := range node.Children {
			node.Children[i] = p.overlayChild(child, overlay, target, facts)
		}
	}
	return p.withPaletteEntries(node, facts)
}

// withPaletteEntries reaches the command list whether it stands alone or
// shares a split with the argument form.
func (p Page) withPaletteEntries(node ui.ViewNode, facts map[string]any) ui.ViewNode {
	if node.Kind == ui.KindPicker {
		return p.paletteNode(node, facts)
	}
	node.Children = slices.Clone(node.Children)
	for i, child := range node.Children {
		node.Children[i] = p.withPaletteEntries(child, facts)
	}
	return node
}

// OverlayForm projects catalog form parameters and contextual defaults into
// the overlay's declared native form. Workspace can initialize a widget from
// these props before publishing its live native projection.
func OverlayForm(snapshot Snapshot, overlay, target values.Ref) ui.ViewNode {
	node, _ := snapshot.Definitions().Overlay(overlay)
	form := findKind(node, ui.KindForm)
	return NewPage(snapshot).formNode(form, localRef("form", overlay.ID()), target)
}

func findKind(node ui.ViewNode, kind string) ui.ViewNode {
	if node.Kind == kind {
		return node
	}
	for _, child := range node.Children {
		if found := findKind(child, kind); found.Kind != "" {
			return found
		}
	}
	return ui.ViewNode{}
}

func (p Page) formNode(node ui.ViewNode, form, target values.Ref) ui.ViewNode {
	definitions := p.snapshot.Definitions()
	descriptor, found := definitions.Lookup(form)
	if !found || node.Kind == "" {
		return node
	}
	formFields, initial, _ := definitions.Form(form)
	if initial == nil {
		initial = make(map[string]any)
	}
	properties := NewProperties(p.snapshot, target)
	contextual, _ := propertyDefinitionValue(descriptor, "allProperties").(bool)
	if contextual && target.Kind() != "" {
		node = properties.Compose(node)
	}
	fields, _ := node.Props["fields"].([]core.ParamSpec)
	actual, _ := node.Props["values"].(map[string]any)
	for _, field := range formFields {
		p.addFormField(&fields, initial, field, target)
	}
	node.Title = firstText(scopedTitle(propertyDefinitionText(descriptor, "title"), target), node.Title)
	node.Props = mergeFacts(node.Props, map[string]any{
		"fields": fields, "values": mergeFacts(initial, actual),
		"submitRow":   propertyDefinitionValue(descriptor, "submitRow"),
		"submitLabel": propertyDefinitionText(descriptor, "submitLabel"),
		"editing":     propertyDefinitionValue(descriptor, "editing"),
	})
	return node
}

func (p Page) addFormField(fields *[]core.ParamSpec, initial map[string]any, field core.ParamSpec, target values.Ref) {
	for _, existing := range *fields {
		if existing.Name == field.Name {
			return
		}
	}
	*fields = append(*fields, field)
	if _, supplied := initial[field.Name]; !supplied {
		value, _ := nativeValue(propertyValue(NewProperties(p.snapshot, target).data(), field.Name))
		initial[field.Name] = value
	}
}

func scopedTitle(title string, ref values.Ref) string {
	return strings.ReplaceAll(title, "%s", ref.ID())
}

func (p Page) paletteNode(node ui.ViewNode, facts map[string]any) ui.ViewNode {
	node.Facts = mergeFacts(node.Facts, map[string]any{"paletteEntries": facts["paletteEntries"]})
	if filtering, ok := node.Props["filtering"].(bool); ok {
		node.Facts["editing"] = filtering
	}
	if _, captured := node.Props["items"]; captured {
		return node
	}
	commands := p.snapshot.Definitions().Commands()
	items := make([]any, 0, len(commands))
	for _, command := range commands {
		items = append(items, map[string]any{"id": command.ID, "label": command.ID, "description": command.Description})
	}
	palette, _ := p.snapshot.Definitions().Lookup(localRef("palette", "commands"))
	node.Props = mergeFacts(node.Props, map[string]any{
		"items": items, "placeholder": propertyDefinitionText(palette, "placeholder"), "filtering": false,
	})
	return node
}
