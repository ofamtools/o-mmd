package presentation

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// CanvasGraph is shared with workspace for layout, navigation and reveal.
func CanvasGraph(level diagrams.Level, definitions catalog.Definitions) canvas.Graph {
	return newCanvasProjection(level, definitions).graph()
}

// CanvasFrame paints the same canvas for the TUI and headless render.
func CanvasFrame(level diagrams.Level, definitions catalog.Definitions, bounds values.Rect, selected, connectFrom values.Ref, theme ui.Theme, focused bool, overrides ...values.Property) canvas.Frame {
	projection := newCanvasProjection(level, definitions, overrides...)
	window := canvas.NewWindow(bounds, selected, canvasPalette(theme, focused), textMetrics{}).MarkConnection(connectFrom)
	return canvas.Paint(canvas.Layout(projection.graph()), window, focused)
}

type canvasProjection struct {
	level       diagrams.Level
	definitions catalog.Definitions
	settings    []values.Property
}

func newCanvasProjection(level diagrams.Level, definitions catalog.Definitions, settings ...values.Property) canvasProjection {
	return canvasProjection{level: level, definitions: definitions, settings: settings}
}

func (p canvasProjection) graph() canvas.Graph {
	items, itemRows, offsets := p.items()
	links, linkRows := p.links()
	clusters, clusterRows := p.clusters()
	return canvas.NewGraph(items, links, clusters, values.Direction(p.level.Direction()), p.spatialDefinitions()).
		WithTextMetrics(textMetrics{}).
		WithGeometry(values.NewGeometry(nil, offsets)).
		WithAnnotations(canvas.NewAnnotations(values.NewDefinitions(itemRows), linkRows, clusterRows, p.ports()))
}

func (p canvasProjection) spatialDefinitions() values.Definitions {
	entries := p.definitions.Entries()
	density := firstText(propertyText(p.settings, "density"), stringValue(settingValue(p.definitions, "density")))
	if preset, ok := p.definitions.Lookup(localRef("canvas.layout", density)); ok {
		entries = append(entries, values.NewDefinition(localRef("canvas.layout", "default"), preset.Properties()))
	}
	return values.NewDefinitions(entries)
}

func (p canvasProjection) enabled(key string) bool {
	if value, ok := propertyValue(p.settings, key).(bool); ok {
		return value
	}
	return p.definitions.Settings().Bool(key, true)
}

func (p canvasProjection) items() ([]values.Item, []values.Definition, map[values.Ref]values.Point) {
	nodes := p.level.Nodes()
	items := make([]values.Item, 0, len(nodes))
	rows := make([]values.Definition, 0, len(nodes))
	offsets := make(map[values.Ref]values.Point, len(nodes))
	badges := p.enabled("showZoomBadges")
	for _, node := range nodes {
		ref := node.Ref()
		items = append(items, values.NewItem(ref, entityLabel(node), p.frame(node)))
		rows = append(rows, values.NewDefinition(ref, []values.Property{
			values.NewProperty("badge", zoomBadge(node, badges), ""),
			values.NewProperty("tone", p.tone(node), ""),
		}))
		x, y := node.Offset()
		offsets[ref] = values.Point{X: x, Y: y}
	}
	return items, rows, offsets
}

func (p canvasProjection) frame(node diagrams.Entity) string {
	if node.CanZoomIn() {
		return "double"
	}
	row, _ := p.definitions.Lookup(localRef("shape", node.Shape()))
	return firstText(propertyDefinitionText(row, "frame"), "rect")
}

func (p canvasProjection) tone(node diagrams.Entity) string {
	if class := node.Class(); class != "" {
		style, ok := p.level.Class(class)
		if !ok {
			style, _ = p.definitions.Lookup(localRef("style", class))
		}
		return firstText(propertyDefinitionText(style, "tone"), "class."+class)
	}
	if node.CanZoomIn() {
		return "canvas.nested"
	}
	return ""
}

func zoomBadge(node diagrams.Entity, enabled bool) string {
	if !enabled || !node.CanZoomIn() {
		return ""
	}
	if node.IsLinked() && !node.HasChildren() {
		return "⊞ →"
	}
	child, _ := node.ChildLevel()
	return fmt.Sprintf("⊞ %d", len(child.Nodes()))
}

func (p canvasProjection) links() ([]values.Link, []values.Definition) {
	edges := p.level.Edges()
	links := make([]values.Link, 0, len(edges))
	rows := make([]values.Definition, 0, len(edges))
	for _, edge := range edges {
		from := refProperty(edge, "from")
		to := refProperty(edge, "to")
		style, _ := p.definitions.Lookup(localRef("edge-kind", edge.EdgeKind()))
		links = append(links, values.NewLink(from, to, firstText(propertyDefinitionText(style, "linkStyle"), "solid")))
		rows = append(rows, annotation(edge.Ref(), edge.Label()))
	}
	return links, rows
}

func (p canvasProjection) clusters() ([]values.Cluster, []values.Definition) {
	groups := p.level.Groups()
	clusters := make([]values.Cluster, 0, len(groups))
	rows := make([]values.Definition, 0, len(groups))
	for _, group := range groups {
		prop, _ := group.Property("nodeIDs")
		members, _ := prop.Value().([]values.Ref)
		clusters = append(clusters, values.NewCluster(members, "group"))
		rows = append(rows, annotation(group.Ref(), entityLabel(group)))
	}
	return clusters, rows
}

func (p canvasProjection) ports() []values.Definition {
	if !p.enabled("showBoundaryPorts") {
		return nil
	}
	var rows []values.Definition
	for _, port := range p.level.BoundaryPorts() {
		rows = append(rows, p.port(port))
	}
	return rows
}

func (p canvasProjection) port(port diagrams.Entity) values.Definition {
	peerRef, edgeRef := refProperty(port, "external"), refProperty(port, "edge")
	parent, _ := p.level.Parent()
	peer, _ := parent.Entity(peerRef)
	edge, _ := parent.Entity(edgeRef)
	return values.NewDefinition(port.Ref(), []values.Property{
		values.NewProperty("label", firstText(peer.Label(), peerRef.ID(), port.Label()), ""),
		values.NewProperty("detail", edge.Label(), ""),
		values.NewProperty("side", propertyText(port.Properties(), "side"), ""),
	})
}

func annotation(ref values.Ref, label string) values.Definition {
	return values.NewDefinition(ref, []values.Property{values.NewProperty("label", label, "")})
}

func entityLabel(entity diagrams.Entity) string {
	return firstText(entity.Label(), entity.ID())
}

func refProperty(entity diagrams.Entity, key string) values.Ref {
	property, _ := entity.Property(key)
	ref, _ := property.Value().(values.Ref)
	return ref
}

func canvasPalette(theme ui.Theme, focused bool) map[string]string {
	palette := make(map[string]string, len(theme.Tones)+7)
	for role := range theme.Tones {
		switch role {
		case "focus.border", "selected", "selected.inactive":
			continue
		default:
			palette[role] = theme.SGR(role)
		}
	}
	for _, role := range [...]string{"canvas", "canvas.background", "canvas.cluster", "canvas.edge", "canvas.port", "text", "muted", "accent"} {
		palette[role] = theme.SGR(role)
	}
	if focused {
		palette["focus.border"] = theme.SGR("focus.border")
		palette["selected"] = theme.SGR("selected")
	} else {
		palette["selected.inactive"] = theme.SGR("selected.inactive")
	}
	return palette
}
