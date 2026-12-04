package domain

import (
	"maps"
	"slices"
)

func textProperty(key, label, value string) Property {
	return Property{Key: key, Label: label, Value: value, Kind: "text"}
}

func enumProperty(key, label, value string, choices []string) Property {
	return Property{Key: key, Label: label, Value: value, Kind: "enum", Choices: choices}
}

func withCustomProperties(properties []Property, custom map[string]string) []Property {
	for _, key := range slices.Sorted(maps.Keys(custom)) {
		properties = append(properties, textProperty(key, key, custom[key]))
	}
	return properties
}

func setCustomProperty(props map[string]string, key, value string) map[string]string {
	if value == "" {
		if _, exists := props[key]; !exists {
			return props
		}
		props = maps.Clone(props)
		delete(props, key)
		return props
	}
	if props == nil {
		return map[string]string{key: value}
	}
	props = maps.Clone(props)
	props[key] = value
	return props
}
