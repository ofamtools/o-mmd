package terminal

import (
	"context"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/ochazuke/core"
)

// Script sends the same messages as a live terminal, with no device or timer.
type Script struct {
	model *model
	quit  bool
}

func newScript(model *model) *Script { return &Script{model: model} }

func (t *Transport) Script() *Script { return newScript(t.model) }

func (s *Script) Resize(w, h int)          { s.send(tea.WindowSizeMsg{Width: w, Height: h}) }
func (s *Script) Command(cmd core.Command) { s.send(core.CommandEvent{Command: cmd}) }
func (s *Script) Frame() string            { return s.model.View().Content }
func (s *Script) Quit() bool               { return s.quit }

func (s *Script) Keys(keys ...string) {
	for _, key := range keys {
		s.key(key)
	}
}

func (s *Script) key(key string) {
	if native, ok := namedKeys[key]; ok {
		s.send(native)
		return
	}
	if r, mod, ok := modifiedRune(key); ok {
		s.send(tea.KeyPressMsg{Code: r, Mod: mod})
		return
	}
	for _, r := range key {
		s.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

var namedKeys = map[string]tea.KeyPressMsg{
	"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"backspace": {Code: tea.KeyBackspace}, "space": {Code: tea.KeySpace, Text: " "},
	"left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
}

var modifiers = map[string]tea.KeyMod{"ctrl": tea.ModCtrl, "alt": tea.ModAlt, "shift": tea.ModShift}

func modifiedRune(key string) (rune, tea.KeyMod, bool) {
	var mods tea.KeyMod
	for prefix, rest, ok := strings.Cut(key, "+"); ok; prefix, rest, ok = strings.Cut(key, "+") {
		mod, known := modifiers[prefix]
		if !known {
			return 0, 0, false
		}
		mods |= mod
		if r, size := utf8.DecodeRuneInString(rest); size > 0 && size == len(rest) {
			return r, mods, true
		}
		key = rest
	}
	return 0, 0, false
}

func (s *Script) send(msg tea.Msg) {
	_, cmd := s.model.Update(msg)
	if cmd == nil {
		return
	}
	for _, effect := range s.model.effects() {
		switch effect.(type) {
		case core.QuitEffect:
			s.quit = true
		case core.PassToWidgetEffect, core.EmitEffect, core.CustomEffect:
			s.pump(cmd())
			return
		}
	}
}

func (m *model) effects() []core.Effect { return m.lastEffects }

func (s *Script) pump(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, command := range msg {
			s.pump(command())
		}
	case tea.QuitMsg:
		s.quit = true
	default:
		s.send(msg)
	}
}

// RunScript runs a deterministic input sequence through the native shell.
func (t *Transport) RunScript(ctx context.Context, run func(*Script) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return run(t.Script())
}
