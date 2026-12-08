package documents

import "ofam.dev/o-mmd/subsystems/values"

var instances values.Named[*Documents]

func Register(key string, instance *Documents) error { return instances.Register(key, instance) }

func Get(key string) (*Documents, bool)    { return instances.Get(key) }
func Remove(key string) (*Documents, bool) { return instances.Remove(key) }
func Keys() []string                       { return instances.Keys() }

func Open(location values.Location, grammar values.Definitions) (*Buffer, error) {
	return defaultInstance().Open(location, grammar)
}

func Save(buffer *Buffer, location values.Location) error {
	return defaultInstance().Save(buffer, location)
}

func Export(buffer *Buffer, target values.Export) (values.Delivery, error) {
	return defaultInstance().Export(buffer, target)
}

func defaultInstance() *Documents {
	instance, ok := Get("default")
	if !ok {
		return &Documents{}
	}
	return instance
}
