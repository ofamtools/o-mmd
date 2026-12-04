package domain

import (
	"maps"
	"slices"
)

func New(direction Direction) Diagram {
	dialect := defaultRegistry.dialects[0]
	if direction == "" {
		direction = dialect.DefaultDirection
	}
	return Diagram{data: DiagramData{Dialect: dialect.ID, Direction: direction}}
}

func FromData(data DiagramData) Diagram { return Diagram{data: data.clone()} }

func (d Diagram) Data() DiagramData { return d.data.clone() }

func (d Diagram) Dialect() string {
	if d.data.Dialect == "" {
		return defaultRegistry.dialects[0].ID
	}
	return d.data.Dialect
}

func (d Diagram) Direction() Direction {
	if d.data.Direction != "" {
		return d.data.Direction
	}
	return d.dialectSpec().DefaultDirection
}

func (d Diagram) dialectSpec() DialectSpec {
	if spec, ok := defaultRegistry.dialect(d.Dialect()); ok {
		return spec
	}
	return defaultRegistry.dialects[0]
}

func (d Diagram) Root() Level { return Level{diagram: d, graph: d.data.Root} }

func (d Diagram) Level(path ZoomPath) (Level, error) {
	level := d.Root()
	for _, id := range path.segments {
		var err error
		level, err = level.descend(id)
		if err != nil {
			return Level{}, err
		}
	}
	return level, nil
}

func (d Diagram) Class(name string) (StyleClass, bool) {
	if style, ok := d.data.Classes[name]; ok {
		return style, true
	}
	return defaultRegistry.Preset(name)
}

func (d Diagram) Classes() []StyleClass {
	names := slices.Sorted(maps.Keys(d.data.Classes))
	classes := make([]StyleClass, 0, len(names))
	for _, name := range names {
		classes = append(classes, d.data.Classes[name])
	}
	return classes
}

func (d Diagram) Prop(key string) (string, bool) {
	switch key {
	case "dialect":
		return d.Dialect(), true
	case "direction":
		return string(d.Direction()), true
	default:
		value, ok := d.data.Props[key]
		return value, ok
	}
}

func (d Diagram) Properties() []Property {
	return withCustomProperties([]Property{
		enumProperty("dialect", "Dialect", d.Dialect(), registryIDs(defaultRegistry.dialects, dialectID)),
		enumProperty("direction", "Direction", string(d.Direction()), d.directionChoices()),
	}, d.data.Props)
}

func (d Diagram) directionChoices() []string {
	directions := d.dialectSpec().Directions
	choices := make([]string, 0, len(directions))
	for _, direction := range directions {
		choices = append(choices, string(direction))
	}
	return choices
}

func (d Diagram) classChoices() []string {
	names := make(map[string]struct{}, len(d.data.Classes)+len(defaultRegistry.presets))
	for name := range d.data.Classes {
		names[name] = struct{}{}
	}
	for _, preset := range defaultRegistry.presets {
		names[preset.Name] = struct{}{}
	}
	return append([]string{""}, slices.Sorted(maps.Keys(names))...)
}

func (d Diagram) Outline() []OutlineEntry {
	var entries []OutlineEntry
	walkLevels(d.Root(), nil, func(node Node, _ bool) {
		level := node.ParentLevel()
		entries = append(entries, OutlineEntry{
			Path: node.ChildPath(), ParentPath: level.Path(),
			NodeID: node.ID(), Label: node.Label(), Class: node.Class(),
			Depth: level.Depth(), ChildCount: node.ChildCount(),
			Zoomable: node.CanZoomIn(), Linked: node.IsLinked(),
		})
	})
	return entries
}
