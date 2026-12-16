package model

import (
	"reflect"

	"github.com/Oudwins/zog"
	"github.com/jordanbrauer/hex/validate"
)

// fieldValidator validates one already-typed field value and returns zog
// issues with an empty path; the input validation plan supplies the field
// path/name context.
type fieldValidator func(value reflect.Value) validate.Issues

// schemaFieldValidator adapts a built hex/validate (zog) schema into a
// per-field validator. The extra pointer wrapper lets every schema kind
// (including named-type custom schemas) validate through zog's exported
// PointerSchema.Validate without relying on StructSchema field-name traversal,
// so flattened embedded pointers and duplicate promoted names are handled by
// the caller's explicit field paths instead of zog reflection.
func schemaFieldValidator(fieldType reflect.Type, schema validate.Schema) fieldValidator {
	return func(value reflect.Value) validate.Issues {
		holder := reflect.New(fieldType)
		if value.IsValid() {
			switch {
			case value.Type().AssignableTo(fieldType):
				holder.Elem().Set(value)
			case value.Type().ConvertibleTo(fieldType):
				holder.Elem().Set(value.Convert(fieldType))
			}
		}

		outer := reflect.New(reflect.PointerTo(fieldType))
		outer.Elem().Set(holder)

		return zog.Ptr(schema).Validate(outer.Interface())
	}
}
