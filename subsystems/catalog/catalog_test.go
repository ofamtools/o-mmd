package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

func loadCatalog(t *testing.T, c *Catalog) Definitions {
	t.Helper()
	d, err := c.Load()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestBuiltinsProjectIntoNativeSurfaces(t *testing.T) {
	d := loadCatalog(t, New(values.Location{}))
	if len(d.Entries()) < 150 {
		t.Fatalf("incomplete catalog: %d entries", len(d.Entries()))
	}
	bindings := d.Bindings()
	for key, command := range map[string]string{"[": "page.prev", "]": "page.next", "V": "view.split.toggle"} {
		if !slices.ContainsFunc(bindings, func(b core.Binding) bool {
			return reflect.DeepEqual(b.Keys, []string{key}) && b.Command == command
		}) {
			t.Errorf("missing binding %q for %q", key, command)
		}
	}
	if got := d.Settings().String("theme", ""); got != "c4-midnight" {
		t.Errorf("legacy theme: %s", got)
	}
	for _, theme := range d.Themes() {
		inactive, exists := theme.Tones["selected.inactive"]
		if !exists || inactive.Bg != "surface.focus" || inactive.Bold || inactive.Fg == "focus" {
			t.Errorf("%s inactive selection: %+v", theme.Name, inactive)
		}
	}
	if d.Trail().Placement != ui.TrailHeader {
		t.Errorf("trail placement: %+v", d.Trail())
	}
	flags := d.CLIParameters("default")
	if len(flags) != 7 || flags[0].Flag != "--smoke" || flags[6].Default != "36" {
		t.Errorf("default options: %+v", flags)
	}
	if len(d.CLICommands()) != 9 || len(d.CLIParameters("node.set")) != 4 {
		t.Error("missing nested CLI command descriptors")
	}
	n, err := d.Overlay(rootRef("overlay", "help"))
	if err != nil || n.Kind != ui.KindOverlay || n.Props["focusTrap"] != true || len(n.Children) != 1 {
		t.Fatalf("help overlay: %+v, %v", n, err)
	}
	var shapes []struct {
		ID    string
		Frame string
	}
	if err := d.DecodeKind("shape", &shapes); err != nil || len(shapes) != 8 || shapes[0].Frame != "rect" {
		t.Fatalf("legacy shapes: %+v, %v", shapes, err)
	}
	p := values.NewProperty("shape", "rect", "")
	control, err := d.Control(rootRef("node", "test"), p)
	if err != nil || control.Description != "Shape" || len(control.Enum) != len(shapes) {
		t.Fatalf("shape control: %+v, %v", control, err)
	}
}

func TestLayerAndPublicationAreAtomic(t *testing.T) {
	dir := t.TempDir()
	writeLayer(t, dir, "local.jsonc", "directory", 100, "title")
	root := values.NewLocation("directory", dir, "")
	c := NewConfigured(root, Adapters{}, layerBytes("extension", 60, "off"))
	base := loadCatalog(t, c)
	if base.Trail().Placement != "title" {
		t.Fatalf("directory did not override extension: %+v", base.Trail())
	}
	key := rootRef("setting", "trail.placement")
	patch := func(value string) values.Definition {
		return values.NewDefinition(key, []values.Property{values.NewProperty("value", value, "enum")})
	}
	next, err := c.Publish(patch("off"))
	if err != nil || next.Trail().Placement != "off" || base.Trail().Placement != "title" {
		t.Fatalf("publication: %+v, %v", next.Trail(), err)
	}
	edits, err := filepath.Glob(filepath.Join(dir, ".catalog", "*.json"))
	if err != nil || len(edits) != 1 {
		t.Fatalf("edit paths: %v, %v", edits, err)
	}
	stored, err := os.ReadFile(edits[0])
	if err != nil {
		t.Fatal(err)
	}
	failed, err := c.Publish(patch("invalid"))
	if err == nil || failed.Trail().Placement != "off" {
		t.Fatalf("invalid edit replaced snapshot: %+v, %v", failed.Trail(), err)
	}
	after, err := os.ReadFile(edits[0])
	if err != nil || string(stored) != string(after) {
		t.Fatalf("invalid edit changed file: %v", err)
	}
	reopened := loadCatalog(t, New(root))
	if reopened.Trail().Placement != "off" {
		t.Fatalf("edit did not round trip: %+v", reopened.Trail())
	}
	writeLayer(t, dir, "duplicate.json", "duplicate", 100, "header")
	if current, err := c.Load(); err == nil || !strings.Contains(err.Error(), "duplicate") || current.Trail().Placement != "off" {
		t.Fatalf("duplicate layer replaced snapshot: %+v, %v", current.Trail(), err)
	}
}

func TestWriteFailureLeavesPreviousDefinitions(t *testing.T) {
	dir := t.TempDir()
	c := New(values.NewLocation("directory", dir, ""))
	loadCatalog(t, c)
	if err := os.WriteFile(filepath.Join(dir, ".catalog"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ref := rootRef("setting", "trail.placement")
	edit := values.NewDefinition(ref, []values.Property{values.NewProperty("value", "title", "")})
	if d, err := c.Publish(edit); err == nil || d.Trail().Placement != ui.TrailHeader {
		t.Fatalf("write failure replaced snapshot: %v, %v", d.Trail(), err)
	}
}

func TestScopedRecordsAndAdapters(t *testing.T) {
	schema := rootRef("verb", "canvas.nav")
	atom := values.NewAdapter("canvas.nav", schema)
	adapters, err := (Adapters{}).Register(atom, func(event values.Event) (values.Change, error) {
		return values.NewChange(event.Verb(), event.Scope(), event.Arguments()), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	root := values.NewLocation("directory", t.TempDir(), "")
	c := NewConfigured(root, adapters)
	first := loadCatalog(t, c)
	ref := values.NewRef("extension", "me", values.NewPath(values.NewSegment(rootRef("example", "parent"))))
	record := values.NewDefinition(ref, []values.Property{values.NewProperty("style", map[string]any{"color": "accent"}, "json")})
	d, err := c.Publish(record)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := first.Lookup(ref); ok {
		t.Fatal("older snapshot changed")
	}
	got, ok := d.Lookup(ref)
	if !ok {
		t.Fatal("missing scoped record")
	}
	style := got.Properties()[0].Value().(map[string]any)
	style["color"] = "other"
	detached, _ := loadCatalog(t, NewConfigured(root, adapters)).Lookup(ref)
	if got.Properties()[0].Value().(map[string]any)["color"] != "accent" || detached.Ref() != ref {
		t.Fatal("scoped identity or detached property was lost")
	}
	if _, err := d.Invoke(values.NewEvent("canvas.nav", ref, nil)); err == nil {
		t.Fatal("required action argument was accepted")
	}
	event := values.NewEvent("canvas.nav", ref, []values.Property{values.NewProperty("dir", "right", "")})
	change, err := d.Invoke(event)
	if err != nil || change.Target() != ref {
		t.Fatalf("invoke: %+v, %v", change, err)
	}
}

func writeLayer(t *testing.T, dir, file, name string, priority int, placement string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), layerBytes(name, priority, placement), 0o600); err != nil {
		t.Fatal(err)
	}
}

func layerBytes(name string, priority int, placement string) []byte {
	raw, _ := json.Marshal(map[string]any{
		"name": name, "priority": priority,
		"entries": []rowData{{Ref: refData{Kind: "setting", ID: "trail.placement"},
			Properties: map[string]any{"value": placement}, Editors: map[string]string{"value": "enum"}}},
	})
	return append([]byte("// catalog source\n"), raw...)
}
