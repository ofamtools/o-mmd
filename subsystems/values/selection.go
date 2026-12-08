package values

// Selection identifies a path and an optional entity at that location.
type Selection struct {
	path      Path
	entity    Ref
	hasEntity bool
}

func NewSelection(path Path, entity *Ref) Selection {
	if entity == nil {
		return Selection{path: path}
	}
	return Selection{path: path, entity: *entity, hasEntity: true}
}

func (s Selection) Path() Path { return s.path }

func (s Selection) Entity() (Ref, bool) {
	return s.entity, s.hasEntity
}
