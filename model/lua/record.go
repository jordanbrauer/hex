package modellua

import (
	"fmt"
	"reflect"
	"time"

	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/luafield"
	"github.com/jordanbrauer/hex/str"
)

var timeType = reflect.TypeFor[time.Time]()

type typeMode int

const (
	typeOutput typeMode = iota
	typeInput
)

type recordKey struct {
	typ   reflect.Type
	shape string
}

type recordDef struct {
	name   string
	doc    string
	fields []lua.RecordField
}

type recordSet struct {
	moduleName string
	adapter    *Adapter
	order      []recordDef
	byKey      map[recordKey]string
	byName     map[string]recordKey
	building   map[recordKey]string
}

func newRecordSet(moduleName string, adapter *Adapter) *recordSet {
	return &recordSet{
		moduleName: moduleName,
		adapter:    adapter,
		byKey:      make(map[recordKey]string),
		byName:     make(map[string]recordKey),
		building:   make(map[recordKey]string),
	}
}

func (rs *recordSet) ordered() []recordDef {
	out := make([]recordDef, len(rs.order))
	for i := range rs.order {
		record := rs.order[i]
		record.fields = append([]lua.RecordField(nil), record.fields...)
		out[i] = record
	}

	return out
}

func (rs *recordSet) ensure(
	key recordKey,
	preferred, doc string,
	build func() ([]lua.RecordField, error),
) (string, error) {
	if name, ok := rs.byKey[key]; ok {
		return name, nil
	}

	if name, ok := rs.building[key]; ok {
		return name, nil
	}

	if preferred == "" {
		return "", fmt.Errorf("record has no name")
	}

	if preferred == rs.moduleName {
		preferred += "_record"
	}

	if existing, exists := rs.byName[preferred]; exists && existing != key {
		return "", fmt.Errorf("record name %q conflicts with another record", preferred)
	}

	rs.building[key] = preferred

	fields, err := build()
	if err != nil {
		delete(rs.building, key)

		return "", err
	}

	delete(rs.building, key)

	rs.byKey[key] = preferred
	rs.byName[preferred] = key
	rs.order = append(rs.order, recordDef{name: preferred, doc: doc, fields: fields})

	return preferred, nil
}

func (rs *recordSet) ensureModelOutput(schema *model.ModelSchema) (string, error) {
	key := recordKey{typ: schema.Type(), shape: "model_output"}
	name := modelRecordName(schema)
	doc := fmt.Sprintf("%s model record.", schema.Name())

	return rs.ensure(key, name, doc, func() ([]lua.RecordField, error) {
		var fields []lua.RecordField

		for _, field := range schema.Fields() {
			if !field.Lua.Visible {
				continue
			}

			name := field.Lua.Name
			if name == "" {
				name = field.Name
			}

			var (
				typ string
				err error
			)

			if field.Relation != nil {
				typ, err = rs.relationType(field)
			} else {
				typ, err = rs.typeName(field.Type, typeOutput)
			}

			if err != nil {
				return nil, fmt.Errorf("field %s: %w", field.Name, err)
			}

			fields = append(fields, lua.RecordField{Name: name, Type: typ})
		}

		return fields, nil
	})
}

func (rs *recordSet) ensureModelInput(schema *model.ModelSchema, includePrimary bool) (string, error) {
	shape := "model_input"
	suffix := "_input"
	description := "Writable input for %s store."

	if !includePrimary {
		shape = "model_update"
		suffix = "_update"
		description = "Writable input for %s update."
	}

	key := recordKey{typ: schema.Type(), shape: shape}
	name := modelRecordName(schema) + suffix
	doc := fmt.Sprintf(description, schema.Name())

	return rs.ensure(key, name, doc, func() ([]lua.RecordField, error) {
		var fields []lua.RecordField

		for _, field := range schema.Fields() {
			if !field.Lua.Visible || field.Readonly || field.Transient || field.Relation != nil {
				continue
			}

			if !includePrimary && field.Primary {
				continue
			}

			name := field.Lua.Name
			if name == "" {
				name = field.Name
			}

			typ, err := rs.typeName(field.Type, typeInput)
			if err != nil {
				return nil, fmt.Errorf("field %s: %w", field.Name, err)
			}

			fields = append(fields, lua.RecordField{Name: name, Type: typ})
		}

		return fields, nil
	})
}

func (rs *recordSet) ensureGeneric(t reflect.Type, shape, hint string) (string, error) {
	base := derefType(t)
	if base == nil {
		return "any", nil
	}

	if base.Kind() != reflect.Struct || base == timeType {
		return rs.typeName(base, typeOutput)
	}

	if schema, ok := rs.adapter.schemas[base]; ok {
		if shape == "model_update" {
			return rs.ensureModelInput(schema, false)
		}

		if shape == "model_input" {
			return rs.ensureModelInput(schema, true)
		}

		return rs.ensureModelOutput(schema)
	}

	if hint == "" {
		hint = customRecordHint(base, "record")
	}

	key := recordKey{typ: base, shape: "struct"}
	doc := fmt.Sprintf("Lua record for %s.", hint)

	return rs.ensure(key, hint, doc, func() ([]lua.RecordField, error) {
		fields, err := luafieldFor(base)
		if err != nil {
			return nil, err
		}

		out := make([]lua.RecordField, 0, len(fields))

		for _, field := range fields {
			typ, err := rs.typeName(field.Type, typeOutput)
			if err != nil {
				return nil, fmt.Errorf("field %s: %w", field.GoName, err)
			}

			out = append(out, lua.RecordField{Name: field.Name, Type: typ})
		}

		return out, nil
	})
}

func (rs *recordSet) relationType(field model.Field) (string, error) {
	target := field.Relation.Target
	if target == nil {
		return "any", nil
	}

	var (
		name string
		err  error
	)

	if schema, ok := rs.adapter.schemas[target]; ok {
		name, err = rs.ensureModelOutput(schema)
	} else {
		name, err = rs.ensureGeneric(target, "struct", customRecordHint(target, str.SnakeCase(field.Name)+"_record"))
	}

	if err != nil {
		return "", err
	}

	if field.Type.Kind() == reflect.Slice {
		return "{" + name + "}", nil
	}

	return name, nil
}

func (rs *recordSet) typeName(t reflect.Type, mode typeMode) (string, error) {
	if t == nil {
		return "any", nil
	}

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == timeType {
		return "string", nil
	}

	if isBytesType(t) {
		return "string", nil
	}

	switch t.Kind() {
	case reflect.String:
		return "string", nil
	case reflect.Bool:
		return "boolean", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer", nil
	case reflect.Float32, reflect.Float64:
		return "number", nil
	case reflect.Slice, reflect.Array:
		elem, err := rs.typeName(t.Elem(), mode)
		if err != nil {
			return "", err
		}

		return "{" + elem + "}", nil
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return "{string:any}", nil
		}

		elem, err := rs.typeName(t.Elem(), mode)
		if err != nil {
			return "", err
		}

		return "{string:" + elem + "}", nil
	case reflect.Interface:
		return "any", nil
	case reflect.Struct:
		if schema, ok := rs.adapter.schemas[t]; ok {
			if mode == typeInput {
				return rs.ensureModelInput(schema, true)
			}

			return rs.ensureModelOutput(schema)
		}

		if t.Name() == "" {
			return "{string:any}", nil
		}

		return rs.ensureGeneric(t, "struct", str.SnakeCase(t.Name()))
	default:
		return "", fmt.Errorf("unsupported Go type %s", t)
	}
}

func modelRecordName(schema *model.ModelSchema) string {
	name := str.Singular(str.SnakeCase(schema.Name()))
	if name == "" {
		return "model"
	}

	return name
}

func luafieldFor(t reflect.Type) ([]luafield.Field, error) {
	return luafield.ReflectStruct(t)
}

func isBytesType(t reflect.Type) bool {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t != nil && t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8
}
