package modelmcp

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

var (
	bytesType      = reflect.TypeFor[[]byte]()
	jsonNumberType = reflect.TypeFor[json.Number]()
)

// prepareEncoding precomputes the immutable encoding metadata used by tool
// response projection: catalog models, reflectable relation targets, custom
// output structs, and generic httpfield field lists. This keeps tool calls
// free of reflection discovery for known types.
func (a *Adapter) prepareEncoding() {
	a.schemas = make(map[reflect.Type]*model.ModelSchema)
	a.cachedFields = make(map[reflect.Type][]httpfield.Field)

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
	}

	for _, plan := range a.tools {
		if plan.action.OutputType != nil {
			roots = append(roots, plan.action.OutputType)
		}
	}

	seen := make(map[reflect.Type]bool)

	var visit func(reflect.Type)

	visit = func(t reflect.Type) {
		t = derefType(t)
		if t == nil || t == timeType || t == bytesType || seen[t] {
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
		for _, field := range schema.Fields() {
			if field.Relation != nil {
				visit(field.Relation.Target)
			} else {
				visit(field.Type)
			}
		}

		return
	}

	if schema, err := model.ReflectType(t); err == nil {
		a.schemas[t] = schema

		for _, field := range schema.Fields() {
			if field.Relation != nil {
				visit(field.Relation.Target)
			} else {
				visit(field.Type)
			}
		}

		return
	}

	fields, err := httpfield.ReflectStruct(t)
	if err != nil {
		fields = nil
	}

	a.cachedFields[t] = fields

	for _, field := range fields {
		visit(field.Type)
	}
}

func (a *Adapter) schemaForValueType(t reflect.Type) *model.ModelSchema {
	base := derefType(t)
	if base == nil {
		return nil
	}

	return a.schemas[base]
}

func (a *Adapter) encodeValue(value reflect.Value) (any, error) {
	if !value.IsValid() {
		return nil, nil
	}

	value, ok := unwrapValue(value)
	if !ok {
		return nil, nil
	}

	if value.Type() == timeType {
		return value.Interface().(time.Time).Format(time.RFC3339Nano), nil
	}

	if value.Type() == jsonNumberType {
		return value.Interface(), nil
	}

	if isBytesType(value.Type()) {
		return encodeBytes(value), nil
	}

	switch value.Kind() {
	case reflect.Struct:
		return a.encodeStructValue(value)
	case reflect.Slice, reflect.Array:
		return a.encodeSliceValue(value)
	case reflect.Map:
		return a.encodeMapValue(value)
	default:
		return encodeScalarValue(value), nil
	}
}

func unwrapValue(value reflect.Value) (reflect.Value, bool) {
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}

		value = value.Elem()
	}

	return value, true
}

func encodeBytes(value reflect.Value) any {
	if value.Kind() == reflect.Slice && value.IsNil() {
		return nil
	}

	if value.Type() != bytesType {
		value = value.Convert(bytesType)
	}

	return base64.StdEncoding.EncodeToString(value.Bytes())
}

func (a *Adapter) encodeStructValue(value reflect.Value) (any, error) {
	if schema := a.schemaForValueType(value.Type()); schema != nil {
		return a.encodeModelStruct(schema, value)
	}

	return a.encodeGenericStruct(value)
}

func (a *Adapter) encodeSliceValue(value reflect.Value) (any, error) {
	items := make([]any, value.Len())
	for i := 0; i < value.Len(); i++ {
		encoded, err := a.encodeValue(value.Index(i))
		if err != nil {
			return nil, err
		}

		items[i] = encoded
	}

	return items, nil
}

func (a *Adapter) encodeMapValue(value reflect.Value) (any, error) {
	if value.IsNil() {
		return nil, nil
	}

	out := make(map[string]any, value.Len())
	iter := value.MapRange()

	for iter.Next() {
		key := iter.Key()
		if key.Kind() == reflect.Interface {
			key = key.Elem()
		}

		if key.Kind() != reflect.String {
			continue
		}

		encoded, err := a.encodeValue(iter.Value())
		if err != nil {
			return nil, err
		}

		out[key.String()] = encoded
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

func (a *Adapter) encodeModelStruct(schema *model.ModelSchema, value reflect.Value) (any, error) {
	out := make(map[string]any, len(schema.Fields()))

	for _, field := range schema.Fields() {
		if !field.HTTPX.Visible {
			continue
		}

		encoded, err := a.encodeValue(httpfield.Lookup(value, field.Path))
		if err != nil {
			return nil, err
		}

		out[field.HTTPX.Name] = encoded
	}

	return out, nil
}

func (a *Adapter) encodeGenericStruct(value reflect.Value) (any, error) {
	fields, ok := a.cachedFields[value.Type()]
	if !ok {
		var err error

		fields, err = httpfield.ReflectStruct(value.Type())
		if err != nil {
			return nil, err
		}
	}

	out := make(map[string]any, len(fields))

	for _, field := range fields {
		encoded, err := a.encodeValue(httpfield.Lookup(value, field.Path))
		if err != nil {
			return nil, err
		}

		out[field.Name] = encoded
	}

	return out, nil
}
