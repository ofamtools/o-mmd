package values

import "reflect"

// Property is one editable value and its schema-resolved editor key.
// Collections in property data are detached on input and output. Opaque
// values, such as other sealed values from this package, own their internals.
type Property struct {
	key    string
	value  any
	editor string
}

func NewProperty(key string, value any, editor string) Property {
	return Property{key: key, value: clonePropertyValue(value), editor: editor}
}

func (p Property) Key() string    { return p.key }
func (p Property) Value() any     { return clonePropertyValue(p.value) }
func (p Property) Editor() string { return p.editor }

func clonePropertyValue(value any) any {
	if value == nil {
		return nil
	}
	return make(propertyCopies).clone(reflect.ValueOf(value)).Interface()
}

// Track visited references so cyclic data can be copied.
type propertyReference struct {
	typ     reflect.Type
	pointer uintptr
	length  int
}

func newPropertyReference(value reflect.Value) propertyReference {
	length := 0
	if value.Kind() == reflect.Slice {
		length = value.Len()
	}
	return propertyReference{typ: value.Type(), pointer: value.Pointer(), length: length}
}

type propertyCopies map[propertyReference]reflect.Value

func (copies propertyCopies) clone(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		return copies.clone(value.Elem())
	case reflect.Map, reflect.Slice, reflect.Pointer:
		return copies.cloneReference(value)
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := range value.Len() {
			out.Index(i).Set(copies.clone(value.Index(i)))
		}
		return out
	case reflect.Struct:
		return copies.cloneStruct(value)
	default:
		return value
	}
}

func (copies propertyCopies) cloneReference(value reflect.Value) reflect.Value {
	if value.IsNil() {
		return value
	}
	ref := newPropertyReference(value)
	if out, found := copies[ref]; found {
		return out
	}
	switch value.Kind() {
	case reflect.Map:
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		copies[ref] = out
		for entries := value.MapRange(); entries.Next(); {
			key := copies.clone(entries.Key())
			out.SetMapIndex(key, copies.clone(entries.Value()))
		}
		return out
	case reflect.Slice:
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		copies[ref] = out
		for i := range value.Len() {
			out.Index(i).Set(copies.clone(value.Index(i)))
		}
		return out
	default:
		out := reflect.New(value.Type().Elem()).Convert(value.Type())
		copies[ref] = out
		out.Elem().Set(copies.clone(value.Elem()))
		return out
	}
}

func (copies propertyCopies) cloneStruct(value reflect.Value) reflect.Value {
	out := reflect.New(value.Type()).Elem()
	out.Set(value)
	for i := range value.NumField() {
		field := out.Field(i)
		if field.CanSet() {
			field.Set(copies.clone(value.Field(i)))
		}
	}
	return out
}
