package diagrams

import (
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

type Diagram struct {
	root    Level
	props   cells
	classes []Entity
	lineage values.Lineage
	catalog schema
}

func NewDiagram(root Level, properties []values.Property) Diagram {
	return Diagram{root: root.unbound(), props: slices.Clone(properties)}
}

func (d Diagram) WithDefinitions(definitions values.Definitions) Diagram {
	d.catalog = newSchema(definitions)
	return d
}

func (d Diagram) Root() Level        { return d.root.boundRoot(d) }
func (d Diagram) rootStorage() Level { return d.root }

// StoredProperties returns the supplied diagram values for codecs.
func (d Diagram) StoredProperties() []values.Property { return slices.Clone(d.props) }

// WithClasses replaces the graph's local style definitions.
func (d Diagram) WithClasses(classes []values.Definition) Diagram {
	styles := make([]Entity, 0, len(classes))
	for _, class := range classes {
		styles = append(styles, NewEntity(localRef(KindStyle, class.Ref().ID()), class.Properties(), nil, values.Lineage{}))
	}
	return d.withClasses(styles)
}

func (d Diagram) raw() cells                                 { return d.props }
func (d Diagram) schema() schema                             { return d.catalog }
func (d Diagram) withRoot(root Level) Diagram                { d.root = root.unbound(); return d }
func (d Diagram) withProperties(props cells) Diagram         { d.props = props; return d }
func (d Diagram) withLineage(lineage values.Lineage) Diagram { d.lineage = lineage; return d }
func (d Diagram) styleEntities() []Entity                    { return slices.Clone(d.classes) }

func (d Diagram) withClasses(styles []Entity) Diagram {
	d.classes = slices.Clone(styles)
	slices.SortStableFunc(d.classes, func(left, right Entity) int { return strings.Compare(left.ID(), right.ID()) })
	return d
}

func (d Diagram) Ref() values.Ref { return localRef(KindDiagram, d.props.text("id")) }

func (d Diagram) Level(path values.Path) (Level, bool) {
	current := d.Root()
	for _, segment := range path.Segments() {
		next, ok := current.Child(segment)
		if !ok {
			return Level{}, false
		}
		current = next
	}
	return current, true
}

func (d Diagram) ClosestLevel(path values.Path) Level {
	for {
		if level, ok := d.Level(path); ok {
			return level
		}
		path = path.Parent()
	}
}

func (d Diagram) Dialect() string {
	if dialect := d.props.text("dialect"); dialect != "" {
		return dialect
	}
	if dialect := d.catalog.defaultText(KindDiagram, "dialect"); dialect != "" {
		return dialect
	}
	return d.catalog.first("dialect").Ref().ID()
}

func (d Diagram) dialect() values.Definition {
	if row, ok := d.catalog.matching("dialect", d.Dialect()); ok {
		return row
	}
	return d.catalog.first("dialect")
}

func (d Diagram) Direction() Direction {
	if direction := d.props.text("direction"); direction != "" {
		return Direction(direction)
	}
	if direction := cells(d.dialect().Properties()).text("defaultDirection"); direction != "" {
		return Direction(direction)
	}
	return Direction(d.catalog.defaultText(KindDiagram, "direction"))
}

func (d Diagram) Properties() []values.Property {
	props := d.props.merge([]values.Property{
		cell("id", d.Ref().ID()), cell("dialect", d.Dialect()), cell("direction", string(d.Direction())),
	})
	if _, present := props.property("classes"); !present {
		refs := make([]values.Ref, 0, len(d.classes))
		for _, class := range d.classes {
			refs = append(refs, class.Ref())
		}
		props = props.merge([]values.Property{cell("classes", refs)})
	}
	return d.catalog.properties(KindDiagram, withLineage(props, d.lineage))
}

func (d Diagram) scope() Entity {
	return NewEntity(d.Ref(), d.Properties(), nil, suppliedLineage(d.props, d.lineage))
}

func (d Diagram) style(id string) (Entity, bool) {
	for _, style := range d.classes {
		if style.ID() == id {
			return style, true
		}
	}
	return Entity{}, false
}

func (d Diagram) Class(id string) (values.Definition, bool) {
	if style, ok := d.style(id); ok {
		return d.styleDefinition(style), true
	}
	if preset, ok := d.catalog.matching("preset", id); ok {
		return values.NewDefinition(localRef(KindStyle, id), preset.Properties()), true
	}
	return d.catalog.matching(KindStyle, id)
}

func (d Diagram) Classes() []values.Definition {
	out := make([]values.Definition, 0, len(d.classes))
	for _, style := range d.classes {
		out = append(out, d.styleDefinition(style))
	}
	return out
}

func (d Diagram) styleDefinition(style Entity) values.Definition {
	return values.NewDefinition(style.Ref(), style.StoredProperties())
}

func (d Diagram) Outline() []Entity {
	var out []Entity
	d.walk(nil, func(entity Entity, _ bool) { out = append(out, entity) })
	return out
}

func (d Diagram) walk(level func(Level), entity func(Entity, bool)) {
	walkLevel(d.Root(), make(map[*Level]bool), level, entity)
}

func walkLevel(l Level, active map[*Level]bool, visitLevel func(Level), visitEntity func(Entity, bool)) {
	if visitLevel != nil {
		visitLevel(l)
	}
	for _, entity := range l.Entities() {
		handle := entity.childStorage()
		cycle := active[handle]
		if visitEntity != nil {
			visitEntity(entity, cycle)
		}
		if handle == nil || cycle {
			continue
		}
		active[handle] = true
		child, _ := entity.ChildLevel()
		walkLevel(child, active, visitLevel, visitEntity)
		delete(active, handle)
	}
}
