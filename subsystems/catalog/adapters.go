package catalog

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

type atomic struct {
	descriptor values.Adapter
	invoke     func(values.Event) (values.Change, error)
}

func newAtomic(descriptor values.Adapter, invoke func(values.Event) (values.Change, error)) atomic {
	return atomic{descriptor: descriptor, invoke: invoke}
}

func (a atomic) adapter() values.Adapter { return a.descriptor }

func (a atomic) run(event values.Event) (values.Change, error) {
	if a.invoke == nil {
		return values.Change{}, fmt.Errorf("capability %q has no owner operation in this catalog", a.descriptor.Key())
	}
	return a.invoke(event)
}

// Adapters is the immutable common registry for actions, editors and delivery.
type Adapters struct {
	entries map[string]atomic
}

func (a Adapters) ByKey(key string) (values.Adapter, bool) {
	entry, ok := a.entries[key]
	return entry.adapter(), ok
}

func (a Adapters) Invoke(event values.Event) (values.Change, error) {
	entry, ok := a.entries[event.Verb()]
	if !ok {
		return values.Change{}, fmt.Errorf("unknown capability %q", event.Verb())
	}
	if err := checkArguments(event.Arguments()); err != nil {
		return values.Change{}, err
	}
	return entry.run(event)
}

func (a Adapters) Register(atom values.Adapter, invoke func(values.Event) (values.Change, error)) (Adapters, error) {
	if strings.TrimSpace(atom.Key()) == "" {
		return a, errors.New("empty capability key")
	}
	if _, exists := a.entries[atom.Key()]; exists {
		return a, fmt.Errorf("duplicate capability %q", atom.Key())
	}
	next := make(map[string]atomic, len(a.entries)+1)
	maps.Copy(next, a.entries)
	next[atom.Key()] = newAtomic(atom, invoke)
	return Adapters{entries: next}, nil
}

func (a Adapters) Keys() []string { return slices.Sorted(maps.Keys(a.entries)) }

func checkArguments(arguments []values.Property) error {
	seen := make(map[string]bool, len(arguments))
	for _, arg := range arguments {
		if strings.TrimSpace(arg.Key()) == "" || seen[arg.Key()] {
			return fmt.Errorf("duplicate or empty argument %q", arg.Key())
		}
		seen[arg.Key()] = true
	}
	return nil
}

func (a Adapters) declared(entry values.Definition) (Adapters, error) {
	key := entry.Ref().ID()
	var ref values.Ref
	if raw, ok := findProperty(entry, "schema"); ok && raw.Value() != nil {
		var schema refData
		if err := decodeValue(entry.Ref(), raw.Value(), &schema); err != nil {
			return a, err
		}
		ref = schema.ref()
	}
	if existing, ok := a.ByKey(key); ok {
		if ref.Kind() != "" && existing.Schema().Kind() != "" && existing.Schema() != ref {
			return a, fmt.Errorf("conflicting schemas for capability %q", key)
		}
		return a, nil
	}
	return a.Register(values.NewAdapter(key, ref), nil)
}
