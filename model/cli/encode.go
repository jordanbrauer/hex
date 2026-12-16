package modelcli

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/clifield"
)

type encodeRef struct {
	typ reflect.Type
	ptr uintptr
}

// prepareEncoding precomputes the immutable encoding metadata used to project
// action results onto the CLI surface: catalog models, reflectable relation
// targets, custom output structs, and generic clifield field lists.
func (a *Adapter) prepareEncoding() {
	a.schemas = make(map[reflect.Type]*model.ModelSchema)
	a.cachedFields = make(map[reflect.Type][]clifield.Field)

	for _, schema := range a.catalog.Models() {
		a.schemas[schema.Type()] = schema
	}

	var roots []reflect.Type

	for _, schema := range a.catalog.Models() {
		for _, field := range schema.Fields() {
			if field.Relation != nil {
				roots = append(roots, field.Relation.Target)
			} else {
				roots = append(roots, field.Type)
			}
		}

		for _, action := range schema.Actions() {
			if action.OutputType != nil {
				roots = append(roots, action.OutputType)
			}
		}
	}

	seen := make(map[reflect.Type]bool)
	var visit func(reflect.Type)

	visit = func(t reflect.Type) {
		t = baseType(t)
		if t == nil || t == timeType || isBytesType(t) || seen[t] {
			return
		}

		seen[t] = true

		switch t.Kind() {
		case reflect.Struct:
			a.visitStructEncoding(t, visit)
		case reflect.Slice, reflect.Array, reflect.Map:
			visit(t.Elem())
		}
	}

	for _, root := range roots {
		visit(root)
	}
}

func (a *Adapter) visitStructEncoding(t reflect.Type, visit func(reflect.Type)) {
	if schema, ok := a.schemas[t]; ok {
		a.visitSchemaEncoding(schema, visit)

		return
	}

	if schema, err := model.ReflectType(t); err == nil {
		a.schemas[t] = schema
		a.visitSchemaEncoding(schema, visit)

		return
	}

	fields, err := clifield.ReflectStruct(t)
	if err != nil {
		fields = nil
	}

	a.cachedFields[t] = fields

	for _, field := range fields {
		visit(field.Type)
	}
}

func (a *Adapter) visitSchemaEncoding(schema *model.ModelSchema, visit func(reflect.Type)) {
	for _, field := range schema.Fields() {
		if field.Relation != nil {
			visit(field.Relation.Target)
		} else {
			visit(field.Type)
		}
	}
}

func (a *Adapter) schemaForValueType(t reflect.Type) *model.ModelSchema {
	base := baseType(t)
	if base == nil {
		return nil
	}

	return a.schemas[base]
}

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

		return encodeBytes(value), nil
	}

	switch value.Kind() {
	case reflect.Struct:
		return a.encodeStructValue(value, seen)
	case reflect.Slice, reflect.Array:
		return a.encodeSequence(value, seen)
	case reflect.Map:
		return a.encodeMapValue(value, seen)
	default:
		return encodeScalarValue(value), nil
	}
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

func encodeBytes(value reflect.Value) any {
	bytesType := reflect.TypeFor[[]byte]()
	if value.Type() != bytesType {
		value = value.Convert(bytesType)
	}

	return base64.StdEncoding.EncodeToString(value.Bytes())
}

func (a *Adapter) encodeStructValue(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	if schema := a.schemaForValueType(value.Type()); schema != nil {
		return a.encodeModelStruct(schema, value, seen)
	}

	return a.encodeGenericStruct(value, seen)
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

func (a *Adapter) encodeMapValue(value reflect.Value, seen map[encodeRef]bool) (any, error) {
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
		mapKey := iter.Key()
		if mapKey.Kind() == reflect.Interface {
			mapKey = mapKey.Elem()
		}

		if mapKey.Kind() != reflect.String {
			continue
		}

		encoded, err := a.encodeValueSeen(iter.Value(), seen)
		if err != nil {
			return nil, err
		}

		out[mapKey.String()] = encoded
	}

	return out, nil
}

func encodeScalarValue(value reflect.Value) any {
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value.Uint()
	case reflect.Float32, reflect.Float64:
		return value.Float()
	default:
		if value.CanInterface() {
			return value.Interface()
		}

		return nil
	}
}

func (a *Adapter) encodeModelStruct(
	schema *model.ModelSchema,
	value reflect.Value,
	seen map[encodeRef]bool,
) (any, error) {
	out := make(map[string]any, len(schema.Fields()))

	for _, field := range schema.Fields() {
		if !field.CLI.Visible {
			continue
		}

		name := field.CLI.Name
		if name == "" {
			name = field.Name
		}

		encoded, err := a.encodeValueSeen(clifield.Lookup(value, field.Path), seen)
		if err != nil {
			return nil, err
		}

		out[name] = encoded
	}

	return out, nil
}

func (a *Adapter) encodeGenericStruct(value reflect.Value, seen map[encodeRef]bool) (any, error) {
	fields := a.cachedFields[value.Type()]
	if fields == nil {
		reflected, err := clifield.ReflectStruct(value.Type())
		if err != nil {
			return nil, err
		}

		fields = reflected
	}

	out := make(map[string]any, len(fields))

	for _, field := range fields {
		encoded, err := a.encodeValueSeen(clifield.Lookup(value, field.Path), seen)
		if err != nil {
			return nil, err
		}

		out[field.Name] = encoded
	}

	return out, nil
}
