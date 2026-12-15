// Package terminal adapts the Ochazuke shell to live and scripted input.
package terminal

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
)

const refresh = "terminal.refresh"

// Transport owns one native event loop and exposes no runtime state.
type Transport struct {
	model   *model
	program *tea.Program
	mu      sync.Mutex
	running bool
	done    chan struct{}
}

type model struct {
	shell           *otea.Shell
	settle          func(core.State) (core.State, bool)
	lastEffects     []core.Effect
	modifierTaps    modifierTaps
	doubleTapWindow func() time.Duration
}

func newModel(shell *otea.Shell, settle func(core.State) (core.State, bool)) *model {
	return &model{shell: shell, settle: settle}
}

func New(engine *core.Engine, initial core.State, view func() ui.ViewNode, theme ui.Theme, settle func(core.State) (core.State, bool)) *Transport {
	bindRefresh(engine)
	shell := otea.New(engine, initial, func(core.State) ui.ViewNode { return view() }, theme)
	return &Transport{model: newModel(shell, settle)}
}

func bindRefresh(engine *core.Engine) {
	engine.Handle(refresh, func(s core.State, _ core.Command) core.StepResult {
		return core.Next(s, core.CustomEffect{Kind: refresh})
	})
}

// ReplaceEngine runs inside a terminal event and keeps the active shell state.
func ReplaceEngine(t *Transport, engine *core.Engine, theme ui.Theme, trail ui.TrailOptions) {
	t.replaceEngine(engine, theme, trail)
}

func (t *Transport) replaceEngine(engine *core.Engine, theme ui.Theme, trail ui.TrailOptions) {
	t.model.replaceEngine(engine, theme, trail)
}

func (m *model) replaceEngine(engine *core.Engine, theme ui.Theme, trail ui.TrailOptions) {
	bindRefresh(engine)
	m.shell.Engine = engine
	m.shell.Theme = theme
	m.shell.Renderer.Trail = trail
}

func (t *Transport) Configure(facts func() map[string]any, passthrough func(core.PassToWidgetEffect) core.Command, theme func() ui.Theme, trail func() ui.TrailOptions) {
	t.model.configure(facts, passthrough, theme, trail)
}

// ConfigureModifierTaps supplies the current double-tap interval before Run.
func (t *Transport) ConfigureModifierTaps(window func() time.Duration) {
	t.model.configureModifierTaps(window)
}

func (m *model) configureModifierTaps(window func() time.Duration) {
	m.doubleTapWindow = window
}

func (m *model) configure(facts func() map[string]any, pass func(core.PassToWidgetEffect) core.Command, theme func() ui.Theme, trail func() ui.TrailOptions) {
	m.shell.AppFacts = func(core.State) map[string]any { return facts() }
	m.shell.OnPassThrough = func(effect core.PassToWidgetEffect) tea.Cmd {
		cmd := pass(effect)
		if cmd.ID == "" {
			return nil
		}
		return func() tea.Msg { return core.CommandEvent{Command: cmd} }
	}
	m.shell.Renderer.Trail = trail()
	m.shell.OnCustom = func(effect core.CustomEffect) tea.Cmd {
		if effect.Kind == refresh {
			m.shell.Theme = theme()
			m.shell.Renderer.Trail = trail()
		}
		return nil
	}
}

func (t *Transport) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	program := tea.NewProgram(t.model, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out))
	t.mu.Lock()
	if t.program != nil {
		t.mu.Unlock()
		return errors.New("terminal is already open")
	}
	t.program, t.running, t.done = program, true, make(chan struct{})
	t.mu.Unlock()

	_, err := program.Run()
	t.mu.Lock()
	t.running = false
	close(t.done)
	t.mu.Unlock()
	return err
}

func (t *Transport) Close() error {
	t.mu.Lock()
	program, running := t.program, t.running
	t.mu.Unlock()
	if running {
		program.Quit()
	}
	return nil
}

type posted struct {
	command core.Command
	done    chan error
}

func newPosted(command core.Command, done chan error) posted {
	return posted{command: command, done: done}
}

func (p posted) payload() core.Command { return p.command }
func (p posted) finish(err error)      { p.done <- err }

func (t *Transport) Dispatch(command core.Command) error {
	t.mu.Lock()
	program, running, done := t.program, t.running, t.done
	t.mu.Unlock()
	if !running {
		return errors.New("terminal is not running")
	}
	ack := make(chan error, 1)
	program.Send(newPosted(command, ack))
	select {
	case err := <-ack:
		return err
	case <-done:
		return errors.New("terminal closed before dispatch")
	}
}

func (m *model) Init() tea.Cmd { return m.shell.Init() }

func (m *model) View() tea.View {
	view := m.shell.View()
	view.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	view.KeyboardEnhancements.ReportEventTypes = true
	return view
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.doubleTapWindow != nil {
		var deliver bool
		msg, deliver = m.modifierTaps.translate(msg, time.Now(), m.doubleTapWindow())
		if !deliver {
			return m, nil
		}
	}
	event, isPosted := msg.(posted)
	if isPosted {
		msg = core.CommandEvent{Command: event.payload()}
	}
	_, cmd := m.shell.Update(msg)
	m.lastEffects = m.shell.LastEffects
	for range 3 {
		next, changed := m.settle(m.shell.State)
		m.shell.State = next
		if !changed {
			break
		}
		m.shell.Update(core.CommandEvent{Command: core.Command{ID: refresh}})
	}
	if isPosted {
		event.finish(m.dispatchError())
	}
	return m, cmd
}

func (m *model) dispatchError() error {
	for _, effect := range m.lastEffects {
		if custom, ok := effect.(core.CustomEffect); ok && custom.Kind == "workspace.error" {
			if err, ok := custom.Data.(error); ok {
				return err
			}
		}
	}
	return nil
}
