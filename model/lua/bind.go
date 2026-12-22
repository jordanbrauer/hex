package modellua

import (
	"encoding/base64"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/luafield"
)

type fieldSpec struct {
	Name string
	Path []int
	Type reflect.Type
}

func modelFieldSpecs(schema *model.ModelSchema, includePrimary bool) []fieldSpec {
	fields := schema.Fields()
	specs := make([]fieldSpec, 0, len(fields))

	for _, field := range fields {
		if !field.Lua.Visible || field.Readonly || field.Transient || field.Relation != nil {
			continue
		}

		if !includePrimary && field.Primary {
			continue
		}

		name := field.Lua.Name
		if name == "" {
			name = field.Name
		}

		specs = append(specs, fieldSpec{Name: name, Path: field.Path, Type: field.Type})
	}

	return specs
}

func fieldSpecsFromLua(fields []luafield.Field) []fieldSpec {
	specs := make([]fieldSpec, len(fields))
	for i, field := range fields {
		specs[i] = fieldSpec{Name: field.Name, Path: field.Path, Type: field.Type}
	}

	return specs
}

func bindIndex(c *lua.Call, schema *model.ModelSchema) (any, error) {
	var params struct {
		Limit   int
		Offset  int
		Filters map[string]any
		Sorts   []string
		Include []string
	}

	target := reflect.ValueOf(&params).Elem()
	raw, present, err := tableArg(c, 1, "query")
	if err != nil {
		return nil, err
	}

	if present {
		specs := []fieldSpec{
			{Name: "limit", Path: []int{0}, Type: reflect.TypeFor[int]()},
			{Name: "offset", Path: []int{1}, Type: reflect.TypeFor[int]()},
			{Name: "filters", Path: []int{2}, Type: reflect.TypeFor[map[string]any]()},
			{Name: "sorts", Path: []int{3}, Type: reflect.TypeFor[[]string]()},
			{Name: "include", Path: []int{4}, Type: reflect.TypeFor[[]string]()},
		}

		if err := decodeStructObject(target, raw, specs, "query"); err != nil {
			return nil, err
		}
	}

	out := map[string]any{"limit": params.Limit, "offset": params.Offset}

	filters, err := bindLuaFilters(params.Filters, schema)
	if err != nil {
		return nil, err
	}
	if len(filters) > 0 {
		out["filters"] = filters
	}

	sorts, err := bindLuaSorts(params.Sorts, schema)
	if err != nil {
		return nil, err
	}
	if len(sorts) > 0 {
		out["sorts"] = sorts
	}

	if err := validateLuaIncludes(params.Include, schema); err != nil {
		return nil, err
	}
	if len(params.Include) > 0 {
		out["include"] = params.Include
	}

	return out, nil
}

func bindLuaFilters(values map[string]any, schema *model.ModelSchema) (map[string]any, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	filters := make(map[string]any, len(keys))
	for _, name := range keys {
		field, ok := schema.QueryField(name)
		if !ok {
			return nil, fmt.Errorf("query filters: field %q is not allowlisted by a query tag", name)
		}

		target := reflect.New(field.Type).Elem()
		if err := decodeValue(target, values[name], "query.filters."+name); err != nil {
			return nil, err
		}

		filters[field.Name] = target.Interface()
	}

	return filters, nil
}

func bindLuaSorts(values []string, schema *model.ModelSchema) ([]string, error) {
	sorts := make([]string, 0, len(values))
	for _, raw := range values {
		descending := strings.HasPrefix(raw, "-")
		name := strings.TrimPrefix(raw, "-")
		if name == "" {
			return nil, fmt.Errorf("query sorts: sort field is empty")
		}

		field, ok := schema.QueryField(name)
		if !ok {
			return nil, fmt.Errorf("query sorts: field %q is not allowlisted by a query tag", name)
		}

		if descending {
			sorts = append(sorts, "-"+field.Name)
		} else {
			sorts = append(sorts, field.Name)
		}
	}

	return sorts, nil
}

func validateLuaIncludes(values []string, schema *model.ModelSchema) error {
	for _, path := range values {
		if err := schema.ValidateQueryRelation(path); err != nil {
			return fmt.Errorf("query include: %w", err)
		}
	}

	return nil
}

func bindShow(c *lua.Call, schema *model.ModelSchema, primary model.Field, name string) (any, error) {
	id, err := bindPrimary(c, primary, name)
	if err != nil {
		return nil, err
	}

	var includes []string
	if c.NumArgs() >= 2 {
		raw, err := c.Value(2)
		if err != nil {
			return nil, err
		}

		if raw != nil {
			if err := decodeValue(reflect.ValueOf(&includes).Elem(), raw, "include"); err != nil {
				return nil, err
			}

			if err := validateLuaIncludes(includes, schema); err != nil {
				return nil, err
			}
		}
	}

	out := map[string]any{primary.GoName: id}
	if len(includes) > 0 {
		out["Include"] = includes
	}

	return out, nil
}

func bindPrimary(c *lua.Call, primary model.Field, name string) (any, error) {
	if c.NumArgs() < 1 {
		return nil, fmt.Errorf("argument %q is required", name)
	}

	raw, err := c.Value(1)
	if err != nil {
		return nil, err
	}

	if raw == nil {
		return nil, fmt.Errorf("argument %q is required", name)
	}

	target := reflect.New(primary.Type).Elem()
	if err := decodeValue(target, raw, name); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

func bindModelInput(c *lua.Call, schema *model.ModelSchema, includePrimary bool, arg int, label string) (any, error) {
	raw, present, err := tableArg(c, arg, label)
	if err != nil {
		return nil, err
	}

	if !present {
		return nil, fmt.Errorf("argument %q is required", label)
	}

	target := reflect.New(schema.Type()).Elem()
	specs := modelFieldSpecs(schema, includePrimary)

	if err := decodeStructObject(target, raw, specs, label); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

func bindUpdate(c *lua.Call, schema *model.ModelSchema, primary model.Field, primaryName string) (any, error) {
	id, err := bindPrimary(c, primary, primaryName)
	if err != nil {
		return nil, err
	}

	raw, present, err := tableArg(c, 2, "input")
	if err != nil {
		return nil, err
	}

	if !present {
		return nil, fmt.Errorf("argument %q is required", "input")
	}

	target := reflect.New(schema.Type()).Elem()
	specs := modelFieldSpecs(schema, false)

	if err := decodeStructObject(target, raw, specs, "input"); err != nil {
		return nil, err
	}

	primaryField, err := luafield.SettableAt(target, primary.Path)
	if err != nil {
		return nil, fmt.Errorf("primary field %s: %w", primary.Name, err)
	}

	primaryField.Set(reflect.ValueOf(id))

	return target.Interface(), nil
}

func bindCustomScalar(c *lua.Call, inputType reflect.Type) (any, error) {
	if c.NumArgs() < 1 {
		return nil, fmt.Errorf("argument %q is required", "value")
	}

	raw, err := c.Value(1)
	if err != nil {
		return nil, err
	}

	if raw == nil {
		return nil, fmt.Errorf("argument %q is required", "value")
	}

	return decodeHolder(inputType, raw, "value")
}

func bindCustomStruct(c *lua.Call, inputType reflect.Type, specs []fieldSpec, label string) (any, error) {
	raw, present, err := tableArg(c, 1, label)
	if err != nil {
		return nil, err
	}

	if !present {
		return nil, fmt.Errorf("argument %q is required", label)
	}

	base := derefType(inputType)
	if inputType.Kind() == reflect.Pointer {
		holder := reflect.New(base)

		if err := decodeStructObject(holder.Elem(), raw, specs, label); err != nil {
			return nil, err
		}

		return holder.Interface(), nil
	}

	target := reflect.New(base).Elem()
	if err := decodeStructObject(target, raw, specs, label); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

func decodeHolder(inputType reflect.Type, raw any, label string) (any, error) {
	base := derefType(inputType)
	if inputType.Kind() == reflect.Pointer {
		holder := reflect.New(base)
		if err := decodeValue(holder.Elem(), raw, label); err != nil {
			return nil, err
		}

		return holder.Interface(), nil
	}

	target := reflect.New(base).Elem()
	if err := decodeValue(target, raw, label); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

func zeroInput(inputType reflect.Type) any {
	if inputType.Kind() == reflect.Pointer {
		return reflect.New(inputType.Elem()).Interface()
	}

	return reflect.Zero(inputType).Interface()
}

func tableArg(c *lua.Call, arg int, label string) (map[string]any, bool, error) {
	if c.NumArgs() < arg {
		return nil, false, nil
	}

	raw, err := c.Value(arg)
	if err != nil {
		return nil, false, err
	}

	if raw == nil {
		return nil, false, nil
	}

	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("argument %q: want table, got %T", label, raw)
	}

	return obj, true, nil
}

func decodeStructObject(target reflect.Value, object map[string]any, specs []fieldSpec, label string) error {
	byName := make(map[string]fieldSpec, len(specs))
	for _, spec := range specs {
		byName[spec.Name] = spec
	}

	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	for _, key := range keys {
		spec, ok := byName[key]
		if !ok {
			return fmt.Errorf("%s: unknown field %q", label, key)
		}

		fieldValue, err := luafield.SettableAt(target, spec.Path)
		if err != nil {
			return fmt.Errorf("%s: %w", joinPath(label, key), err)
		}

		if err := decodeValue(fieldValue, object[key], joinPath(label, key)); err != nil {
			return err
		}
	}

	return nil
}

func decodeValue(dst reflect.Value, data any, path string) error {
	if !dst.IsValid() || !dst.CanSet() {
		return fmt.Errorf("%s: destination is not settable", path)
	}

	if data == nil {
		dst.SetZero()

		return nil
	}

	if dst.Kind() == reflect.Pointer {
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}

		return decodeValue(dst.Elem(), data, path)
	}

	if dst.Type() == timeType {
		return decodeTime(dst, data, path)
	}

	if isBytesType(dst.Type()) {
		return decodeBytes(dst, data, path)
	}

	switch dst.Kind() {
	case reflect.Struct:
		return decodeStructValue(dst, data, path)
	case reflect.Map:
		return decodeMapValue(dst, data, path)
	case reflect.Slice:
		return decodeSliceValue(dst, data, path)
	case reflect.Array:
		return decodeArrayValue(dst, data, path)
	case reflect.Interface:
		return decodeInterfaceValue(dst, data, path)
	case reflect.String, reflect.Bool:
		return decodeScalarValue(dst, data, path)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return decodeNumberValue(dst, data, path)
	default:
		return fmt.Errorf("%s: unsupported destination type %s", path, dst.Type())
	}
}

func decodeInterfaceValue(dst reflect.Value, data any, path string) error {
	if dst.Type().NumMethod() != 0 {
		return fmt.Errorf("%s: cannot decode into non-empty interface %s", path, dst.Type())
	}

	dst.Set(reflect.ValueOf(data))

	return nil
}

func decodeScalarValue(dst reflect.Value, data any, path string) error {
	if dst.Kind() == reflect.String {
		text, ok := data.(string)
		if !ok {
			return fmt.Errorf("%s: want string, got %T", path, data)
		}

		dst.SetString(text)

		return nil
	}

	value, ok := data.(bool)
	if !ok {
		return fmt.Errorf("%s: want boolean, got %T", path, data)
	}

	dst.SetBool(value)

	return nil
}

func decodeNumberValue(dst reflect.Value, data any, path string) error {
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value, ok := numberAsInt64(data)
		if !ok {
			return fmt.Errorf("%s: want integer, got %T", path, data)
		}

		if dst.OverflowInt(value) {
			return fmt.Errorf("%s: integer %d overflows %s", path, value, dst.Type())
		}

		dst.SetInt(value)

		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value, ok := numberAsUint64(data)
		if !ok {
			return fmt.Errorf("%s: want unsigned integer, got %T", path, data)
		}

		if dst.OverflowUint(value) {
			return fmt.Errorf("%s: integer %d overflows %s", path, value, dst.Type())
		}

		dst.SetUint(value)

		return nil
	default:
		value, ok := numberAsFloat64(data)
		if !ok {
			return fmt.Errorf("%s: want number, got %T", path, data)
		}

		if dst.OverflowFloat(value) {
			return fmt.Errorf("%s: number %v overflows %s", path, value, dst.Type())
		}

		dst.SetFloat(value)

		return nil
	}
}

func decodeTime(dst reflect.Value, data any, path string) error {
	if value, ok := data.(time.Time); ok {
		dst.Set(reflect.ValueOf(value))

		return nil
	}

	text, ok := data.(string)
	if !ok {
		return fmt.Errorf("%s: want RFC 3339 string, got %T", path, data)
	}

	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, text)
		if err != nil {
			return fmt.Errorf("%s: invalid time %q: %w", path, text, err)
		}
	}

	dst.Set(reflect.ValueOf(parsed))

	return nil
}

func decodeBytes(dst reflect.Value, data any, path string) error {
	switch value := data.(type) {
	case string:
		decoded, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return fmt.Errorf("%s: invalid base64 value: %w", path, err)
		}

		setByteSlice(dst, decoded)

		return nil
	case []byte:
		setByteSlice(dst, value)

		return nil
	case []any:
		decoded := make([]byte, len(value))

		for i, item := range value {
			num, ok := numberAsInt64(item)
			if !ok || num < 0 || num > math.MaxUint8 {
				return fmt.Errorf("%s[%d]: want byte, got %T", path, i, item)
			}

			decoded[i] = byte(num)
		}

		setByteSlice(dst, decoded)

		return nil
	default:
		return fmt.Errorf("%s: want base64 string, got %T", path, data)
	}
}

func setByteSlice(dst reflect.Value, data []byte) {
	slice := reflect.MakeSlice(dst.Type(), len(data), len(data))
	for i := range data {
		slice.Index(i).SetUint(uint64(data[i]))
	}

	dst.Set(slice)
}

func decodeStructValue(dst reflect.Value, data any, path string) error {
	object, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: want table, got %T", path, data)
	}

	fields, err := luafield.ReflectStruct(dst.Type())
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return decodeStructObject(dst, object, fieldSpecsFromLua(fields), path)
}

func decodeMapValue(dst reflect.Value, data any, path string) error {
	object, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: want table, got %T", path, data)
	}

	if dst.Type().Key().Kind() != reflect.String {
		return fmt.Errorf("%s: map keys must be strings", path)
	}

	mapped := reflect.MakeMapWithSize(dst.Type(), len(object))

	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	for _, key := range keys {
		elem := reflect.New(dst.Type().Elem()).Elem()
		if err := decodeValue(elem, object[key], fmt.Sprintf("%s[%q]", path, key)); err != nil {
			return err
		}

		mapped.SetMapIndex(reflect.ValueOf(key).Convert(dst.Type().Key()), elem)
	}

	dst.Set(mapped)

	return nil
}

func decodeSliceValue(dst reflect.Value, data any, path string) error {
	items, ok := data.([]any)
	if !ok {
		return fmt.Errorf("%s: want array, got %T", path, data)
	}

	slice := reflect.MakeSlice(dst.Type(), len(items), len(items))
	for i, item := range items {
		if err := decodeValue(slice.Index(i), item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}

	dst.Set(slice)

	return nil
}

func decodeArrayValue(dst reflect.Value, data any, path string) error {
	items, ok := data.([]any)
	if !ok || len(items) > dst.Len() {
		return fmt.Errorf("%s: want array of at most %d items", path, dst.Len())
	}

	for i, item := range items {
		if err := decodeValue(dst.Index(i), item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}

	return nil
}

func numberAsInt64(data any) (int64, bool) {
	switch value := data.(type) {
	case int:
		return int64(value), true
	case int8:
		return int64(value), true
	case int16:
		return int64(value), true
	case int32:
		return int64(value), true
	case int64:
		return value, true
	case uint:
		if uint64(value) > math.MaxInt64 {
			return 0, false
		}

		return int64(value), true
	case uint8:
		return int64(value), true
	case uint16:
		return int64(value), true
	case uint32:
		return int64(value), true
	case uint64:
		if value > math.MaxInt64 {
			return 0, false
		}

		return int64(value), true
	case float32:
		return integralFloat(float64(value))
	case float64:
		return integralFloat(value)
	default:
		return 0, false
	}
}

func numberAsUint64(data any) (uint64, bool) {
	if value, ok := numberAsInt64(data); ok {
		if value < 0 {
			return 0, false
		}

		return uint64(value), true
	}

	switch value := data.(type) {
	case uint:
		return uint64(value), true
	case uint8:
		return uint64(value), true
	case uint16:
		return uint64(value), true
	case uint32:
		return uint64(value), true
	case uint64:
		return value, true
	default:
		return 0, false
	}
}

func numberAsFloat64(data any) (float64, bool) {
	switch value := data.(type) {
	case int:
		return float64(value), true
	case int8:
		return float64(value), true
	case int16:
		return float64(value), true
	case int32:
		return float64(value), true
	case int64:
		return float64(value), true
	case uint:
		return float64(value), true
	case uint8:
		return float64(value), true
	case uint16:
		return float64(value), true
	case uint32:
		return float64(value), true
	case uint64:
		return float64(value), true
	case float32:
		return float64(value), true
	case float64:
		return value, true
	default:
		return 0, false
	}
}

func integralFloat(value float64) (int64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}

	if value != math.Trunc(value) || value < math.MinInt64 || value > math.MaxInt64 {
		return 0, false
	}

	return int64(value), true
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}

	return prefix + "." + name
}
