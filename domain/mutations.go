package domain

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func (d Diagram) editLevel(path ZoomPath, op, target string, edit func(Level, *GraphData) error) (Diagram, ChangeSet, error) {
	root, err := editGraph(d.Root(), path.segments, edit)
	if err != nil {
		return d, ChangeSet{}, err
	}
	d.data.Root = root
	return d, newChange(op, path, target), nil
}

func editGraph(level Level, segments []string, edit func(Level, *GraphData) error) (GraphData, error) {
	graph := level.graph.editable()
	if len(segments) == 0 {
		err := edit(level, &graph)
		return graph, err
	}
	id := segments[0]
	child, err := level.descend(id)
	if err != nil {
		return GraphData{}, err
	}
	next, err := editGraph(child, segments[1:], edit)
	if err != nil {
		return GraphData{}, err
	}
	node := graph.Nodes[id]
	node.Children = &next
	graph.Nodes[id] = node
	return graph, nil
}

func newChange(op string, path ZoomPath, target string) ChangeSet {
	summary := strings.ReplaceAll(op, "-", " ")
	if target != "" {
		summary += " " + target
	}
	return ChangeSet{Op: op, Summary: summary, Path: path, Target: target}
}

func (d Diagram) AddNode(path ZoomPath, node NodeData) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "add-node", node.ID, func(_ Level, graph *GraphData) error {
		if err := graph.checkNodeID(node.ID); err != nil {
			return err
		}
		graph.insertNode(node.clone(make(map[*GraphData]*GraphData)))
		return nil
	})
}

func (g *GraphData) checkNodeID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("node ID is empty")
	}
	if _, exists := g.Nodes[id]; exists {
		return fmt.Errorf("node %q already exists", id)
	}
	return nil
}

func (g *GraphData) insertNode(node NodeData) {
	g.Order = append(g.orderedNodeIDs(), node.ID)
	if g.Nodes == nil {
		g.Nodes = make(map[string]NodeData)
	}
	g.Nodes[node.ID] = node
}

func (d Diagram) DeleteNode(path ZoomPath, id string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "delete-node", id, func(_ Level, graph *GraphData) error {
		if _, ok := graph.Nodes[id]; !ok {
			return fmt.Errorf("node %q does not exist", id)
		}
		delete(graph.Nodes, id)
		graph.Order = slices.DeleteFunc(graph.Order, func(nodeID string) bool { return nodeID == id })
		graph.Edges = slices.DeleteFunc(graph.Edges, func(edge EdgeData) bool {
			if edge.From == id || edge.To == id {
				graph.updateChildPorts(edge, EdgeData{})
				return true
			}
			return false
		})
		removed := map[string]bool{id: true}
		for i, group := range graph.Groups {
			graph.Groups[i].NodeIDs = withoutNodes(group.NodeIDs, removed)
		}
		return nil
	})
}

func (d Diagram) SetNodeProp(path ZoomPath, id, key, value string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "set-node-prop", id, func(_ Level, graph *GraphData) error {
		node, ok := graph.Nodes[id]
		if !ok {
			return fmt.Errorf("node %q does not exist", id)
		}
		switch key {
		case "id":
			if value != id {
				if err := graph.renameNode(id, value); err != nil {
					return err
				}
			}
			id, node.ID = value, value
		case "label":
			node.Label = value
		case "shape":
			node.Shape = value
		case "class":
			node.Class = value
		case "childLink":
			node.ChildLink = value
		default:
			node.Props = setCustomProperty(node.Props, key, value)
		}
		graph.Nodes[id] = node
		return nil
	})
}

func (g *GraphData) renameNode(id, nextID string) error {
	if err := g.checkNodeID(nextID); err != nil {
		return err
	}
	g.Order = g.orderedNodeIDs()
	delete(g.Nodes, id)
	for i, nodeID := range g.Order {
		if nodeID == id {
			g.Order[i] = nextID
		}
	}
	for i, edge := range g.Edges {
		if edge.From == id {
			g.Edges[i].From = nextID
		}
		if edge.To == id {
			g.Edges[i].To = nextID
		}
	}
	for i, group := range g.Groups {
		if !slices.Contains(group.NodeIDs, id) {
			continue
		}
		members := slices.Clone(group.NodeIDs)
		for j, member := range members {
			if member == id {
				members[j] = nextID
			}
		}
		g.Groups[i].NodeIDs = members
	}
	return nil
}

func (d Diagram) Connect(path ZoomPath, edge EdgeData) (Diagram, ChangeSet, error) {
	next, change, err := d.editLevel(path, "connect", edge.ID, func(level Level, graph *GraphData) error {
		if err := level.checkEndpoint(edge.From, PortIn); err != nil {
			return err
		}
		if err := level.checkEndpoint(edge.To, PortOut); err != nil {
			return err
		}
		if edge.ID == "" {
			edge.ID = graph.newEdgeID()
		} else if err := graph.checkEdgeID(edge.ID); err != nil {
			return err
		}
		edge.Props = maps.Clone(edge.Props)
		graph.Edges = append(graph.Edges, edge)
		return nil
	})
	if err == nil {
		change = newChange(change.Op, path, edge.ID)
	}
	return next, change, err
}

func (l Level) checkEndpoint(id string, side PortSide) error {
	if !l.hasEndpoint(id, side) {
		return fmt.Errorf("node or %s port %q does not exist at %s", side, id, l.Path())
	}
	return nil
}

func (g GraphData) newEdgeID() string {
	ids := make(map[string]bool, len(g.Edges))
	for _, edge := range g.Edges {
		ids[edge.ID] = true
	}
	return availableID("e", func(id string) bool { return ids[id] })
}

func availableID(prefix string, used func(string) bool) string {
	for number := 1; ; number++ {
		id := prefix + strconv.Itoa(number)
		if !used(id) {
			return id
		}
	}
}

func (g GraphData) checkEdgeID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("edge ID is empty")
	}
	if g.edgeIndex(id) >= 0 {
		return fmt.Errorf("edge %q already exists", id)
	}
	return nil
}

func (d Diagram) Disconnect(path ZoomPath, id string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "disconnect", id, func(_ Level, graph *GraphData) error {
		index := graph.edgeIndex(id)
		if index < 0 {
			return fmt.Errorf("edge %q does not exist", id)
		}
		graph.updateChildPorts(graph.Edges[index], EdgeData{})
		graph.Edges = slices.Delete(graph.Edges, index, index+1)
		return nil
	})
}

func (d Diagram) SetEdgeProp(path ZoomPath, id, key, value string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "set-edge-prop", id, func(level Level, graph *GraphData) error {
		index := graph.edgeIndex(id)
		if index < 0 {
			return fmt.Errorf("edge %q does not exist", id)
		}
		edge := graph.Edges[index]
		switch key {
		case "id":
			if value != id {
				if err := graph.checkEdgeID(value); err != nil {
					return err
				}
			}
			edge.ID = value
		case "from":
			if err := level.checkEndpoint(value, PortIn); err != nil {
				return err
			}
			edge.From = value
		case "to":
			if err := level.checkEndpoint(value, PortOut); err != nil {
				return err
			}
			edge.To = value
		case "label":
			edge.Label = value
		case "kind":
			edge.Kind = value
		default:
			edge.Props = setCustomProperty(edge.Props, key, value)
		}
		graph.updateChildPorts(graph.Edges[index], edge)
		graph.Edges[index] = edge
		return nil
	})
}

func (d Diagram) GroupNodes(path ZoomPath, group GroupData) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "group-nodes", group.ID, func(_ Level, graph *GraphData) error {
		if err := graph.checkGroupID(group.ID); err != nil {
			return err
		}
		for _, id := range group.NodeIDs {
			if _, ok := graph.Nodes[id]; !ok {
				return fmt.Errorf("group member %q does not exist", id)
			}
		}
		graph.Groups = append(graph.Groups, group.clone())
		return nil
	})
}

func (g GraphData) checkGroupID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("group ID is empty")
	}
	if g.groupIndex(id) >= 0 {
		return fmt.Errorf("group %q already exists", id)
	}
	return nil
}

func (d Diagram) Ungroup(path ZoomPath, id string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "ungroup", id, func(_ Level, graph *GraphData) error {
		index := graph.groupIndex(id)
		if index < 0 {
			return fmt.Errorf("group %q does not exist", id)
		}
		graph.Groups = slices.Delete(graph.Groups, index, index+1)
		return nil
	})
}

// SetGroupProp edits an ordinary group property at a level.
func (d Diagram) SetGroupProp(path ZoomPath, id, key, value string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "set-group-prop", id, func(_ Level, graph *GraphData) error {
		index := graph.groupIndex(id)
		if index < 0 {
			return fmt.Errorf("group %q does not exist", id)
		}
		group := graph.Groups[index]
		switch key {
		case "id":
			if value != id {
				if err := graph.checkGroupID(value); err != nil {
					return err
				}
			}
			group.ID = value
		case "label":
			group.Label = value
		case "direction":
			group.Direction = Direction(value)
		default:
			group.Props = setCustomProperty(group.Props, key, value)
		}
		graph.Groups[index] = group
		return nil
	})
}

func (d Diagram) SetDirection(path ZoomPath, direction Direction) (Diagram, ChangeSet, error) {
	if path.IsRoot() {
		d.data.Direction = direction
		d.data.Root.Direction = ""
		return d, newChange("set-direction", path, string(direction)), nil
	}
	return d.editLevel(path, "set-direction", string(direction), func(_ Level, graph *GraphData) error {
		graph.Direction = direction
		return nil
	})
}

func (d Diagram) SetClass(style StyleClass) (Diagram, ChangeSet, error) {
	if strings.TrimSpace(style.Name) == "" {
		return d, ChangeSet{}, fmt.Errorf("class name is empty")
	}
	if d.data.Classes == nil {
		d.data.Classes = make(map[string]StyleClass)
	} else {
		d.data.Classes = maps.Clone(d.data.Classes)
	}
	d.data.Classes[style.Name] = style
	return d, newChange("set-class", RootPath(), style.Name), nil
}

func (d Diagram) DeleteClass(name string) (Diagram, ChangeSet, error) {
	if _, ok := d.data.Classes[name]; !ok {
		return d, ChangeSet{}, fmt.Errorf("diagram class %q does not exist", name)
	}
	d.data.Classes = maps.Clone(d.data.Classes)
	delete(d.data.Classes, name)
	return d, newChange("delete-class", RootPath(), name), nil
}

func (d Diagram) SetProp(key, value string) (Diagram, ChangeSet, error) {
	switch key {
	case "dialect":
		d.data.Dialect = value
	case "direction":
		d.data.Direction = Direction(value)
		d.data.Root.Direction = ""
	default:
		d.data.Props = setCustomProperty(d.data.Props, key, value)
	}
	return d, newChange("set-prop", RootPath(), key), nil
}
