package formats

import (
	"ofam.dev/o-mmd/ext/jsonc"
	"ofam.dev/o-mmd/subsystems/values"
)

type engine struct{}

func (engine) normalize(source values.Source) values.Source {
	if codecKey(source.Format()) != "ommd" {
		return source
	}
	content := (jsonc.Normalizer{}).Normalize(source.Bytes())
	return values.NewSource(source.Location(), source.Format(), content)
}
