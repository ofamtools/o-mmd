package diagrams

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// edgeAppearance resolves the paired line/arrow dimensions from a kind preset
// and any explicitly supplied dimensions. Kind classifies that appearance.
type edgeAppearance struct {
	kind, line, arrows string
}

func newEdgeAppearance(kind, line, arrows string) edgeAppearance {
	return edgeAppearance{kind: kind, line: line, arrows: arrows}
}

func (a edgeAppearance) kindValue() string  { return a.kind }
func (a edgeAppearance) lineValue() string  { return a.line }
func (a edgeAppearance) arrowValue() string { return a.arrows }

func (a edgeAppearance) overridden(props cells) edgeAppearance {
	if line := props.text("lineStyle"); line != "" {
		a.line = line
	}
	if arrows := props.text("arrows"); arrows != "" {
		a.arrows = arrows
	}
	return a
}

func (a edgeAppearance) classified(kind string) edgeAppearance {
	a.kind = kind
	return a
}

func (s schema) edgePreset(kind string) edgeAppearance {
	if kind == "" {
		kind = s.defaultText(KindEdge, "kind")
	}
	if kind == "" {
		kind = s.first("edge-kind").Ref().ID()
	}
	row, _ := s.matching("edge-kind", kind)
	properties := cells(row.Properties())
	line, arrows := properties.text("lineStyle"), properties.text("arrows")
	if line == "" {
		line = "solid"
	}
	if arrows == "" {
		arrows = "end"
	}
	return newEdgeAppearance(kind, line, arrows)
}

func (s schema) appearance(props cells) edgeAppearance {
	preset := s.edgePreset(props.text("kind"))
	result := preset.overridden(props)
	if result != preset {
		result = result.classified(s.classifyAppearance(result))
	}
	return result
}

func (s schema) classifyAppearance(a edgeAppearance) string {
	best, weight := a.kindValue(), 0
	for _, row := range s.entries("edge-kind") {
		props := cells(row.Properties())
		line, arrows := props.text("lineStyle"), props.text("arrows")
		switch {
		case line == a.lineValue() && arrows == a.arrowValue():
			return row.Ref().ID()
		case props.text("classifyBy") == "arrows" && arrows == a.arrowValue() && weight < 2:
			best, weight = row.Ref().ID(), 2
		case props.text("classifyBy") == "lineStyle" && line == a.lineValue() && weight < 1:
			best, weight = row.Ref().ID(), 1
		}
	}
	return best
}

func (s schema) editEdgeAppearance(props, changes cells) cells {
	_, kind := changes.property("kind")
	_, line := changes.property("lineStyle")
	_, arrows := changes.property("arrows")
	if !kind && !line && !arrows {
		return props
	}
	if kind {
		props = slices.DeleteFunc(props, func(p values.Property) bool {
			return (p.Key() == "lineStyle" && !line) || (p.Key() == "arrows" && !arrows)
		})
	}
	appearance := s.appearance(props)
	preset := s.edgePreset(appearance.kindValue())
	props = props.merge([]values.Property{
		cell("kind", appearance.kindValue()), cell("lineStyle", appearance.lineValue()), cell("arrows", appearance.arrowValue()),
	})
	props = slices.DeleteFunc(props, func(p values.Property) bool {
		return (p.Key() == "lineStyle" && appearance.lineValue() == preset.lineValue()) ||
			(p.Key() == "arrows" && appearance.arrowValue() == preset.arrowValue())
	})
	return props
}

func (e Entity) edgeAppearance() edgeAppearance {
	if e.level != nil {
		return e.level.schema().appearance(e.properties)
	}
	return schema{}.appearance(e.properties)
}

func (e Entity) EdgeKind() string      { return e.edgeAppearance().kindValue() }
func (e Entity) EdgeLineStyle() string { return e.edgeAppearance().lineValue() }
func (e Entity) EdgeArrows() string    { return e.edgeAppearance().arrowValue() }

func (e Entity) EdgeRouting() values.LinkRouting {
	props := e.properties
	source, target := props.text("fromSide"), props.text("toSide")
	if source == "" {
		source = "auto"
	}
	if target == "" {
		target = "auto"
	}
	return values.NewLinkRouting(source, target, propertyInt(props.value("fromOffset")),
		propertyInt(props.value("toOffset")), propertyInt(props.value("bendOffset")), e.EdgeArrows())
}

func (e Entity) edgeProperties(props cells) cells {
	appearance, routing := e.edgeAppearance(), e.EdgeRouting()
	return props.merge([]values.Property{
		cell("kind", appearance.kindValue()), cell("lineStyle", appearance.lineValue()), cell("arrows", appearance.arrowValue()),
		cell("from", e.endpoint("from", PortIn)), cell("to", e.endpoint("to", PortOut)),
		cell("fromSide", routing.FromSide()), cell("toSide", routing.ToSide()),
		cell("fromOffset", routing.FromOffset()), cell("toOffset", routing.ToOffset()), cell("bendOffset", routing.BendOffset()),
	})
}
