package formats

import (
	"fmt"
	"maps"
	"slices"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func (d diagramWire) diagram(grammar values.Definitions, origins map[values.Path]values.Location) diagrams.Diagram {
	props := wireProperties(map[string]any{"dialect": d.dialect, "direction": d.direction, "id": d.id}, d.props, d.extra)
	root := d.root.level(values.Path{}, origins)
	classes := make([]values.Definition, 0, len(d.classes))
	for _, id := range slices.Sorted(maps.Keys(d.classes)) {
		class := d.classes[id]
		ref := values.NewRef(diagrams.KindStyle, id, values.Path{})
		classes = append(classes, values.NewDefinition(ref, wireProperties(class.properties(), nil, class.extras())))
	}
	return diagrams.NewDiagram(root, props).WithClasses(classes).WithDefinitions(grammar)
}

func (l levelWire) level(path values.Path, origins map[values.Path]values.Location) diagrams.Level {
	if l.origin != (values.Location{}) {
		origins[path] = l.origin
	}
	entities := make([]diagrams.Entity, 0, len(l.nodes)+len(l.edges)+len(l.groups))
	for _, id := range l.nodeIDs() {
		entities = append(entities, l.nodes[id].entity(id, path, origins))
	}
	for i, edge := range l.edges {
		entities = append(entities, edge.entity(i, path))
	}
	for i, group := range l.groups {
		entities = append(entities, group.entity(i, path))
	}
	props := wireProperties(map[string]any{"direction": l.direction, "order": l.order, "id": l.id}, nil, l.extra)
	return diagrams.NewLevel(path, entities).WithProperties(props)
}

func (n nodeWire) entity(id string, path values.Path, origins map[values.Path]values.Location) diagrams.Entity {
	declaredID := n.id
	if declaredID == "" {
		declaredID = id
	}
	var child *diagrams.Level
	if n.children != nil {
		level := n.children.level(diagrams.ChildPath(path, id), origins)
		child = &level
	}
	ref := values.NewRef(diagrams.KindNode, id, path)
	props := wireProperties(map[string]any{
		"id": declaredID, "label": n.label, "shape": n.shape, "class": n.class, "childLink": n.childLink,
	}, n.props, n.extra)
	return diagrams.NewEntity(ref, props, child, values.Lineage{})
}

func (e edgeWire) entity(i int, path values.Path) diagrams.Entity {
	id := e.id
	if id == "" {
		id = fmt.Sprintf("e%d", i+1)
	}
	ref := values.NewRef(diagrams.KindEdge, id, path)
	props := wireProperties(map[string]any{
		"id": id, "from": e.from, "to": e.to, "label": e.label, "kind": e.kind,
	}, e.props, e.extra)
	return diagrams.NewEntity(ref, props, nil, values.Lineage{})
}

func (g groupWire) entity(i int, path values.Path) diagrams.Entity {
	id := g.id
	if id == "" {
		id = fmt.Sprintf("group%d", i+1)
	}
	ref := values.NewRef(diagrams.KindGroup, id, path)
	props := wireProperties(map[string]any{
		"id": id, "label": g.label, "nodeIDs": g.nodeIDs, "direction": g.direction,
	}, g.props, g.extra)
	return diagrams.NewEntity(ref, props, nil, values.Lineage{})
}
