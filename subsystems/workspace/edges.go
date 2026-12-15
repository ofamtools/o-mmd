package workspace

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func (s Session) attachedEdges(ref values.Ref) []diagrams.Entity {
	if ref.Kind() == diagrams.KindEdge {
		return s.pair.ActiveLevel().Edges()
	}
	if ref.Kind() != diagrams.KindNode {
		return nil
	}
	var edges []diagrams.Entity
	for _, edge := range s.pair.ActiveLevel().Edges() {
		if edge.FromID() == ref.ID() || edge.ToID() == ref.ID() {
			edges = append(edges, edge)
		}
	}
	return edges
}

func (s Session) workingEdge(ref values.Ref) values.Ref {
	if ref.Kind() == diagrams.KindEdge {
		return ref
	}
	edges := s.attachedEdges(ref)
	for _, edge := range edges {
		if edge.Ref() == s.activeEdge {
			return s.activeEdge
		}
	}
	if len(edges) > 0 {
		return edges[0].Ref()
	}
	return values.Ref{}
}

func (s *Session) selectEdge(a invocation) error {
	ref := s.target(a)
	edges := s.attachedEdges(ref)
	if len(edges) == 0 {
		return nil
	}
	dir := a.int("dir")
	index := slices.IndexFunc(edges, func(edge diagrams.Entity) bool {
		return edge.Ref() == s.activeEdge
	})
	if index < 0 {
		index = 0
		if dir < 0 {
			index = len(edges) - 1
		}
	} else {
		index = (index + dir + len(edges)) % len(edges)
	}
	s.pair = s.pair.FromCanvas(edges[index].Ref())
	return nil
}

func (s *Session) selectEndpoint(a invocation) error {
	edge, ok := s.pair.ActiveLevel().Entity(s.target(a))
	if !ok || edge.Kind() != diagrams.KindEdge {
		return nil
	}
	endpoint := values.NewRef(diagrams.KindNode, edge.FromID(), edge.Ref().Path())
	if endpoint == s.edgeOrigin {
		endpoint = values.NewRef(diagrams.KindNode, edge.ToID(), edge.Ref().Path())
	}
	s.pair = s.pair.FromCanvas(endpoint)
	return nil
}
