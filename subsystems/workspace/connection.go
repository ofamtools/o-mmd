package workspace

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// Connection carries only the first endpoint; the shared pair owns the target.
type Connection struct{ first values.Ref }

func (c Connection) Begin(ref values.Ref) Connection { return Connection{first: ref} }
func (c Connection) Cancel() Connection              { return Connection{} }
func (c Connection) Idle() bool                      { return c.first == (values.Ref{}) }
func (c Connection) First() values.Ref               { return c.first }

func (c Connection) Complete(ref values.Ref) (values.Change, error) {
	if c.Idle() || ref.Kind() != diagrams.KindNode || c.first.Path() != ref.Path() {
		return values.Change{}, fmt.Errorf("connection needs two nodes in the same level")
	}
	return edgeChange(c.first, ref, ""), nil
}

func edgeChange(from, to values.Ref, kind string) values.Change {
	props := []values.Property{
		values.NewProperty("from", from, "ref"),
		values.NewProperty("to", to, "ref"),
	}
	if kind != "" {
		props = append(props, values.NewProperty("kind", kind, "enum"))
	}
	return values.NewChange("add", values.NewRef(diagrams.KindEdge, "", from.Path()), props)
}
