package domain

import (
	_ "embed"
	"encoding/json"
)

//go:embed data/sample.json
var sampleSource []byte

var sampleC4 = func() Diagram {
	var data DiagramData
	if err := json.Unmarshal(sampleSource, &data); err != nil {
		panic("data/sample.json: " + err.Error())
	}
	data.Classes = make(map[string]StyleClass, len(defaultRegistry.presets))
	for _, preset := range defaultRegistry.presets {
		data.Classes[preset.Name] = preset
	}
	return Diagram{data: data}
}()

// SampleC4 returns a starter diagram with context, container, and component levels.
func SampleC4() Diagram { return sampleC4 }
