package modelmcp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

func buildInputSchema(plan toolPlan) (mcp.ToolInputSchema, error) {
	switch plan.action.Kind {
	case model.ActionKindIndex:
		limit := schemaForType(reflect.TypeFor[int](), nil)
		limit["description"] = "Maximum number of records to return."

		offset := schemaForType(reflect.TypeFor[int](), nil)
		offset["description"] = "Number of records to skip."

		filters := indexFiltersSchema(plan.schema)
		sorts := schemaForType(reflect.TypeFor[[]string](), nil)
		sorts["description"] = "Sort by an allowlisted query field; prefix with '-' for descending."

		include := schemaForType(reflect.TypeFor[[]string](), nil)
		include["description"] = "Eager-load declared relations by name."

		return objectSchema(map[string]any{
			"limit":   limit,
			"offset":  offset,
			"filters": filters,
			"sorts":   sorts,
			"include": include,
		}, nil), nil
	case model.ActionKindShow:
		props := map[string]any{
			plan.primaryName: schemaForType(plan.primary.Type, plan.primary.Validation.Rules),
		}
		include := schemaForType(reflect.TypeFor[[]string](), nil)
		include["description"] = "Eager-load declared relations by name."
		props["include"] = include

		return objectSchema(props, []string{plan.primaryName}), nil
	case model.ActionKindDestroy:
		props := map[string]any{
			plan.primaryName: schemaForType(plan.primary.Type, plan.primary.Validation.Rules),
		}

		return objectSchema(props, []string{plan.primaryName}), nil
	case model.ActionKindStore:
		return modelInputSchema(plan, false), nil
	case model.ActionKindUpdate:
		return modelInputSchema(plan, true), nil
	case model.ActionKindCustom:
		return customInputSchema(plan), nil
	default:
		return mcp.ToolInputSchema{}, fmt.Errorf("unsupported action kind %q", plan.action.Kind)
	}
}

func buildOutputSchema(plan toolPlan) (json.RawMessage, error) {
	if plan.action.Kind != model.ActionKindIndex {
		return nil, nil
	}

	page := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"items": map[string]any{
				"type":  "array",
				"items": schemaForType(plan.schema.Type(), nil),
			},
			"total":  map[string]any{"type": "integer", "format": "int32"},
			"limit":  map[string]any{"type": "integer", "format": "int32"},
			"offset": map[string]any{"type": "integer", "format": "int32"},
		},
		"required": []string{"items", "total", "limit", "offset"},
	}

	raw, err := json.Marshal(page)
	if err != nil {
		return nil, fmt.Errorf("render page output schema: %w", err)
	}

	return raw, nil
}

func indexFiltersSchema(schema *model.ModelSchema) map[string]any {
	properties := make(map[string]any)
	for _, field := range schema.QueryableFields() {
		properties[field.Query.Name] = schemaForType(field.Type, nil)
	}

	return map[string]any{
		"type":                 "object",
		"description":          "Filter records by allowlisted query field equality.",
		"properties":           properties,
		"additionalProperties": false,
	}
}

func modelInputSchema(plan toolPlan, update bool) mcp.ToolInputSchema {
	props := make(map[string]any)
	required := make([]string, 0)
	requiredSet := make(map[string]bool)

	if update {
		props[plan.primaryName] = schemaForType(plan.primary.Type, plan.primary.Validation.Rules)
		required = append(required, plan.primaryName)
		requiredSet[plan.primaryName] = true
	}

	for _, field := range plan.schema.Fields() {
		if !field.HTTPX.Visible || field.Readonly || field.Transient || field.Relation != nil {
			continue
		}

		if update && field.Primary {
			continue
		}

		props[field.HTTPX.Name] = schemaForType(field.Type, field.Validation.Rules)

		if hasRule(field.Validation.Rules, "required") && !requiredSet[field.HTTPX.Name] {
			required = append(required, field.HTTPX.Name)
			requiredSet[field.HTTPX.Name] = true
		}
	}

	return objectSchema(props, required)
}

func customInputSchema(plan toolPlan) mcp.ToolInputSchema {
	if plan.inputBase != nil && plan.inputBase.Kind() == reflect.Struct && plan.inputBase != timeType {
		props := make(map[string]any, len(plan.httpFields))
		required := make([]string, 0)

		for _, field := range plan.httpFields {
			props[field.Name] = schemaForType(field.Type, field.Rules)

			if hasRule(field.Rules, "required") {
				required = append(required, field.Name)
			}
		}

		return objectSchema(props, required)
	}

	return objectSchema(map[string]any{
		"value": schemaForType(plan.action.InputType, nil),
	}, nil)
}

func objectSchema(props map[string]any, required []string) mcp.ToolInputSchema {
	if props == nil {
		props = make(map[string]any)
	}

	return mcp.ToolInputSchema{
		Type:       "object",
		Properties: props,
		Required:   required,
	}
}

func schemaForType(t reflect.Type, rules []model.ValidationRule) map[string]any {
	return schemaForTypeStack(t, rules, make(map[reflect.Type]bool))
}

func schemaForTypeStack(t reflect.Type, rules []model.ValidationRule, stack map[reflect.Type]bool) map[string]any {
	if t == nil {
		return map[string]any{}
	}

	if t.Kind() == reflect.Pointer {
		inner := schemaForTypeStack(t.Elem(), rules, stack)
		if hasRule(rules, "required") {
			return inner
		}

		return nullableSchema(inner)
	}

	if t == timeType {
		return map[string]any{"type": "string", "format": "date-time"}
	}

	if isBytesType(t) {
		return map[string]any{"type": "string", "format": "byte"}
	}

	switch t.Kind() {
	case reflect.String:
		schema := map[string]any{"type": "string"}
		applyStringRules(schema, rules)

		return schema
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		schema := map[string]any{"type": "integer", "format": intFormat(t)}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		schema := map[string]any{"type": "integer", "format": intFormat(t)}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Float32:
		schema := map[string]any{"type": "number", "format": "float"}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Float64:
		schema := map[string]any{"type": "number", "format": "double"}
		applyNumberRules(schema, rules, t.Kind())

		return schema
	case reflect.Slice, reflect.Array:
		schema := map[string]any{
			"type":  "array",
			"items": schemaForTypeStack(t.Elem(), nil, stack),
		}
		applySliceRules(schema, rules)

		return schema
	case reflect.Map:
		schema := map[string]any{"type": "object"}
		if t.Elem().Kind() == reflect.Interface {
			schema["additionalProperties"] = true
		} else {
			schema["additionalProperties"] = schemaForTypeStack(t.Elem(), nil, stack)
		}

		return schema
	case reflect.Interface:
		return map[string]any{}
	case reflect.Struct:
		return schemaForStructType(t, stack)
	default:
		return map[string]any{}
	}
}

func schemaForStructType(t reflect.Type, stack map[reflect.Type]bool) map[string]any {
	if stack[t] {
		return map[string]any{"type": "object"}
	}

	stack[t] = true
	defer delete(stack, t)

	fields, err := httpfield.ReflectStruct(t)
	if err != nil {
		return map[string]any{"type": "object"}
	}

	props := make(map[string]any, len(fields))
	required := make([]string, 0)

	for _, field := range fields {
		props[field.Name] = schemaForTypeStack(field.Type, field.Rules, stack)

		if hasRule(field.Rules, "required") {
			required = append(required, field.Name)
		}
	}

	return objectSchemaMap(props, required)
}

func objectSchemaMap(props map[string]any, required []string) map[string]any {
	schema := map[string]any{
		"type":       "object",
		"properties": props,
	}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

func nullableSchema(inner map[string]any) map[string]any {
	if inner == nil {
		return map[string]any{"type": "null"}
	}

	if ref, ok := inner["$ref"]; ok && ref != nil {
		return map[string]any{"anyOf": []any{inner, map[string]any{"type": "null"}}}
	}

	if _, hasAnyOf := inner["anyOf"]; hasAnyOf {
		return map[string]any{"anyOf": []any{inner, map[string]any{"type": "null"}}}
	}

	switch typed := inner["type"].(type) {
	case string:
		inner["type"] = []string{typed, "null"}

		return inner
	case []string:
		inner["type"] = append(append([]string(nil), typed...), "null")

		return inner
	default:
		return map[string]any{"anyOf": []any{inner, map[string]any{"type": "null"}}}
	}
}

func intFormat(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int64, reflect.Uint64:
		return "int64"
	default:
		return "int32"
	}
}

func applyStringRules(schema map[string]any, rules []model.ValidationRule) {
	for _, rule := range rules {
		switch rule.Name {
		case "oneof":
			values := strings.Fields(rule.Value)
			if len(values) > 0 {
				schema["enum"] = values
			}
		case "email":
			schema["format"] = "email"
		case "url":
			schema["format"] = "uri"
		case "uuid":
			schema["format"] = "uuid"
		case "min":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["minLength"] = n
			}
		case "max":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["maxLength"] = n
			}
		case "len":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["minLength"] = n
				schema["maxLength"] = n
			}
		}
	}
}

func applyNumberRules(schema map[string]any, rules []model.ValidationRule, kind reflect.Kind) {
	for _, rule := range rules {
		if rule.Name == "oneof" {
			applyNumberEnum(schema, rule.Value, kind)
			continue
		}

		applyNumberBound(schema, rule)
	}
}

func applyNumberEnum(schema map[string]any, value string, kind reflect.Kind) {
	enum := make([]any, 0)

	for _, item := range strings.Fields(value) {
		if parsed := parseEnumNumber(item, kind); parsed != nil {
			enum = append(enum, parsed)
		}
	}

	if len(enum) > 0 {
		schema["enum"] = enum
	}
}

func applyNumberBound(schema map[string]any, rule model.ValidationRule) {
	switch rule.Name {
	case "min", "gte", "gt":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema["minimum"] = n
		}
	case "max", "lte", "lt":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema["maximum"] = n
		}
	case "eq":
		if n, err := strconv.ParseFloat(rule.Value, 64); err == nil {
			schema["minimum"] = n
			schema["maximum"] = n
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

func applySliceRules(schema map[string]any, rules []model.ValidationRule) {
	for _, rule := range rules {
		switch rule.Name {
		case "min":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["minItems"] = n
			}
		case "max":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["maxItems"] = n
			}
		case "len":
			if n, err := nonNegativeInt(rule.Value); err == nil {
				schema["minItems"] = n
				schema["maxItems"] = n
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

func isBytesType(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8
}
