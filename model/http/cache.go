package modelhttp

import (
	"reflect"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

// prepareEncoding precomputes the immutable encoding metadata used by response
// projection: catalog models, reflectable relation targets, custom output
// structs, and the generic httpfield field lists for non-model structs. This
// keeps request handling free of reflection discovery for known types.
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

	for _, plan := range a.routes {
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
