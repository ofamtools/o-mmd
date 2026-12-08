package catalog

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/values"
)

// Format resolves a declared codec/output descriptor and attaches the same
// inspectable grammar records supplied to pure diagram peers.
func (d Definitions) Format(key string) (values.Format, bool) {
	row, ok := d.Lookup(rootRef("format", key))
	if !ok {
		return values.Format{}, false
	}
	grammar := values.NewProperty("grammar", d.Values(), "json")
	return values.NewFormat(key, overlay(row, values.NewDefinition(row.Ref(), []values.Property{grammar}))), true
}

// Export resolves one declared projection and delivery capability. The key
// selects the definition while destination, scope and depth are input values.
func (d Definitions) Export(key string, path values.Path, destination values.Location, options ...values.Property) (values.Export, error) {
	ref := rootRef("delivery", key)
	definition, ok := d.Lookup(ref)
	if !ok {
		return values.Export{}, fmt.Errorf("unsupported export kind %q", key)
	}
	if err := checkArguments(options); err != nil {
		return values.Export{}, err
	}
	definition = overlay(definition, values.NewDefinition(ref, options))
	props := propertyMap(definition)
	formatKey, _ := props["format"].(string)
	driver, _ := props["driver"].(string)
	format, ok := d.Format(formatKey)
	if !ok {
		return values.Export{}, fmt.Errorf("unknown format %q for export %q", formatKey, key)
	}
	input := values.NewDefinition(ref, []values.Property{
		values.NewProperty("format", format, "ref"),
	})
	return values.NewExport(driver, path, destination, overlay(definition, input)), nil
}
