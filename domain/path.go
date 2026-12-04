package domain

import (
	"slices"
	"strings"
)

func RootPath() ZoomPath { return ZoomPath{} }

func NewZoomPath(segments ...string) ZoomPath {
	return ZoomPath{segments: slices.Clone(segments)}
}

func (p ZoomPath) IsRoot() bool { return len(p.segments) == 0 }
func (p ZoomPath) Depth() int   { return len(p.segments) }

func (p ZoomPath) CurrentID() string {
	if p.IsRoot() {
		return ""
	}
	return p.segments[len(p.segments)-1]
}

func (p ZoomPath) Parent() ZoomPath {
	if p.IsRoot() {
		return p
	}
	return ZoomPath{segments: p.segments[:len(p.segments)-1]}
}

func (p ZoomPath) Child(id string) ZoomPath {
	return ZoomPath{segments: append(slices.Clone(p.segments), id)}
}

func (p ZoomPath) Segments() []string { return slices.Clone(p.segments) }

func (p ZoomPath) Equal(other ZoomPath) bool { return slices.Equal(p.segments, other.segments) }

func (p ZoomPath) String() string { return "/" + strings.Join(p.segments, "/") }
