package workspace

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/expr"
)

type actionStep struct {
	action string
	when   string
	args   map[string]any
}

func newActionStep(action, when string, args map[string]any) actionStep {
	return actionStep{action: action, when: when, args: args}
}

func (s actionStep) capability() string        { return s.action }
func (s actionStep) guard() string             { return s.when }
func (s actionStep) arguments() map[string]any { return s.args }

func verbSteps(defs catalog.Definitions, verb string) ([]actionStep, error) {
	entry, ok := defs.Lookup(rootRef("verb", verb))
	if !ok {
		return nil, fmt.Errorf("unknown catalog record verb:%s", verb)
	}
	raw, ok := property(entry.Properties(), "steps")
	if !ok || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, nil
	}
	steps := make([]actionStep, 0, len(items))
	for _, item := range items {
		row, _ := item.(map[string]any)
		args, _ := row["args"].(map[string]any)
		steps = append(steps, newActionStep(text(row["action"]), text(row["when"]), args))
	}
	return steps, nil
}

func definitionText(defs catalog.Definitions, ref values.Ref, key string) string {
	entry, ok := defs.Lookup(ref)
	if !ok {
		return ""
	}
	val, ok := property(entry.Properties(), key)
	if !ok {
		return ""
	}
	return text(val)
}

type invocation struct {
	event values.Event
	args  map[string]any
	keys  bindingContext
}

func newInvocation(event values.Event, args map[string]any, keys bindingContext) invocation {
	return invocation{event: event, args: args, keys: keys}
}

func (a invocation) bindingContext() bindingContext { return a.keys }

func (a invocation) rawEvent() values.Event  { return a.event }
func (a invocation) scope() values.Ref       { return a.event.Scope() }
func (a invocation) argument(key string) any { return a.args[key] }
func (a invocation) text(key string) string  { return text(a.argument(key)) }
func (a invocation) int(key string) int      { return number(a.argument(key)) }
func (a invocation) bool(key string) bool {
	value, _ := a.argument(key).(bool)
	return value
}
func (a invocation) strings(key string) []string {
	switch items := a.argument(key).(type) {
	case []string:
		return items
	case []any:
		out := make([]string, 0, len(items))
		for _, item := range items {
			out = append(out, text(item))
		}
		return out
	default:
		return nil
	}
}

func (a invocation) argsExcept(keys ...string) []values.Property {
	out := make([]values.Property, 0, len(a.args))
	for _, key := range slices.Sorted(maps.Keys(a.args)) {
		if !slices.Contains(keys, key) {
			out = append(out, values.NewProperty(key, a.args[key], ""))
		}
	}
	return out
}

func (a invocation) native(id string) core.Command {
	args := maps.Clone(a.args)
	delete(args, "command")
	delete(args, "widgetCommand")
	delete(args, "count")
	return core.Command{ID: id, Args: args, Count: a.int("count")}
}

var atoms = map[string]func(*Session, invocation) error{
	"catalog.reload":           (*Session).reloadCatalog,
	"native.run":               (*Session).runNative,
	"location.neighbor":        (*Session).selectNeighbor,
	"location.select":          (*Session).selectLocation,
	"location.enter":           (*Session).enterLevel,
	"location.exit":            (*Session).exitLevel,
	"location.root":            (*Session).rootLevel,
	"location.jump":            (*Session).jumpOutline,
	"viewport.pan":             (*Session).panViewport,
	"viewport.center":          (*Session).centerViewport,
	"viewport.centerSelection": (*Session).centerSelection,
	"location.edge.step":       (*Session).selectEdge,
	"location.endpoint":        (*Session).selectEndpoint,
	"property.reset":           (*Session).resetProperties,
	"widget.form.apply":        (*Session).applyProperties,
	"widget.form.cancel":       (*Session).cancelProperties,
	"connection.begin":         (*Session).beginConnection,
	"connection.complete":      (*Session).completeConnection,
	"connection.cancel":        (*Session).cancelConnection,
	"setting.toggle":           (*Session).toggleSetting,
	"setting.cycle":            (*Session).cycleSetting,
	"setting.set":              (*Session).setSetting,
	"document.history":         (*Session).historyMove,
	"document.save":            (*Session).saveDocument,
	"property.mutate":          (*Session).mutate,
	"property.adjust":          (*Session).adjustProperties,
	"property.cycle":           (*Session).cycleProperty,
	"entity.insert":            (*Session).insertEntity,
	"overlay.open":             (*Session).openOverlay,
	"overlay.close":            (*Session).closeOverlay,
	"overlay.submit":           (*Session).submitOverlay,
	"overlay.pick":             (*Session).pickOverlay,
	"line.move":                (*Session).moveLine,
	"line.open":                (*Session).openLine,
	"line.insert":              (*Session).insertLine,
	"line.delete":              (*Session).deleteLine,
	"line.shift":               (*Session).shiftLine,
	"line.reveal":              (*Session).revealLine,
	"slot.move":                (*Session).moveSlot,
	"slot.cycle":               (*Session).cycleSlot,
	"slot.set":                 (*Session).setSlot,
	"slot.clear":               (*Session).clearSlot,
	"slot.edit":                (*Session).editSlot,
	"slot.commit":              (*Session).commitSlot,
	"slot.leave":               (*Session).leaveSlot,
	"slot.type":                (*Session).typeSlot,
	"widget.handle":            (*Session).handleWidget,
	"widget.text":              (*Session).handleWidgetText,
}

func (s *Session) apply(event values.Event, keys bindingContext) error {
	steps, err := verbSteps(s.definitions, event.Verb())
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		change, err := s.definitions.Invoke(event)
		if err != nil {
			return err
		}
		return s.commit(change)
	}
	env := map[string]any{"facts": s.facts()}
	for _, step := range steps {
		if err := s.runStep(event, env, step, keys); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) runStep(event values.Event, env map[string]any, step actionStep, keys bindingContext) error {
	condition, err := expr.Parse(step.guard())
	if err != nil || !condition.Eval(env) {
		return err
	}
	action, ok := atoms[step.capability()]
	if !ok {
		return fmt.Errorf("unknown workspace capability %q", step.capability())
	}
	stepArgs := step.arguments()
	args := make(map[string]any, len(stepArgs)+len(event.Arguments()))
	maps.Copy(args, stepArgs)
	for _, arg := range event.Arguments() {
		args[arg.Key()] = arg.Value()
	}
	return action(s, newInvocation(event, args, keys))
}

func (s *Session) runNative(a invocation) error {
	s.native = append(s.native, a.native(a.text("command")))
	return nil
}

func property(properties []values.Property, key string) (any, bool) {
	for _, prop := range properties {
		if prop.Key() == key {
			return prop.Value(), true
		}
	}
	return nil, false
}

func text(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func number(value any) int {
	if n, ok := value.(int); ok {
		return n
	}
	n, _ := strconv.Atoi(text(value))
	return n
}
