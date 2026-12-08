package values_test

import (
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

type choiceRows []map[string][]string

func TestPropertyDetachesNestedData(t *testing.T) {
	choices := choiceRows{{"labels": {"before"}}}
	nested := map[string]any{
		"choices": choices,
		"typed":   &struct{ Data [1][]int }{Data: [1][]int{{1}}},
		"nil":     []string(nil),
	}
	property := values.NewProperty("form", nested, "picker")
	choices[0]["labels"][0] = "changed"
	nested["typed"].(*struct{ Data [1][]int }).Data[0][0] = 2
	nested["new"] = "changed"

	got := property.Value().(map[string]any)
	got["choices"].(choiceRows)[0]["labels"][0] = "also changed"
	got["typed"].(*struct{ Data [1][]int }).Data[0][0] = 3

	again := property.Value().(map[string]any)
	if again["choices"].(choiceRows)[0]["labels"][0] != "before" ||
		again["typed"].(*struct{ Data [1][]int }).Data[0][0] != 1 ||
		again["nil"].([]string) != nil || len(again) != 3 {
		t.Fatalf("property data leaked changes: %#v", again)
	}
	if property.Key() != "form" || property.Editor() != "picker" {
		t.Fatal("property lost key or editor")
	}
}

func TestPropertyDetachesCyclicData(t *testing.T) {
	linked := map[string]any{"value": "stored"}
	linked["self"] = linked
	property := values.NewProperty("linked", linked, "object")
	linked["value"] = "changed"

	got := property.Value().(map[string]any)
	got["self"].(map[string]any)["value"] = "local"
	if got["value"] != "local" {
		t.Fatal("copy lost the relationship between the map and its self-reference")
	}
	if again := property.Value().(map[string]any)["value"]; again != "stored" {
		t.Fatalf("cycle snapshot leaked mutations: %v", again)
	}
}

func TestPropertyCollectionsAreDetached(t *testing.T) {
	ref := values.NewRef("setting", "theme", values.Path{})
	property := values.NewProperty("theme", "dusk", "picker")
	input := []values.Property{property}
	change := values.NewChange("edit", ref, input)
	definition := values.NewDefinition(ref, input)
	event := values.NewEvent("submit", ref, input)
	input[0] = values.Property{}

	for _, fixture := range []struct {
		name   string
		access func() []values.Property
	}{
		{"change", change.Properties},
		{"definition", definition.Properties},
		{"event", event.Arguments},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			fixture.access()[0] = values.Property{}
			if got := fixture.access()[0].Value(); got != "dusk" {
				t.Fatalf("collection value = %v, want dusk", got)
			}
		})
	}
}

func TestDefinitionsKeepsOrderAndExactRefKeys(t *testing.T) {
	path := values.NewPath(segment("level", "child", values.Path{}))
	first := values.NewRef("node", "same", values.Path{})
	second := values.NewRef("node", "same", path)
	old := values.NewDefinition(first, nil)
	updated := values.NewDefinition(first, []values.Property{values.NewProperty("value", 1, "number")})
	input := []values.Definition{old, values.NewDefinition(second, nil), updated}
	definitions := values.NewDefinitions(input)
	input[1] = values.Definition{}
	definitions.Entries()[0] = values.Definition{}

	got := definitions.Entries()
	if len(got) != 2 || got[0].Ref() != first || got[1].Ref() != second {
		t.Fatalf("ordered definition keys = %v", got)
	}
	if found, ok := definitions.Get(first); !ok || found.Properties()[0].Value() != 1 {
		t.Fatalf("latest definition = %v, found %v", found, ok)
	}
	if _, ok := definitions.Get(values.Ref{}); ok {
		t.Error("unknown definition unexpectedly found")
	}
}
