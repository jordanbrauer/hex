package modelmcp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"time"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

func bindArguments(plan toolPlan, args map[string]any) (any, error) {
	if args == nil {
		args = map[string]any{}
	}

	switch plan.action.Kind {
	case model.ActionKindIndex:
		return bindIndexParams(args)
	case model.ActionKindShow, model.ActionKindDestroy:
		return bindPrimary(args, plan)
	case model.ActionKindStore:
		return bindModelArgs(args, plan, false)
	case model.ActionKindUpdate:
		return bindModelArgs(args, plan, true)
	case model.ActionKindCustom:
		return bindCustomArgs(args, plan)
	default:
		return nil, fmt.Errorf("unsupported action kind %q", plan.action.Kind)
	}
}

func bindIndexParams(args map[string]any) (map[string]any, error) {
	var params struct {
		Limit  int
		Offset int
	}

	target := reflect.ValueOf(&params).Elem()

	for _, item := range []struct {
		name  string
		field string
	}{
		{"limit", "Limit"},
		{"offset", "Offset"},
	} {
		raw, ok := args[item.name]
		if !ok {
			continue
		}

		if err := decodeJSONValue(target.FieldByName(item.field), raw); err != nil {
			return nil, fmt.Errorf("argument %q: %w", item.name, err)
		}
	}

	return map[string]any{"limit": params.Limit, "offset": params.Offset}, nil
}

func bindPrimary(args map[string]any, plan toolPlan) (any, error) {
	raw, ok := args[plan.primaryName]
	if !ok {
		return nil, fmt.Errorf("missing required argument %q", plan.primaryName)
	}

	target := reflect.New(plan.primary.Type).Elem()
	if err := decodeJSONValue(target, raw); err != nil {
		return nil, fmt.Errorf("argument %q: %w", plan.primaryName, err)
	}

	return target.Interface(), nil
}

func bindModelArgs(args map[string]any, plan toolPlan, update bool) (any, error) {
	target := reflect.New(plan.schema.Type()).Elem()

	for _, field := range plan.schema.Fields() {
		if !field.HTTPX.Visible || field.Readonly || field.Transient || field.Relation != nil {
			continue
		}

		if update && field.Primary {
			continue
		}

		raw, ok := args[field.HTTPX.Name]
		if !ok {
			continue
		}

		dst, err := settableAtPath(target, field.Path)
		if err != nil {
			return nil, fmt.Errorf("argument %q: %w", field.HTTPX.Name, err)
		}

		if err := decodeJSONValue(dst, raw); err != nil {
			return nil, fmt.Errorf("argument %q: %w", field.HTTPX.Name, err)
		}
	}

	if update {
		raw, ok := args[plan.primaryName]
		if !ok {
			return nil, fmt.Errorf("missing required argument %q", plan.primaryName)
		}

		dst, err := settableAtPath(target, plan.primary.Path)
		if err != nil {
			return nil, fmt.Errorf("argument %q: %w", plan.primaryName, err)
		}

		if err := decodeJSONValue(dst, raw); err != nil {
			return nil, fmt.Errorf("argument %q: %w", plan.primaryName, err)
		}
	}

	return target.Interface(), nil
}

func bindCustomArgs(args map[string]any, plan toolPlan) (any, error) {
	inputType := plan.action.InputType
	if inputType == nil {
		return nil, fmt.Errorf("action %s has no input type", plan.action.Name)
	}

	holder := newCustomInputHolder(inputType)
	target := holder
	if holder.Kind() == reflect.Pointer {
		target = holder.Elem()
	}

	if plan.inputBase != nil && plan.inputBase.Kind() == reflect.Struct && plan.inputBase != timeType {
		for _, field := range plan.httpFields {
			raw, ok := args[field.Name]
			if !ok {
				continue
			}

			dst, err := settableAtPath(target, field.Path)
			if err != nil {
				return nil, fmt.Errorf("argument %q: %w", field.Name, err)
			}

			if err := decodeJSONValue(dst, raw); err != nil {
				return nil, fmt.Errorf("argument %q: %w", field.Name, err)
			}
		}

		return holder.Interface(), nil
	}

	if raw, ok := args["value"]; ok {
		if err := decodeJSONValue(target, raw); err != nil {
			return nil, fmt.Errorf("argument %q: %w", "value", err)
		}
	}

	return holder.Interface(), nil
}

func newCustomInputHolder(inputType reflect.Type) reflect.Value {
	if inputType.Kind() == reflect.Pointer {
		return reflect.New(inputType.Elem())
	}

	return reflect.New(inputType).Elem()
}

func settableAtPath(root reflect.Value, path []int) (reflect.Value, error) {
	current := root

	for _, index := range path {
		for current.Kind() == reflect.Pointer {
			if current.IsNil() {
				if !current.CanSet() {
					return reflect.Value{}, fmt.Errorf("cannot allocate embedded pointer")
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

func decodeJSONValue(dst reflect.Value, data any) error {
	if !dst.IsValid() || !dst.CanSet() {
		return fmt.Errorf("field is not settable")
	}

	if data == nil {
		dst.SetZero()

		return nil
	}

	t := dst.Type()
	if t.Kind() == reflect.Pointer {
		if dst.IsNil() {
			dst.Set(reflect.New(t.Elem()))
		}

		return decodeJSONValue(dst.Elem(), data)
	}

	if t == timeType {
		return decodeJSONTime(dst, data)
	}

	if isBytesType(t) {
		return decodeJSONBytes(dst, data)
	}

	switch t.Kind() {
	case reflect.String, reflect.Bool:
		return decodeJSONScalar(dst, data)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return decodeJSONNumber(dst, data)
	case reflect.Slice:
		return decodeJSONSlice(dst, data)
	case reflect.Array:
		return decodeJSONArray(dst, data)
	case reflect.Map:
		return decodeJSONMap(dst, data)
	case reflect.Interface:
		return decodeJSONInterface(dst, data)
	case reflect.Struct:
		return decodeJSONStruct(dst, data)
	default:
		return fmt.Errorf("unsupported field type %s", t)
	}
}

func decodeJSONTime(dst reflect.Value, data any) error {
	text, ok := data.(string)
	if !ok {
		return fmt.Errorf("want RFC 3339 string, got %T", data)
	}

	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, text)
		if err != nil {
			return fmt.Errorf("invalid time %q: %w", text, err)
		}
	}

	dst.Set(reflect.ValueOf(parsed))

	return nil
}

func decodeJSONBytes(dst reflect.Value, data any) error {
	text, ok := data.(string)
	if !ok {
		return fmt.Errorf("want base64 string, got %T", data)
	}

	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return fmt.Errorf("invalid base64 value: %w", err)
	}

	setByteSlice(dst, decoded)

	return nil
}

func decodeJSONScalar(dst reflect.Value, data any) error {
	if dst.Kind() == reflect.String {
		text, ok := data.(string)
		if !ok {
			return fmt.Errorf("want string, got %T", data)
		}

		dst.SetString(text)

		return nil
	}

	value, ok := data.(bool)
	if !ok {
		return fmt.Errorf("want boolean, got %T", data)
	}

	dst.SetBool(value)

	return nil
}

func decodeJSONNumber(dst reflect.Value, data any) error {
	number, ok := numberText(data)
	if !ok {
		return fmt.Errorf("want number, got %T", data)
	}

	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return decodeSignedInteger(dst, number)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return decodeUnsignedInteger(dst, number)
	default:
		return decodeFloat(dst, number)
	}
}

func decodeSignedInteger(dst reflect.Value, number string) error {
	value, err := strconv.ParseInt(number, 10, integerBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid integer %q: %w", number, err)
	}

	dst.SetInt(value)

	return nil
}

func decodeUnsignedInteger(dst reflect.Value, number string) error {
	value, err := strconv.ParseUint(number, 10, integerBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid unsigned integer %q: %w", number, err)
	}

	dst.SetUint(value)

	return nil
}

func decodeFloat(dst reflect.Value, number string) error {
	bits := 64
	if dst.Kind() == reflect.Float32 {
		bits = 32
	}

	value, err := strconv.ParseFloat(number, bits)
	if err != nil {
		return fmt.Errorf("invalid number %q: %w", number, err)
	}

	dst.SetFloat(value)

	return nil
}

func decodeJSONSlice(dst reflect.Value, data any) error {
	items, ok := data.([]any)
	if !ok {
		return fmt.Errorf("want array, got %T", data)
	}

	slice := reflect.MakeSlice(dst.Type(), len(items), len(items))
	for i, item := range items {
		if err := decodeJSONValue(slice.Index(i), item); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}

	dst.Set(slice)

	return nil
}

func decodeJSONArray(dst reflect.Value, data any) error {
	items, ok := data.([]any)
	if !ok || len(items) > dst.Len() {
		return fmt.Errorf("want array of at most %d items", dst.Len())
	}

	for i, item := range items {
		if err := decodeJSONValue(dst.Index(i), item); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}

	return nil
}

func decodeJSONMap(dst reflect.Value, data any) error {
	object, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("want object, got %T", data)
	}

	if dst.Type().Key().Kind() != reflect.String {
		return fmt.Errorf("map keys must be strings")
	}

	mapped := reflect.MakeMapWithSize(dst.Type(), len(object))
	for key, item := range object {
		elem := reflect.New(dst.Type().Elem()).Elem()
		if err := decodeJSONValue(elem, item); err != nil {
			return fmt.Errorf("[%s]: %w", key, err)
		}

		mapped.SetMapIndex(reflect.ValueOf(key).Convert(dst.Type().Key()), elem)
	}

	dst.Set(mapped)

	return nil
}

func decodeJSONInterface(dst reflect.Value, data any) error {
	if dst.Type().NumMethod() != 0 {
		return fmt.Errorf("cannot decode into non-empty interface %s", dst.Type())
	}

	dst.Set(reflect.ValueOf(data))

	return nil
}

func decodeJSONStruct(dst reflect.Value, data any) error {
	object, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("want object, got %T", data)
	}

	fields, err := httpfield.ReflectStruct(dst.Type())
	if err != nil {
		return err
	}

	for _, field := range fields {
		raw, ok := object[field.Name]
		if !ok {
			continue
		}

		target, err := settableAtPath(dst, field.Path)
		if err != nil {
			return fmt.Errorf("field %q: %w", field.Name, err)
		}

		if err := decodeJSONValue(target, raw); err != nil {
			return fmt.Errorf("field %q: %w", field.Name, err)
		}
	}

	return nil
}

func setByteSlice(dst reflect.Value, data []byte) {
	slice := reflect.MakeSlice(dst.Type(), len(data), len(data))
	for i := range data {
		slice.Index(i).SetUint(uint64(data[i]))
	}

	dst.Set(slice)
}

func numberText(data any) (string, bool) {
	switch value := data.(type) {
	case json.Number:
		return value.String(), true
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64), true
	case int:
		return strconv.Itoa(value), true
	case int64:
		return strconv.FormatInt(value, 10), true
	case uint64:
		return strconv.FormatUint(value, 10), true
	default:
		return "", false
	}
}

func integerBits(kind reflect.Kind) int {
	switch kind {
	case reflect.Int8, reflect.Uint8:
		return 8
	case reflect.Int16, reflect.Uint16:
		return 16
	case reflect.Int32, reflect.Uint32:
		return 32
	default:
		return 64
	}
}
