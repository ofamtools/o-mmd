package terminal

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/ochazuke/core"
)

const (
	altDoubleTap  = "alt-double-tap"
	ctrlDoubleTap = "ctrl-double-tap"
)

// modifierTaps tracks one isolated press and the last completed clean tap.
type modifierTaps struct {
	held        rune
	pressed     time.Time
	lastKey     string
	lastPressed time.Time
}

func (t *modifierTaps) translate(msg tea.Msg, now time.Time, window time.Duration) (tea.Msg, bool) {
	switch event := msg.(type) {
	case tea.KeyPressMsg:
		key := event.Key()
		action, mod := modifierTapKey(key.Code)
		if action != "" {
			t.press(key, mod, now)
			return nil, false
		}
		*t = modifierTaps{}
		return msg, !standaloneModifier(key.Code)
	case tea.KeyReleaseMsg:
		key := event.Key()
		action, mod := modifierTapKey(key.Code)
		if action != "" {
			return t.release(key, action, mod, now, window)
		}
	case tea.BlurMsg, tea.MouseClickMsg, tea.PasteMsg:
		*t = modifierTaps{}
	}
	return msg, true
}

func (t *modifierTaps) press(key tea.Key, mod tea.KeyMod, now time.Time) {
	if key.IsRepeat || t.held != 0 || hasOtherModifier(key, mod) {
		*t = modifierTaps{}
		return
	}
	t.held, t.pressed = key.Code, now
}

func (t *modifierTaps) release(key tea.Key, action string, mod tea.KeyMod, now time.Time, window time.Duration) (tea.Msg, bool) {
	if t.held != key.Code || window <= 0 || hasOtherModifier(key, mod) || now.Sub(t.pressed) > window {
		*t = modifierTaps{}
		return nil, false
	}
	if t.lastKey == action && t.pressed.Sub(t.lastPressed) <= window {
		*t = modifierTaps{}
		return core.KeyEvent{Key: action}, true
	}
	*t = modifierTaps{lastKey: action, lastPressed: t.pressed}
	return nil, false
}

func modifierTapKey(code rune) (string, tea.KeyMod) {
	switch code {
	case tea.KeyLeftAlt, tea.KeyRightAlt:
		return altDoubleTap, tea.ModAlt
	case tea.KeyLeftCtrl, tea.KeyRightCtrl:
		return ctrlDoubleTap, tea.ModCtrl
	default:
		return "", 0
	}
}

func hasOtherModifier(key tea.Key, mod tea.KeyMod) bool {
	return key.Mod&^(mod|tea.ModCapsLock|tea.ModNumLock) != 0
}

func standaloneModifier(code rune) bool {
	switch code {
	case tea.KeyLeftShift, tea.KeyRightShift, tea.KeyLeftSuper, tea.KeyRightSuper,
		tea.KeyLeftHyper, tea.KeyRightHyper, tea.KeyLeftMeta, tea.KeyRightMeta,
		tea.KeyIsoLevel3Shift, tea.KeyIsoLevel5Shift:
		return true
	default:
		return false
	}
}
