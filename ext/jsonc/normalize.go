// Package jsonc isolates the upstream pure JSONC normalizer.
package jsonc

import "ofam.dev/ochazuke/config"

type Normalizer struct{}

func (Normalizer) Normalize(input []byte) []byte { return config.StripJSONC(input) }
