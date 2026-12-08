package documents

import (
	"crypto/sha256"

	"ofam.dev/o-mmd/subsystems/values"
)

// Savepoint records the exact bytes confirmed at a destination.
type Savepoint struct {
	location values.Location
	digest   [sha256.Size]byte
	revision values.Revision
}

func (s Savepoint) Matches(payload values.Source, location values.Location) bool {
	return s.location.Kind() == location.Kind() && s.location.Key() == location.Key() &&
		s.digest == sha256.Sum256(payload.Bytes())
}

func (s Savepoint) Confirm(revision Revision, location values.Location) Savepoint {
	return savedPayload(revision.ID(), revision.Writable(), location)
}

func savedPayload(revision values.Revision, payload values.Source, location values.Location) Savepoint {
	return Savepoint{location: location, digest: sha256.Sum256(payload.Bytes()), revision: revision}
}
