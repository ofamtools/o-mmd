package presentation

import (
	"maps"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

func localRef(kind, id string) values.Ref {
	return values.NewRef(kind, id, values.Path{})
}

func uiRef(ref values.Ref) *core.Ref {
	return &core.Ref{Kind: ref.Kind(), ID: ref.ID()}
}

func propertyValue(properties []values.Property, key string) any {
	for _, property := range properties {
		if property.Key() == key {
			return property.Value()
		}
	}
	return nil
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func propertyText(properties []values.Property, key string) string {
	return stringValue(propertyValue(properties, key))
}

func propertyDefinitionValue(definition values.Definition, key string) any {
	return propertyValue(definition.Properties(), key)
}

func propertyDefinitionText(definition values.Definition, key string) string {
	return stringValue(propertyDefinitionValue(definition, key))
}

// composeWidget combines configuration with the workspace's settled native
// state. The template owns layout and the widget supplies its live projection.
func composeWidget(template, node ui.ViewNode) ui.ViewNode {
	if node.Kind == "" {
		return template
	}
	props, facts := template.Props, template.Facts
	var badges []ui.Badge
	if len(template.Badges) > 0 {
		badges = template.Badges
	}
	node.ID = template.ID
	node.Focusable = node.Focusable || template.Focusable
	node.Scope = firstText(template.Scope, node.Scope)
	node.Title = firstText(node.Title, template.Title)
	node.Tone = firstText(template.Tone, node.Tone)
	node.Box, node.Padding, node.Border = template.Box, template.Padding, template.Border
	node.Traits = append(slices.Clone(node.Traits), template.Traits...)
	node.Props = mergeFacts(props, node.Props)
	node.Facts = mergeFacts(facts, node.Facts)
	node.Badges = append(badges, node.Badges...)
	return node
}

func mergeFacts(base, extension map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extension))
	maps.Copy(out, base)
	maps.Copy(out, extension)
	return out
}

func firstText(choices ...string) string {
	for _, text := range choices {
		if text != "" {
			return text
		}
	}
	return ""
}

func withCollectionTraits(node ui.ViewNode) ui.ViewNode {
	switch node.Kind {
	case ui.KindTable, ui.KindTree, ui.KindPicker:
		for _, trait := range [...]string{traits.TraitNav, traits.TraitScroll, traits.TraitFilter, traits.TraitSelect} {
			if !slices.Contains(node.Traits, trait) {
				node.Traits = append(node.Traits, trait)
			}
		}
	}
	for i, child := range node.Children {
		node.Children[i] = withCollectionTraits(child)
	}
	return node
}
