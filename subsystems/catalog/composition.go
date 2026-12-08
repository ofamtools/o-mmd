package catalog

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/expr"
)

func (d Definitions) validateComposition(entry values.Definition) error {
	raw, exists := findProperty(entry, "steps")
	if !exists {
		return nil
	}
	var steps []map[string]any
	if err := decodeValue(entry.Ref(), raw.Value(), &steps); err != nil {
		return err
	}
	for i, step := range steps {
		action, _ := step["action"].(string)
		if _, ok := d.adapters.ByKey(action); !ok {
			return fmt.Errorf("%s step %d: unknown capability %q", displayRef(entry.Ref()), i+1, action)
		}
		when, _ := step["when"].(string)
		if _, err := expr.Parse(when); err != nil {
			return fmt.Errorf("%s step %d: %w", displayRef(entry.Ref()), i+1, err)
		}
	}
	return nil
}
