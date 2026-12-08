// Package catalog admits configuration instances into one inspectable snapshot.
package catalog

import "ofam.dev/o-mmd/subsystems/values"

// Catalog owns a named configuration source and its published definitions.
type Catalog struct {
	core *engine
}

// New opens an embedded catalog with an optional directory in root.Key().
func New(root values.Location) *Catalog { return NewConfigured(root, Adapters{}) }

// NewConfigured also accepts owner atomics and JSON/JSONC definition layers.
// An empty directory key keeps published edits in memory.
func NewConfigured(root values.Location, adapters Adapters, sources ...[]byte) *Catalog {
	return &Catalog{core: newEngine(root, adapters, sources)}
}

// Load validates the complete effective layer set before publishing it.
func (c *Catalog) Load() (Definitions, error) {
	return c.engine().load()
}

// Publish overlays the supplied properties, persists the edit, and publishes.
func (c *Catalog) Publish(entry values.Definition) (Definitions, error) {
	return c.engine().register(entry)
}

// Resolve reads the latest published value without accessing the feed.
func (c *Catalog) Resolve(key values.Ref) (values.Definition, bool) {
	return c.engine().resolve(key)
}

func (c *Catalog) engine() *engine {
	if c == nil {
		return nil
	}
	return c.core
}
