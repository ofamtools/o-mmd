package values

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Named is a concurrent registry of named instances. Its zero value is ready
// to use. A Named must not be copied after first use.
type Named[T any] struct {
	mu      sync.RWMutex
	entries map[string]T
}

// Register inserts an unused, nonempty key.
func (n *Named[T]) Register(key string, value T) error {
	if key == "" {
		return errors.New("registry key must be nonempty")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, exists := n.entries[key]; exists {
		return fmt.Errorf("registry key %q already registered", key)
	}
	if n.entries == nil {
		n.entries = make(map[string]T)
	}
	n.entries[key] = value
	return nil
}

func (n *Named[T]) Get(key string) (T, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	value, ok := n.entries[key]
	return value, ok
}

func (n *Named[T]) Remove(key string) (T, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	value, ok := n.entries[key]
	delete(n.entries, key)
	return value, ok
}

// Keys returns a sorted snapshot of the registered keys.
func (n *Named[T]) Keys() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return slices.Sorted(maps.Keys(n.entries))
}
