package modelhttp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
)

var (
	bytesType      = reflect.TypeFor[[]byte]()
	jsonNumberType = reflect.TypeFor[json.Number]()
)

func (a *Adapter) handler(plan routePlan) echo.HandlerFunc {
	return func(c *echo.Context) error {
		input, err := a.bindRequest(c, plan)
		if err != nil {
			return err
		}

		output, err := a.dispatcher.Invoke(c.Request().Context(), model.Invocation{
			Model:  plan.model.Name(),
			Action: plan.action.Name,
			Input:  input,
		})
		if err != nil {
			return err
		}

		return a.writeSuccess(c, plan, output)
	}
}

func (a *Adapter) bindRequest(c *echo.Context, plan routePlan) (any, error) {
	switch plan.action.Kind {
	case model.ActionKindIndex:
		return bindIndexParams(c, plan.model)
	case model.ActionKindShow:
		return bindShow(c, plan)
	case model.ActionKindDestroy:
		return bindPrimary(c, plan)
	case model.ActionKindStore:
		return bindModelBody(c, plan, false)
	case model.ActionKindUpdate:
		return bindModelBody(c, plan, true)
	case model.ActionKindCustom:
		return bindCustomRequest(c, plan)
	default:
		return nil, newBindError("unsupported action kind %q", plan.action.Kind)
	}
}

func bindIndexParams(c *echo.Context, schema *model.ModelSchema) (map[string]any, error) {
	query := c.QueryParams()
	out := make(map[string]any)

	if values, ok := query["limit"]; ok && len(values) > 0 {
		limit, err := strconv.Atoi(values[0])
		if err != nil {
			return nil, newBindError("query parameter %q: %v", "limit", err)
		}

		out["limit"] = limit
	}

	if values, ok := query["offset"]; ok && len(values) > 0 {
		offset, err := strconv.Atoi(values[0])
		if err != nil {
			return nil, newBindError("query parameter %q: %v", "offset", err)
		}

		out["offset"] = offset
	}

	filters, err := bindIndexFilters(query, schema)
	if err != nil {
		return nil, err
	}
	if len(filters) > 0 {
		out["filters"] = filters
	}

	sorts, err := bindIndexSorts(query["sort"], schema)
	if err != nil {
		return nil, err
	}
	if len(sorts) > 0 {
		out["sorts"] = sorts
	}

	includes, err := bindIncludes(query["include"], schema)
	if err != nil {
		return nil, err
	}
	if len(includes) > 0 {
		out["include"] = includes
	}

	return out, nil
}

func bindIndexFilters(query map[string][]string, schema *model.ModelSchema) (map[string]any, error) {
	keys := make([]string, 0, len(query))
	for key := range query {
		if strings.HasPrefix(key, "filter.") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	filters := make(map[string]any, len(keys))
	for _, key := range keys {
		name := strings.TrimPrefix(key, "filter.")
		if name == "" {
			return nil, newBindError("query parameter %q: filter field is empty", key)
		}

		field, ok := schema.QueryField(name)
		if !ok {
			return nil, newBindError("query parameter %q: field %q is not allowlisted by a query tag", key, name)
		}

		values := query[key]
		if len(values) == 0 {
			continue
		}

		target := reflect.New(field.Type).Elem()
		if err := parseScalarString(values[len(values)-1], target); err != nil {
			return nil, newBindError("query parameter %q: %v", key, err)
		}

		filters[field.Name] = target.Interface()
	}

	return filters, nil
}

func bindIndexSorts(values []string, schema *model.ModelSchema) ([]string, error) {
	sorts := make([]string, 0, len(values))
	for _, raw := range values {
		descending := strings.HasPrefix(raw, "-")
		name := strings.TrimPrefix(raw, "-")
		if name == "" {
			return nil, newBindError("query parameter %q: sort field is empty", "sort")
		}

		field, ok := schema.QueryField(name)
		if !ok {
			return nil, newBindError("query parameter %q: field %q is not allowlisted by a query tag", "sort", name)
		}

		if descending {
			sorts = append(sorts, "-"+field.Name)
		} else {
			sorts = append(sorts, field.Name)
		}
	}

	return sorts, nil
}

func bindIncludes(values []string, schema *model.ModelSchema) ([]string, error) {
	includes := make([]string, 0, len(values))
	for _, path := range values {
		if err := schema.ValidateQueryRelation(path); err != nil {
			return nil, newBindError("query parameter %q: %v", "include", err)
		}

		includes = append(includes, path)
	}

	return includes, nil
}

func bindShow(c *echo.Context, plan routePlan) (map[string]any, error) {
	raw := c.Param(plan.primaryParam)
	value := reflect.New(plan.primary.Type).Elem()
	if err := parseScalarString(raw, value); err != nil {
		return nil, newBindError("path parameter %q: %v", plan.primaryParam, err)
	}

	includes, err := bindIncludes(c.QueryParams()["include"], plan.model)
	if err != nil {
		return nil, err
	}

	out := map[string]any{plan.primary.GoName: value.Interface()}
	if len(includes) > 0 {
		out["Include"] = includes
	}

	return out, nil
}

func bindPrimary(c *echo.Context, plan routePlan) (any, error) {
	raw := c.Param(plan.primaryParam)
	value := reflect.New(plan.primary.Type).Elem()

	if err := parseScalarString(raw, value); err != nil {
		return nil, newBindError("path parameter %q: %v", plan.primaryParam, err)
	}

	return value.Interface(), nil
}

func bindModelBody(c *echo.Context, plan routePlan, update bool) (any, error) {
	bodyValue, present, err := readJSONRequest(c, true)
	if err != nil {
		return nil, err
	}

	if !present {
		return nil, newBindError("request body is required")
	}

	object, ok := bodyValue.(map[string]any)
	if !ok {
		return nil, newBindError("request body must be a JSON object")
	}

	target := reflect.New(plan.model.Type()).Elem()

	for _, field := range plan.model.Fields() {
		if !field.HTTPX.Visible || field.Readonly || field.Transient || field.Relation != nil {
			continue
		}

		if update && field.Primary {
			continue
		}

		raw, ok := object[field.HTTPX.Name]
		if !ok {
			continue
		}

		dst, err := settableAtPath(target, field.Path)
		if err != nil {
			return nil, newBindError("field %q: %v", field.HTTPX.Name, err)
		}

		if err := decodeJSONValue(dst, raw); err != nil {
			return nil, newBindError("field %q: %v", field.HTTPX.Name, err)
		}
	}

	if update {
		raw := c.Param(plan.primaryParam)
		dst, err := settableAtPath(target, plan.primary.Path)
		if err != nil {
			return nil, newBindError("path parameter %q: %v", plan.primaryParam, err)
		}

		if err := parseScalarString(raw, dst); err != nil {
			return nil, newBindError("path parameter %q: %v", plan.primaryParam, err)
		}
	}

	return target.Interface(), nil
}

func bindCustomRequest(c *echo.Context, plan routePlan) (any, error) {
	inputType := plan.action.InputType
	if inputType == nil {
		return nil, newBindError("action %s has no input type", plan.action.Name)
	}

	holder := newCustomInputHolder(inputType)
	target := holder
	if holder.Kind() == reflect.Pointer {
		target = holder.Elem()
	}

	base := plan.inputBase
	if base != nil && base.Kind() == reflect.Struct && base != timeType {
		if err := bindCustomStructFields(c, plan, target); err != nil {
			return nil, err
		}

		return holder.Interface(), nil
	}

	if plan.hasBody {
		if err := bindCustomScalarBody(c, plan, target); err != nil {
			return nil, err
		}
	}

	return holder.Interface(), nil
}

func newCustomInputHolder(inputType reflect.Type) reflect.Value {
	if inputType.Kind() == reflect.Pointer {
		return reflect.New(inputType.Elem())
	}

	if inputType.Kind() == reflect.Struct {
		return reflect.New(inputType).Elem()
	}

	return reflect.New(inputType).Elem()
}

func bindCustomStructFields(c *echo.Context, plan routePlan, target reflect.Value) error {
	if plan.hasBody {
		if err := bindCustomBody(c, plan, target); err != nil {
			return err
		}
	}

	for _, field := range plan.inputFields {
		switch field.Location {
		case httpfield.Query, httpfield.Header, httpfield.Path:
			if err := bindHTTPField(c, target, field); err != nil {
				return err
			}
		}
	}

	return nil
}

func bindCustomBody(c *echo.Context, plan routePlan, target reflect.Value) error {
	bodyValue, present, err := readJSONRequest(c, false)
	if err != nil || !present {
		return err
	}

	object, ok := bodyValue.(map[string]any)
	if !ok {
		return newBindError("request body must be a JSON object")
	}

	for _, field := range plan.inputFields {
		if field.Location != httpfield.Body {
			continue
		}

		raw, ok := object[field.Name]
		if !ok {
			continue
		}

		dst, err := settableAtPath(target, field.Path)
		if err != nil {
			return newBindError("field %q: %v", field.Name, err)
		}

		if err := decodeJSONValue(dst, raw); err != nil {
			return newBindError("field %q: %v", field.Name, err)
		}
	}

	return nil
}

func bindCustomScalarBody(c *echo.Context, plan routePlan, target reflect.Value) error {
	bodyValue, present, err := readJSONRequest(c, false)
	if err != nil || !present {
		return err
	}

	if err := decodeJSONValue(target, bodyValue); err != nil {
		return newBindError("request body: %v", err)
	}

	return nil
}

func bindHTTPField(c *echo.Context, target reflect.Value, field httpfield.Field) error {
	var (
		raw string
		ok  bool
	)

	switch field.Location {
	case httpfield.Query:
		values := c.QueryParams()
		list, exists := values[field.Name]
		if exists && len(list) > 0 {
			raw, ok = list[0], true
		}
	case httpfield.Header:
		list := c.Request().Header.Values(field.Name)
		if len(list) > 0 {
			raw, ok = list[0], true
		}
	case httpfield.Path:
		raw = c.Param(field.Name)
		ok = raw != ""
	}

	if !ok {
		return nil
	}

	dst, err := settableAtPath(target, field.Path)
	if err != nil {
		return newBindError("%s parameter %q: %v", field.Location, field.Name, err)
	}

	if err := parseScalarString(raw, dst); err != nil {
		return newBindError("%s parameter %q: %v", field.Location, field.Name, err)
	}

	return nil
}

func readJSONRequest(c *echo.Context, required bool) (any, bool, error) {
	req := c.Request()
	if req.Body == nil {
		if required {
			return nil, false, newBindError("request body is required")
		}

		return nil, false, nil
	}

	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, false, newBindError("read request body: %v", err)
	}

	if len(bytes.TrimSpace(data)) == 0 {
		if required {
			return nil, false, newBindError("request body is required")
		}

		return nil, false, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, false, newBindError("invalid JSON request body: %v", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, false, newBindError("invalid JSON request body: unexpected trailing data")
	}

	return value, true, nil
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
		if field.Location != httpfield.Body {
			continue
		}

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

func parseScalarString(raw string, dst reflect.Value) error {
	if !dst.IsValid() || !dst.CanSet() {
		return fmt.Errorf("field is not settable")
	}

	if dst.Kind() == reflect.Pointer {
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}

		return parseScalarString(raw, dst.Elem())
	}

	t := dst.Type()
	if t == timeType {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return fmt.Errorf("invalid time %q", raw)
		}

		dst.Set(reflect.ValueOf(parsed))

		return nil
	}

	if isBytesType(t) {
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return fmt.Errorf("invalid base64 value")
		}

		setByteSlice(dst, decoded)

		return nil
	}

	return parseScalarKind(raw, dst)
}

func parseScalarKind(raw string, dst reflect.Value) error {
	t := dst.Type()

	switch t.Kind() {
	case reflect.String:
		dst.SetString(raw)
	case reflect.Bool:
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("invalid boolean %q", raw)
		}

		dst.SetBool(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return parseSignedScalar(raw, dst)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return parseUnsignedScalar(raw, dst)
	case reflect.Float32, reflect.Float64:
		return parseFloatScalar(raw, dst)
	default:
		return fmt.Errorf("unsupported parameter type %s", t)
	}

	return nil
}

func parseSignedScalar(raw string, dst reflect.Value) error {
	value, err := strconv.ParseInt(raw, 10, integerBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid integer %q", raw)
	}

	dst.SetInt(value)

	return nil
}

func parseUnsignedScalar(raw string, dst reflect.Value) error {
	value, err := strconv.ParseUint(raw, 10, integerBits(dst.Kind()))
	if err != nil {
		return fmt.Errorf("invalid unsigned integer %q", raw)
	}

	dst.SetUint(value)

	return nil
}

func parseFloatScalar(raw string, dst reflect.Value) error {
	bits := 64
	if dst.Kind() == reflect.Float32 {
		bits = 32
	}

	value, err := strconv.ParseFloat(raw, bits)
	if err != nil {
		return fmt.Errorf("invalid number %q", raw)
	}

	dst.SetFloat(value)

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

func isBytesType(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8
}

func (a *Adapter) writeSuccess(c *echo.Context, plan routePlan, output any) error {
	status := http.StatusOK
	noContent := false

	switch plan.action.Kind {
	case model.ActionKindStore:
		status = http.StatusCreated
	case model.ActionKindDestroy:
		status = http.StatusNoContent
		noContent = true
	}

	if noContent {
		return c.NoContent(status)
	}

	encoded, err := a.encodeValue(reflect.ValueOf(output))
	if err != nil {
		return fmt.Errorf("modelhttp: encode response: %w", err)
	}

	data, err := json.Marshal(encoded)
	if err != nil {
		return fmt.Errorf("modelhttp: encode response: %w", err)
	}

	return c.Blob(status, echo.MIMEApplicationJSON, data)
}

func (a *Adapter) encodeValue(value reflect.Value) (any, error) {
	if !value.IsValid() {
		return nil, nil
	}

	value, ok := unwrapValue(value)
	if !ok {
		return nil, nil
	}

	if value.Type() == timeType {
		return value.Interface().(time.Time).Format(time.RFC3339Nano), nil
	}

	if value.Type() == jsonNumberType {
		return value.Interface(), nil
	}

	if isBytesType(value.Type()) {
		return encodeBytes(value), nil
	}

	switch value.Kind() {
	case reflect.Struct:
		return a.encodeStructValue(value)
	case reflect.Slice, reflect.Array:
		return a.encodeSliceValue(value)
	case reflect.Map:
		return a.encodeMapValue(value)
	default:
		return encodeScalarValue(value), nil
	}
}

func unwrapValue(value reflect.Value) (reflect.Value, bool) {
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}

		value = value.Elem()
	}

	return value, true
}

func encodeBytes(value reflect.Value) any {
	if value.Kind() == reflect.Slice && value.IsNil() {
		return nil
	}

	if value.Type() != bytesType {
		value = value.Convert(bytesType)
	}

	return base64.StdEncoding.EncodeToString(value.Bytes())
}

func (a *Adapter) encodeStructValue(value reflect.Value) (any, error) {
	if schema := a.schemaForValueType(value.Type()); schema != nil {
		return a.encodeModelStruct(schema, value)
	}

	return a.encodeGenericStruct(value)
}

func (a *Adapter) encodeSliceValue(value reflect.Value) (any, error) {
	items := make([]any, value.Len())
	for i := 0; i < value.Len(); i++ {
		encoded, err := a.encodeValue(value.Index(i))
		if err != nil {
			return nil, err
		}

		items[i] = encoded
	}

	return items, nil
}

func (a *Adapter) encodeMapValue(value reflect.Value) (any, error) {
	if value.IsNil() {
		return nil, nil
	}

	out := make(map[string]any, value.Len())
	iter := value.MapRange()
	for iter.Next() {
		key := iter.Key()
		if key.Kind() == reflect.Interface {
			key = key.Elem()
		}

		if key.Kind() != reflect.String {
			continue
		}

		encoded, err := a.encodeValue(iter.Value())
		if err != nil {
			return nil, err
		}

		out[key.String()] = encoded
	}

	return out, nil
}

func encodeScalarValue(value reflect.Value) any {
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value.Uint()
	case reflect.Float32, reflect.Float64:
		return value.Float()
	default:
		if value.CanInterface() {
			return value.Interface()
		}

		return nil
	}
}

func (a *Adapter) encodeModelStruct(schema *model.ModelSchema, value reflect.Value) (any, error) {
	out := make(map[string]any, len(schema.Fields()))

	for _, field := range schema.Fields() {
		if !field.HTTPX.Visible {
			continue
		}

		encoded, err := a.encodeValue(httpfield.Lookup(value, field.Path))
		if err != nil {
			return nil, err
		}

		out[field.HTTPX.Name] = encoded
	}

	return out, nil
}

func (a *Adapter) encodeGenericStruct(value reflect.Value) (any, error) {
	fields, ok := a.cachedFields[value.Type()]
	if !ok {
		var err error
		fields, err = httpfield.ReflectStruct(value.Type())
		if err != nil {
			return nil, err
		}
	}

	out := make(map[string]any, len(fields))
	for _, field := range fields {
		encoded, err := a.encodeValue(httpfield.Lookup(value, field.Path))
		if err != nil {
			return nil, err
		}

		out[field.Name] = encoded
	}

	return out, nil
}
