package domain

import (
	"fmt"
	"maps"
	"slices"
)

func (d Diagram) OpenChildGraph(path ZoomPath, nodeID string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "open-child-graph", nodeID, func(_ Level, graph *GraphData) error {
		node, ok := graph.Nodes[nodeID]
		if !ok {
			return fmt.Errorf("node %q does not exist", nodeID)
		}
		if node.Children == nil {
			node.Children = new(GraphData)
			graph.Nodes[nodeID] = node
		}
		return nil
	})
}

func (d Diagram) NestInto(path ZoomPath, targetNodeID string, nodeIDs []string) (Diagram, ChangeSet, error) {
	return d.editLevel(path, "nest-into", targetNodeID, func(_ Level, parent *GraphData) error {
		target, ok := parent.Nodes[targetNodeID]
		if !ok {
			return fmt.Errorf("node %q does not exist", targetNodeID)
		}
		if len(nodeIDs) == 0 {
			return nil
		}
		child := GraphData{}
		if target.Children != nil {
			child = *target.Children
		}
		moved := make(map[string]bool, len(nodeIDs))
		for _, id := range nodeIDs {
			if id == targetNodeID {
				return fmt.Errorf("cannot nest node %q inside itself", id)
			}
			if _, ok := parent.Nodes[id]; !ok {
				return fmt.Errorf("node %q does not exist", id)
			}
			if err := child.checkNodeID(id); err != nil {
				return err
			}
			moved[id] = true
		}

		var inside []EdgeData
		remaining := make([]EdgeData, 0, len(parent.Edges))
		for _, edge := range parent.Edges {
			if !moved[edge.From] && !moved[edge.To] {
				remaining = append(remaining, edge)
			}
		}
		kept := make([]EdgeData, 0, len(parent.Edges))
		for _, edge := range parent.Edges {
			switch {
			case moved[edge.From] && moved[edge.To]:
				inside = append(inside, edge)
			case moved[edge.From] || moved[edge.To]:
				rewired := edge
				if moved[edge.From] {
					rewired.From = targetNodeID
				} else {
					rewired.To = targetNodeID
				}
				switch index := matchingEdge(remaining, rewired); {
				case rewired.From == rewired.To:
					parent.updateChildPorts(edge, EdgeData{})
				case index >= 0:
					parent.updateChildPorts(edge, remaining[index])
				default:
					parent.updateChildPorts(edge, rewired)
					remaining = append(remaining, rewired)
					kept = append(kept, rewired)
				}
			default:
				kept = append(kept, edge)
			}
		}
		target = parent.Nodes[targetNodeID]
		if target.Children != nil {
			child = target.Children.editable()
		}
		transferNodes(parent, &child, moved)
		child.appendMovedEdges(inside, moved)
		parent.Edges = kept
		target.Children = &child
		parent.Nodes[targetNodeID] = target
		return nil
	})
}

func (d Diagram) PromoteOut(path ZoomPath, nodeID string) (Diagram, ChangeSet, error) {
	if path.IsRoot() {
		return d, ChangeSet{}, fmt.Errorf("root has no parent level")
	}
	containerID := path.CurrentID()
	next, change, err := d.editLevel(path.Parent(), "promote-out", nodeID, func(level Level, parent *GraphData) error {
		container, ok := level.Node(containerID)
		if !ok || !container.HasChildren() {
			return fmt.Errorf("node %q has no inline graph", containerID)
		}
		if err := parent.checkNodeID(nodeID); err != nil {
			return err
		}
		child := container.data.Children.editable()
		if _, ok := child.Nodes[nodeID]; !ok {
			return fmt.Errorf("node %q does not exist at %s", nodeID, path)
		}

		childLevel, _ := container.ChildLevel()
		ports := make(map[string]BoundaryPort)
		for _, port := range childLevel.BoundaryPorts() {
			ports[port.ID()] = port
		}
		var lifted []EdgeData
		kept := make([]EdgeData, 0, len(child.Edges))
		for _, edge := range child.Edges {
			rewired := edge
			switch {
			case edge.From == nodeID && edge.To == nodeID:
				lifted = append(lifted, rewired)
				continue
			case edge.From == nodeID:
				rewired.To = promotedPeer(child, ports, edge.To, containerID, PortOut)
			case edge.To == nodeID:
				rewired.From = promotedPeer(child, ports, edge.From, containerID, PortIn)
			default:
				kept = append(kept, edge)
				continue
			}
			child.updateChildPorts(edge, rewired)
			lifted = append(lifted, rewired)
		}
		moved := map[string]bool{nodeID: true}
		transferNodes(&child, parent, moved)
		parent.appendMovedEdges(lifted, moved)
		child.Edges = kept
		container.data.Children = &child
		parent.Nodes[containerID] = container.data
		return nil
	})
	if err == nil {
		change.Path = path
	}
	return next, change, err
}

func promotedPeer(child GraphData, ports map[string]BoundaryPort, id, containerID string, side PortSide) string {
	if _, isNode := child.Nodes[id]; !isNode {
		if port, ok := ports[id]; ok && port.Side() == side {
			if side == PortIn {
				return port.Edge().FromID()
			}
			return port.Edge().ToID()
		}
	}
	return containerID
}

// transferNodes keeps origin order and carries groups whose entire membership
// moves. Groups that span the selection keep their remaining members.
func transferNodes(from, to *GraphData, moved map[string]bool) {
	to.Order = to.orderedNodeIDs()
	if to.Nodes == nil {
		to.Nodes = make(map[string]NodeData, len(moved))
	}
	for _, id := range from.orderedNodeIDs() {
		if moved[id] {
			to.Nodes[id] = from.Nodes[id]
			to.Order = append(to.Order, id)
			delete(from.Nodes, id)
		}
	}
	from.Order = withoutNodes(from.Order, moved)
	from.Groups = slices.DeleteFunc(from.Groups, func(group GroupData) bool {
		remaining := withoutNodes(group.NodeIDs, moved)
		if len(remaining) != 0 || len(group.NodeIDs) == 0 {
			return false
		}
		if to.groupIndex(group.ID) >= 0 {
			group.ID = availableID(group.ID+"-", func(id string) bool { return to.groupIndex(id) >= 0 })
		}
		to.Groups = append(to.Groups, group)
		return true
	})
	for i, group := range from.Groups {
		from.Groups[i].NodeIDs = withoutNodes(group.NodeIDs, moved)
	}
}

func withoutNodes(ids []string, removed map[string]bool) []string {
	if !slices.ContainsFunc(ids, func(id string) bool { return removed[id] }) {
		return ids
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return removed[id] })
}

// appendMovedEdges reserves original IDs for edges that can keep them.
func (g *GraphData) appendMovedEdges(edges []EdgeData, moved map[string]bool) {
	reserved := make(map[string]bool, len(g.Edges)+len(edges))
	for _, edge := range g.Edges {
		reserved[edge.ID] = true
	}
	for _, edge := range edges {
		reserved[edge.ID] = true
	}
	for _, edge := range edges {
		original := edge
		if edge.ID == "" || g.edgeIndex(edge.ID) >= 0 {
			edge.ID = availableID("e", func(id string) bool { return reserved[id] })
			reserved[edge.ID] = true
			if moved[edge.From] && original.ID != "" {
				g.updateChildPort(edge.From, edge.From, original.ID, edge.ID, PortOut, nil)
			}
			if moved[edge.To] && original.ID != "" {
				g.updateChildPort(edge.To, edge.To, original.ID, edge.ID, PortIn, nil)
			}
		}
		g.Edges = append(g.Edges, edge)
	}
}

func matchingEdge(edges []EdgeData, candidate EdgeData) int {
	return slices.IndexFunc(edges, func(edge EdgeData) bool {
		return edge.From == candidate.From && edge.To == candidate.To &&
			edgeKind(edge.Kind) == edgeKind(candidate.Kind) &&
			edge.Label == candidate.Label && maps.Equal(edge.Props, candidate.Props)
	})
}
