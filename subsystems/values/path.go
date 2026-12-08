package values

import "encoding/binary"

// Path is a comparable, root-relative hierarchy address. Its zero value is
// root. The canonical key is a sequence of length-prefixed kind, ID and scope
// strings, so even separators and empty components round-trip exactly.
type Path struct {
	key string
}

func NewPath(segments ...Segment) Path {
	var key []byte
	for _, segment := range segments {
		key = appendSegment(key, segment)
	}
	return Path{key: string(key)}
}

func (p Path) Segments() []Segment {
	var segments []Segment
	for index := 0; index < len(p.key); {
		var segment Segment
		segment, index = p.readSegment(index)
		segments = append(segments, segment)
	}
	return segments
}

func (p Path) Child(segment Segment) Path {
	return Path{key: string(appendSegment([]byte(p.key), segment))}
}

func (p Path) Parent() Path {
	parent := 0
	for index := 0; index < len(p.key); {
		parent = index
		_, index = p.readSegment(index)
	}
	return Path{key: p.key[:parent]}
}

func (p Path) IsRoot() bool          { return p.key == "" }
func (p Path) Equal(other Path) bool { return p == other }

// Segment is one typed hierarchy step, including the full scope of its ref.
type Segment struct {
	ref Ref
}

func NewSegment(ref Ref) Segment { return Segment{ref: ref} }
func (s Segment) Ref() Ref       { return s.ref }

func appendSegment(dst []byte, segment Segment) []byte {
	ref := segment.Ref()
	prefix := len(dst)
	dst = appendPart(dst, ref.Kind())
	dst = appendPart(dst, ref.ID())
	return ref.Path().appendScope(dst, prefix)
}

// Encode the common prefix once. Scoped refs often repeat their ancestor
// path, and writing that full path at every step would grow exponentially.
func (p Path) appendScope(dst []byte, prefix int) []byte {
	shared := 0
	limit := min(len(p.key), prefix)
	for shared < limit && p.key[shared] == dst[shared] {
		shared++
	}
	dst = binary.AppendUvarint(dst, uint64(shared))
	return appendPart(dst, p.key[shared:])
}

func (p Path) readSegment(index int) (Segment, int) {
	kind, key := readPart(p.key[index:])
	id, key := readPart(key)
	shared, prefixBytes := binary.Uvarint([]byte(key))
	tail, key := readPart(key[prefixBytes:])
	scope := p.key[:int(shared)] + tail
	return NewSegment(NewRef(kind, id, Path{key: scope})), len(p.key) - len(key)
}

func appendPart(dst []byte, part string) []byte {
	return append(binary.AppendUvarint(dst, uint64(len(part))), part...)
}

func readPart(key string) (part, rest string) {
	// Only appendPart produces keys. Length prefixes always fit a Go int.
	length, prefix := binary.Uvarint([]byte(key))
	end := prefix + int(length)
	return key[prefix:end], key[end:]
}
