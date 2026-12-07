package conv_test

import (
	"reflect"
	"testing"

	"github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/conv"
)

func newState(t *testing.T) *lua.LState {
	t.Helper()

	L := lua.NewState()
	t.Cleanup(L.Close)

	return L
}

func TestToGo_scalars(t *testing.T) {
	tests := map[string]struct {
		in   lua.LValue
		want any
	}{
		"nil value":  {lua.LNil, nil},
		"string":     {lua.LString("hello"), "hello"},
		"true":       {lua.LBool(true), true},
		"false":      {lua.LBool(false), false},
		"integer":    {lua.LNumber(42), int64(42)},
		"negative":   {lua.LNumber(-7), int64(-7)},
		"fractional": {lua.LNumber(3.5), 3.5},
		"zero":       {lua.LNumber(0), int64(0)},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := conv.ToGo(tt.in)
			if err != nil {
				t.Fatalf("ToGo: %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ToGo(%v) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestToGo_nilInterface(t *testing.T) {
	got, err := conv.ToGo(nil)
	if err != nil {
		t.Fatalf("ToGo(nil): %v", err)
	}

	if got != nil {
		t.Errorf("ToGo(nil) = %#v, want nil", got)
	}
}

func TestToGo_arrayTable(t *testing.T) {
	L := newState(t)

	tbl := L.NewTable()
	tbl.Append(lua.LString("a"))
	tbl.Append(lua.LNumber(2))

	got, err := conv.ToGo(tbl)
	if err != nil {
		t.Fatalf("ToGo: %v", err)
	}

	want := []any{"a", int64(2)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ToGo = %#v, want %#v", got, want)
	}
}

func TestToGo_mappingTable(t *testing.T) {
	L := newState(t)

	tbl := L.NewTable()
	tbl.RawSetString("name", lua.LString("alice"))
	tbl.RawSetString("age", lua.LNumber(30))

	got, err := conv.ToGo(tbl)
	if err != nil {
		t.Fatalf("ToGo: %v", err)
	}

	want := map[string]any{"name": "alice", "age": int64(30)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ToGo = %#v, want %#v", got, want)
	}
}

func TestToGo_nestedTables(t *testing.T) {
	L := newState(t)

	inner := L.NewTable()
	inner.Append(lua.LNumber(1))
	inner.Append(lua.LNumber(2))

	outer := L.NewTable()
	outer.RawSetString("items", inner)
	outer.RawSetString("ok", lua.LBool(true))

	got, err := conv.ToGo(outer)
	if err != nil {
		t.Fatalf("ToGo: %v", err)
	}

	want := map[string]any{"items": []any{int64(1), int64(2)}, "ok": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ToGo = %#v, want %#v", got, want)
	}
}

func TestToGo_mixedKeyTableBecomesMap(t *testing.T) {
	L := newState(t)

	tbl := L.NewTable()
	tbl.RawSetInt(1, lua.LString("first"))
	tbl.RawSetInt(2, lua.LString("second"))
	tbl.RawSetString("extra", lua.LString("value"))

	got, err := conv.ToGo(tbl)
	if err != nil {
		t.Fatalf("ToGo: %v", err)
	}

	if _, ok := got.(map[string]any); !ok {
		t.Fatalf("ToGo = %T, want map[string]any", got)
	}
}

func TestToGo_unsupportedKindsError(t *testing.T) {
	L := newState(t)

	tests := map[string]lua.LValue{
		"function": L.NewFunction(func(*lua.LState) int { return 0 }),
		"channel":  make(lua.LChannel),
		"userdata": L.NewUserData(),
	}

	for name, v := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := conv.ToGo(v); err == nil {
				t.Errorf("ToGo(%s) returned nil error", name)
			}
		})
	}
}

func TestToGo_unsupportedNestedValueErrors(t *testing.T) {
	L := newState(t)

	tbl := L.NewTable()
	tbl.RawSetString("fn", L.NewFunction(func(*lua.LState) int { return 0 }))

	if _, err := conv.ToGo(tbl); err == nil {
		t.Error("ToGo on table containing a function returned nil error")
	}
}

func TestToLua_scalars(t *testing.T) {
	L := newState(t)

	tests := map[string]struct {
		in   any
		want lua.LValue
	}{
		"string":    {"hi", lua.LString("hi")},
		"bool":      {true, lua.LBool(true)},
		"int":       {int(1), lua.LNumber(1)},
		"int64":     {int64(2), lua.LNumber(2)},
		"uint64":    {uint64(3), lua.LNumber(3)},
		"float64":   {4.5, lua.LNumber(4.5)},
		"nil":       {nil, lua.LNil},
		"lua value": {lua.LString("passthrough"), lua.LString("passthrough")},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := conv.ToLua(L, tt.in)
			if err != nil {
				t.Fatalf("ToLua: %v", err)
			}

			if got != tt.want {
				t.Errorf("ToLua(%#v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestToLua_sliceBecomesArrayTable(t *testing.T) {
	L := newState(t)

	got, err := conv.ToLua(L, []any{"a", 2, true})
	if err != nil {
		t.Fatalf("ToLua: %v", err)
	}

	tbl, ok := got.(*lua.LTable)
	if !ok {
		t.Fatalf("ToLua = %T, want *lua.LTable", got)
	}

	if tbl.Len() != 3 {
		t.Fatalf("table len = %d, want 3", tbl.Len())
	}

	if tbl.RawGetInt(1) != lua.LString("a") {
		t.Errorf("index 1 = %v", tbl.RawGetInt(1))
	}

	if tbl.RawGetInt(3) != lua.LBool(true) {
		t.Errorf("index 3 = %v", tbl.RawGetInt(3))
	}
}

func TestToLua_mapBecomesTable(t *testing.T) {
	L := newState(t)

	got, err := conv.ToLua(L, map[string]any{"name": "alice", "age": int64(30)})
	if err != nil {
		t.Fatalf("ToLua: %v", err)
	}

	tbl, ok := got.(*lua.LTable)
	if !ok {
		t.Fatalf("ToLua = %T, want *lua.LTable", got)
	}

	if tbl.RawGetString("name") != lua.LString("alice") {
		t.Errorf("name = %v", tbl.RawGetString("name"))
	}

	if tbl.RawGetString("age") != lua.LNumber(30) {
		t.Errorf("age = %v", tbl.RawGetString("age"))
	}
}

func TestToLua_nestedSlicesAndMaps(t *testing.T) {
	L := newState(t)

	got, err := conv.ToLua(L, map[string]any{
		"tags": []string{"a", "b"},
		"meta": map[string]any{"n": 1},
	})
	if err != nil {
		t.Fatalf("ToLua: %v", err)
	}

	tbl := got.(*lua.LTable)

	tags, ok := tbl.RawGetString("tags").(*lua.LTable)
	if !ok || tags.Len() != 2 {
		t.Fatalf("tags = %v", tbl.RawGetString("tags"))
	}

	meta, ok := tbl.RawGetString("meta").(*lua.LTable)
	if !ok || meta.RawGetString("n") != lua.LNumber(1) {
		t.Fatalf("meta = %v", tbl.RawGetString("meta"))
	}
}

func TestToLua_namedScalarTypes(t *testing.T) {
	L := newState(t)

	type count int64
	type label string
	type ratio float64
	type flag bool

	tests := map[string]struct {
		in   any
		want lua.LValue
	}{
		"named int":    {count(5), lua.LNumber(5)},
		"named string": {label("x"), lua.LString("x")},
		"named float":  {ratio(0.5), lua.LNumber(0.5)},
		"named bool":   {flag(true), lua.LBool(true)},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := conv.ToLua(L, tt.in)
			if err != nil {
				t.Fatalf("ToLua: %v", err)
			}

			if got != tt.want {
				t.Errorf("ToLua(%#v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestToGo_typedNilPointerIsNil(t *testing.T) {
	var tbl *lua.LTable

	got, err := conv.ToGo(tbl)
	if err != nil {
		t.Fatalf("ToGo(nil table): %v", err)
	}

	if got != nil {
		t.Errorf("ToGo(nil table) = %#v, want nil", got)
	}
}

func TestToLua_typedNilPointerIsNil(t *testing.T) {
	L := newState(t)

	var tbl *lua.LTable

	got, err := conv.ToLua(L, tbl)
	if err != nil {
		t.Fatalf("ToLua(nil table): %v", err)
	}

	if got != lua.LNil {
		t.Errorf("ToLua(nil table) = %v, want LNil", got)
	}
}

func TestToLua_unsupportedTypeErrors(t *testing.T) {
	L := newState(t)

	type unsupported struct{ X int }

	if _, err := conv.ToLua(L, unsupported{X: 1}); err == nil {
		t.Error("ToLua(struct) returned nil error")
	}

	if _, err := conv.ToLua(nil, "value"); err == nil {
		t.Error("ToLua(nil state) returned nil error")
	}
}

func TestRoundTrip_preservesNestedShape(t *testing.T) {
	L := newState(t)

	in := map[string]any{
		"name": "alice",
		"nums": []any{int64(1), int64(2)},
		"on":   true,
	}

	lv, err := conv.ToLua(L, in)
	if err != nil {
		t.Fatalf("ToLua: %v", err)
	}

	out, err := conv.ToGo(lv)
	if err != nil {
		t.Fatalf("ToGo: %v", err)
	}

	if !reflect.DeepEqual(out, in) {
		t.Errorf("round trip = %#v, want %#v", out, in)
	}
}
