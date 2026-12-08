package documents

import (
	"sync"

	"ofam.dev/o-mmd/subsystems/values"
)

var writes destinationLocks

type destinationLocks struct {
	mu      sync.Mutex
	entries map[values.Location]*destinationLock
}

type destinationLock struct {
	mu   sync.Mutex
	refs int
}

func (d *destinationLocks) lock(location values.Location) func() {
	key := values.NewLocation(location.Kind(), location.Key(), "")
	d.mu.Lock()
	if d.entries == nil {
		d.entries = make(map[values.Location]*destinationLock)
	}
	entry := d.entries[key]
	if entry == nil {
		entry = &destinationLock{}
		d.entries[key] = entry
	}
	entry.retain()
	d.mu.Unlock()

	entry.lock()
	return func() {
		entry.unlock()
		d.mu.Lock()
		defer d.mu.Unlock()
		if entry.release() {
			delete(d.entries, key)
		}
	}
}

func (l *destinationLock) lock()   { l.mu.Lock() }
func (l *destinationLock) unlock() { l.mu.Unlock() }
func (l *destinationLock) retain() { l.refs++ }
func (l *destinationLock) release() bool {
	l.refs--
	return l.refs == 0
}
