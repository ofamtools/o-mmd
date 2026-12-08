// Package workspace owns the native diagram editing session.
package workspace

import (
	"context"

	"ofam.dev/o-mmd/subsystems/values"
)

// Workspace is one named native workspace.
type Workspace struct{ core *engine }

func New(location values.Location) *Workspace {
	return &Workspace{core: newEngine(location)}
}

func (w *Workspace) Open(ctx context.Context, session Session) error {
	return w.core.open(ctx, session)
}

func (w *Workspace) Dispatch(event values.Event) error {
	return w.core.dispatch(event)
}

func (w *Workspace) Close() error {
	return w.core.close()
}
