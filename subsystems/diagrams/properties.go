package diagrams

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

type cells []values.Property

func (p cells) property(key string) (values.Property, bool) {
	for _, cell := range p {
		if cell.Key() == key {
			return cell, true
		}
	}
	return values.Property{}, false
}

func (p cells) value(key string) any {
	cell, _ := p.property(key)
	return cell.Value()
}

func (p cells) text(key string) string {
	switch value := p.value(key).(type) {
	case string:
		return value
	case Direction:
		return string(value)
	case values.Ref:
		return value.ID()
	default:
		return ""
	}
}

func (p cells) ids(key string) []string {
	switch value := p.value(key).(type) {
	case []string:
		return value
	case []values.Ref:
		out := make([]string, len(value))
		for i, ref := range value {
			out[i] = ref.ID()
		}
		return out
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if id, ok := item.(string); ok {
				out = append(out, id)
			}
		}
		return out
	default:
		return nil
	}
}

func (p cells) merge(changes []values.Property) cells {
	out := slices.Clone(p)
	for _, change := range changes {
		key := change.Key()
		i := slices.IndexFunc(out, func(cell values.Property) bool { return cell.Key() == key })
		if i < 0 {
			out = append(out, change)
			continue
		}
		out[i] = change
	}
	return out
}

func cell(key string, value any) values.Property { return values.NewProperty(key, value, "") }

type schema struct {
	definitions values.Definitions
	kinds       map[string][]values.Definition
}

func newSchema(definitions values.Definitions) schema {
	kinds := make(map[string][]values.Definition)
	for _, row := range definitions.Entries() {
		kind := row.Ref().Kind()
		kinds[kind] = append(kinds[kind], row)
	}
	return schema{definitions: definitions, kinds: kinds}
}

func (s schema) entries(kind string) []values.Definition { return s.kinds[kind] }

func (s schema) properties(kind string, raw cells) cells {
	var declared cells
	for _, descriptor := range s.entries("property") {
		ref := descriptor.Ref()
		segments := ref.Path().Segments()
		if len(segments) != 1 || segments[0].Ref().Kind() != kind {
			continue
		}
		declared = append(declared, schemaCell(ref.ID(), cells(descriptor.Properties()), raw))
	}
	out := slices.Clone(declared)
	for _, prop := range raw {
		if _, ok := declared.property(prop.Key()); !ok {
			out = append(out, prop)
		}
	}
	return out
}

func schemaCell(key string, descriptor, raw cells) values.Property {
	prop, present := raw.property(key)
	value := prop.Value()
	if !present {
		value = descriptor.value("default")
	}
	editor := descriptor.text("editor")
	if editor == "" {
		editor = prop.Editor()
	}
	return values.NewProperty(key, value, editor)
}

func (s schema) matching(kind, id string) (values.Definition, bool) {
	if row, ok := s.definitions.Get(localRef(kind, id)); ok {
		return row, true
	}
	for _, row := range s.entries(kind) {
		if slices.Contains(cells(row.Properties()).ids("aliases"), id) {
			return row, true
		}
	}
	return values.Definition{}, false
}

func (s schema) first(kind string) values.Definition {
	for _, row := range s.entries(kind) {
		return row
	}
	return values.Definition{}
}

func (s schema) defaultText(kind, key string) string {
	descriptor, _ := s.definitions.Get(SchemaRef(kind, key))
	return cells(descriptor.Properties()).text("default")
}

func withLineage(props cells, lineage values.Lineage) cells {
	if _, present := props.property("lineage"); present || len(lineage.Outgoing()) == 0 {
		return props
	}
	return props.merge([]values.Property{cell("lineage", lineage)})
}

func suppliedLineage(props cells, fallback values.Lineage) values.Lineage {
	if lineage, ok := props.value("lineage").(values.Lineage); ok {
		return lineage
	}
	return fallback
}
