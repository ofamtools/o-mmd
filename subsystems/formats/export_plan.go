package formats

import (
	"bytes"

	"ofam.dev/o-mmd/subsystems/values"
)

type ExportPlan struct {
	content []byte
	driver  string
	target  values.Export
}

func (p ExportPlan) Bytes() []byte         { return bytes.Clone(p.content) }
func (p ExportPlan) Driver() string        { return p.driver }
func (p ExportPlan) Target() values.Export { return p.target }
