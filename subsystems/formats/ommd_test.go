package formats_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
)

func TestOMMDUnknownFieldsAndJSONCRoundTrip(t *testing.T) {
	const input = `{
  // Preserve unknown typed properties at every wire scope.
  "direction":"LR",
  "custom": {"id":900719925474099312345, "enabled":false, "list":[1,"x",null]},
  "props": {"custom":"separate legacy property", "direction":"display direction"},
  "root":{
    "custom":"level",
    "nodes":{
      "node":{"id":"node","label":"A","custom":{"x":1},"props":{"label":"secondary","n":900719925474099312345},"children":{
        "nodes":{"z":{"id":"z","label":"Z","custom":true}},
      }},
      "other":{"id":"other","label":"B"},
    },
    "edges":[{"id":"e","from":"node","to":"other","custom":[1,2,3]}],
    "groups":[{"id":"g","label":"Group","nodeIDs":["node"],"custom":{"group":true}}],
  },
  "classes":{"own":{"name":"own","custom":"style"}},
}`
	defs := grammar(t)
	source := unit("/diagram.ommd", "ommd", input, defs)
	result := decode(t, source, defs)
	graph := result.Diagram()
	level, ok := graph.Level(diagrams.Path("node"))
	child, found := level.Node("z")
	field, available := child.Property("ommd.field.custom")
	if !ok || !found || !available || field.Value() != true {
		t.Fatalf("child unknown property is unavailable: %t %t %t %v", ok, found, available, field.Value())
	}
	encoded, err := formats.Encode(graph, source.Format())
	if err != nil {
		t.Fatal(err)
	}
	object := jsonObject(t, string(encoded))
	root := object["root"].(map[string]any)
	nodes := root["nodes"].(map[string]any)
	node := nodes["node"].(map[string]any)
	edges := root["edges"].([]any)
	groups := root["groups"].([]any)
	styles := object["classes"].(map[string]any)
	for _, check := range []struct {
		actual   any
		expected any
	}{
		{object["custom"], map[string]any{"enabled": false, "id": json.Number("900719925474099312345"), "list": []any{json.Number("1"), "x", nil}}},
		{object["props"], map[string]any{"custom": "separate legacy property", "direction": "display direction"}},
		{root["custom"], "level"},
		{node["custom"], map[string]any{"x": json.Number("1")}},
		{node["props"], map[string]any{"label": "secondary", "n": json.Number("900719925474099312345")}},
		{edges[0].(map[string]any)["custom"], []any{json.Number("1"), json.Number("2"), json.Number("3")}},
		{groups[0].(map[string]any)["custom"], map[string]any{"group": true}},
		{styles["own"].(map[string]any)["custom"], "style"},
	} {
		if !reflect.DeepEqual(check.actual, check.expected) {
			t.Errorf("unknown field = %#v, want %#v", check.actual, check.expected)
		}
	}
	requireCanonical(t, result, defs)
}

func jsonObject(t *testing.T, data string) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		t.Fatal(err)
	}
	return object
}
