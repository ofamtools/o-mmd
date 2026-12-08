package values

// Location names a source or destination. The key is canonical within kind;
// origin carries the original spelling or other provenance.
type Location struct {
	kind   string
	key    string
	origin string
}

func NewLocation(kind, key, origin string) Location {
	return Location{kind: kind, key: key, origin: origin}
}

func (l Location) Kind() string   { return l.kind }
func (l Location) Key() string    { return l.key }
func (l Location) Origin() string { return l.origin }

func (l Location) identity() locationIdentity {
	return newLocationIdentity(l.kind, l.key)
}

type locationIdentity struct {
	kind string
	key  string
}

func newLocationIdentity(kind, key string) locationIdentity {
	return locationIdentity{kind: kind, key: key}
}
