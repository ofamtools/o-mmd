package catalog

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"slices"
	"sync"
	syncatomic "sync/atomic"

	"ofam.dev/o-mmd/ext/config"
	"ofam.dev/o-mmd/subsystems/values"
	upstream "ofam.dev/ochazuke/config"
)

//go:embed data/*.json
var builtin embed.FS

var errUnconfigured = errors.New("catalog is not configured")

type engine struct {
	feed     config.Feed
	adapters Adapters
	sources  [][]byte
	mu       sync.Mutex
	current  syncatomic.Pointer[Definitions]
	memory   []values.Definition
	inMemory bool
}

func newEngine(root values.Location, adapters Adapters, sources [][]byte) *engine {
	input := make([][]byte, len(sources))
	for i, source := range sources {
		input[i] = bytes.Clone(source)
	}
	return &engine{
		feed: config.New(root, builtin), adapters: adapters, sources: input,
		inMemory: root.Key() == "",
	}
}

func (e *engine) load() (Definitions, error) {
	if e == nil {
		return Definitions{}, errUnconfigured
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	data, err := e.read()
	if err != nil {
		return e.snapshot(), err
	}
	return e.publish(data, nil)
}

func (e *engine) register(entry values.Definition) (Definitions, error) {
	if e == nil {
		return Definitions{}, errUnconfigured
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	data, err := e.read()
	if err != nil {
		return e.snapshot(), err
	}
	return e.publish(data, &entry)
}

func (e *engine) read() (layers, error) {
	sources, err := e.feed.Read()
	if err != nil {
		return layers{}, err
	}
	edits, err := e.feed.ReadEdits()
	if err != nil {
		return layers{}, err
	}
	parsed, err := decodeLayers(normalizeSources(append(sources, e.sources...)), normalizeSources(edits))
	if e.inMemory {
		return parsed.withEdits(e.memory), err
	}
	return parsed, err
}

func normalizeSources(sources [][]byte) [][]byte {
	normalized := make([][]byte, len(sources))
	for i, source := range sources {
		normalized[i] = upstream.StripJSONC(source)
	}
	return normalized
}

func (l layers) withEdits(edits []values.Definition) layers {
	l.edits = slices.Clone(edits)
	return l
}

func (e *engine) snapshot() Definitions {
	if e == nil {
		return Definitions{}
	}
	if current := e.current.Load(); current != nil {
		return *current
	}
	return Definitions{}
}

func (e *engine) resolve(key values.Ref) (values.Definition, bool) { return e.snapshot().Lookup(key) }

func (e *engine) publish(data layers, incoming *values.Definition) (Definitions, error) {
	next, edits, edit, err := prepare(data, incoming, e.adapters)
	if err != nil {
		return e.snapshot(), err
	}
	if incoming != nil {
		if err := e.feed.Write(incoming.Ref(), edit); err != nil {
			return e.snapshot(), fmt.Errorf("persist %s: %w", displayRef(incoming.Ref()), err)
		}
		if e.inMemory {
			e.memory = edits
		}
	}
	e.current.Store(&next)
	return next, nil
}
