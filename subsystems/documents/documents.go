// Package documents owns editable diagram buffers and document delivery.
package documents

import (
	"io"

	"ofam.dev/o-mmd/subsystems/values"
)

type Documents struct {
	core *engine
}

func New(origin values.Location) *Documents {
	return &Documents{core: newEngine(origin)}
}

// NewWithStreams binds the standard streams supplied by a host.
func NewWithStreams(origin values.Location, stdin io.Reader, stdout io.Writer) *Documents {
	return &Documents{core: newStreamEngine(origin, stdin, stdout)}
}

func (d *Documents) Open(location values.Location, grammar values.Definitions) (*Buffer, error) {
	return d.core.open(location, grammar)
}

func (d *Documents) Save(buffer *Buffer, location values.Location) error {
	return d.core.save(buffer, location)
}

func (d *Documents) Export(buffer *Buffer, target values.Export) (values.Delivery, error) {
	return d.core.export(buffer, target)
}
