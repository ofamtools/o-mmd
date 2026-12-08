package presentation

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

// Properties resolves the same editable property stream for any surface.
type Properties struct {
	snapshot Snapshot
	target   values.Ref
}

func NewProperties(snapshot Snapshot, ref values.Ref) Properties {
	return Properties{snapshot: snapshot, target: ref}
}

func (p Properties) Rows() []values.Property {
	stored := p.data()
	declared := p.snapshot.Definitions().Properties(p.target)
	index := make(map[string]values.Property, len(stored))
	for _, property := range stored {
		index[property.Key()] = property
	}
	out := make([]values.Property, 0, len(declared)+len(stored))
	for _, field := range declared {
		actual, exists := index[field.Key()]
		value := actual.Value()
		if !exists {
			value = field.Value()
		}
		out = append(out, values.NewProperty(field.Key(), value, firstText(field.Editor(), actual.Editor())))
		delete(index, field.Key())
	}
	for _, property := range stored {
		if _, extra := index[property.Key()]; extra {
			out = append(out, property)
		}
	}
	return out
}

func (p Properties) data() []values.Property {
	if entity, exists := diagrams.Inspect(p.snapshot.Graph(), p.target); exists {
		return entity.Properties()
	}
	if entry, exists := p.snapshot.Definitions().Lookup(p.target); exists {
		props := entry.Properties()
		if !slices.ContainsFunc(props, func(property values.Property) bool { return property.Key() == "id" }) {
			props = append(props, values.NewProperty("id", p.target.ID(), "text"))
		}
		return props
	}
	return nil
}

// View projects the property controls into a catalog-loaded layout. The same
// rows can fill a native form or table directly, or appear in a container.
func (p Properties) View(layout values.Definition) ui.ViewNode {
	node, err := p.snapshot.Definitions().View(layout.Ref())
	if err != nil {
		return ui.ViewNode{}
	}
	return p.Compose(node)
}

// Compose resolves a declarative surface's contextual form and table slots.
func (p Properties) Compose(node ui.ViewNode) ui.ViewNode {
	return withCollectionTraits(p.compose(node, p.Rows()))
}

func (p Properties) compose(node ui.ViewNode, rows []values.Property) ui.ViewNode {
	switch node.Kind {
	case ui.KindForm:
		return p.form(node, rows)
	case ui.KindTable:
		return p.table(node, rows)
	}
	node.Children = slices.Clone(node.Children)
	for i, child := range node.Children {
		node.Children[i] = p.compose(child, rows)
	}
	node.Ref = uiRef(p.target)
	node.Facts = mergeFacts(node.Facts, p.scopeFacts(rows))
	return node
}

func (p Properties) scopeFacts(rows []values.Property) map[string]any {
	return map[string]any{
		"ref": p.target, "path": p.target.Path(),
		"properties": rows,
	}
}

func (p Properties) form(node ui.ViewNode, rows []values.Property) ui.ViewNode {
	fields := make([]core.ParamSpec, 0, len(rows))
	actual := make(map[string]any, len(rows))
	labels := make(map[string][]string)
	owners := make(map[string][]values.Ref)
	editors := make(map[string]string)
	for _, property := range rows {
		field := p.control(property)
		fields = append(fields, field)
		value, refs := nativeValue(property.Value())
		actual[field.Name] = value
		if len(refs) > 0 {
			owners[field.Name] = refs
			for _, ref := range refs {
				labels[field.Name] = append(labels[field.Name], p.label(ref))
			}
		}
		if editor, ok := p.snapshot.Definitions().Editor(property); ok {
			editors[property.Key()] = editor.Key()
		}
	}
	node.Ref = uiRef(p.target)
	node.Focusable = true
	node.Facts = mergeFacts(node.Facts, p.scopeFacts(rows))
	node.Facts["propertyRefs"] = owners
	node.Facts["propertyEditors"] = editors
	node.Props = mergeFacts(node.Props, map[string]any{
		"fields": fields, "values": actual, "valueLabels": labels, "valueIds": true,
	})
	return node
}

func (p Properties) control(property values.Property) core.ParamSpec {
	field, err := p.snapshot.Definitions().Control(p.target, property)
	if err != nil {
		field = core.ParamSpec{Name: property.Key(), Type: fallbackType(property.Value())}
	}
	field.Description = firstText(field.Description, property.Key())
	switch ref := property.Value().(type) {
	case values.Ref:
		field.Type = core.ParamRef
		if len(field.RefKinds) == 0 && ref.Kind() != "" {
			field.RefKinds = []string{ref.Kind()}
		}
	case []values.Ref:
		field.Type, field.Repeatable = core.ParamRef, true
		for _, target := range ref {
			if !slices.Contains(field.RefKinds, target.Kind()) {
				field.RefKinds = append(field.RefKinds, target.Kind())
			}
		}
	}
	return field
}

func fallbackType(value any) core.ParamType {
	switch value.(type) {
	case bool:
		return core.ParamBool
	case values.Ref, []values.Ref:
		return core.ParamRef
	case int, int64:
		return core.ParamInt
	case float32, float64:
		return core.ParamFloat
	case map[string]any:
		return core.ParamObject
	case []any, []string:
		return core.ParamList
	default:
		return core.ParamString
	}
}

func nativeValue(value any) (any, []values.Ref) {
	switch refs := value.(type) {
	case values.Ref:
		if refs.ID() == "" {
			return "", nil
		}
		return refText(refs), []values.Ref{refs}
	case []values.Ref:
		out := make([]string, len(refs))
		for i, ref := range refs {
			out[i] = refText(ref)
		}
		return out, refs
	default:
		return value, nil
	}
}

func refText(ref values.Ref) string { return ref.Kind() + ":" + ref.ID() }

func (p Properties) label(ref values.Ref) string {
	if entity, ok := diagrams.Inspect(p.snapshot.Graph(), ref); ok {
		return entityLabel(entity)
	}
	if entry, ok := p.snapshot.Definitions().Lookup(ref); ok {
		return firstText(propertyDefinitionText(entry, "label"), propertyDefinitionText(entry, "title"), ref.ID())
	}
	return ref.ID()
}

func (p Properties) table(node ui.ViewNode, properties []values.Property) ui.ViewNode {
	rows := make([][]string, 0, len(properties))
	for _, property := range properties {
		label := p.control(property).Description
		rows = append(rows, []string{label, p.display(property.Value())})
	}
	node.Ref = uiRef(p.target)
	node.Facts = mergeFacts(node.Facts, p.scopeFacts(properties))
	node.Props = mergeFacts(node.Props, map[string]any{"rows": rows})
	return node
}

func (p Properties) display(value any) string {
	plain, refs := nativeValue(value)
	if len(refs) > 0 {
		labels := make([]string, len(refs))
		for i, ref := range refs {
			labels[i] = p.label(ref)
		}
		return strings.Join(labels, ", ")
	}
	if plain == nil {
		return ""
	}
	return fmt.Sprint(plain)
}
