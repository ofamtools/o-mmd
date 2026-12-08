package catalog

import "ofam.dev/o-mmd/subsystems/values"

var instances values.Named[*Catalog]

func Register(key string, instance *Catalog) error { return instances.Register(key, instance) }
func Get(key string) (*Catalog, bool)              { return instances.Get(key) }
func Remove(key string) (*Catalog, bool)           { return instances.Remove(key) }
func Keys() []string                               { return instances.Keys() }

func Load() (Definitions, error)                       { return defaultInstance().Load() }
func Resolve(key values.Ref) (values.Definition, bool) { return defaultInstance().Resolve(key) }
func Publish(entry values.Definition) (Definitions, error) {
	return defaultInstance().Publish(entry)
}

func defaultInstance() *Catalog {
	instance, _ := Get("default")
	return instance
}
