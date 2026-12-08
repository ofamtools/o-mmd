package values_test

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestNamedRegistryConcurrentOperations(t *testing.T) {
	var registry values.Named[int]
	if err := registry.Register("", 1); err == nil {
		t.Fatal("expected an error for an empty key")
	}

	const workers = 32
	var wg sync.WaitGroup
	var registered atomic.Int32
	start := make(chan struct{})
	for i := range workers {
		wg.Go(func() {
			<-start
			if err := registry.Register("shared", i); err == nil {
				registered.Add(1)
			}
			key := fmt.Sprintf("worker-%02d", i)
			if err := registry.Register(key, i); err != nil {
				t.Error(err)
				return
			}
			if got, ok := registry.Get(key); !ok || got != i {
				t.Errorf("Get(%q) = %d, %v", key, got, ok)
			}
			keys := registry.Keys()
			if !slices.IsSorted(keys) {
				t.Errorf("keys out of order: %v", keys)
			}
			if i%2 == 0 {
				if got, ok := registry.Remove(key); !ok || got != i {
					t.Errorf("Remove(%q) = %d, %v", key, got, ok)
				}
			}
		})
	}
	close(start)
	wg.Wait()
	if got := registered.Load(); got != 1 {
		t.Errorf("successful registrations for shared key = %d, want 1", got)
	}
	if _, ok := registry.Get("shared"); !ok {
		t.Error("shared registration missing")
	}
	want := []string{"shared"}
	for i := 1; i < workers; i += 2 {
		want = append(want, fmt.Sprintf("worker-%02d", i))
	}
	keys := registry.Keys()
	if !slices.Equal(keys, want) {
		t.Fatalf("Keys() = %v, want %v", keys, want)
	}
	keys[0] = "changed"
	if got := registry.Keys(); !slices.Equal(got, want) {
		t.Errorf("mutating snapshot changed registered keys: %v", got)
	}
}
