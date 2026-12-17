package workspace

import (
	"fmt"
	"slices"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/ochazuke/ui"
)

func theme(definitions catalog.Definitions) ui.Theme {
	themes := definitions.Themes()
	key := definitions.Settings().String("theme", "")
	if i := slices.IndexFunc(themes, func(t ui.Theme) bool { return t.Name == key }); i >= 0 {
		return themes[i]
	}
	if len(themes) > 0 {
		return themes[0]
	}
	return ui.DefaultDarkTheme()
}

func (s *Session) reloadCatalog(invocation) error {
	definitions, err := s.catalog.Load()
	if err != nil {
		return fmt.Errorf("reload config: %w", err)
	}
	candidate := *s
	candidate.definitions = definitions
	if err := candidate.applyLaunchSettings(); err != nil {
		return fmt.Errorf("reload launch settings: %w", err)
	}
	keymap, err := compile(candidate)
	if err != nil {
		return err
	}
	if err := s.page.structuredSource().configure(definitions); err != nil {
		return fmt.Errorf("reload line types: %w", err)
	}
	s.definitions = candidate.definitions
	s.reloadKeymap = keymap
	s.page = s.page.withStatus("Reloaded config", "accent")
	return nil
}

func (s *Session) toggleSetting(a invocation) error {
	key := a.text("key")
	on := !s.definitions.Settings().Bool(key, false)
	if err := s.configure(map[string]any{key: on}); err != nil {
		return err
	}
	s.page = s.page.withStatus(fmt.Sprintf("%s %s", key, map[bool]string{true: "ON", false: "OFF"}[on]), "accent")
	return nil
}

func (s *Session) cycleSetting(a invocation) error {
	key := a.text("key")
	next := nextChoice(s.definitions.Settings().String(key, ""), s.choices(a))
	if next == "" {
		return nil
	}
	return s.configure(map[string]any{key: next})
}

func (s *Session) setSetting(a invocation) error {
	key := a.text("key")
	return s.configure(map[string]any{key: a.argument(key)})
}

func (s Session) choices(a invocation) []string {
	if explicit := a.strings("choices"); len(explicit) > 0 {
		return explicit
	}
	return definitionIDs(s.definitions, a.text("choicesKind"))
}

func definitionIDs(defs catalog.Definitions, kind string) []string {
	definitions := defs.ByKind(kind)
	options := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		options = append(options, definition.Ref().ID())
	}
	return options
}

func nextChoice(current string, choices []string) string {
	if len(choices) == 0 {
		return ""
	}
	return choices[(slices.Index(choices, current)+1)%len(choices)]
}
