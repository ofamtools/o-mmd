package domain

import (
	"maps"
	"slices"
)

func (g Group) ID() string           { return g.data.ID }
func (g Group) Label() string        { return g.data.Label }
func (g Group) Direction() Direction { return g.data.Direction }

func (g Group) Prop(key string) (string, bool) {
	switch key {
	case "id":
		return g.ID(), true
	case "label":
		return g.Label(), true
	case "direction":
		return string(g.Direction()), true
	default:
		value, ok := g.data.Props[key]
		return value, ok
	}
}

func (g Group) Properties() []Property {
	return withCustomProperties([]Property{
		textProperty("id", "ID", g.ID()),
		textProperty("label", "Label", g.Label()),
		enumProperty("direction", "Direction", string(g.Direction()), append([]string{""}, g.level.diagram.directionChoices()...)),
	}, g.data.Props)
}

func (g Group) Members() []Node {
	members := make([]Node, 0, len(g.data.NodeIDs))
	for _, id := range g.data.NodeIDs {
		if node, ok := g.level.Node(id); ok {
			members = append(members, node)
		}
	}
	return members
}

func (g Group) Contains(id string) bool { return slices.Contains(g.data.NodeIDs, id) }

func (g Group) Data() GroupData { return g.data.clone() }

func (g GroupData) clone() GroupData {
	g.NodeIDs = slices.Clone(g.NodeIDs)
	g.Props = maps.Clone(g.Props)
	return g
}

func (g GraphData) groupIndex(id string) int {
	for i, group := range g.Groups {
		if group.ID == id {
			return i
		}
	}
	return -1
}
