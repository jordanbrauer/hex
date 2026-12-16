package model

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zconst"
	"github.com/jordanbrauer/hex/validate"
)

// buildValidation checks rule compatibility with the field type and builds a
// hex/validate (zog) schema for the field. Relation fields, maps, and other
// complex transient values keep their parsed rules but have no built schema.
func buildValidation(fieldType reflect.Type, rules []ValidationRule, isRelation bool) (Validation, error) {
	validation := Validation{Rules: append([]ValidationRule(nil), rules...)}

	schema, err := buildFieldSchema(fieldType, rules, isRelation)
	if err != nil {
		return Validation{}, err
	}

	validation.Schema = schema
	if schema != nil {
		validation.validator = schemaFieldValidator(fieldType, schema)
	}

	return validation, nil
}

func buildFieldSchema(fieldType reflect.Type, rules []ValidationRule, isRelation bool) (validate.Schema, error) {
	if fieldType.Kind() == reflect.Pointer {
		return buildPointerSchema(fieldType, rules, isRelation)
	}

	switch fieldType.Kind() {
	case reflect.String:
		return buildStringFieldSchema(fieldType, rules)
	case reflect.Bool:
		return buildBoolFieldSchema(fieldType, rules)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return buildNumberSchema(fieldType, rules)
	case reflect.Struct:
		return buildStructFieldSchema(fieldType, rules)
	case reflect.Slice:
		return buildSliceFieldSchema(fieldType, rules, isRelation)
	case reflect.Map, reflect.Interface:
		if len(rules) > 0 {
			return nil, fmt.Errorf("validate rules are not supported on %s fields", fieldType.Kind())
		}

		return nil, nil
	default:
		return nil, fmt.Errorf("validate rules are not supported on field type %s", fieldType)
	}
}

func buildPointerSchema(fieldType reflect.Type, rules []ValidationRule, isRelation bool) (validate.Schema, error) {
	inner, err := buildFieldSchema(fieldType.Elem(), rules, isRelation)
	if err != nil || inner == nil {
		return inner, err
	}

	ptr := zog.Ptr(inner)
	if hasRule(rules, "required") {
		ptr = ptr.NotNil()
	}

	return ptr, nil
}

func buildStringFieldSchema(fieldType reflect.Type, rules []ValidationRule) (validate.Schema, error) {
	schema, err := buildStringSchema(rules)
	if err != nil {
		return nil, err
	}

	if !isNamedType(fieldType) {
		return schema, nil
	}

	return newNamedSchema[string](
		func(data any, dest *string) zog.ZogIssueList { return schema.Parse(data, dest) },
		func(dest *string) zog.ZogIssueList { return schema.Validate(dest) },
		zconst.TypeString,
	), nil
}

func buildBoolFieldSchema(fieldType reflect.Type, rules []ValidationRule) (validate.Schema, error) {
	schema, err := buildBoolSchema(rules)
	if err != nil {
		return nil, err
	}

	if !isNamedType(fieldType) {
		return schema, nil
	}

	return newNamedSchema[bool](
		func(data any, dest *bool) zog.ZogIssueList { return schema.Parse(data, dest) },
		func(dest *bool) zog.ZogIssueList { return schema.Validate(dest) },
		zconst.TypeBool,
	), nil
}

func buildStructFieldSchema(fieldType reflect.Type, rules []ValidationRule) (validate.Schema, error) {
	if fieldType == timeType {
		return buildTimeSchema(rules)
	}

	if len(rules) > 0 {
		return nil, fmt.Errorf("validate rules are not supported on struct fields")
	}

	return nil, nil
}

func buildSliceFieldSchema(fieldType reflect.Type, rules []ValidationRule, isRelation bool) (validate.Schema, error) {
	if isRelation {
		if len(rules) > 0 {
			return nil, fmt.Errorf("validate rules are not supported on relation fields")
		}

		return nil, nil
	}

	if isBytes(fieldType) {
		schema := zog.Slice(zog.UintLike[uint8]())
		return applySliceRules(schema, rules, "[]byte")
	}

	if err := requireOnlyRules(rules, []string{"required", "min", "max", "len"}, "slice"); err != nil {
		return nil, err
	}

	elementSchema, err := buildFieldSchema(fieldType.Elem(), nil, false)
	if err != nil {
		return nil, err
	}

	if elementSchema == nil {
		return nil, nil
	}

	return applySliceRules(zog.Slice(elementSchema), rules, "slice")
}

func buildStringSchema(rules []ValidationRule) (*zog.StringSchema[string], error) {
	schema := zog.String()

	for _, rule := range rules {
		switch rule.Name {
		case "required":
			schema = schema.Required()
		case "min":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Min(n)
		case "max":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Max(n)
		case "len":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Len(n)
		case "email":
			schema = schema.Email()
		case "url":
			schema = schema.URL()
		case "uuid":
			schema = schema.UUID()
		case "oneof":
			values := strings.Fields(rule.Value)
			if len(values) == 0 {
				return nil, fmt.Errorf("invalid oneof rule: no values")
			}

			schema = schema.OneOf(values)
		default:
			return nil, fmt.Errorf("validate rule %q is not supported on string fields", rule.Name)
		}
	}

	return schema, nil
}

func buildBoolSchema(rules []ValidationRule) (*zog.BoolSchema[bool], error) {
	schema := zog.Bool()

	for _, rule := range rules {
		if rule.Name != "required" {
			return nil, fmt.Errorf("validate rule %q is not supported on bool fields", rule.Name)
		}

		schema = schema.Required()
	}

	return schema, nil
}

func buildTimeSchema(rules []ValidationRule) (validate.Schema, error) {
	schema := zog.Time()

	for _, rule := range rules {
		if rule.Name != "required" {
			return nil, fmt.Errorf("validate rule %q is not supported on time.Time fields", rule.Name)
		}

		schema = schema.Required()
	}

	return schema, nil
}

func buildNumberSchema(fieldType reflect.Type, rules []ValidationRule) (validate.Schema, error) {
	named := isNamedType(fieldType)

	switch fieldType.Kind() {
	case reflect.Int:
		return numberFieldSchema[int](rules, named, func() *zog.NumberSchema[int] { return zog.Int() },
			func(value string) (int, error) {
				parsed, err := strconv.ParseInt(value, 10, strconv.IntSize)
				return int(parsed), err
			})
	case reflect.Int8:
		return numberFieldSchema[int8](rules, named, func() *zog.NumberSchema[int8] { return zog.IntLike[int8]() },
			func(value string) (int8, error) {
				parsed, err := strconv.ParseInt(value, 10, 8)
				return int8(parsed), err
			})
	case reflect.Int16:
		return numberFieldSchema[int16](rules, named, func() *zog.NumberSchema[int16] { return zog.IntLike[int16]() },
			func(value string) (int16, error) {
				parsed, err := strconv.ParseInt(value, 10, 16)
				return int16(parsed), err
			})
	case reflect.Int32:
		return numberFieldSchema[int32](rules, named, func() *zog.NumberSchema[int32] { return zog.IntLike[int32]() },
			func(value string) (int32, error) {
				parsed, err := strconv.ParseInt(value, 10, 32)
				return int32(parsed), err
			})
	case reflect.Int64:
		return numberFieldSchema[int64](rules, named, func() *zog.NumberSchema[int64] { return zog.Int64() },
			func(value string) (int64, error) {
				return strconv.ParseInt(value, 10, 64)
			})
	case reflect.Uint:
		return numberFieldSchema[uint](rules, named, func() *zog.NumberSchema[uint] { return zog.Uint() },
			func(value string) (uint, error) {
				parsed, err := strconv.ParseUint(value, 10, strconv.IntSize)
				return uint(parsed), err
			})
	case reflect.Uint8:
		return numberFieldSchema[uint8](rules, named, func() *zog.NumberSchema[uint8] { return zog.UintLike[uint8]() },
			func(value string) (uint8, error) {
				parsed, err := strconv.ParseUint(value, 10, 8)
				return uint8(parsed), err
			})
	case reflect.Uint16:
		return numberFieldSchema[uint16](rules, named, func() *zog.NumberSchema[uint16] { return zog.UintLike[uint16]() },
			func(value string) (uint16, error) {
				parsed, err := strconv.ParseUint(value, 10, 16)
				return uint16(parsed), err
			})
	case reflect.Uint32:
		return numberFieldSchema[uint32](rules, named, func() *zog.NumberSchema[uint32] { return zog.UintLike[uint32]() },
			func(value string) (uint32, error) {
				parsed, err := strconv.ParseUint(value, 10, 32)
				return uint32(parsed), err
			})
	case reflect.Uint64:
		return numberFieldSchema[uint64](rules, named, func() *zog.NumberSchema[uint64] { return zog.UintLike[uint64]() },
			func(value string) (uint64, error) {
				return strconv.ParseUint(value, 10, 64)
			})
	case reflect.Float32:
		return numberFieldSchema[float32](rules, named, func() *zog.NumberSchema[float32] { return zog.FloatLike[float32]() },
			func(value string) (float32, error) {
				parsed, err := strconv.ParseFloat(value, 32)
				return float32(parsed), err
			})
	case reflect.Float64:
		return numberFieldSchema[float64](rules, named, func() *zog.NumberSchema[float64] { return zog.Float64() },
			func(value string) (float64, error) {
				return strconv.ParseFloat(value, 64)
			})
	default:
		return nil, fmt.Errorf("unsupported numeric field kind %s", fieldType.Kind())
	}
}

func numberFieldSchema[T zog.Numeric](
	rules []ValidationRule,
	named bool,
	newSchema func() *zog.NumberSchema[T],
	parse func(string) (T, error),
) (validate.Schema, error) {
	schema, err := numericSchema(rules, newSchema, parse)
	if err != nil {
		return nil, err
	}

	if !named {
		return schema, nil
	}

	return newNamedSchema[T](
		func(data any, dest *T) zog.ZogIssueList { return schema.Parse(data, dest) },
		func(dest *T) zog.ZogIssueList { return schema.Validate(dest) },
		zconst.TypeNumber,
	), nil
}

func numericSchema[T zog.Numeric](
	rules []ValidationRule,
	newSchema func() *zog.NumberSchema[T],
	parse func(string) (T, error),
) (*zog.NumberSchema[T], error) {
	schema := newSchema()

	for _, rule := range rules {
		var err error

		schema, err = applyNumericRule(schema, rule, parse)
		if err != nil {
			return nil, err
		}
	}

	return schema, nil
}

func applyNumericRule[T zog.Numeric](
	schema *zog.NumberSchema[T],
	rule ValidationRule,
	parse func(string) (T, error),
) (*zog.NumberSchema[T], error) {
	switch rule.Name {
	case "required":
		return schema.Required(), nil
	case "oneof":
		return applyNumericOneOf(schema, rule, parse)
	case "min", "max", "gte", "gt", "lte", "lt", "eq":
		value, err := parseNumericRule(rule, parse)
		if err != nil {
			return nil, err
		}

		return applyNumericComparison(schema, rule.Name, value), nil
	default:
		return nil, fmt.Errorf("validate rule %q is not supported on numeric fields", rule.Name)
	}
}

func applyNumericComparison[T zog.Numeric](
	schema *zog.NumberSchema[T],
	name string,
	value T,
) *zog.NumberSchema[T] {
	switch name {
	case "min", "gte":
		return schema.GTE(value)
	case "max", "lte":
		return schema.LTE(value)
	case "gt":
		return schema.GT(value)
	case "lt":
		return schema.LT(value)
	default:
		return schema.EQ(value)
	}
}

func applyNumericOneOf[T zog.Numeric](
	schema *zog.NumberSchema[T],
	rule ValidationRule,
	parse func(string) (T, error),
) (*zog.NumberSchema[T], error) {
	fields := strings.Fields(rule.Value)
	if len(fields) == 0 {
		return nil, fmt.Errorf("invalid oneof rule: no values")
	}

	values := make([]T, 0, len(fields))

	for _, field := range fields {
		value, err := parse(field)
		if err != nil {
			return nil, fmt.Errorf("invalid oneof value %q: %w", field, err)
		}

		values = append(values, value)
	}

	return schema.OneOf(values), nil
}

func applySliceRules(schema *zog.SliceSchema, rules []ValidationRule, label string) (validate.Schema, error) {
	for _, rule := range rules {
		switch rule.Name {
		case "required":
			schema = schema.Required()
		case "min":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Min(n)
		case "max":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Max(n)
		case "len":
			n, err := nonNegativeInt(rule)
			if err != nil {
				return nil, err
			}

			schema = schema.Len(n)
		default:
			return nil, fmt.Errorf("validate rule %q is not supported on %s fields", rule.Name, label)
		}
	}

	return schema, nil
}

func requireOnlyRules(rules []ValidationRule, allowed []string, category string) error {
	for _, rule := range rules {
		if !containsString(allowed, rule.Name) {
			return fmt.Errorf("validate rule %q is not supported on %s fields", rule.Name, category)
		}
	}

	return nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}

func hasRule(rules []ValidationRule, name string) bool {
	for _, rule := range rules {
		if rule.Name == name {
			return true
		}
	}

	return false
}

func isNamedType(fieldType reflect.Type) bool {
	return fieldType.Name() != "" && fieldType.PkgPath() != ""
}

func nonNegativeInt(rule ValidationRule) (int, error) {
	n, err := strconv.Atoi(rule.Value)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid %s value %q: want a non-negative integer", rule.Name, rule.Value)
	}

	return n, nil
}

func parseNumericRule[T zog.Numeric](rule ValidationRule, parse func(string) (T, error)) (T, error) {
	var zero T

	value, err := parse(rule.Value)
	if err != nil {
		return zero, fmt.Errorf("invalid %s value %q: %w", rule.Name, rule.Value, err)
	}

	return value, nil
}
