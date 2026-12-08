package canvas

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Graph holds ordered spatial inputs and their resolved definitions.
type Graph struct {
	items       []values.Item
	links       []values.Link
	clusters    []values.Cluster
	direction   values.Direction
	definitions values.Definitions
	geometry    values.Geometry
	text        values.TextMetrics
	annotations Annotations
}

func NewGraph(items []values.Item, links []values.Link, clusters []values.Cluster, direction values.Direction, config values.Definitions) Graph {
	return Graph{
		items: slices.Clone(items), links: slices.Clone(links), clusters: slices.Clone(clusters),
		direction: direction, definitions: config,
	}
}

func (g Graph) Items() []values.Item            { return slices.Clone(g.items) }
func (g Graph) Links() []values.Link            { return slices.Clone(g.links) }
func (g Graph) Clusters() []values.Cluster      { return slices.Clone(g.clusters) }
func (g Graph) Direction() values.Direction     { return g.direction }
func (g Graph) Definitions() values.Definitions { return g.definitions }

func (g Graph) WithGeometry(geometry values.Geometry) Graph {
	g.geometry = geometry
	return g
}

// WithTextMetrics uses the same display-cell metrics for layout as for painting.
func (g Graph) WithTextMetrics(text values.TextMetrics) Graph {
	g.text = text
	return g
}

func (g Graph) WithAnnotations(annotations Annotations) Graph {
	g.annotations = annotations
	return g
}

func (g Graph) offset(ref values.Ref) values.Point {
	offset, _ := g.geometry.Offset(ref)
	return offset
}

func (g Graph) textMetrics() values.TextMetrics { return metricsOrDefault(g.text) }
func (g Graph) decorations() Annotations        { return g.annotations }

// Annotations adds instance labels, paint roles and boundary markers.
// Link and cluster rows follow the input order so parallel links and clusters
// with identical members can carry independent descriptors.
type Annotations struct {
	items    values.Definitions
	links    []values.Definition
	clusters []values.Definition
	ports    []values.Definition
}

func NewAnnotations(items values.Definitions, links, clusters, ports []values.Definition) Annotations {
	return Annotations{items: items, links: slices.Clone(links), clusters: slices.Clone(clusters), ports: slices.Clone(ports)}
}

func (a Annotations) item(ref values.Ref) values.Definition {
	def, _ := a.items.Get(ref)
	return def
}

func (a Annotations) cluster(index int) values.Definition {
	return definitionAt(a.clusters, index)
}

func (a Annotations) allLinks() []values.Definition { return slices.Clone(a.links) }
func (a Annotations) allPorts() []values.Definition { return slices.Clone(a.ports) }

func definitionAt(defs []values.Definition, index int) values.Definition {
	if index < len(defs) {
		return defs[index]
	}
	return values.Definition{}
}
