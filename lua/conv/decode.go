package conv

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/gopher-lua"
)

// DecodeOption configures one DecodeWith call.
type DecodeOption func(*decodeConfig)

// decodeConfig is the resolved configuration for one decode.
type decodeConfig struct {
	ignoreUnknown bool
}

// IgnoreUnknown makes DecodeWith skip table keys that match no struct
// field instead of returning an error. The default is strict: an unknown
// key is a typo in the Lua script and is reported with the field path.
func IgnoreUnknown() DecodeOption {
	return func(c *decodeConfig) { c.ignoreUnknown = true }
}

// Decode decodes a Lua value into the Go value out points to.
//
// Decode is the strict form of DecodeWith: a table key that matches no
// struct field is an error.
func Decode(lv lua.LValue, out any) error {
	return DecodeWith(lv, out)
}

// DecodeWith decodes a Lua value into the Go value out points to, which
// must be a non-nil pointer.
//
// The mapping is the typed counterpart of ToGo:
//
//	*LTable (object)   -> struct, map with string keys, or *LTable-shaped
//	                      slice/array (keys 1..n)
//	LBool              -> bool
//	LString            -> string (a named string type works too)
//	LNumber            -> int/uint/float field when the number is integral
//	                      and in range for the field; float fields accept any
//	                      number
//	LNil / absent      -> the destination is left untouched; a pointer field
//	                      stays nil
//
// Struct fields are matched by their lua:"name" tag. A field without a tag
// matches its Go name; matching is case-insensitive when no exact match
// exists. A lua:"-" tag skips the field entirely (the corresponding Lua
// key then counts as unknown). Unexported fields are never decoded.
// Anonymous embedded structs are flattened into the parent's key space,
// including embedded pointers, which are allocated only when one of their
// keys is present; an unexported embedded pointer type cannot be allocated
// and is an error when one of its keys is present. If two fields match one
// key at the same embedding depth the decode fails as ambiguous.
//
// Nested structs, pointers, slices, arrays and maps decode recursively.
// Slices and arrays require the table's array part (keys 1..n with no
// holes, and no other keys); arrays may be filled by a shorter table but
// not overflowed. Maps require string keys and decode by merging: entries
// already in the map are kept unless the table carries that key, and an
// empty table leaves an existing map as it was, while a nil map becomes
// empty. An absent key leaves the field as it was.
//
// A decode that fails part-way may have populated the fields and map
// entries it reached before the error; the destination is not rolled back.
// A float field accepts any Lua number, including NaN and the infinities.
//
// Unlike the Call scalar helpers, Decode performs no string↔number
// coercion: a Lua string never becomes an integer field and a number never
// becomes a string field. That strictness is the point of a typed options
// table, where "300" and 300 coming from the script should not paper over a
// bug in the caller.
//
// A table that contains itself, directly or through other tables, has no
// Go equivalent: it is an error carrying the field path, e.g.
// "results[1].self: cyclic table", rather than unbounded recursion. A table
// reachable twice without forming a cycle (the same table under two keys)
// decodes twice as usual.
//
// Errors carry the field path and describe the mismatch, for example
// "options.timeout_ms: want integer, got string" or
// "jobs[2].labels["env"]: want string, got number". Unknown keys read
// "options: unknown field \"timout\"". Decode prefixes the whole message
// with "conv: decode: ".
func DecodeWith(lv lua.LValue, out any, opts ...DecodeOption) error {
	cfg := decodeConfig{}

	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	rv := reflect.ValueOf(out)
	if !rv.IsValid() || rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("conv: decode: want a non-nil pointer, got %T", out)
	}

	if isLuaNil(lv) {
		return nil
	}

	st := &decodeState{decodeConfig: cfg, seen: make(map[*lua.LTable]struct{})}

	if err := decodeValue("", lv, rv.Elem(), st); err != nil {
		return fmt.Errorf("conv: decode: %w", err)
	}

	return nil
}

// decodeState carries one decode's configuration and the tables currently
// being decoded, so a cyclic table is reported instead of recursing until
// the stack or memory is exhausted.
type decodeState struct {
	decodeConfig

	seen map[*lua.LTable]struct{}
}

// enter records tbl as being decoded and returns the matching leave. A
// table met twice on one decode path is a cycle; a table that is merely
// shared between sibling fields is entered and left per field.
func (st *decodeState) enter(path string, tbl *lua.LTable) (func(), error) {
	if _, ok := st.seen[tbl]; ok {
		return nil, decodeErrf(path, "cyclic table")
	}

	st.seen[tbl] = struct{}{}

	return func() { delete(st.seen, tbl) }, nil
}

// decodeValue decodes lv into the settable value rv.
func decodeValue(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	if isLuaNil(lv) {
		return nil
	}

	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			rv.Set(reflect.New(rv.Type().Elem()))
		}

		return decodeValue(path, lv, rv.Elem(), st)
	}

	switch rv.Kind() {
	case reflect.Struct:
		return decodeStruct(path, lv, rv, st)

	case reflect.Map:
		return decodeMap(path, lv, rv, st)

	case reflect.Slice:
		return decodeSlice(path, lv, rv, st)

	case reflect.Array:
		return decodeArray(path, lv, rv, st)

	case reflect.Interface:
		return decodeInterface(path, lv, rv, st)

	case reflect.String:
		return decodeString(path, lv, rv)

	case reflect.Bool:
		return decodeBool(path, lv, rv)

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return decodeInt(path, lv, rv)

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return decodeUint(path, lv, rv)

	case reflect.Float32, reflect.Float64:
		return decodeFloat(path, lv, rv)

	default:
		return decodeErrf(path, "unsupported destination type %s", rv.Type())
	}
}

// decodeStruct fills a struct from the string keys of a Lua table.
func decodeStruct(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	tbl, err := wantTable(path, lv)
	if err != nil {
		return err
	}

	leave, err := st.enter(path, tbl)
	if err != nil {
		return err
	}

	defer leave()

	fields := structFields(rv.Type())

	for _, entry := range tableEntries(tbl) {
		key, ok := entry.key.(lua.LString)
		if !ok {
			return decodeErrf(path, "want string key, got %s", entry.key.Type())
		}

		name := string(key)

		field, err := lookupField(path, fields, name)
		if err != nil {
			return err
		}

		if field == nil {
			if st.ignoreUnknown {
				continue
			}

			return decodeErrf(path, "unknown field %q", name)
		}

		fv, err := fieldValue(rv, field)
		if err != nil {
			return decodeErrf(path, "%v", err)
		}

		if err := decodeValue(joinField(path, name), entry.value, fv, st); err != nil {
			return err
		}
	}

	return nil
}

// decodeMap fills a map with string keys from a Lua table.
func decodeMap(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	tbl, err := wantTable(path, lv)
	if err != nil {
		return err
	}

	leave, err := st.enter(path, tbl)
	if err != nil {
		return err
	}

	defer leave()

	keyType := rv.Type().Key()
	if keyType.Kind() != reflect.String {
		return decodeErrf(path, "unsupported map key type %s", keyType)
	}

	if rv.IsNil() {
		rv.Set(reflect.MakeMap(rv.Type()))
	}

	for _, entry := range tableEntries(tbl) {
		key, ok := entry.key.(lua.LString)
		if !ok {
			return decodeErrf(path, "want string key, got %s", entry.key.Type())
		}

		elem := reflect.New(rv.Type().Elem()).Elem()

		if err := decodeValue(joinIndex(path, strconv.Quote(string(key))), entry.value, elem, st); err != nil {
			return err
		}

		rv.SetMapIndex(reflect.ValueOf(string(key)).Convert(keyType), elem)
	}

	return nil
}

// decodeSlice fills a slice from a Lua table's array part.
func decodeSlice(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	tbl, err := wantTable(path, lv)
	if err != nil {
		return err
	}

	leave, err := st.enter(path, tbl)
	if err != nil {
		return err
	}

	defer leave()

	n, err := arrayLen(path, tbl)
	if err != nil {
		return err
	}

	out := reflect.MakeSlice(rv.Type(), n, n)

	for i := 1; i <= n; i++ {
		if err := decodeValue(joinIndex(path, strconv.Itoa(i)), tbl.RawGetInt(i), out.Index(i-1), st); err != nil {
			return err
		}
	}

	rv.Set(out)

	return nil
}

// decodeArray fills an array from a Lua table's array part. A shorter table
// leaves the trailing elements at their current value; a longer table is an
// error.
func decodeArray(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	tbl, err := wantTable(path, lv)
	if err != nil {
		return err
	}

	leave, err := st.enter(path, tbl)
	if err != nil {
		return err
	}

	defer leave()

	n, err := arrayLen(path, tbl)
	if err != nil {
		return err
	}

	if n > rv.Len() {
		return decodeErrf(path, "array length %d exceeds %d", n, rv.Len())
	}

	for i := 1; i <= n; i++ {
		if err := decodeValue(joinIndex(path, strconv.Itoa(i)), tbl.RawGetInt(i), rv.Index(i-1), st); err != nil {
			return err
		}
	}

	return nil
}

// decodeInterface stores the value's natural Go form, the same mapping ToGo
// applies. It is limited to the empty interface.
func decodeInterface(path string, lv lua.LValue, rv reflect.Value, st *decodeState) error {
	if rv.Type().NumMethod() != 0 {
		return decodeErrf(path, "unsupported destination type %s", rv.Type())
	}

	// Share the decode path so a cycle that loops back through this
	// interface is reported once, with this field's path.
	value, err := toGo(lv, st.seen)
	if err != nil {
		return decodeErrf(path, "%s", strings.TrimPrefix(err.Error(), "conv: "))
	}

	if value == nil {
		return nil
	}

	rv.Set(reflect.ValueOf(value))

	return nil
}

// decodeString fills a string (or named string) field.
func decodeString(path string, lv lua.LValue, rv reflect.Value) error {
	str, ok := lv.(lua.LString)
	if !ok {
		return decodeErrf(path, "want string, got %s", describe(lv))
	}

	rv.SetString(string(str))

	return nil
}

// decodeBool fills a bool (or named bool) field.
func decodeBool(path string, lv lua.LValue, rv reflect.Value) error {
	b, ok := lv.(lua.LBool)
	if !ok {
		return decodeErrf(path, "want boolean, got %s", describe(lv))
	}

	rv.SetBool(bool(b))

	return nil
}

// decodeInt fills a signed integer field, requiring an integral Lua number
// that fits the field's width.
func decodeInt(path string, lv lua.LValue, rv reflect.Value) error {
	num, ok := lv.(lua.LNumber)
	if !ok {
		return decodeErrf(path, "want integer, got %s", describe(lv))
	}

	n := float64(num)
	if err := whole(path, n); err != nil {
		return err
	}

	if n < math.MinInt64 || n >= math.Ldexp(1, 63) {
		return decodeErrf(path, "%v out of range for %s", n, rv.Type())
	}

	i := int64(n)
	if rv.OverflowInt(i) {
		return decodeErrf(path, "%d overflows %s", i, rv.Type())
	}

	rv.SetInt(i)

	return nil
}

// decodeUint fills an unsigned integer field, requiring a non-negative
// integral Lua number that fits the field's width.
func decodeUint(path string, lv lua.LValue, rv reflect.Value) error {
	num, ok := lv.(lua.LNumber)
	if !ok {
		return decodeErrf(path, "want integer, got %s", describe(lv))
	}

	n := float64(num)
	if err := whole(path, n); err != nil {
		return err
	}

	if n < 0 || n >= math.Ldexp(1, 64) {
		return decodeErrf(path, "%v out of range for %s", n, rv.Type())
	}

	u := uint64(n)
	if rv.OverflowUint(u) {
		return decodeErrf(path, "%d overflows %s", u, rv.Type())
	}

	rv.SetUint(u)

	return nil
}

// decodeFloat fills a float field from any Lua number.
func decodeFloat(path string, lv lua.LValue, rv reflect.Value) error {
	num, ok := lv.(lua.LNumber)
	if !ok {
		return decodeErrf(path, "want number, got %s", describe(lv))
	}

	f := float64(num)
	if rv.OverflowFloat(f) {
		return decodeErrf(path, "%v overflows %s", f, rv.Type())
	}

	rv.SetFloat(f)

	return nil
}

// whole reports whether n is an integral number, returning the type error
// when it is fractional, NaN or infinite.
func whole(path string, n float64) error {
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
		return decodeErrf(path, "want integer, got %v", n)
	}

	return nil
}

// wantTable returns lv as a Lua table, or the type error for the path.
func wantTable(path string, lv lua.LValue) (*lua.LTable, error) {
	tbl, ok := lv.(*lua.LTable)
	if !ok {
		return nil, decodeErrf(path, "want table, got %s", describe(lv))
	}

	return tbl, nil
}

// arrayLen returns the array length of a table destined for a slice or
// array, rejecting any key outside the contiguous 1..n array part.
func arrayLen(path string, tbl *lua.LTable) (int, error) {
	maxn := tbl.MaxN()

	for _, entry := range tableEntries(tbl) {
		num, ok := entry.key.(lua.LNumber)
		if !ok {
			return 0, decodeErrf(path, "want array, got key %s", describeKey(entry.key))
		}

		i := float64(num)
		if i != math.Trunc(i) || i < 1 || i > float64(maxn) {
			return 0, decodeErrf(path, "want array, got key %s", describeKey(entry.key))
		}
	}

	for i := 1; i <= maxn; i++ {
		if tbl.RawGetInt(i) == lua.LNil {
			return 0, decodeErrf(path, "want array, missing index %d", i)
		}
	}

	return maxn, nil
}

// fieldInfo is one decodable struct field after tag resolution and
// embedded-struct flattening.
type fieldInfo struct {
	// name is the Lua key the field answers to.
	name string

	// index is the reflect field index path from the struct root.
	index []int

	// depth is the embedding depth, used to prefer shallower fields.
	depth int

	// label names the field for ambiguity errors, e.g. "Options.Timeout".
	label string
}

// structFields lists the decodable fields of a struct type, flattening
// untagged anonymous struct (and struct pointer) fields.
func structFields(t reflect.Type) []fieldInfo {
	fields := make([]fieldInfo, 0, t.NumField())

	// A pointer may embed its own struct type, which is legal Go but would
	// unroll forever when flattening. seen holds the types on the current
	// flattening path; a recursive embedding contributes nothing new.
	seen := make(map[reflect.Type]bool)

	var walk func(t reflect.Type, prefix []int, depth int, label string)

	walk = func(t reflect.Type, prefix []int, depth int, label string) {
		seen[t] = true

		defer delete(seen, t)

		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)

			name, skip, tagged := luaFieldName(field)
			if skip {
				continue
			}

			index := make([]int, len(prefix)+1)
			copy(index, prefix)
			index[len(prefix)] = i

			if inner, ok := embeddedStruct(field, tagged); ok {
				if !seen[inner] {
					walk(inner, index, depth+1, label+"."+field.Name)
				}

				continue
			}

			if field.PkgPath != "" {
				continue
			}

			if name == "" {
				name = field.Name
			}

			fields = append(fields, fieldInfo{
				name:  name,
				index: index,
				depth: depth,
				label: strings.TrimPrefix(label+"."+field.Name, "."),
			})
		}
	}

	walk(t, nil, 0, t.Name())

	return fields
}

// embeddedStruct reports the struct type that an untagged anonymous field
// promotes into its parent, if it promotes one at all.
func embeddedStruct(field reflect.StructField, tagged bool) (reflect.Type, bool) {
	if !field.Anonymous || tagged {
		return nil, false
	}

	inner := field.Type
	if inner.Kind() == reflect.Pointer {
		inner = inner.Elem()
	}

	if inner.Kind() != reflect.Struct {
		return nil, false
	}

	return inner, true
}

// luaFieldName resolves a field's Lua name from its lua tag. skip reports a
// "-" tag and tagged reports whether the tag supplied an explicit name.
func luaFieldName(field reflect.StructField) (name string, skip, tagged bool) {
	tag, ok := field.Tag.Lookup("lua")
	if !ok {
		return "", false, false
	}

	if i := strings.IndexByte(tag, ','); i >= 0 {
		tag = tag[:i]
	}

	switch tag {
	case "-":
		return "", true, true
	case "":
		return "", false, false
	default:
		return tag, false, true
	}
}

// lookupField finds the field answering to key: exact matches first, then
// case-insensitive ones, preferring the shallowest embedding depth. A nil
// field with a nil error means no field matched.
func lookupField(path string, fields []fieldInfo, key string) (*fieldInfo, error) {
	exact := make([]*fieldInfo, 0, 1)
	folded := make([]*fieldInfo, 0, 1)

	for i := range fields {
		switch {
		case fields[i].name == key:
			exact = append(exact, &fields[i])
		case strings.EqualFold(fields[i].name, key):
			folded = append(folded, &fields[i])
		}
	}

	matches := exact
	if len(matches) == 0 {
		matches = folded
	}

	if len(matches) == 0 {
		return nil, nil
	}

	depth := matches[0].depth
	for _, match := range matches[1:] {
		if match.depth < depth {
			depth = match.depth
		}
	}

	best := make([]*fieldInfo, 0, len(matches))

	for _, match := range matches {
		if match.depth == depth {
			best = append(best, match)
		}
	}

	if len(best) > 1 {
		return nil, decodeErrf(path, "ambiguous field %q (%s and %s)", key, best[0].label, best[1].label)
	}

	return best[0], nil
}

// fieldValue returns the settable value for a field index path,
// allocating any nil embedded pointers along the way.
func fieldValue(rv reflect.Value, field *fieldInfo) (reflect.Value, error) {
	for _, i := range field.index[:len(field.index)-1] {
		rv = rv.Field(i)

		if rv.Kind() == reflect.Pointer {
			if rv.IsNil() {
				if !rv.CanSet() {
					return reflect.Value{}, fmt.Errorf("cannot allocate embedded pointer %s", rv.Type())
				}

				rv.Set(reflect.New(rv.Type().Elem()))
			}

			rv = rv.Elem()
		}
	}

	fv := rv.Field(field.index[len(field.index)-1])
	if !fv.CanSet() {
		return reflect.Value{}, fmt.Errorf("cannot set field %s", field.label)
	}

	return fv, nil
}

// tableEntry is one key/value pair of a Lua table.
type tableEntry struct {
	key   lua.LValue
	value lua.LValue
}

// tableEntries snapshots a table's pairs, sorted by key so error reporting
// is deterministic rather than dependent on Go's map iteration order.
func tableEntries(tbl *lua.LTable) []tableEntry {
	entries := make([]tableEntry, 0, tbl.Len())

	tbl.ForEach(func(key, value lua.LValue) {
		entries = append(entries, tableEntry{key: key, value: value})
	})

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].key.Type() != entries[j].key.Type() {
			return entries[i].key.Type().String() < entries[j].key.Type().String()
		}

		return entries[i].key.String() < entries[j].key.String()
	})

	return entries
}

// isLuaNil reports whether v is Lua's nil, including a typed nil LValue.
func isLuaNil(v lua.LValue) bool {
	if v == nil || v == lua.LNil {
		return true
	}

	rv := reflect.ValueOf(v)

	return isNilable(rv.Kind()) && rv.IsNil()
}

// describe names a Lua value's type for a mismatch message.
func describe(v lua.LValue) string {
	return v.Type().String()
}

// describeKey renders a table key for an error message: string keys are
// quoted, numbers render as their value.
func describeKey(v lua.LValue) string {
	switch key := v.(type) {
	case lua.LString:
		return strconv.Quote(string(key))
	case lua.LNumber:
		return strconv.FormatFloat(float64(key), 'g', -1, 64)
	default:
		return describe(v)
	}
}

// joinField extends a field path with a struct field name.
func joinField(path, name string) string {
	if path == "" {
		return name
	}

	return path + "." + name
}

// joinIndex extends a path with a slice index or map key.
func joinIndex(path, index string) string {
	return path + "[" + index + "]"
}

// decodeErrf builds an error carrying the field path. An empty path is the
// decode root, which needs no prefix.
func decodeErrf(path, format string, args ...any) error {
	message := fmt.Sprintf(format, args...)
	if path == "" {
		return errors.New(message)
	}

	return fmt.Errorf("%s: %s", path, message)
}
