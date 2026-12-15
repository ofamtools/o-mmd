package formats

import (
	"maps"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

func defaultDiagramWire() diagramWire { return diagramWire{dialect: "flowchart", direction: "TD"} }

func (w *diagramWire) applyDefaults() {
	if w.dialect == "" {
		w.dialect = "flowchart"
	}
	if w.direction == "" {
		w.direction = "TD"
	}
}

func newWireLevel(id, direction string, extra map[string]any) levelWire {
	return levelWire{id: id, direction: direction, extra: extra, nodes: make(map[string]nodeWire)}
}

func (w *levelWire) setDirection(direction string)    { w.direction = direction }
func (w *levelWire) setOrigin(origin values.Location) { w.origin = origin }

func (w *levelWire) addNode(id string, node nodeWire) {
	w.order = append(w.order, id)
	w.nodes[id] = node
}

func (w *levelWire) upsertNode(parsed parsedNode) (exists bool) {
	id := parsed.identity()
	node, exists := w.nodes[id]
	if !exists {
		w.addNode(id, newNodeWire(id, id, "rect", "", "", nil, nil, nil))
		node = w.nodes[id]
	}
	w.nodes[id] = node.apply(parsed)
	return exists
}

func (w *levelWire) addEdge(edge edgeWire) { w.edges = append(w.edges, edge) }

func (w *levelWire) addParsedEdge(edge edgeWire) {
	for i := len(w.edges); ; i++ {
		id := parsedEdgeID(i)
		if !slices.ContainsFunc(w.edges, func(existing edgeWire) bool { return existing.idValue() == id }) {
			w.addEdge(edge.withID(id))
			return
		}
	}
}

func (e edgeWire) withID(id string) edgeWire { e.id = id; return e }

func (w *levelWire) addGroup(group groupWire) int {
	w.groups = append(w.groups, group)
	return len(w.groups) - 1
}

func (w *levelWire) addGroupMember(index int, id string)     { w.groups[index].addMember(id) }
func (w *levelWire) setGroupDirection(index int, dir string) { w.groups[index].setDirection(dir) }
func (g *groupWire) addMember(id string)                     { g.nodeIDs = append(g.nodeIDs, id) }
func (g *groupWire) setDirection(direction string)           { g.direction = direction }

func (w *levelWire) attachZoom(id string, child *levelWire) {
	node := w.nodes[id]
	node.attach(child)
	w.nodes[id] = node
}

func (w *levelWire) linkZoom(id, link string, child *levelWire) {
	node := w.nodes[id]
	node.link(link, child)
	w.nodes[id] = node
}

func (w *levelWire) addProperties(id string, props map[string]any) {
	node := w.nodes[id]
	node.mergeProperties(props)
	w.nodes[id] = node
}

func (n nodeWire) withID(id string) nodeWire { n.id = id; return n }
func (n *nodeWire) attach(child *levelWire)  { n.children = child }

func (n *nodeWire) link(link string, child *levelWire) {
	n.childLink = link
	if child != nil {
		n.children = child
	}
}

func (n *nodeWire) mergeProperties(props map[string]any) {
	if n.props == nil {
		n.props = props
	} else {
		maps.Copy(n.props, props)
	}
}

func namedClass(name string) classWire { return classWire{name: name} }

func (c *classWire) inheritPreset(preset classWire) {
	c.tone, c.description, c.defaultShape = preset.tone, preset.description, preset.defaultShape
}

func (c *classWire) setStyle(key, value string) {
	switch key {
	case "fill":
		c.fill = value
	case "stroke":
		c.stroke = value
	case "stroke-width":
		c.strokeWidth = value
	case "stroke-dasharray":
		c.dashArray = value
	case "color":
		c.color = value
	default:
		if c.extra == nil {
			c.extra = make(map[string]any)
		}
		c.extra[key] = value
	}
}

func (c classWire) extras() map[string]any { return c.extra }
