package main

import (
	"os"
	"path/filepath"
	"testing"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestConfigDirectory(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(home, "xdg")
	override := filepath.Join(home, "override")
	for _, tt := range []struct{ name, override, xdg, want string }{
		{"override", override, xdg, override},
		{"xdg", "", xdg, filepath.Join(xdg, "o-mmd")},
		{"home", "", "", filepath.Join(home, ".config", "o-mmd")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := configDirectory(tt.override, tt.xdg, home); got != tt.want {
				t.Fatalf("config directory = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUserConfigLayers(t *testing.T) {
	dir := configDirectory("", "", t.TempDir())
	if _, err := newCLI(dir, nil); err != nil {
		t.Fatalf("absent config directory: %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"keys.json": `{"name":"user keys","priority":10,"entries":[
			{"ref":{"kind":"binding","id":"normal/app/?"},"properties":{"keys":["F2"]}},
			{"ref":{"kind":"binding","id":"user-help"},"properties":{"mode":"normal","keys":["F3"],"command":"help.toggle"}}
		]}`,
		"appearance.jsonc": `{
			// One layer can override settings and themes and contribute a view.
			"name":"appearance","priority":10,"entries":[
				{"ref":{"kind":"setting","id":"showOutline"},"properties":{"value":true}},
				{"ref":{"kind":"theme","id":"c4-midnight"},"properties":{"borderStyle":"sharp"}},
				{"ref":{"kind":"page","id":"custom"},"properties":{"view":{"id":"custom-panel","kind":"box"}}}
			]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := newCLI(dir, nil); err != nil {
		t.Fatalf("CLI with config: %v", err)
	}
	defs, err := catalog.New(values.NewLocation("dir", dir, "")).Load()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"normal/app/?": "F2", "user-help": "F3"} {
		ref := values.NewRef("binding", id, values.Path{})
		var binding struct {
			Keys []string
		}
		if err := defs.Decode(ref, &binding); err != nil || len(binding.Keys) != 1 || binding.Keys[0] != want {
			t.Fatalf("%s = %+v, want %q, err %v", id, binding, want, err)
		}
	}
	if !defs.Settings().Bool("showOutline", false) {
		t.Fatal("user setting did not replace the default")
	}
	for _, theme := range defs.Themes() {
		if theme.Name == "c4-midnight" && theme.BorderStyle != "sharp" {
			t.Fatalf("user theme style = %v", theme.BorderStyle)
		}
	}
	view, err := defs.View(values.NewRef("page", "custom", values.Path{}))
	if err != nil || view.ID != "custom-panel" {
		t.Fatalf("user view = %+v, err %v", view, err)
	}
}
