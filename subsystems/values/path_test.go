package values_test

import (
	"fmt"
	"slices"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestPathRoundTripsScopedIdentities(t *testing.T) {
	root := values.Path{}
	if !root.IsRoot() || root.Parent() != root || values.NewPath() != root {
		t.Fatal("zero and empty paths must agree at the root")
	}

	outside := root.Child(segment("level", "another/scope", root))
	segments := []values.Segment{
		segment("level", "a/b:π\x00", outside),
		segment("level/π", "", root),
		segment("", "", root),
	}
	path := values.NewPath(segments...)
	if path.IsRoot() || !path.Equal(values.NewPath(segments...)) {
		t.Fatal("constructed path did not preserve identity")
	}
	if got := path.Segments(); !slices.Equal(got, segments) {
		t.Fatalf("segments = %v, want %v", got, segments)
	}
	path.Segments()[0] = values.Segment{}
	first := segments[0]
	segments[0] = values.Segment{}
	if got := path.Segments()[0]; got != first {
		t.Fatalf("mutating slices changed the path: %v", got)
	}
	if got := path.Parent().Child(segments[2]); got != path {
		t.Fatal("Parent and Child failed to recover the same comparable path")
	}

	left := root.Child(segment("level", "a/b", root))
	right := values.NewPath(segment("level", "a", root), segment("level", "b", root))
	noun := values.NewRef("node", "same", left)
	other := values.NewRef("node", "same", right)
	if left == right || noun == other || (map[values.Ref]int{noun: 1})[other] != 0 {
		t.Fatal("distinct hierarchies share identity")
	}
	if pathByLevel := map[values.Path]int{left: 1, right: 2}; len(pathByLevel) != 2 {
		t.Fatal("paths cannot serve as independent map keys")
	}
}

func TestPathRetainsDeepParentScopes(t *testing.T) {
	var path values.Path
	var steps []values.Segment
	for i := range 64 {
		step := segment("level", fmt.Sprintf("child-%d", i), path)
		path = path.Child(step)
		steps = append(steps, step)
	}
	if got := path.Segments(); !slices.Equal(got, steps) {
		t.Fatal("deep path lost a scoped segment")
	}
	if rebuilt := values.NewPath(steps...); rebuilt != path {
		t.Fatal("Child and NewPath disagreed on canonical identity")
	}
	for i := len(steps) - 1; i >= 0; i-- {
		path = path.Parent()
		if got := steps[i].Ref().Path(); path != got {
			t.Fatalf("parent depth %d lost its scope", i)
		}
	}
}

func segment(kind, id string, scope values.Path) values.Segment {
	return values.NewSegment(values.NewRef(kind, id, scope))
}

func TestSelectionOwnsOptionalRef(t *testing.T) {
	path := values.NewPath(segment("level", "children", values.Path{}))
	ref := values.NewRef("node", "member", path)
	selection := values.NewSelection(path, &ref)
	want := ref
	ref = values.Ref{}
	if got, ok := selection.Entity(); !ok || got != want || selection.Path() != path {
		t.Fatalf("selection changed with input ref: %v, %v", got, ok)
	}
	if _, ok := values.NewSelection(path, nil).Entity(); ok {
		t.Error("level-only selection unexpectedly has an entity")
	}
	if _, ok := values.NewSelection(path, &ref).Entity(); !ok {
		t.Error("an explicit zero ref was treated as absent")
	}
}
