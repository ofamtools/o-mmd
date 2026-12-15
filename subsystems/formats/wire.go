package formats

import "ofam.dev/o-mmd/subsystems/values"

// The sealed wire records live only at the format seam.
type diagramWire struct {
	id        string
	dialect   string
	direction string
	root      levelWire
	classes   map[string]classWire
	props     map[string]any
	extra     map[string]any
}

func newDiagramWire(id string, dialect string, direction string, root levelWire, classes map[string]classWire, props map[string]any, extra map[string]any) diagramWire {
	return diagramWire{id: id, dialect: dialect, direction: direction, root: root, classes: classes, props: props, extra: extra}
}

func (w diagramWire) dialectValue() string               { return w.dialect }
func (w diagramWire) directionValue() string             { return w.direction }
func (w diagramWire) rootValue() levelWire               { return w.root }
func (w diagramWire) classesValue() map[string]classWire { return w.classes }

func (w *diagramWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"id": &w.id, "dialect": &w.dialect, "direction": &w.direction, "root": &w.root, "classes": &w.classes, "props": &w.props,
	})
}

func (w diagramWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"id", "dialect", "direction", "root", "classes", "props"}, map[string]any{
		"id": optional(w.id), "dialect": w.dialect, "direction": w.direction, "root": w.root, "classes": optional(w.classes), "props": optional(w.props),
	})
}

type levelWire struct {
	id        string
	direction string
	order     []string
	nodes     map[string]nodeWire
	edges     []edgeWire
	groups    []groupWire
	extra     map[string]any
	origin    values.Location
}

func newLevelWire(id string, direction string, order []string, nodes map[string]nodeWire, edges []edgeWire, groups []groupWire, extra map[string]any) levelWire {
	return levelWire{id: id, direction: direction, order: order, nodes: nodes, edges: edges, groups: groups, extra: extra}
}

func (w levelWire) directionValue() string          { return w.direction }
func (w levelWire) nodesValue() map[string]nodeWire { return w.nodes }
func (w levelWire) edgesValue() []edgeWire          { return w.edges }
func (w levelWire) groupsValue() []groupWire        { return w.groups }

func (w *levelWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"id": &w.id, "direction": &w.direction, "order": &w.order, "nodes": &w.nodes, "edges": &w.edges, "groups": &w.groups,
	})
}

func (w levelWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"id", "direction", "order", "nodes", "edges", "groups"}, map[string]any{
		"id": optional(w.id), "direction": optional(w.direction), "order": optional(w.order), "nodes": optional(w.nodes), "edges": optional(w.edges), "groups": optional(w.groups),
	})
}

type nodeWire struct {
	id        string
	label     string
	shape     string
	class     string
	childLink string
	props     map[string]any
	children  *levelWire
	extra     map[string]any
}

func newNodeWire(id string, label string, shape string, class string, childLink string, props map[string]any, children *levelWire, extra map[string]any) nodeWire {
	return nodeWire{id: id, label: label, shape: shape, class: class, childLink: childLink, props: props, children: children, extra: extra}
}

func (w nodeWire) idValue() string            { return w.id }
func (w nodeWire) labelValue() string         { return w.label }
func (w nodeWire) shapeValue() string         { return w.shape }
func (w nodeWire) classValue() string         { return w.class }
func (w nodeWire) childLinkValue() string     { return w.childLink }
func (w nodeWire) propsValue() map[string]any { return w.props }
func (w nodeWire) childrenValue() *levelWire  { return w.children }

func (w *nodeWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"id": &w.id, "label": &w.label, "shape": &w.shape, "class": &w.class, "childLink": &w.childLink, "props": &w.props, "children": &w.children,
	})
}

func (w nodeWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"id", "label", "shape", "class", "childLink", "props", "children"}, map[string]any{
		"id": w.id, "label": w.label, "shape": optional(w.shape), "class": optional(w.class), "childLink": optional(w.childLink), "props": optional(w.props), "children": optional(w.children),
	})
}

type edgeWire struct {
	id    string
	from  string
	to    string
	label string
	kind  string
	props map[string]any
	extra map[string]any
}

func newEdgeWire(id string, from string, to string, label string, kind string, props map[string]any, extra map[string]any) edgeWire {
	return edgeWire{id: id, from: from, to: to, label: label, kind: kind, props: props, extra: extra}
}

func (w edgeWire) idValue() string    { return w.id }
func (w edgeWire) fromValue() string  { return w.from }
func (w edgeWire) toValue() string    { return w.to }
func (w edgeWire) labelValue() string { return w.label }
func (w edgeWire) kindValue() string  { return w.kind }

func (w *edgeWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"id": &w.id, "from": &w.from, "to": &w.to, "label": &w.label, "kind": &w.kind, "props": &w.props,
	})
}

func (w edgeWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"id", "from", "to", "label", "kind", "props"}, map[string]any{
		"id": optional(w.id), "from": w.from, "to": w.to, "label": optional(w.label), "kind": optional(w.kind), "props": optional(w.props),
	})
}

type groupWire struct {
	id        string
	label     string
	nodeIDs   []string
	direction string
	props     map[string]any
	extra     map[string]any
}

func newGroupWire(id string, label string, nodeIDs []string, direction string, props map[string]any, extra map[string]any) groupWire {
	return groupWire{id: id, label: label, nodeIDs: nodeIDs, direction: direction, props: props, extra: extra}
}

func (w groupWire) idValue() string        { return w.id }
func (w groupWire) labelValue() string     { return w.label }
func (w groupWire) nodeIDsValue() []string { return w.nodeIDs }
func (w groupWire) directionValue() string { return w.direction }

func (w *groupWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"id": &w.id, "label": &w.label, "nodeIDs": &w.nodeIDs, "direction": &w.direction, "props": &w.props,
	})
}

func (w groupWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"id", "label", "nodeIDs", "direction", "props"}, map[string]any{
		"id": w.id, "label": w.label, "nodeIDs": optional(w.nodeIDs), "direction": optional(w.direction), "props": optional(w.props),
	})
}

type classWire struct {
	name         string
	description  string
	defaultShape string
	fill         string
	stroke       string
	strokeWidth  string
	dashArray    string
	color        string
	tone         string
	extra        map[string]any
}

func (w classWire) nameValue() string         { return w.name }
func (w classWire) descriptionValue() string  { return w.description }
func (w classWire) defaultShapeValue() string { return w.defaultShape }
func (w classWire) toneValue() string         { return w.tone }

func (w *classWire) UnmarshalJSON(data []byte) error {
	return decodeWireObject(data, &w.extra, map[string]any{
		"name": &w.name, "description": &w.description, "defaultShape": &w.defaultShape, "fill": &w.fill, "stroke": &w.stroke, "strokeWidth": &w.strokeWidth, "dashArray": &w.dashArray, "color": &w.color, "tone": &w.tone,
	})
}

func (w classWire) MarshalJSON() ([]byte, error) {
	return encodeWireObject(w.extra, []string{"name", "description", "defaultShape", "fill", "stroke", "strokeWidth", "dashArray", "color", "tone"}, map[string]any{
		"name": w.name, "description": optional(w.description), "defaultShape": optional(w.defaultShape), "fill": optional(w.fill), "stroke": optional(w.stroke), "strokeWidth": optional(w.strokeWidth), "dashArray": optional(w.dashArray), "color": optional(w.color), "tone": optional(w.tone),
	})
}
