package workspace

import "ofam.dev/o-mmd/subsystems/values"

// Focus is a read-only copy of the native frame's active widget.
type Focus struct {
	active values.Ref
	mode   string
}

func newFocus(active values.Ref, mode string) Focus { return Focus{active: active, mode: mode} }

func (f Focus) Active() values.Ref      { return f.active }
func (f Focus) Is(pane values.Ref) bool { return f.active == pane }
func (f Focus) Mode() string            { return f.mode }
