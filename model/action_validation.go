package model

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jordanbrauer/hex/str"
)

// inputFieldValidation is the cached validation plan for one input field. Path
// is the explicit reflect field index path from the input struct, avoiding
// zog's FieldByName traversal through embedded pointers.
type inputFieldValidation struct {
	path      []int
	goName    string
	name      string
	validator fieldValidator
}

// inputValidation is the cached validation plan for one action input type.
type inputValidation struct {
	fields []inputFieldValidation
}

func newInputValidation(schema *ModelSchema, inputType reflect.Type) *inputValidation {
	base := inputType
	for base != nil && base.Kind() == reflect.Pointer {
		base = base.Elem()
	}

	if base != schema.typ {
		return nil
	}

	fields := make([]inputFieldValidation, 0)

	for i := range schema.fields {
		field := &schema.fields[i]
		if field.Validation.validator == nil {
			continue
		}

		fields = append(fields, inputFieldValidation{
			path:      append([]int(nil), field.Path...),
			goName:    field.GoName,
			name:      field.Name,
			validator: field.Validation.validator,
		})
	}

	if len(fields) == 0 {
		return nil
	}

	return &inputValidation{fields: fields}
}

func rejectQueryType(kind string, actionType reflect.Type) error {
	return walkQueryType(actionType, kind, make(map[reflect.Type]bool))
}

func walkQueryType(t reflect.Type, path string, stack map[reflect.Type]bool) error {
	if t == nil {
		return nil
	}

	if isModelQueryType(t) {
		return fmt.Errorf("%s may not use model.Query[T]", path)
	}

	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
		return walkQueryType(t.Elem(), path, stack)
	case reflect.Map:
		if err := walkQueryType(t.Key(), path, stack); err != nil {
			return err
		}

		return walkQueryType(t.Elem(), path, stack)
	case reflect.Func:
		for i := 0; i < t.NumIn(); i++ {
			if err := walkQueryType(t.In(i), path, stack); err != nil {
				return err
			}
		}

		for i := 0; i < t.NumOut(); i++ {
			if err := walkQueryType(t.Out(i), path, stack); err != nil {
				return err
			}
		}

		return nil
	case reflect.Struct:
		if stack[t] {
			return nil
		}

		stack[t] = true
		defer delete(stack, t)

		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if err := walkQueryType(field.Type, path+"."+field.Name, stack); err != nil {
				return err
			}
		}
	}

	return nil
}

func isModelQueryType(t reflect.Type) bool {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == nil || t.Kind() != reflect.Interface {
		return false
	}

	queryType := reflect.TypeFor[Query[struct{}]]()

	return t.PkgPath() == queryType.PkgPath() && strings.HasPrefix(t.Name(), "Query[")
}

func newCustomInputValidation(schema *ModelSchema, inputType reflect.Type) (*inputValidation, error) {
	if err := rejectQueryType("input", inputType); err != nil {
		return nil, err
	}

	base := inputType
	for base != nil && base.Kind() == reflect.Pointer {
		base = base.Elem()
	}

	if base == schema.typ {
		return newInputValidation(schema, schema.typ), nil
	}

	if base == nil || base.Kind() != reflect.Struct || base == timeType {
		return nil, nil
	}

	fields := make([]inputFieldValidation, 0)
	seen := make(map[string]bool)
	stack := make(map[reflect.Type]bool)

	if err := collectCustomValidationFields(base, nil, &fields, seen, stack); err != nil {
		return nil, err
	}

	if len(fields) == 0 {
		return nil, nil
	}

	return &inputValidation{fields: fields}, nil
}

func collectCustomValidationFields(
	structType reflect.Type,
	prefix []int,
	fields *[]inputFieldValidation,
	seen map[string]bool,
	stack map[reflect.Type]bool,
) error {
	if stack[structType] {
		return fmt.Errorf("cyclic embedded input struct %s", structType.Name())
	}

	stack[structType] = true
	defer delete(stack, structType)

	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)
		if !field.IsExported() {
			continue
		}

		path := append(append([]int(nil), prefix...), i)

		if embedded := embeddedStructType(field); embedded != nil {
			if err := collectCustomValidationFields(embedded, path, fields, seen, stack); err != nil {
				return err
			}

			continue
		}

		if seen[field.Name] {
			return fmt.Errorf("duplicate or ambiguous input field %s", field.Name)
		}

		seen[field.Name] = true

		if err := addCustomFieldValidation(field, path, fields); err != nil {
			return err
		}
	}

	return nil
}

func embeddedStructType(field reflect.StructField) reflect.Type {
	if !field.Anonymous {
		return nil
	}

	embedded := field.Type
	for embedded.Kind() == reflect.Pointer {
		embedded = embedded.Elem()
	}

	if embedded.Kind() != reflect.Struct || embedded == timeType {
		return nil
	}

	return embedded
}

func addCustomFieldValidation(
	field reflect.StructField,
	path []int,
	fields *[]inputFieldValidation,
) error {
	rules, err := parseValidateRules(field.Tag)
	if err != nil {
		return fmt.Errorf("field %s: %w", field.Name, err)
	}

	if len(rules) == 0 {
		return nil
	}

	validation, err := buildValidation(field.Type, rules, false)
	if err != nil {
		return fmt.Errorf("field %s: %w", field.Name, err)
	}

	if validation.Schema == nil || validation.validator == nil {
		return nil
	}

	*fields = append(*fields, inputFieldValidation{
		path:      append([]int(nil), path...),
		goName:    field.Name,
		name:      str.SnakeCase(field.Name),
		validator: validation.validator,
	})

	return nil
}

func (v *inputValidation) validate(_ *ModelSchema, value any) []FieldError {
	if v == nil || len(v.fields) == 0 {
		return nil
	}

	root := reflect.ValueOf(value)
	if !root.IsValid() {
		return []FieldError{{Code: "required", Message: "input is required"}}
	}

	if root.Kind() == reflect.Pointer {
		if root.IsNil() {
			return []FieldError{{Code: "required", Message: "input is required"}}
		}

		root = root.Elem()
	}

	if root.Kind() != reflect.Struct {
		return nil
	}

	fields := make([]FieldError, 0)

	for _, field := range v.fields {
		fieldValue := valueAtPath(root, field.path)
		issues := field.validator(fieldValue)

		for _, issue := range issues {
			message := issue.Message
			if message == "" {
				message = string(issue.Code)
			}

			path := make([]string, 0, 1+len(issue.Path))
			path = append(path, field.name)
			if len(issue.Path) > 0 {
				path = append(path, issue.Path...)
			}

			fields = append(fields, FieldError{
				Field:   field.name,
				Path:    path,
				Code:    string(issue.Code),
				Message: message,
			})
		}
	}

	return fields
}

// valueAtPath resolves an explicit field index path. A nil embedded pointer on
// the path yields an invalid Value so the field validator treats the promoted
// field as its zero value instead of panicking.
func valueAtPath(root reflect.Value, path []int) reflect.Value {
	current := root

	for _, index := range path {
		for current.IsValid() && current.Kind() == reflect.Pointer {
			if current.IsNil() {
				return reflect.Value{}
			}

			current = current.Elem()
		}

		if !current.IsValid() || current.Kind() != reflect.Struct || index >= current.NumField() {
			return reflect.Value{}
		}

		current = current.Field(index)
	}

	return current
}

func validateActionInput(schema *ModelSchema, action Action, input any) error {
	if action.validation == nil {
		return nil
	}

	fields := action.validation.validate(schema, input)
	if len(fields) == 0 {
		return nil
	}

	return newValidationError(schema.Name(), action.Name, fields)
}
