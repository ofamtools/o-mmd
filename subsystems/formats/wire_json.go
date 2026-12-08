package formats

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

func decodeWireObject(data []byte, extra *map[string]any, known map[string]any) error {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	folded := make(map[string]any, len(known))
	for key, target := range known {
		folded[strings.ToLower(key)] = target
	}
	extras := make(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(input)) {
		target, ok := folded[strings.ToLower(key)]
		if !ok {
			var value any
			target = &value
			if err := decodeWireField(input[key], target); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			extras[key] = value
			continue
		}
		if err := decodeWireField(input[key], target); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	*extra = extras
	return nil
}

func decodeWireField(data json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func optional(value any) any {
	r := reflect.ValueOf(value)
	switch r.Kind() {
	case reflect.Map, reflect.Slice, reflect.String:
		if r.Len() == 0 {
			return nil
		}
	default:
		if r.IsZero() {
			return nil
		}
	}
	return value
}

func encodeWireObject(extra map[string]any, order []string, fields map[string]any) ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for _, name := range order {
		if value := fields[name]; value != nil {
			if err := writeJSONField(&out, name, value); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		if err := writeJSONField(&out, name, extra[name]); err != nil {
			return nil, err
		}
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

func writeJSONField(out *bytes.Buffer, name string, value any) error {
	if out.Len() > 1 {
		out.WriteByte(',')
	}
	key, _ := json.Marshal(name)
	out.Write(key)
	out.WriteByte(':')
	data, err := json.Marshal(value)
	out.Write(data)
	return err
}
