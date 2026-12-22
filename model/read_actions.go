package model

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jordanbrauer/hex/errors"
)

// indexInput is the internal primitive input carrier for the default index
// action. Surfaces bind primitive request params into a map and the dispatcher
// coerces that map into this struct; it is never an action input type that
// exposes Query[T] or a public filter/sort DTO.
type indexInput struct {
	Limit   int
	Offset  int
	Filters map[string]any
	Sorts   []string
	Include []string
}

func showInputType(schema *ModelSchema) reflect.Type {
	primary, ok := schema.Primary()
	if !ok {
		primary = Field{GoName: "ID", Type: reflect.TypeFor[string]()}
	}

	fields := []reflect.StructField{
		{
			Name: primary.GoName,
			Type: primary.Type,
		},
	}

	if primary.GoName != "Include" {
		fields = append(fields, reflect.StructField{
			Name: "Include",
			Type: reflect.TypeFor[[]string](),
		})
	}

	return reflect.StructOf(fields)
}

func pageOutputType(modelType reflect.Type) reflect.Type {
	return reflect.StructOf([]reflect.StructField{
		{Name: "Items", Type: reflect.SliceOf(modelType)},
		{Name: "Total", Type: reflect.TypeFor[int]()},
		{Name: "Limit", Type: reflect.TypeFor[int]()},
		{Name: "Offset", Type: reflect.TypeFor[int]()},
	})
}

func decodeIndexInput(input any) (indexInput, error) {
	switch value := input.(type) {
	case indexInput:
		return value, nil
	case *indexInput:
		if value == nil {
			return indexInput{}, nil
		}

		return *value, nil
	case map[string]any:
		return decodeIndexMap(value)
	default:
		return indexInput{}, fmt.Errorf("index input has type %T, want index request parameters", input)
	}
}

func decodeIndexMap(value map[string]any) (indexInput, error) {
	var out indexInput

	if err := decodeIndexInt(value, "limit", &out.Limit); err != nil {
		return indexInput{}, err
	}
	if err := decodeIndexInt(value, "offset", &out.Offset); err != nil {
		return indexInput{}, err
	}
	if err := decodeIndexFilters(value, &out); err != nil {
		return indexInput{}, err
	}
	if err := decodeIndexStrings(value, "sorts", &out.Sorts); err != nil {
		return indexInput{}, err
	}
	if err := decodeIndexStrings(value, "include", &out.Include); err != nil {
		return indexInput{}, err
	}

	return out, nil
}

func decodeIndexInt(value map[string]any, key string, target *int) error {
	raw, ok := value[key]
	if !ok {
		return nil
	}
	if err := assignPrimitive(raw, reflect.ValueOf(target).Elem()); err != nil {
		return fmt.Errorf("index input %s: %w", key, err)
	}
	return nil
}

func decodeIndexFilters(value map[string]any, out *indexInput) error {
	raw, ok := value["filters"]
	if !ok || raw == nil {
		return nil
	}
	filters, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("index input filters has type %T, want map[string]any", raw)
	}
	out.Filters = filters
	return nil
}

func decodeIndexStrings(value map[string]any, key string, target *[]string) error {
	raw, ok := value[key]
	if !ok || raw == nil {
		return nil
	}
	items, err := stringSliceValue(raw)
	if err != nil {
		return fmt.Errorf("index input %s: %w", key, err)
	}
	*target = items
	return nil
}

func stringSliceValue(raw any) ([]string, error) {
	switch value := raw.(type) {
	case []string:
		return value, nil
	case []any:
		out := make([]string, len(value))
		for i, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("item %d has type %T, want string", i, item)
			}
			out[i] = text
		}
		return out, nil
	default:
		return nil, fmt.Errorf("has type %T, want string slice", raw)
	}
}

func assignPrimitive(raw any, target reflect.Value) error {
	if raw == nil {
		target.SetZero()
		return nil
	}

	value := reflect.ValueOf(raw)
	converted, ok := convertInputValue(value, target.Type())
	if !ok {
		return fmt.Errorf("has type %T, want %s", raw, target.Type())
	}

	target.Set(converted)
	return nil
}

func coerceIndexInput(input any) (indexInput, error) {
	return decodeIndexInput(input)
}

func coerceShowInput(schema *ModelSchema, target reflect.Type, input any) (reflect.Value, error) {
	if input == nil {
		return reflect.Value{}, errors.Newf(errors.CodeInvalidArgument,
			"show action requires input of type %s", typeLabel(target))
	}

	value := reflect.ValueOf(input)
	if value.Type().AssignableTo(target) {
		return value, nil
	}

	if converted, ok := convertInputValue(value, target); ok {
		return converted, nil
	}

	out := reflect.New(target).Elem()
	primaryValue := out.Field(0)

	if converted, ok := convertInputValue(value, primaryValue.Type()); ok {
		primaryValue.Set(converted)
		return out, nil
	}

	if object, ok := mapValue(input); ok {
		for name, raw := range object {
			index := -1
			for i := 0; i < target.NumField(); i++ {
				field := target.Field(i)
				if strings.EqualFold(field.Name, name) || strings.EqualFold(toSnake(name), field.Name) {
					index = i
					break
				}
			}

			if index < 0 {
				return reflect.Value{}, errors.Newf(errors.CodeInvalidArgument,
					"show input has unknown field %q", name)
			}

			if err := assignPrimitive(raw, out.Field(index)); err != nil {
				return reflect.Value{}, errors.Newf(errors.CodeInvalidArgument,
					"show input field %q: %v", name, err)
			}
		}

		return out, nil
	}

	return reflect.Value{}, errors.Newf(errors.CodeInvalidArgument,
		"action show input has type %T, want %s", input, typeLabel(target))
}

func mapValue(input any) (map[string]any, bool) {
	switch value := input.(type) {
	case map[string]any:
		return value, true
	case map[string]string:
		out := make(map[string]any, len(value))
		for key, item := range value {
			out[key] = item
		}
		return out, true
	default:
		return nil, false
	}
}

func toSnake(name string) string {
	var b strings.Builder

	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + 'a' - 'A')
			continue
		}
		b.WriteRune(r)
	}

	return b.String()
}

func showInputValues(schema *ModelSchema, input any) (any, []string, error) {
	primary, ok := schema.Primary()
	if !ok {
		return nil, nil, errors.Newf(errors.CodeInternal, "model %s has no primary field", schema.Name())
	}

	value := reflect.ValueOf(input)
	if value.IsValid() && value.Kind() == reflect.Struct && value.NumField() > 0 {
		id := value.Field(0).Interface()
		var include []string
		if value.NumField() > 1 {
			if items, ok := value.Field(1).Interface().([]string); ok {
				include = items
			}
		}
		return id, include, nil
	}

	_ = primary
	return input, nil, nil
}

func applyIndexQuery[T any](schema *ModelSchema, query Query[T], input indexInput) Query[T] {
	if len(input.Filters) > 0 {
		columns := make([]string, 0, len(input.Filters))
		for column := range input.Filters {
			columns = append(columns, column)
		}
		sort.Strings(columns)

		for _, column := range columns {
			query = query.WhereEq(column, input.Filters[column])
		}
	}

	for _, sortSpec := range input.Sorts {
		descending := strings.HasPrefix(sortSpec, "-")
		column := strings.TrimPrefix(sortSpec, "-")
		if descending {
			query = query.OrderByDesc(column)
			continue
		}
		query = query.OrderBy(column)
	}

	if len(input.Include) > 0 {
		query = query.With(input.Include...)
	}

	return query
}

func invokeIndexGeneric[T any](ctx context.Context, schema *ModelSchema, repo any, input any) (any, error) {
	if repo == nil {
		return nil, errors.Newf(errors.CodeUnavailable,
			"model %s action %s has no repository configured", schema.Name(), ActionIndex)
	}

	querier, ok := repo.(Querier[T])
	if !ok {
		return nil, errors.Newf(errors.CodeUnavailable,
			"repository %T does not implement Query(context.Context) model.Query[%s]", repo, schema.Name())
	}

	params, err := decodeIndexInput(input)
	if err != nil {
		return nil, errors.Newf(errors.CodeInvalidArgument, "index input: %v", err)
	}

	query := applyIndexQuery(schema, querier.Query(ctx), params)
	page, err := query.Paginate(params.Limit, params.Offset)
	if err != nil {
		return nil, err
	}

	return page, nil
}

func invokeShowGeneric[T any](ctx context.Context, schema *ModelSchema, repo any, input any) (any, error) {
	if repo == nil {
		return nil, errors.Newf(errors.CodeUnavailable,
			"model %s action %s has no repository configured", schema.Name(), ActionShow)
	}

	querier, ok := repo.(Querier[T])
	if !ok {
		return nil, errors.Newf(errors.CodeUnavailable,
			"repository %T does not implement Query(context.Context) model.Query[%s]", repo, schema.Name())
	}

	primary, ok := schema.Primary()
	if !ok {
		return nil, errors.Newf(errors.CodeInternal, "model %s has no primary field", schema.Name())
	}

	id, include, err := showInputValues(schema, input)
	if err != nil {
		return nil, err
	}

	query := querier.Query(ctx).WhereEq(primary.Name, id)
	if len(include) > 0 {
		query = query.With(include...)
	}

	return query.First()
}
