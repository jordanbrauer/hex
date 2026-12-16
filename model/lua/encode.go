package modellua

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/luafield"
)

type encodeRef struct {
	typ reflect.Type
	ptr uintptr
}

// encodeValue converts a dispatcher result into values lua/conv can push:
// only Lua-surface-visible fields are emitted, with snake_case lua names,
// RFC 3339 strings for time.Time, base64 for []byte, and recursive relation
// tables. Internal model metadata, repositories, and hooks never reach the
// returned value.
func (a *Adapter) encodeValue(value reflect.Value) (any, error) {
	return a.encodeValueSeen(value, make(map[encodeRef]bool))
}

func (a *Adapter) encodeValueSeen(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	if !value.IsValid() {
		return nil, nil
	}

	if value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, nil
		}

		return a.encodeValueSeen(value.Elem(), seen)
	}

	if value.Kind() == reflect.Pointer {
		return a.encodePointer(value, seen)
	}

	if value.Type() == timeType {
		return value.Interface().(time.Time).Format(time.RFC3339Nano), nil
	}

	if isBytesType(value.Type()) {
		if value.IsNil() {
			return nil, nil
		}

		return base64.StdEncoding.EncodeToString(value.Bytes()), nil
	}

	if schema, ok := a.schemas[value.Type()]; ok {
		return a.encodeModelStruct(schema, value, seen)
	}

	return a.encodeKind(value, seen)
}

func (a *Adapter) encodePointer(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	if value.IsNil() {
		return nil, nil
	}

	key := encodeRef{typ: value.Type(), ptr: value.Pointer()}
	if seen[key] {
		return nil, fmt.Errorf("cyclic value %s", value.Type())
	}

	seen[key] = true
	defer delete(seen, key)

	return a.encodeValueSeen(value.Elem(), seen)
}

func (a *Adapter) encodeKind(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	switch value.Kind() {
	case reflect.Struct:
		return a.encodeGenericStruct(value, seen)
	case reflect.Slice, reflect.Array:
		return a.encodeSequence(value, seen)
	case reflect.Map:
		return a.encodeMap(value, seen)
	default:
		return encodeScalar(value)
	}
}

func (a *Adapter) encodeSequence(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	if value.Kind() == reflect.Slice {
		if value.IsNil() {
			return nil, nil
		}

		key := encodeRef{typ: value.Type(), ptr: value.Pointer()}
		if seen[key] {
			return nil, fmt.Errorf("cyclic value %s", value.Type())
		}

		seen[key] = true
		defer delete(seen, key)
	}

	items := make([]any, value.Len())
	for i := 0; i < value.Len(); i++ {
		encoded, err := a.encodeValueSeen(value.Index(i), seen)
		if err != nil {
			return nil, err
		}

		items[i] = encoded
	}

	return items, nil
}

func (a *Adapter) encodeMap(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	if value.IsNil() {
		return nil, nil
	}

	key := encodeRef{typ: value.Type(), ptr: value.Pointer()}
	if seen[key] {
		return nil, fmt.Errorf("cyclic value %s", value.Type())
	}

	seen[key] = true
	defer delete(seen, key)

	out := make(map[string]any, value.Len())
	iter := value.MapRange()

	for iter.Next() {
		mapKey, ok := stringMapKey(iter.Key())
		if !ok {
			return nil, fmt.Errorf("map key type %s is not a string", iter.Key().Type())
		}

		encoded, err := a.encodeValueSeen(iter.Value(), seen)
		if err != nil {
			return nil, err
		}

		out[mapKey] = encoded
	}

	return out, nil
}

func stringMapKey(key reflect.Value) (string, bool) {
	if key.Kind() == reflect.Interface {
		key = key.Elem()
	}

	if key.Kind() != reflect.String {
		return "", false
	}

	return key.String(), true
}

func encodeScalar(value reflect.Value) (any, error) {
	switch value.Kind() {
	case reflect.String:
		return value.String(), nil
	case reflect.Bool:
		return value.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value.Uint(), nil
	case reflect.Float32, reflect.Float64:
		return value.Float(), nil
	default:
		return nil, fmt.Errorf("unsupported Go type %s", value.Type())
	}
}

func (a *Adapter) encodeModelStruct(schema *model.ModelSchema, value reflect.Value, seen map[encodeRef]bool) (any, error) {
	out := make(map[string]any, len(schema.Fields()))

	for _, field := range schema.Fields() {
		if !field.Lua.Visible {
			continue
		}

		name := field.Lua.Name
		if name == "" {
			name = field.Name
		}

		encoded, err := a.encodeValueSeen(luafield.Lookup(value, field.Path), seen)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", field.Name, err)
		}

		out[name] = encoded
	}

	return out, nil
}

func (a *Adapter) encodeGenericStruct(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	fields, err := luafield.ReflectStruct(value.Type())
	if err != nil {
		return nil, err
	}

	out := make(map[string]any, len(fields))

	for _, field := range fields {
		encoded, err := a.encodeValueSeen(luafield.Lookup(value, field.Path), seen)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", field.Name, err)
		}

		out[field.Name] = encoded
	}

	return out, nil
}
