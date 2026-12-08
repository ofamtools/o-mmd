package values_test

import (
	"slices"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestLineagePrefersClosestDistinctRefs(t *testing.T) {
	direct := values.NewRef("project", "direct", values.Path{})
	inherited := values.NewRef("project", "inherited", values.Path{})
	first := values.NewRef("task", "first", values.Path{})
	second := values.NewRef("task", "second", values.Path{})
	tied := []values.Ref{first, second}
	input := map[int][]values.Ref{2: {inherited, direct}, 1: tied, 0: {direct, direct}}
	lineage := values.NewLineage(input)

	input[0][0] = inherited
	tied[0] = direct
	lineage.Immediate()[0] = inherited
	lineage.Outgoing()[1][0] = direct

	if immediate := lineage.Immediate(); !slices.Equal(immediate, []values.Ref{direct}) {
		t.Errorf("immediate = %v, want only the direct project", immediate)
	}
	if got, ok := lineage.Nearest("project"); !ok || got != direct {
		t.Errorf("nearest project = %v, %v, want direct", got, ok)
	}
	if _, ok := lineage.Nearest("task"); ok {
		t.Error("same-depth tasks should remain ambiguous")
	}
	if got := lineage.Outgoing(); !slices.Equal(got[1], []values.Ref{first, second}) ||
		!slices.Equal(got[2], []values.Ref{inherited}) {
		t.Fatalf("outgoing refs lost ties or kept a distant duplicate: %v", got)
	}
}
