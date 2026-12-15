package terminal

import (
	"reflect"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
)

func TestModifierTapsRequireTwoCleanPressesAndReleases(t *testing.T) {
	altDown := tea.KeyPressMsg{Code: tea.KeyLeftAlt, Mod: tea.ModAlt}
	altUp := tea.KeyReleaseMsg{Code: tea.KeyLeftAlt}
	rightAltDown := tea.KeyPressMsg{Code: tea.KeyRightAlt, Mod: tea.ModAlt | tea.ModCapsLock}
	rightAltUp := tea.KeyReleaseMsg{Code: tea.KeyRightAlt, Mod: tea.ModCapsLock}
	ctrlDown := tea.KeyPressMsg{Code: tea.KeyRightCtrl, Mod: tea.ModCtrl}
	ctrlUp := tea.KeyReleaseMsg{Code: tea.KeyRightCtrl}
	altH := tea.KeyPressMsg{Code: 'h', Mod: tea.ModAlt}
	ctrlH := tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl}
	plainH := tea.KeyPressMsg{Code: 'h', Text: "h"}
	altRepeat := tea.KeyPressMsg{Code: tea.KeyLeftAlt, Mod: tea.ModAlt, IsRepeat: true}
	shiftDown := tea.KeyPressMsg{Code: tea.KeyLeftShift, Mod: tea.ModShift}
	ctrlWithShift := tea.KeyPressMsg{Code: tea.KeyRightCtrl, Mod: tea.ModCtrl | tea.ModShift}
	for _, tc := range []struct {
		name   string
		events []tea.Msg
		want   []tea.Msg
	}{
		{"Alt across sides", []tea.Msg{altDown, altUp, rightAltDown, rightAltUp}, []tea.Msg{core.KeyEvent{Key: altDoubleTap}}},
		{"Ctrl", []tea.Msg{ctrlDown, ctrlUp, ctrlDown, ctrlUp}, []tea.Msg{core.KeyEvent{Key: ctrlDoubleTap}}},
		{"held Alt", []tea.Msg{altDown, altRepeat, altUp, altDown, altUp}, nil},
		{"ordinary key between taps", []tea.Msg{altDown, altUp, plainH, altDown, altUp}, []tea.Msg{plainH}},
		{"Alt hold chord", []tea.Msg{altDown, altH, altUp, altDown, altUp}, []tea.Msg{altH}},
		{"Ctrl hold chord", []tea.Msg{ctrlDown, ctrlUp, ctrlDown, ctrlH, ctrlUp}, []tea.Msg{ctrlH}},
		{"Ctrl and Shift overlap", []tea.Msg{ctrlDown, ctrlUp, shiftDown, ctrlWithShift, ctrlUp}, nil},
		{"different modifiers", []tea.Msg{altDown, altUp, ctrlDown, ctrlUp}, nil},
		{"separate pairs", []tea.Msg{altDown, altUp, altDown, altUp, ctrlDown, ctrlUp, ctrlDown, ctrlUp}, []tea.Msg{core.KeyEvent{Key: altDoubleTap}, core.KeyEvent{Key: ctrlDoubleTap}}},
		{"press without release", []tea.Msg{altDown, altDown, altUp}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var taps modifierTaps
			var delivered []tea.Msg
			start := time.Unix(0, 0)
			for i, msg := range tc.events {
				event, ok := taps.translate(msg, start.Add(time.Duration(i)*10*time.Millisecond), 350*time.Millisecond)
				if ok {
					delivered = append(delivered, event)
				}
			}
			if !reflect.DeepEqual(delivered, tc.want) {
				t.Fatalf("events = %#v, want %#v", delivered, tc.want)
			}
		})
	}
}

func TestModifierTapsUseTheConfiguredInterval(t *testing.T) {
	start := time.Unix(0, 0)
	events := []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyLeftAlt, Mod: tea.ModAlt},
		tea.KeyReleaseMsg{Code: tea.KeyLeftAlt},
		tea.KeyPressMsg{Code: tea.KeyLeftAlt, Mod: tea.ModAlt},
		tea.KeyReleaseMsg{Code: tea.KeyLeftAlt},
	}
	at := []time.Duration{0, 15, 280, 295}
	for _, window := range []time.Duration{350, 280, 200, 0} {
		var taps modifierTaps
		var emitted bool
		for i, msg := range events {
			_, emitted = taps.translate(msg, start.Add(at[i]*time.Millisecond), window*time.Millisecond)
		}
		if want := window >= 280; emitted != want {
			t.Errorf("interval %d ms emitted %v, want %v", window, emitted, want)
		}
	}
}

func TestShiftedShortcutKeyNames(t *testing.T) {
	for _, tc := range []struct {
		event tea.KeyPressMsg
		name  string
	}{
		{tea.KeyPressMsg{Code: 'h', ShiftedCode: 'H', Mod: tea.ModAlt | tea.ModShift}, "alt+shift+h"},
		{tea.KeyPressMsg{Code: 'h', ShiftedCode: 'H', Mod: tea.ModCtrl | tea.ModShift}, "ctrl+shift+h"},
		{tea.KeyPressMsg{Code: 'H', Mod: tea.ModAlt}, "alt+H"},
		{tea.KeyPressMsg{Code: 'H', Mod: tea.ModCtrl}, "ctrl+H"},
	} {
		event, ok := otea.Translate(tc.event)
		if want := (core.KeyEvent{Key: tc.name}); !ok || event != want {
			t.Errorf("translate %+v: got %#v, want %#v", tc.event, event, want)
		}
	}
}

func TestTransportNegotiatesKittyAndDispatchesThroughTheKeymap(t *testing.T) {
	modes := []core.Mode{{Name: "normal"}, {Name: "nudge"}, {Name: "pan"}}
	bindings := []core.Binding{
		{Mode: "normal", Scope: "canvas", Keys: []string{altDoubleTap}, Command: core.CmdModeSet, Args: map[string]any{"mode": "nudge"}},
		{Mode: "nudge", Scope: "canvas", Keys: []string{ctrlDoubleTap}, Command: core.CmdModeSet, Args: map[string]any{"mode": "pan"}},
		{Mode: "pan", Scope: "canvas", Keys: []string{"ctrl+shift+h"}, Command: core.CmdModeSet, Args: map[string]any{"mode": "normal"}},
	}
	keymap, err := core.NewKeymap(modes, bindings)
	if err != nil {
		t.Fatal(err)
	}
	engine := core.NewEngine(keymap)
	initial := core.NewState(core.Frame{ID: "editor", FocusID: "canvas", Mode: "normal"})
	transport := New(engine, initial, func() ui.ViewNode {
		return ui.ViewNode{ID: "canvas", Kind: ui.KindCard, Scope: "canvas", Focusable: true}
	}, ui.DefaultDarkTheme(), func(state core.State) (core.State, bool) { return state, false })
	transport.ConfigureModifierTaps(func() time.Duration { return 10 * time.Second })
	view := transport.model.View()
	if !view.KeyboardEnhancements.ReportAllKeysAsEscapeCodes || !view.KeyboardEnhancements.ReportEventTypes {
		t.Fatalf("modifier press/release reporting not requested: %+v", view.KeyboardEnhancements)
	}
	script := transport.Script()
	script.Resize(80, 24)
	tap := func(code rune, mod tea.KeyMod) {
		script.send(tea.KeyPressMsg{Code: code, Mod: mod})
		script.send(tea.KeyReleaseMsg{Code: code})
	}
	tap(tea.KeyRightAlt, tea.ModAlt)
	tap(tea.KeyRightAlt, tea.ModAlt)
	if got := transport.model.shell.State.ActiveFrame().Mode; got != "nudge" {
		t.Fatalf("Alt double tap mode = %q, want nudge", got)
	}
	tap(tea.KeyLeftCtrl, tea.ModCtrl)
	tap(tea.KeyLeftCtrl, tea.ModCtrl)
	if got := transport.model.shell.State.ActiveFrame().Mode; got != "pan" {
		t.Fatalf("Ctrl double tap mode = %q, want pan", got)
	}
	script.Keys("ctrl+shift+h")
	if got := transport.model.shell.State.ActiveFrame().Mode; got != "normal" {
		t.Fatalf("Ctrl+Shift+h mode = %q, want normal", got)
	}
}
