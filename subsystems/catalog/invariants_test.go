package catalog

import (
	"slices"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestRegistryParity(t *testing.T) {
	instance := New(values.Location{})
	const key = "parity-test"
	if err := Register(key, instance); err != nil {
		t.Fatalf("Register: %v", err)
	}
	t.Cleanup(func() { Remove(key) })

	got, ok := Get(key)
	if !ok || got != instance {
		t.Fatalf("Get(%q) = %v, %v", key, got, ok)
	}
	if !slices.Contains(Keys(), key) {
		t.Fatalf("Keys() missing %q: %v", key, Keys())
	}

	defs, err := got.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, kind := range []string{"mode", "binding", "verb", "setting", "theme", "overlay", "cli-command", "shape", "edge-kind", "dialect", "property"} {
		if len(defs.ByKind(kind)) == 0 {
			t.Errorf("catalog missing records of kind %q", kind)
		}
	}
	for _, mode := range defs.Modes() {
		if mode.Name == "modal" && mode.Base != "" {
			t.Errorf("modal mode must be isolated, got base %q", mode.Base)
		}
	}
	for _, binding := range defs.Bindings() {
		for _, k := range binding.Keys {
			if (k == "[" && binding.Command != "page.prev") || (k == "]" && binding.Command != "page.next") {
				t.Errorf("reserved key %q bound to %q", k, binding.Command)
			}
		}
	}
	if _, removed := Remove(key); !removed {
		t.Fatalf("Remove(%q) returned false", key)
	}
}
