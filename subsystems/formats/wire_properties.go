package formats

import (
	"maps"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

// Wire fields and the optional props object are both editable properties.
// Qualify unknown wire fields and colliding props to retain their JSON nesting.
const wireKeyPrefix = "ommd.field."
const propsKeyPrefix = "ommd.props."

func wireProperties(known, custom, extra map[string]any) []values.Property {
	all := maps.Clone(known)
	if all == nil {
		all = make(map[string]any)
	}
	for key, value := range custom {
		_, used := known[key]
		if used || strings.HasPrefix(key, wireKeyPrefix) || strings.HasPrefix(key, propsKeyPrefix) {
			key = propsKeyPrefix + key
		}
		all[key] = value
	}
	for key, value := range extra {
		all[wireKeyPrefix+key] = value
	}
	out := make([]values.Property, 0, len(all))
	for _, key := range slices.Sorted(maps.Keys(all)) {
		out = append(out, values.NewProperty(key, all[key], ""))
	}
	return out
}

func splitProperties(properties map[string]any, reserved ...string) (custom, extra map[string]any) {
	custom, extra = make(map[string]any), make(map[string]any)
	for key, value := range properties {
		switch {
		case slices.Contains(reserved, key):
		case strings.HasPrefix(key, wireKeyPrefix):
			extra[strings.TrimPrefix(key, wireKeyPrefix)] = value
		default:
			custom[strings.TrimPrefix(key, propsKeyPrefix)] = value
		}
	}
	return custom, extra
}

func (class classWire) properties() map[string]any {
	return map[string]any{
		"name": class.name, "description": class.description, "defaultShape": class.defaultShape,
		"fill": class.fill, "stroke": class.stroke, "strokeWidth": class.strokeWidth,
		"dashArray": class.dashArray, "color": class.color, "tone": class.tone,
	}
}

func classFromProperties(id string, props map[string]any) classWire {
	name, _ := props["name"].(string)
	if name == "" {
		name = id
	}
	_, extra := splitProperties(props, "name", "description", "defaultShape", "fill", "stroke", "strokeWidth", "dashArray", "color", "tone")
	return classWire{
		name: name, description: textValue(props, "description"), defaultShape: textValue(props, "defaultShape"),
		fill: textValue(props, "fill"), stroke: textValue(props, "stroke"), strokeWidth: textValue(props, "strokeWidth"),
		dashArray: textValue(props, "dashArray"), color: textValue(props, "color"), tone: textValue(props, "tone"), extra: extra,
	}
}
