// Package clifield reflects the CLI-facing field metadata of arbitrary Go
// structs (custom action inputs and outputs, relation targets outside the
// model catalog) from their cli tags. It is an internal helper shared by
// hex/model/cli so command flag registration, input binding, and output
// encoding agree on names and visibility.
package clifield

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/str"
)

// Field is the reflected CLI surface metadata for one struct field.
type Field struct {
	// GoName is the Go struct field name.
	GoName string
	// Name is the CLI-visible name from the cli tag or the snake_case default.
	Name string
	// Type is the field's declared Go type.
	Type reflect.Type
	// Path is the reflect field index path from the root struct.
	Path []int
}

var timeType = reflect.TypeFor[time.Time]()

// ReflectStruct returns the visible CLI fields of a struct type in
// declaration order, flattening embedded structs and honouring cli names and
// visibility ("-"). model:"-" hides a field from every surface and is skipped
// too.
func ReflectStruct(t reflect.Type) ([]Field, error) {
	if t == nil {
		return nil, fmt.Errorf("clifield: nil type")
	}

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("clifield: %s is not a struct", t)
	}

	if t == timeType {
		return nil, nil
	}

	var (
		fields []Field
		stack  = make(map[reflect.Type]bool)
	)

	if err := walk(t, nil, stack, &fields); err != nil {
		return nil, err
	}

	return fields, nil
}

// Lookup resolves a field at an explicit index path. It returns an invalid
// Value when a pointer along the path is nil.
func Lookup(root reflect.Value, path []int) reflect.Value {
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

// SettableAt resolves a settable field at an explicit index path, allocating
// nil embedded pointers along the way.
func SettableAt(root reflect.Value, path []int) (reflect.Value, error) {
	current := root

	for _, index := range path {
		for current.Kind() == reflect.Pointer {
			if current.IsNil() {
				if !current.CanSet() {
					return reflect.Value{}, fmt.Errorf("cannot allocate embedded pointer %s", current.Type())
				}

				current.Set(reflect.New(current.Type().Elem()))
			}

			current = current.Elem()
		}

		if current.Kind() != reflect.Struct || index >= current.NumField() {
			return reflect.Value{}, fmt.Errorf("invalid field path")
		}

		current = current.Field(index)
	}

	if !current.IsValid() || !current.CanSet() {
		return reflect.Value{}, fmt.Errorf("field is not settable")
	}

	return current, nil
}

func walk(
	t reflect.Type,
	prefix []int,
	stack map[reflect.Type]bool,
	out *[]Field,
) error {
	if stack[t] {
		return fmt.Errorf("clifield: cyclic embedded struct %s", t.Name())
	}

	stack[t] = true
	defer delete(stack, t)

	for i := 0; i < t.NumField(); i++ {
		structField := t.Field(i)
		if !structField.IsExported() {
			continue
		}

		if raw, ok := structField.Tag.Lookup("model"); ok && strings.TrimSpace(raw) == "-" {
			continue
		}

		path := appendIndex(prefix, i)

		if inner := embeddedStruct(structField); inner != nil {
			if err := walk(inner, path, stack, out); err != nil {
				return err
			}

			continue
		}

		defaultName := str.SnakeCase(structField.Name)
		name, visible, err := parseCLI(structField.Tag, defaultName)
		if err != nil {
			return fmt.Errorf("field %s: %w", structField.Name, err)
		}

		if !visible {
			continue
		}

		if duplicateField(*out, structField.Name, name) {
			return fmt.Errorf("clifield: duplicate CLI field %q on %s", name, structField.Name)
		}

		*out = append(*out, Field{
			GoName: structField.Name,
			Name:   name,
			Type:   structField.Type,
			Path:   path,
		})
	}

	return nil
}

func duplicateField(fields []Field, goName, name string) bool {
	for _, field := range fields {
		if field.GoName == goName || field.Name == name {
			return true
		}
	}

	return false
}

func embeddedStruct(field reflect.StructField) reflect.Type {
	if !field.Anonymous {
		return nil
	}

	if raw, ok := field.Tag.Lookup("cli"); ok && strings.TrimSpace(raw) != "" {
		return nil
	}

	inner := field.Type
	for inner.Kind() == reflect.Pointer {
		inner = inner.Elem()
	}

	if inner.Kind() != reflect.Struct || inner == timeType {
		return nil
	}

	return inner
}

func appendIndex(prefix []int, index int) []int {
	path := make([]int, len(prefix)+1)
	copy(path, prefix)
	path[len(prefix)] = index

	return path
}

func parseCLI(tag reflect.StructTag, defaultName string) (string, bool, error) {
	raw, ok := tag.Lookup("cli")
	if !ok || strings.TrimSpace(raw) == "" {
		return defaultName, true, nil
	}

	raw = strings.TrimSpace(raw)
	if raw == "-" {
		return "", false, nil
	}

	if !validName(raw) {
		return "", false, fmt.Errorf("invalid cli tag %q: expected a name or '-'", raw)
	}

	return raw, true, nil
}

func validName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}

	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '_', r == '-':
			continue
		default:
			return false
		}
	}

	return true
}
