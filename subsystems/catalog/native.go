package catalog

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

type nativeConfig struct {
	modes    []core.Mode
	bindings []core.Binding
	commands []core.CommandSpec
	settings []byte
	themes   []ui.Theme
	views    map[values.Ref][]byte
	cli      []cliCommand
}

func (d Definitions) prepareNative() (Definitions, error) {
	var native nativeConfig
	for _, step := range []func(Definitions) error{
		native.prepareKeys, native.prepareSettings, native.prepareThemes, native.prepareViews, native.prepareCLI,
	} {
		if err := step(d); err != nil {
			return Definitions{}, err
		}
	}
	d.native = native
	return d, nil
}

func (n *nativeConfig) prepareKeys(d Definitions) error {
	if err := d.DecodeKind("mode", &n.modes); err != nil {
		return err
	}
	if err := d.DecodeKind("verb", &n.commands); err != nil {
		return err
	}
	raw, err := marshalEntries(d.priorityOrder("binding"))
	if err != nil {
		return err
	}
	n.bindings, err = config.LoadBindings(raw)
	if err != nil {
		return err
	}
	return n.checkKeys(d)
}

func (n nativeConfig) checkKeys(d Definitions) error {
	policy, ok := d.Lookup(rootRef("binding-policy", "workspace"))
	if !ok {
		return fmt.Errorf("unknown catalog record binding-policy:workspace")
	}
	var isolated []string
	if raw, ok := findProperty(policy, "isolatedModes"); ok {
		if err := decodeValue(policy.Ref(), raw.Value(), &isolated); err != nil {
			return err
		}
	}
	var reserved map[string]string
	if raw, ok := findProperty(policy, "reserved"); ok {
		if err := decodeValue(policy.Ref(), raw.Value(), &reserved); err != nil {
			return err
		}
	}
	if err := checkModes(n.modes, isolated); err != nil {
		return err
	}
	for index, binding := range n.bindings {
		if err := checkReserved(binding, reserved); err != nil {
			return fmt.Errorf("binding %d: %w", index, err)
		}
	}
	for _, diagnostic := range config.CheckBindings(n.modes, n.bindings, n.commands...) {
		if diagnostic.Severity == config.SevError {
			return fmt.Errorf("binding %d: %s", diagnostic.Index, diagnostic.Message)
		}
	}
	_, err := core.NewKeymap(n.modes, n.bindings, n.commands...)
	return err
}

func checkModes(modes []core.Mode, isolated []string) error {
	names := make(map[string]string, len(modes))
	for _, mode := range modes {
		if _, found := names[mode.Name]; mode.Name == "" || found {
			return fmt.Errorf("empty or duplicate mode name %q", mode.Name)
		}
		if slices.Contains(isolated, mode.Name) && mode.Base != "" {
			return fmt.Errorf("isolated mode %q inherits %q", mode.Name, mode.Base)
		}
		names[mode.Name] = mode.Base
	}
	for _, mode := range modes {
		if err := checkModeChain(mode.Name, names); err != nil {
			return err
		}
	}
	return nil
}

func checkModeChain(start string, bases map[string]string) error {
	seen := make(map[string]bool)
	for name := start; name != ""; name = bases[name] {
		if _, ok := bases[name]; !ok {
			return fmt.Errorf("mode %q inherits unknown mode %q", start, name)
		}
		if seen[name] {
			return fmt.Errorf("mode %q has cyclic inheritance", start)
		}
		seen[name] = true
	}
	return nil
}

func checkReserved(binding core.Binding, reserved map[string]string) error {
	for _, key := range binding.Keys {
		command, tracked := reserved[key]
		if tracked && (len(binding.Keys) != 1 || binding.Command != command) {
			return fmt.Errorf("%q is reserved for %s", key, command)
		}
	}
	return nil
}

func (n *nativeConfig) prepareSettings(d Definitions) error {
	flattened := make(map[string]any)
	for _, entry := range d.ByKind("setting") {
		flattened[entry.Ref().ID()] = propertyMap(entry)["value"]
	}
	data, err := json.Marshal(flattened)
	if err != nil {
		return err
	}
	n.settings = data
	_, err = config.LoadSettings(data, nil)
	return err
}

func (n *nativeConfig) prepareThemes(d Definitions) error {
	for _, entry := range d.ByKind("theme") {
		properties := propertyMap(entry)
		base := ui.DefaultDarkTheme()
		if dark, ok := properties["dark"].(bool); ok && !dark {
			base = ui.DefaultLightTheme()
		}
		raw, err := json.Marshal(properties)
		if err != nil {
			return err
		}
		theme, err := config.LoadTheme(raw, base)
		if err != nil {
			return err
		}
		n.themes = append(n.themes, theme)
	}
	return nil
}

func (d Definitions) Bindings() []core.Binding { return d.native.bindingsCopy() }

func (d Definitions) DefaultAliases() []core.Binding { return config.DefaultAliases() }

func (n nativeConfig) bindingsCopy() []core.Binding {
	out := slices.Clone(n.bindings)
	for i := range out {
		out[i].Keys = slices.Clone(out[i].Keys)
		if out[i].Args != nil {
			out[i].Args, _ = values.NewProperty("args", out[i].Args, "json").Value().(map[string]any)
		}
		if out[i].Layer != nil {
			layer := *out[i].Layer
			layer.Modes = slices.Clone(layer.Modes)
			layer.ExcludeTags = slices.Clone(layer.ExcludeTags)
			out[i].Layer = &layer
		}
	}
	return out
}

func (d Definitions) Modes() []core.Mode { return d.native.modesCopy() }

func (n nativeConfig) modesCopy() []core.Mode { return slices.Clone(n.modes) }

func (d Definitions) Settings() *config.Settings { return d.native.settingsCopy() }

func (n nativeConfig) settingsCopy() *config.Settings {
	raw := n.settings
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	settings, _ := config.LoadSettings(raw, nil)
	return settings
}

func (d Definitions) Themes() []ui.Theme { return d.native.themesCopy() }

func (n nativeConfig) themesCopy() []ui.Theme {
	themes := slices.Clone(n.themes)
	for i := range themes {
		themes[i].Roles = maps.Clone(themes[i].Roles)
		themes[i].Tones = maps.Clone(themes[i].Tones)
	}
	return themes
}

func (d Definitions) Commands() []core.CommandSpec {
	// The native specs contain nested argument metadata. Decode a detached
	// projection of their already-validated definition rows.
	var commands []core.CommandSpec
	_ = d.DecodeKind("verb", &commands)
	return commands
}

func (d Definitions) Trail() ui.TrailOptions {
	return ui.TrailOptions{Placement: d.Settings().String("trail.placement", ui.TrailHeader)}
}
