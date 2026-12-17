package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"ofam.dev/o-mmd/ext/terminal"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	"ofam.dev/ochazuke/ui"
)

var errUnconfigured = errors.New("workspace is not configured")

// ErrInvalidDocument means a diagnostic projection was written with exit code 1.
var ErrInvalidDocument = errors.New("invalid diagram")

type engine struct {
	origin    values.Location
	mu        sync.Mutex
	transport *terminal.Transport
	session   Session
	keymap    *core.Engine
	pageFocus string
}

func newEngine(origin values.Location) *engine { return &engine{origin: origin} }

func (e *engine) open(ctx context.Context, session Session) error {
	if e == nil {
		return errUnconfigured
	}
	launch := session.Launch()
	if command := launch.Command(); command.Verb() != "" {
		return e.project(ctx, session, command)
	}
	transport, err := e.prepare(session)
	if err != nil {
		return err
	}
	defer e.release()
	if launch.Smoke() {
		return transport.RunScript(ctx, func(script *terminal.Script) error {
			return e.smoke(script, launch)
		})
	}
	return transport.Run(ctx, launch.Input(), launch.Output())
}

func (e *engine) release() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.transport = nil
}

func (e *engine) project(ctx context.Context, session Session, command values.Event) error {
	output, err := projectCommand(ctx, session.sourceBuffer(), command, session.configuration())
	if err != nil {
		return err
	}
	writer := session.Launch().CommandWriter()
	if writer == nil {
		return fmt.Errorf("missing command output writer")
	}
	code, err := output.write(writer)
	if err == nil && code == 1 {
		return ErrInvalidDocument
	}
	return err
}

func (e *engine) prepare(session Session) (*terminal.Transport, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.transport != nil {
		return nil, fmt.Errorf("workspace is already open")
	}
	started, err := session.start(e.origin)
	if err != nil {
		return nil, err
	}
	keymap, err := compile(started)
	if err != nil {
		return nil, err
	}
	e.session, e.keymap = started, core.NewEngine(keymap)
	e.bind(keymap)
	state := core.NewState(core.Frame{ID: "editor", FocusID: "canvas", Mode: "normal"})
	e.pageFocus = state.ActiveFrame().FocusID
	e.transport = terminal.New(e.keymap, state, e.view, e.session.activeTheme(), e.settle)
	e.transport.Configure(e.facts, e.pass, e.theme, e.trail)
	e.transport.ConfigureModifierTaps(func() time.Duration {
		return time.Duration(e.session.configuration().Settings().Int("input.doubleTapMs", 350)) * time.Millisecond
	})
	return e.transport, nil
}

func compile(session Session) (*core.Keymap, error) {
	defs := session.configuration()
	bindings := slices.Concat(defs.Bindings(), defs.DefaultAliases())
	keymap, err := core.NewKeymap(defs.Modes(), bindings, defs.Commands()...)
	if err != nil {
		return nil, fmt.Errorf("compile keymap: %w", err)
	}
	return keymap, nil
}

func (e *engine) bind(keymap *core.Keymap) {
	handle := func(state core.State, command core.Command) core.StepResult {
		return e.transition(state, fromCommand(command), keymap)
	}
	for _, command := range e.session.configuration().Commands() {
		steps, _ := verbSteps(e.session.configuration(), command.ID)
		if len(steps) > 0 || !nativeBuiltin(command.ID) {
			e.keymap.Handle(command.ID, handle)
		}
	}
}

func nativeBuiltin(command string) bool {
	for _, spec := range core.BuiltinSpecs() {
		if spec.ID == command {
			return true
		}
	}
	return false
}

func (e *engine) transition(state core.State, event values.Event, activeKeymap *core.Keymap) core.StepResult {
	frame := state.ActiveFrame()
	query := core.KeyQuery{Mode: e.keymap.Mode(state), Input: state.Input}
	if len(state.Modals) > 0 {
		query.Modal = frame.ID
	}
	keys := newBindingContext(activeKeymap, frame.FocusID, query)
	next, err := e.session.transition(event, keys)
	keymap := next.takeReloadKeymap()
	e.session = next
	if keymap != nil {
		e.keymap = core.NewEngine(keymap)
		e.bind(keymap)
		terminal.ReplaceEngine(e.transport, e.keymap, e.theme(), e.trail())
	}
	result := core.Next(state)
	for _, command := range next.pendingNative() {
		step := e.step(result.State, command)
		result.State = step.State
		result.Effects = append(result.Effects, step.Effects...)
		if command.ID == core.CmdModalClose {
			result.State = e.uncover(result.State)
		}
	}
	if err != nil {
		result.Effects = append(result.Effects, core.CustomEffect{Kind: "workspace.error", Data: err})
	}
	return result
}

// uncover returns to the page under a closed overlay before the next frame, so
// a command chosen in that overlay runs with the page's own focus and mode.
func (e *engine) uncover(state core.State) core.State {
	if len(state.Modals) == 0 {
		state.Layout.Trap = layout.FocusTrap{}
		e.session = e.session.refocus(newFocus(pane(state.ActiveFrame().FocusID), e.keymap.Mode(state)))
	}
	return state
}

func (e *engine) step(state core.State, command core.Command) core.StepResult {
	chain := ui.ContextChain(e.view(), state.ActiveFrame().FocusID, e.facts())
	return e.keymap.Step(state, chain, core.CommandEvent{Command: command})
}

func (e *engine) settle(state core.State) (core.State, bool) {
	frame := state.ActiveFrame()
	definitions := e.session.configuration()
	mode, _ := definitions.Lookup(rootRef("mode", frame.Mode))
	followsFocus, _ := property(mode.Properties(), "followsFocus")
	resetOnBlur, _ := property(mode.Properties(), "resetOnBlur")
	paneChanged := frame.FocusID != e.pageFocus
	// Overlay focus belongs to its own frame and does not blur the page pane.
	if len(state.Modals) == 0 {
		e.pageFocus = frame.FocusID
	}
	if len(state.Modals) == 0 && (followsFocus == true || resetOnBlur == true && paneChanged) {
		ref := rootRef("page", frame.FocusID)
		focusMode := cmp.Or(e.session.paneMode(ref), definitionText(definitions, ref, "focusMode"))
		if editMode := definitionText(definitions, ref, "editMode"); editMode != "" && e.session.propertiesEditing() {
			focusMode = editMode
		}
		if focusMode != "" && focusMode != frame.Mode {
			state = e.step(state, core.Command{ID: core.CmdModeSet, Args: map[string]any{"mode": focusMode}}).State
			frame = state.ActiveFrame()
		}
	}
	focus := newFocus(pane(frame.FocusID), e.keymap.Mode(state))
	size := values.Size{Width: state.Width, Height: state.Height}
	next, changed := e.session.settle(focus, measured(state.Layout, size), size)
	e.session = next
	return state, changed
}

func measured(solved layout.Solved, size values.Size) values.Geometry {
	bounds := make(map[values.Ref]values.Rect, len(solved.InnerRects)+1)
	for id, rect := range solved.InnerRects {
		bounds[pane(id)] = values.NewRect(values.Point{X: rect.X, Y: rect.Y}, values.Size{Width: rect.W, Height: rect.H})
	}
	bounds[pane("root")] = values.NewRect(values.Point{}, size)
	return values.NewGeometry(bounds, nil)
}

func (e *engine) view() ui.ViewNode      { return presentation.View(e.session.Snapshot()) }
func (e *engine) facts() map[string]any  { return presentation.NewPage(e.session.Snapshot()).Facts() }
func (e *engine) theme() ui.Theme        { return e.session.activeTheme() }
func (e *engine) trail() ui.TrailOptions { return e.session.Snapshot().TrailOptions() }

func (e *engine) pass(effect core.PassToWidgetEffect) core.Command {
	return e.session.passCommand(effect)
}

func (e *engine) dispatch(event values.Event) error {
	if e == nil {
		return errUnconfigured
	}
	e.mu.Lock()
	transport := e.transport
	e.mu.Unlock()
	if transport == nil {
		return fmt.Errorf("workspace is not open")
	}
	return transport.Dispatch(toCommand(event))
}

func (e *engine) close() error {
	if e == nil {
		return errUnconfigured
	}
	e.mu.Lock()
	transport := e.transport
	e.mu.Unlock()
	if transport == nil {
		return nil
	}
	return transport.Close()
}

func toCommand(event values.Event) core.Command {
	args := make(map[string]any)
	for _, property := range event.Arguments() {
		args[property.Key()] = property.Value()
	}
	args["workspace.event"] = event
	return core.Command{ID: event.Verb(), Args: args, Source: "workspace"}
}

func fromCommand(command core.Command) values.Event {
	if event, ok := command.Args["workspace.event"].(values.Event); ok {
		return event
	}
	args := make([]values.Property, 0, len(command.Args)+1)
	for key, value := range command.Args {
		args = append(args, values.NewProperty(key, value, ""))
	}
	if command.Count > 0 {
		args = append(args, values.NewProperty("count", command.Count, ""))
	}
	return values.NewEvent(command.ID, values.Ref{}, args)
}
