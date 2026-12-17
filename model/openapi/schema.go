package openapi

import (
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

var (
	timeType  = reflect.TypeFor[time.Time]()
	bytesType = reflect.TypeFor[[]byte]()
)

type problemComponent struct{}
type fieldErrorComponent struct{}

// SchemaForModel returns a reference to the output component schema for
// schema, registering it and any relation targets on first use.
func (b *Builder) SchemaForModel(schema *model.ModelSchema) *Schema {
	return b.modelComponent(schema, modeOutput)
}

// InputSchemaForModel returns a reference to the writable request component
// schema for schema. Readonly, transient, relation, and hidden fields are
// excluded.
func (b *Builder) InputSchemaForModel(schema *model.ModelSchema) *Schema {
	return b.modelComponent(schema, modeInput)
}

// SchemaForField returns an inline schema for one model field, including
// validation-derived enum, format, and bounds metadata.
func (b *Builder) SchemaForField(field model.Field) *Schema {
	return b.fieldSchema(field)
}

// SchemaForRules returns an inline schema for t with validation rules applied.
func (b *Builder) SchemaForRules(t reflect.Type, rules []model.ValidationRule) *Schema {
	return b.schemaForTypeRules(t, rules)
}

// SchemaForType returns a schema for t. Named struct types are registered as
// reusable components and returned by reference.
func (b *Builder) SchemaForType(t reflect.Type) *Schema {
	return b.schemaForTypeRules(t, nil)
}

// SchemaForCustomInput returns the request body schema for a custom action
// input type. Only visible body fields are included; query/header/path fields
// become operation parameters instead.
func (b *Builder) SchemaForCustomInput(t reflect.Type) *Schema {
	base := derefType(t)
	if base == nil || base.Kind() != reflect.Struct || base == timeType {
		return b.schemaForTypeRules(t, nil)
	}

	fields := b.customFields(base)
	body := make([]httpfield.Field, 0, len(fields))
	for _, field := range fields {
		if field.Location == httpfield.Body {
			body = append(body, field)
		}
	}

	if base.Name() == "" {
		return b.objectFromHTTPFields(body)
	}

	key := schemaKey{typ: base, mode: modeCustomInput}
	preferred := base.Name()
	if !strings.HasSuffix(strings.ToLower(preferred), "input") {
		preferred += "Input"
	}

	return b.ensureComponent(key, preferred, func(component *Schema) {
		b.populateFromHTTPFields(component, body)
	})
}

// SchemaForCustomOutput returns the response schema for a custom action output
// type. Named struct types are registered as reusable components.
func (b *Builder) SchemaForCustomOutput(t reflect.Type) *Schema {
	base := derefType(t)
	if base == nil || base.Kind() != reflect.Struct || base == timeType {
		return b.schemaForTypeRules(t, nil)
	}

	fields := b.customFields(base)
	if base.Name() == "" {
		return b.objectFromHTTPFields(fields)
	}

	if schema := b.modelSchemaForType(base); schema != nil && b.catalogHas(base) {
		return b.modelComponent(schema, modeOutput)
	}

	key := schemaKey{typ: base, mode: modeCustomOutput}

	return b.ensureComponent(key, base.Name(), func(component *Schema) {
		b.populateFromHTTPFields(component, fields)
	})
}

// ProblemSchema returns a reference to the RFC 9457 problem+json component
// schema, registering Problem and FieldError on first use.
func (b *Builder) ProblemSchema() *Schema {
	if b.problem == "" {
		fieldKey := schemaKey{typ: reflect.TypeFor[fieldErrorComponent](), mode: modeCustomOutput}
		b.fieldError = b.reserveName(fieldKey, "FieldError")
		fieldComponent := &Schema{
			Type: "object",
			Properties: map[string]*Schema{
				"field":   {Type: "string"},
				"path":    {Type: "array", Items: &Schema{Type: "string"}},
				"code":    {Type: "string"},
				"message": {Type: "string"},
			},
			Required: []string{"field", "message"},
		}
		b.doc.Components.Schemas[b.fieldError] = fieldComponent

		problemKey := schemaKey{typ: reflect.TypeFor[problemComponent](), mode: modeCustomOutput}
		b.problem = b.reserveName(problemKey, "Problem")
		problemComponentSchema := &Schema{
			Type: "object",
			Properties: map[string]*Schema{
				"type":       {Type: "string", Format: "uri-reference"},
				"title":      {Type: "string"},
				"status":     {Type: "integer", Format: "int32"},
				"detail":     {Type: "string"},
				"instance":   {Type: "string"},
				"code":       {Type: "string"},
				"kind":       {Type: "string"},
				"retryable":  {Type: "boolean"},
				"fields":     {Type: "array", Items: Ref(b.fieldError)},
				"attrs":      {Type: "object", AdditionalProperties: true},
				"details":    {Type: "object", AdditionalProperties: true},
				"model":      {Type: "string"},
				"action":     {Type: "string"},
				"request_id": {Type: "string"},
				"trace_id":   {Type: "string"},
			},
			Required: []string{"type", "title", "status"},
		}
		b.doc.Components.Schemas[b.problem] = problemComponentSchema
	}

	return Ref(b.problem)
}

func (b *Builder) catalogHas(t reflect.Type) bool {
	if b.catalog == nil {
		return false
	}

	_, ok := b.catalog.Schema(t)

	return ok
}

func (b *Builder) modelComponent(schema *model.ModelSchema, mode schemaMode) *Schema {
	if schema == nil {
		return &Schema{Type: "object"}
	}

	key := schemaKey{typ: schema.Type(), mode: mode}
	if name, ok := b.components[key]; ok {
		return Ref(name)
	}

	preferred := schema.Name()
	if mode == modeInput {
		preferred += "Input"
	}

	return b.ensureComponent(key, preferred, func(component *Schema) {
		for _, field := range schema.Fields() {
			if !field.HTTPX.Visible {
				continue
			}

			if mode == modeInput && !writableField(field) {
				continue
			}

			prop := b.fieldSchema(field)
			if mode == modeOutput && (field.Readonly || field.Transient || field.Relation != nil) {
				prop.ReadOnly = true
			}

			component.Properties[field.HTTPX.Name] = prop

			if hasRule(field.Validation.Rules, "required") {
				component.Required = append(component.Required, field.HTTPX.Name)
			}
		}
	})
}

func writableField(field model.Field) bool {
	return field.HTTPX.Visible && !field.Readonly && !field.Transient && field.Relation == nil
}

func (b *Builder) fieldSchema(field model.Field) *Schema {
	if field.Relation != nil {
		return b.relationSchema(field)
	}

	return b.schemaForTypeRules(field.Type, field.Validation.Rules)
}

func (b *Builder) relationSchema(field model.Field) *Schema {
	target := field.Relation.Target

	var ref *Schema
	if schema := b.modelSchemaForType(target); schema != nil {
		ref = b.modelComponent(schema, modeOutput)
	} else {
		ref = b.genericStructRef(target)
	}

	if field.Type.Kind() == reflect.Slice {
		return &Schema{Type: "array", Items: ref}
	}

	if field.Type.Kind() == reflect.Pointer {
		return &Schema{AnyOf: []*Schema{ref, {Type: "null"}}}
	}

	return ref
}

func (b *Builder) genericStructRef(t reflect.Type) *Schema {
	base := derefType(t)
	if base == nil || base.Kind() != reflect.Struct || base == timeType {
		return b.schemaForTypeRules(t, nil)
	}

	if schema := b.modelSchemaForType(base); schema != nil && b.catalogHas(base) {
		return b.modelComponent(schema, modeOutput)
	}

	fields := b.customFields(base)
	if base.Name() == "" {
		return b.objectFromHTTPFields(fields)
	}

	key := schemaKey{typ: base, mode: modeCustomOutput}

	return b.ensureComponent(key, base.Name(), func(component *Schema) {
		b.populateFromHTTPFields(component, fields)
	})
}

func (b *Builder) customFields(t reflect.Type) []httpfield.Field {
	fields, err := httpfield.ReflectStruct(t)
	if err != nil {
		return nil
	}

	return fields
}

func (b *Builder) objectFromHTTPFields(fields []httpfield.Field) *Schema {
	object := &Schema{Type: "object", Properties: make(map[string]*Schema)}
	b.populateFromHTTPFields(object, fields)

	return object
}

func (b *Builder) populateFromHTTPFields(component *Schema, fields []httpfield.Field) {
	for _, field := range fields {
		component.Properties[field.Name] = b.schemaForTypeRules(field.Type, field.Rules)
		if hasRule(field.Rules, "required") {
			component.Required = append(component.Required, field.Name)
		}
	}
}

func (b *Builder) schemaForTypeRules(t reflect.Type, rules []model.ValidationRule) *Schema {
	if t == nil {
		return &Schema{}
	}

	if t.Kind() == reflect.Pointer {
		inner := b.schemaForTypeRules(t.Elem(), rules)
		if hasRule(rules, "required") {
			return inner
		}

		return nullableSchema(inner)
	}

	if t == timeType {
		return &Schema{Type: "string", Format: "date-time"}
	}

	if t == bytesType || (t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8) {
		return &Schema{Type: "string", Format: "byte"}
	}

	switch t.Kind() {
	case reflect.String:
		schema := &Schema{Type: "string"}
		applyStringRules(schema, rules)

		return schema
	case reflect.Bool:
		return &Schema{Type: "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		schema := &Schema{Type: "integer", Format: intFormat(t)}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		schema := &Schema{Type: "integer", Format: intFormat(t)}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Float32:
		schema := &Schema{Type: "number", Format: "float"}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Float64:
		schema := &Schema{Type: "number", Format: "double"}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Slice, reflect.Array:
		schema := &Schema{Type: "array", Items: b.schemaForTypeRules(t.Elem(), nil)}
		applySliceRules(schema, rules)

		return schema
	case reflect.Map:
		return mapSchema(b, t, rules)
	case reflect.Interface:
		return &Schema{}
	case reflect.Struct:
		if schema := b.modelSchemaForType(t); schema != nil && b.catalogHas(t) {
			return b.modelComponent(schema, modeOutput)
		}

		return b.genericStructRef(t)
	default:
		return &Schema{}
	}
}

func mapSchema(b *Builder, t reflect.Type, rules []model.ValidationRule) *Schema {
	schema := &Schema{Type: "object"}
	if t.Elem().Kind() == reflect.Interface {
		schema.AdditionalProperties = true

		return schema
	}

	schema.AdditionalProperties = b.schemaForTypeRules(t.Elem(), nil)

	return schema
}

func nullableSchema(inner *Schema) *Schema {
	if inner == nil {
		return &Schema{Type: []string{"null"}}
	}

	if inner.Ref != "" || len(inner.AnyOf) > 0 || inner.Type == nil {
		return &Schema{AnyOf: []*Schema{inner, {Type: "null"}}}
	}

	switch typed := inner.Type.(type) {
	case string:
		inner.Type = []string{typed, "null"}
	case []string:
		inner.Type = append(append([]string(nil), typed...), "null")
	default:
		return &Schema{AnyOf: []*Schema{inner, {Type: "null"}}}
	}

	return inner
}

func intFormat(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int64, reflect.Uint64:
		return "int64"
	default:
		return "int32"
	}
}

func applyStringRules(schema *Schema, rules []model.ValidationRule) {
	for _, rule := range rules {
		switch rule.Name {
		case "oneof":
			for _, value := range strings.Fields(rule.Value) {
				schema.Enum = append(schema.Enum, value)
			}
		case "email":
			schema.Format = "email"
		case "url":
			schema.Format = "uri"
		case "uuid":
			schema.Format = "uuid"
		case "min":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MinLength = &n
			}
		case "max":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MaxLength = &n
			}
		case "len":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MinLength = &n
				schema.MaxLength = &n
			}
		}
	}
}

func applyNumberRules(schema *Schema, rules []model.ValidationRule, kind reflect.Kind) {
	for _, rule := range rules {
		if rule.Name == "oneof" {
			applyNumberEnum(schema, rule.Value, kind)
			continue
		}

		applyNumberBound(schema, rule)
	}
}

func applyNumberEnum(schema *Schema, value string, kind reflect.Kind) {
	for _, item := range strings.Fields(value) {
		parsed := parseEnumNumber(item, kind)
		if parsed != nil {
			schema.Enum = append(schema.Enum, parsed)
		}
	}
}

func applyNumberBound(schema *Schema, rule model.ValidationRule) {
	switch rule.Name {
	case "min", "gte", "gt":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema.Minimum = &n
		}
	case "max", "lte", "lt":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema.Maximum = &n
		}
	case "eq":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema.Minimum = &n
			schema.Maximum = &n
		}
	}
}

func parseEnumNumber(value string, kind reflect.Kind) any {
	switch kind {
	case reflect.Float32, reflect.Float64:
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return nil
		}

		return parsed
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return nil
		}

		return parsed
	default:
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil
		}

		return parsed
	}
}

func applySliceRules(schema *Schema, rules []model.ValidationRule) {
	for _, rule := range rules {
		switch rule.Name {
		case "min":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MinItems = &n
			}
		case "max":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MaxItems = &n
			}
		case "len":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema.MinItems = &n
				schema.MaxItems = &n
			}
		}
	}
}

func nonNegativeInt(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0, strconv.ErrSyntax
	}

	return n, nil
}

func hasRule(rules []model.ValidationRule, name string) bool {
	for _, rule := range rules {
		if rule.Name == name {
			return true
		}
	}

	return false
}

func derefType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}
