package diagrams

import (
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

const (
	KindDiagram  = "diagram"
	KindLevel    = "level"
	KindNode     = "node"
	KindEdge     = "edge"
	KindGroup    = "group"
	KindStyle    = "style"
	KindRelation = "relation"
	KindBoundary = "boundary"
)

func Path(ids ...string) values.Path {
	var path values.Path
	for _, id := range ids {
		path = ChildPath(path, id)
	}
	return path
}

func ChildPath(path values.Path, id string) values.Path {
	return path.Child(values.NewSegment(values.NewRef(KindNode, id, path)))
}

// PathString formats a hierarchy address for display.
func PathString(path values.Path) string {
	var ids []string
	for _, segment := range path.Segments() {
		ids = append(ids, segment.Ref().ID())
	}
	return "/" + strings.Join(ids, "/")
}

func localRef(kind, id string) values.Ref { return values.NewRef(kind, id, values.Path{}) }

// SchemaRef identifies a declarative property by owner kind and cell key.
func SchemaRef(kind, key string) values.Ref {
	return values.NewRef("property", key, values.NewPath(values.NewSegment(localRef(kind, kind))))
}
