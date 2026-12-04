// Package app implements the declarative Ochazuke TUI editor and viewer for o-mmd.
package app

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/tree"
)

//go:embed config/*.json
var configFS embed.FS

// Settings holds every declarative visual and layout opt-out toggle.
type Settings struct {
	SplitView         bool    `json:"splitView"`
	SplitRatio        float64 `json:"splitRatio"`
	ShowOutline       bool    `json:"showOutline"`
	OutlineRatio      float64 `json:"outlineRatio"`
	ShowBoundaryPorts bool    `json:"showBoundaryPorts"`
	ShowZoomBadges    bool    `json:"showZoomBadges"`
	Direction         string  `json:"direction"`
	Density           string  `json:"density"`
	Theme             string  `json:"theme"`
}

// DefaultSettings returns the fallback defaults before config/settings.json overlays them.
func DefaultSettings() Settings {
	return Settings{
		SplitView:         false,
		SplitRatio:        0.58,
		ShowOutline:       false,
		OutlineRatio:      0.24,
		ShowBoundaryPorts: true,
		ShowZoomBadges:    true,
		Direction:         "TD",
		Density:           ui.DensityBalanced,
		Theme:             "c4-midnight",
	}
}

// ConfigBundle holds all loaded declarative configuration for o-mmd.
type ConfigBundle struct {
	Modes    []core.Mode
	Bindings []core.Binding
	Themes   []ui.Theme
	Settings Settings
}

// LoadConfig reads and validates the embedded modes, bindings, themes, and settings.
func LoadConfig() (ConfigBundle, error) {
	modesBytes, err := configFS.ReadFile("config/modes.json")
	if err != nil {
		return ConfigBundle{}, fmt.Errorf("read modes.json: %w", err)
	}
	var modes []core.Mode
	if err := json.Unmarshal(config.StripJSONC(modesBytes), &modes); err != nil {
		return ConfigBundle{}, fmt.Errorf("parse modes.json: %w", err)
	}

	bindingsBytes, err := configFS.ReadFile("config/bindings.json")
	if err != nil {
		return ConfigBundle{}, fmt.Errorf("read bindings.json: %w", err)
	}
	bindings, err := config.LoadBindings(bindingsBytes)
	if err != nil {
		return ConfigBundle{}, fmt.Errorf("load bindings.json: %w", err)
	}

	themes, err := loadThemes()
	if err != nil {
		return ConfigBundle{}, err
	}

	settings, err := loadSettings()
	if err != nil {
		return ConfigBundle{}, err
	}

	return ConfigBundle{
		Modes:    modes,
		Bindings: bindings,
		Themes:   themes,
		Settings: settings,
	}, nil
}

func loadThemes() ([]ui.Theme, error) {
	raw, err := configFS.ReadFile("config/themes.json")
	if err != nil {
		return nil, fmt.Errorf("read themes.json: %w", err)
	}
	var rawEntries []json.RawMessage
	if err := json.Unmarshal(config.StripJSONC(raw), &rawEntries); err != nil {
		return nil, fmt.Errorf("parse themes.json: %w", err)
	}

	var themes []ui.Theme
	seen := make(map[string]bool)
	for i, entry := range rawEntries {
		var meta struct {
			Dark *bool `json:"dark"`
		}
		_ = json.Unmarshal(entry, &meta)
		base := ui.DefaultDarkTheme()
		if meta.Dark != nil && !*meta.Dark {
			base = ui.DefaultLightTheme()
		}
		th, err := config.LoadTheme(entry, base)
		if err != nil {
			return nil, fmt.Errorf("load themes.json[%d]: %w", i, err)
		}
		if !seen[th.Name] {
			seen[th.Name] = true
			themes = append(themes, th)
		}
	}

	for _, preset := range ui.ThemePresets() {
		if !seen[preset.Name] {
			seen[preset.Name] = true
			themes = append(themes, preset)
		}
	}
	return themes, nil
}

func loadSettings() (Settings, error) {
	raw, err := configFS.ReadFile("config/settings.json")
	if err != nil {
		return Settings{}, fmt.Errorf("read settings.json: %w", err)
	}
	def := DefaultSettings()
	loaded, err := config.LoadSettings(raw, map[string]any{
		"splitView":         def.SplitView,
		"splitRatio":        def.SplitRatio,
		"showOutline":       def.ShowOutline,
		"outlineRatio":      def.OutlineRatio,
		"showBoundaryPorts": def.ShowBoundaryPorts,
		"showZoomBadges":    def.ShowZoomBadges,
		"direction":         def.Direction,
		"density":           def.Density,
		"theme":             def.Theme,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("load settings.json: %w", err)
	}
	return Settings{
		SplitView:         loaded.Bool("splitView", def.SplitView),
		SplitRatio:        clampRatio(loaded.Float("splitRatio", def.SplitRatio), 0.25, 0.80, def.SplitRatio),
		ShowOutline:       loaded.Bool("showOutline", def.ShowOutline),
		OutlineRatio:      clampRatio(loaded.Float("outlineRatio", def.OutlineRatio), 0.15, 0.45, def.OutlineRatio),
		ShowBoundaryPorts: loaded.Bool("showBoundaryPorts", def.ShowBoundaryPorts),
		ShowZoomBadges:    loaded.Bool("showZoomBadges", def.ShowZoomBadges),
		Direction:         loaded.String("direction", def.Direction),
		Density:           loaded.String("density", def.Density),
		Theme:             loaded.String("theme", def.Theme),
	}, nil
}

func clampRatio(v, lo, hi, fallback float64) float64 {
	if v <= 0 {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ThemeByName finds a theme by name from themes, returning index 0 when absent.
func ThemeByName(themes []ui.Theme, name string) (ui.Theme, int) {
	if len(themes) == 0 {
		return ui.DefaultDarkTheme(), 0
	}
	if i := slices.IndexFunc(themes, func(t ui.Theme) bool { return t.Name == name }); i >= 0 {
		return themes[i], i
	}
	return themes[0], 0
}

// CommandSpecs returns the full declarative command catalog for o-mmd so
// config.CheckBindings and the command palette know every verb.
func CommandSpecs() []core.CommandSpec {
	specs := []core.CommandSpec{
		{ID: "help.toggle", Description: "Toggle contextual help overlay"},
		{ID: "focus.cycle", Description: "Cycle focus to the next workspace pane"},
		{ID: "focus.cycle.prev", Description: "Cycle focus to the previous workspace pane"},
		{ID: "focus.canvas", Description: "Return focus to the visual diagram canvas"},
		{ID: "mode.raw", Description: "Switch to Raw Source Vim editor mode"},
		{ID: "mode.visual", Description: "Return to Visual Canvas mode"},
		{ID: "view.split.toggle", Description: "Toggle side-by-side Visual and Raw Split View"},
		{ID: "view.outline.toggle", Description: "Toggle C4 Architecture Outline tree"},
		{ID: "view.ports.toggle", Description: "Toggle C4 boundary port stubs"},
		{ID: "view.badges.toggle", Description: "Toggle C4 child-count zoom badges"},
		{ID: "diagram.direction.cycle", Description: "Cycle diagram flow direction (TD/LR/BT/RL)"},
		{ID: "view.theme.cycle", Description: "Cycle theme preset"},
		{ID: "history.undo", Description: "Undo the last diagram change"},
		{ID: "history.redo", Description: "Redo the previously undone change"},
		{ID: "file.save", Description: "Save diagram to disk"},
		{ID: "export.open", Description: "Open export overlay (level, flatten, markdown, svg, png, html)"},
		{ID: "palette.open", Description: "Open command palette"},

		// Canvas spatial navigation & manual layout nudge
		{
			ID:          "canvas.nav",
			Description: "Move selection spatially across diagram nodes",
			Params:      []core.ParamSpec{{Name: "dir", Type: core.ParamString, Required: true, Enum: []string{"left", "right", "up", "down"}}},
		},
		{
			ID:          "canvas.pan",
			Description: "Pan the visual canvas viewport",
			Params:      []core.ParamSpec{{Name: "dx", Type: core.ParamInt}, {Name: "dy", Type: core.ParamInt}},
		},
		{ID: "canvas.center", Description: "Center viewport on the active diagram"},
		{
			ID:          "node.nudge",
			Description: "Nudge selected node manual layout offset",
			Params:      []core.ParamSpec{{Name: "dx", Type: core.ParamInt}, {Name: "dy", Type: core.ParamInt}},
		},

		// C4 hierarchical zoom
		{ID: "zoom.in", Description: "Zoom into the selected node (creates inner graph if leaf)"},
		{ID: "zoom.out", Description: "Zoom out to the parent C4 level"},
		{ID: "zoom.root", Description: "Jump back to the Root C4 level"},
		{ID: "node.promote", Description: "Promote selected node up to parent C4 level"},

		// Visual editing verbs
		{ID: "node.add", Description: "Add a new node to the active level"},
		{ID: "node.add.linked", Description: "Add a new node connected from the selected node"},
		{ID: "edge.connect.start", Description: "Enter connect mode to link selected node to a target"},
		{ID: "edge.connect.commit", Description: "Connect source node to the selected target node"},
		{ID: "edge.connect.cancel", Description: "Cancel connect mode"},
		{ID: "edge.kind.cycle", Description: "Cycle edge style on outgoing edge of selected node"},
		{ID: "node.edit.label", Description: "Edit label of the selected node"},
		{ID: "node.edit.props", Description: "Open universal Property Inspector for the selected node"},
		{ID: "node.shape.cycle", Description: "Cycle node shape preset"},
		{ID: "node.class.cycle", Description: "Cycle C4 semantic style class (app, biz, dat)"},
		{ID: "node.delete", Description: "Delete the selected node"},

		// Outline navigation
		{ID: "outline.jump", Description: "Jump canvas to the focused outline level and node"},

		// Passthrough & modal commands
		{ID: "raw.key", Description: "Forward key to Raw Source Vim editor"},
		{ID: "modal.key", Description: "Forward key to active modal widget"},
		{ID: "modal.submit", Description: "Submit active modal form or action"},
		{ID: "modal.escape", Description: "Stop editing field or close active modal"},
		{ID: "modal.enter", Description: "Edit field, toggle option, or confirm active modal"},
		{ID: form.CmdToggle, Description: "Toggle bool or cycle enum field in active form"},
		{ID: form.CmdCycle, Description: "Cycle enum field in active form"},
	}
	specs = append(specs, tree.Specs()...)
	return specs
}
