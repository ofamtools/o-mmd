package domain

import "maps"

func (e Edge) ID() string     { return e.data.ID }
func (e Edge) FromID() string { return e.data.From }
func (e Edge) ToID() string   { return e.data.To }
func (e Edge) Label() string  { return e.data.Label }
func (e Edge) Kind() string   { return edgeKind(e.data.Kind) }

func edgeKind(kind string) string {
	if kind == "" {
		return defaultRegistry.edges[0].ID
	}
	return kind
}

func (e Edge) Prop(key string) (string, bool) {
	switch key {
	case "id":
		return e.ID(), true
	case "from":
		return e.FromID(), true
	case "to":
		return e.ToID(), true
	case "label":
		return e.Label(), true
	case "kind":
		return e.Kind(), true
	default:
		value, ok := e.data.Props[key]
		return value, ok
	}
}

func (e Edge) Properties() []Property {
	return withCustomProperties([]Property{
		textProperty("id", "ID", e.ID()),
		textProperty("from", "From", e.FromID()),
		textProperty("to", "To", e.ToID()),
		textProperty("label", "Label", e.Label()),
		enumProperty("kind", "Kind", e.Kind(), registryIDs(defaultRegistry.edges, edgeKindID)),
	}, e.data.Props)
}

func (e Edge) Source() (Node, bool) { return e.level.Node(e.FromID()) }
func (e Edge) Target() (Node, bool) { return e.level.Node(e.ToID()) }

func (e Edge) IsDangling() bool {
	return !e.level.hasEndpoint(e.FromID(), PortIn) || !e.level.hasEndpoint(e.ToID(), PortOut)
}

func (e Edge) IsSelfLoop() bool { return e.FromID() != "" && e.FromID() == e.ToID() }

func (e Edge) Data() EdgeData {
	data := e.data
	data.Props = maps.Clone(data.Props)
	return data
}

func (g GraphData) edgeIndex(id string) int {
	for i, edge := range g.Edges {
		if edge.ID == id {
			return i
		}
	}
	return -1
}
