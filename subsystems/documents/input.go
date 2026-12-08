package documents

import (
	"encoding/json"
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

func (e *engine) formatFor(name string) (values.Format, error) {
	var fallback, match values.Format
	longest := 0
	name = strings.ToLower(name)
	for _, entry := range e.grammar.Entries() {
		if entry.Ref().Kind() != "format" || documentCodec(entry) == "" {
			continue
		}
		format := e.codecFormat(entry)
		if primary, _ := definitionValue(entry, "default").(bool); primary || fallback.Key() == "" {
			fallback = format
		}
		ext := matchingExtension(name, entry)
		if ext > longest {
			match, longest = format, ext
		}
	}
	if match.Key() != "" {
		return match, nil
	}
	if fallback.Key() == "" {
		return values.Format{}, fmt.Errorf("no document codec declared for %q", name)
	}
	return fallback, nil
}

func matchingExtension(name string, definition values.Definition) int {
	var longest int
	switch extensions := definitionValue(definition, "extensions").(type) {
	case []string:
		for _, extension := range extensions {
			if strings.HasSuffix(name, strings.ToLower(extension)) {
				longest = max(longest, len(extension))
			}
		}
	case []any:
		for _, value := range extensions {
			extension, _ := value.(string)
			if strings.HasSuffix(name, strings.ToLower(extension)) {
				longest = max(longest, len(extension))
			}
		}
	}
	return longest
}

func documentCodec(definition values.Definition) string {
	if codec, _ := definitionValue(definition, "codec").(string); codec != "" {
		return codec
	}
	adapter, _ := definitionValue(definition, "adapter").(string)
	codec, ok := strings.CutPrefix(adapter, "codec.")
	if !ok {
		return ""
	}
	return codec
}

func definitionValue(definition values.Definition, key string) any {
	for _, property := range definition.Properties() {
		if property.Key() == key {
			return property.Value()
		}
	}
	return nil
}

func (e *engine) codecFormat(definition values.Definition) values.Format {
	props := definition.Properties()
	props = append(props, values.NewProperty("grammar", e.grammar, ""))
	resolved := values.NewDefinition(definition.Ref(), props)
	return values.NewFormat(resolved.Ref().ID(), resolved)
}

func (e *engine) sample(key string) (values.Definition, bool) {
	return e.grammar.Get(values.NewRef("sample", key, values.Path{}))
}

func (e *engine) sampleSource(location values.Location, sample values.Definition) (values.Source, error) {
	format, err := e.formatFor(".ommd")
	if err != nil {
		return values.Source{}, err
	}
	data := make(map[string]any)
	for _, property := range sample.Properties() {
		data[property.Key()] = property.Value()
	}
	content, err := json.Marshal(data)
	if err != nil {
		return values.Source{}, fmt.Errorf("encode sample %q: %w", sample.Ref().ID(), err)
	}
	return values.NewSource(location, format, content), nil
}
