// Package httpfield reflects the HTTP-facing field metadata of arbitrary Go
// structs (custom action inputs and outputs) from their httpx and validate
// tags. It is an internal helper shared by hex/model/http and hex/model/openapi
// so request binding and OpenAPI schema generation agree on names and input
// locations. Model structs themselves use the cached metadata in hex/model.
package httpfield

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/str"
)

// Location identifies where an HTTP field is bound in a request.
type Location string

const (
	// Body binds the field from the JSON request body.
	Body Location = "body"
	// Query binds the field from a URL query parameter.
	Query Location = "query"
	// Header binds the field from an HTTP request header.
	Header Location = "header"
	// Path binds the field from a URL path parameter.
	Path Location = "path"
)

// Field is the reflected HTTP surface metadata for one struct field.
type Field struct {
	// GoName is the Go struct field name.
	GoName string
	// Name is the HTTP/JSON name from the httpx tag or snake_case default.
	Name string
	// Location is where the field binds or projects in HTTP requests.
	Location Location
	// Type is the field's declared Go type.
	Type reflect.Type
	// Path is the reflect field index path from the root struct.
	Path []int
	// Rules are the parsed validate tag rules for the field.
	Rules []model.ValidationRule
}

// ReflectStruct returns the visible HTTP fields of a struct type in
// declaration order, flattening embedded structs and honouring httpx names,
// visibility ("-"), and optional query:/header:/path:/body: location prefixes.
func ReflectStruct(t reflect.Type) ([]Field, error) {
	if t == nil {
		return nil, fmt.Errorf("httpfield: nil type")
	}

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("httpfield: %s is not a struct", t)
	}

	if t == reflect.TypeOf(time.Time{}) {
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

func walk(
	t reflect.Type,
	prefix []int,
	stack map[reflect.Type]bool,
	out *[]Field,
) error {
	if stack[t] {
		return fmt.Errorf("httpfield: cyclic embedded struct %s", t.Name())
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
		name, location, visible, err := parseHTTPX(structField.Tag, defaultName)
		if err != nil {
			return fmt.Errorf("field %s: %w", structField.Name, err)
		}

		fields := *out
		if duplicateField(fields, structField.Name, name, visible) {
			return fmt.Errorf("httpfield: duplicate HTTP field %q on %s", name, structField.Name)
		}

		if !visible {
			continue
		}

		rules, err := parseValidateRules(structField.Tag)
		if err != nil {
			return fmt.Errorf("field %s: %w", structField.Name, err)
		}

		*out = append(*out, Field{
			GoName:   structField.Name,
			Name:     name,
			Location: location,
			Type:     structField.Type,
			Path:     path,
			Rules:    rules,
		})
	}

	return nil
}

func duplicateField(fields []Field, goName, name string, visible bool) bool {
	for _, field := range fields {
		if field.GoName == goName {
			return true
		}

		if visible && field.Name == name {
			return true
		}
	}

	return false
}

func embeddedStruct(field reflect.StructField) reflect.Type {
	if !field.Anonymous {
		return nil
	}

	inner := field.Type
	for inner.Kind() == reflect.Pointer {
		inner = inner.Elem()
	}

	if inner.Kind() != reflect.Struct || inner == reflect.TypeOf(time.Time{}) {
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

func parseHTTPX(tag reflect.StructTag, defaultName string) (string, Location, bool, error) {
	raw, ok := tag.Lookup("httpx")
	if !ok || strings.TrimSpace(raw) == "" {
		return defaultName, Body, true, nil
	}

	raw = strings.TrimSpace(raw)
	if raw == "-" {
		return "", Body, false, nil
	}

	location := Body
	original := raw

	for _, candidate := range []Location{Body, Query, Header, Path} {
		prefix := string(candidate) + ":"
		if rest, found := strings.CutPrefix(raw, prefix); found {
			location = candidate
			raw = rest
			break
		}
	}

	if !validName(raw) {
		return "", Body, false, fmt.Errorf("invalid httpx tag %q: expected a name, '-' or <query|header|path|body>:<name>", original)
	}

	return raw, location, true, nil
}

func validName(name string) bool {
	if name == "" {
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

func parseValidateRules(tag reflect.StructTag) ([]model.ValidationRule, error) {
	raw, ok := tag.Lookup("validate")
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	var rules []model.ValidationRule

	for _, part := range strings.Split(raw, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			return nil, fmt.Errorf("invalid validate tag %q: empty rule", raw)
		}

		name, value, hasValue := strings.Cut(token, "=")
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("invalid validate rule %q: empty name", token)
		}

		if hasValue {
			value = strings.TrimSpace(value)
			if value == "" {
				return nil, fmt.Errorf("invalid validate rule %q: %s requires a value", token, name)
			}
		}

		rules = append(rules, model.ValidationRule{Name: name, Value: value})
	}

	return rules, nil
}
