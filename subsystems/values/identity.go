package values

// Ref identifies a noun at an exact path. It can be used as a map key.
type Ref struct {
	kind string
	id   string
	path Path
}

func NewRef(kind, id string, path Path) Ref {
	return Ref{kind: kind, id: id, path: path}
}

func (r Ref) Kind() string { return r.kind }
func (r Ref) ID() string   { return r.id }
func (r Ref) Path() Path   { return r.path }
