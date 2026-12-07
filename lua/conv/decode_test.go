package conv_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/conv"
)

// object builds a Lua table from string keys.
func object(L *lua.LState, fields map[string]lua.LValue) *lua.LTable {
	tbl := L.NewTable()
	for key, value := range fields {
		tbl.RawSetString(key, value)
	}

	return tbl
}

// array builds a Lua table with values at keys 1..n.
func array(L *lua.LState, values ...lua.LValue) *lua.LTable {
	tbl := L.NewTable()
	for i, value := range values {
		tbl.RawSetInt(i+1, value)
	}

	return tbl
}

func TestDecode_structFields(t *testing.T) {
	L := newState(t)

	type options struct {
		Name    string
		Timeout int    `lua:"timeout_ms"`
		Debug   bool   `lua:"debug"`
		Skipped string `lua:"-"`
		ignored string
	}

	var got options

	tbl := object(L, map[string]lua.LValue{
		"name":       lua.LString("alice"),
		"TIMEOUT_MS": lua.LNumber(300),
		"debug":      lua.LBool(true),
		"Skipped":    lua.LString("nope"),
		"ignored":    lua.LString("nope"),
	})

	// The skipped tag and the unexported field match no field, so
	// IgnoreUnknown is what lets this decode succeed.
	if err := conv.DecodeWith(tbl, &got, conv.IgnoreUnknown()); err != nil {
		t.Fatalf("DecodeWith: %v", err)
	}

	want := options{Name: "alice", Timeout: 300, Debug: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decode = %+v, want %+v", got, want)
	}
}

func TestDecode_nestedStructs(t *testing.T) {
	L := newState(t)

	type pool struct {
		Size int `lua:"size"`
		Idle int `lua:"idle_conns"`
	}

	type server struct {
		Host string `lua:"host"`
		TLS  struct {
			Enabled bool   `lua:"enabled"`
			Cert    string `lua:"cert"`
		} `lua:"tls"`
		Pool *pool `lua:"pool"`
	}

	tbl := object(L, map[string]lua.LValue{
		"host": lua.LString("localhost"),
		"tls": object(L, map[string]lua.LValue{
			"enabled": lua.LBool(true),
			"cert":    lua.LString("/etc/cert.pem"),
		}),
		"pool": object(L, map[string]lua.LValue{
			"size":       lua.LNumber(10),
			"idle_conns": lua.LNumber(2),
		}),
	})

	var got server
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Host != "localhost" {
		t.Errorf("Host = %q", got.Host)
	}

	if !got.TLS.Enabled || got.TLS.Cert != "/etc/cert.pem" {
		t.Errorf("TLS = %+v", got.TLS)
	}

	if got.Pool == nil || *got.Pool != (pool{Size: 10, Idle: 2}) {
		t.Errorf("Pool = %+v", got.Pool)
	}
}

func TestDecode_pointerFieldsAreAbsent(t *testing.T) {
	L := newState(t)

	type inner struct {
		Value int `lua:"value"`
	}

	type outer struct {
		Present *inner `lua:"present"`
		Absent  *inner `lua:"absent"`
		Count   int    `lua:"count"`
	}

	tbl := object(L, map[string]lua.LValue{
		"present": object(L, map[string]lua.LValue{"value": lua.LNumber(7)}),
	})

	got := outer{Count: 42}
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Present == nil || got.Present.Value != 7 {
		t.Errorf("Present = %+v", got.Present)
	}

	if got.Absent != nil {
		t.Errorf("Absent = %+v, want nil", got.Absent)
	}

	if got.Count != 42 {
		t.Errorf("Count = %d, want the untouched 42", got.Count)
	}
}

func TestDecode_topLevelPointerAllocated(t *testing.T) {
	L := newState(t)

	type inner struct {
		Value int `lua:"value"`
	}

	var got *inner

	if err := conv.Decode(object(L, map[string]lua.LValue{"value": lua.LNumber(3)}), &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got == nil || got.Value != 3 {
		t.Fatalf("Decode = %+v, want &{3}", got)
	}
}

func TestDecode_luaNilLeavesDestinationUntouched(t *testing.T) {
	type options struct {
		Name string `lua:"name"`
	}

	var typedNil *lua.LTable

	tests := map[string]lua.LValue{
		"LNil":      lua.LNil,
		"nil value": nil,
		"typed nil": typedNil,
	}

	for name, lv := range tests {
		t.Run(name, func(t *testing.T) {
			got := options{Name: "untouched"}
			if err := conv.Decode(lv, &got); err != nil {
				t.Fatalf("Decode: %v", err)
			}

			if got.Name != "untouched" {
				t.Errorf("Name = %q, want untouched", got.Name)
			}
		})
	}
}

func TestDecode_slices(t *testing.T) {
	L := newState(t)

	type item struct {
		Label string `lua:"label"`
		Count int    `lua:"count"`
	}

	type payload struct {
		Tags  []string `lua:"tags"`
		Items []item   `lua:"items"`
		Pair  [2]int   `lua:"pair"`
	}

	tbl := object(L, map[string]lua.LValue{
		"tags": array(L, lua.LString("x"), lua.LString("y")),
		"items": array(L,
			object(L, map[string]lua.LValue{"label": lua.LString("a"), "count": lua.LNumber(1)}),
			object(L, map[string]lua.LValue{"label": lua.LString("b"), "count": lua.LNumber(2)}),
		),
		"pair": array(L, lua.LNumber(4)),
	})

	var got payload
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	want := payload{
		Tags:  []string{"x", "y"},
		Items: []item{{Label: "a", Count: 1}, {Label: "b", Count: 2}},
		Pair:  [2]int{4, 0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decode = %#v, want %#v", got, want)
	}
}

func TestDecode_emptyTableBecomesEmptySliceAndMap(t *testing.T) {
	L := newState(t)

	type payload struct {
		Tags   []string          `lua:"tags"`
		Labels map[string]string `lua:"labels"`
	}

	tbl := object(L, map[string]lua.LValue{
		"tags":   L.NewTable(),
		"labels": L.NewTable(),
	})

	var got payload
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Tags == nil || len(got.Tags) != 0 {
		t.Errorf("Tags = %#v, want an empty non-nil slice", got.Tags)
	}

	if got.Labels == nil || len(got.Labels) != 0 {
		t.Errorf("Labels = %#v, want an empty non-nil map", got.Labels)
	}
}

func TestDecode_mapsMergeIntoExistingEntries(t *testing.T) {
	L := newState(t)

	got := map[string]string{"keep": "me"}

	if err := conv.Decode(object(L, map[string]lua.LValue{"added": lua.LString("x")}), &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	want := map[string]string{"keep": "me", "added": "x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decode = %#v, want %#v", got, want)
	}
}

func TestDecode_rootMapAndSlice(t *testing.T) {
	L := newState(t)

	type job struct {
		Name   string   `lua:"name"`
		Weight float64  `lua:"weight"`
		Tags   []string `lua:"tags"`
	}

	var jobs []job

	tbl := array(L,
		object(L, map[string]lua.LValue{
			"name":   lua.LString("a"),
			"weight": lua.LNumber(1.5),
			"tags":   array(L, lua.LString("x")),
		}),
		object(L, map[string]lua.LValue{"name": lua.LString("b")}),
	)

	if err := conv.Decode(tbl, &jobs); err != nil {
		t.Fatalf("Decode slice: %v", err)
	}

	want := []job{{Name: "a", Weight: 1.5, Tags: []string{"x"}}, {Name: "b"}}
	if !reflect.DeepEqual(jobs, want) {
		t.Errorf("Decode = %#v, want %#v", jobs, want)
	}

	var byName map[string]job
	if err := conv.Decode(object(L, map[string]lua.LValue{"b": tbl.RawGetInt(2)}), &byName); err != nil {
		t.Fatalf("Decode map: %v", err)
	}

	if byName["b"].Name != "b" {
		t.Errorf("Decode = %#v, want the b entry", byName)
	}
}

func TestDecode_arraysRejectOverflow(t *testing.T) {
	L := newState(t)

	type payload struct {
		Pair [2]int `lua:"pair"`
	}

	var got payload

	err := conv.Decode(object(L, map[string]lua.LValue{
		"pair": array(L, lua.LNumber(1), lua.LNumber(2), lua.LNumber(3)),
	}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a 3-element table into [2]int")
	}

	if !strings.Contains(err.Error(), "array length 3 exceeds 2") {
		t.Errorf("error = %v, want an array-length message", err)
	}
}

func TestDecode_slicesRejectNonArrayKeys(t *testing.T) {
	L := newState(t)

	type payload struct {
		Tags []string `lua:"tags"`
	}

	tbl := object(L, map[string]lua.LValue{
		"tags": object(L, map[string]lua.LValue{"extra": lua.LString("x")}),
	})

	var got payload

	err := conv.Decode(tbl, &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a non-array table into a slice")
	}

	if !strings.Contains(err.Error(), `tags: want array, got key "extra"`) {
		t.Errorf("error = %v, want an array-key message", err)
	}
}

func TestDecode_slicesRejectHoles(t *testing.T) {
	L := newState(t)

	type payload struct {
		Tags []string `lua:"tags"`
	}

	// Key 2 is absent, so the array part is not contiguous.
	tbl := L.NewTable()
	tbl.RawSetInt(1, lua.LString("a"))
	tbl.RawSetInt(3, lua.LString("c"))

	var got payload

	err := conv.Decode(object(L, map[string]lua.LValue{"tags": tbl}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a table with a hole")
	}

	if !strings.Contains(err.Error(), "want array, missing index 2") {
		t.Errorf("error = %v, want a missing-index message", err)
	}
}

func TestDecode_mapsWithStringKeys(t *testing.T) {
	L := newState(t)

	type meta struct {
		Weight int `lua:"weight"`
	}

	type payload struct {
		Labels map[string]string `lua:"labels"`
		Meta   map[string]meta   `lua:"meta"`
		Any    map[string]any    `lua:"any"`
	}

	tbl := object(L, map[string]lua.LValue{
		"labels": object(L, map[string]lua.LValue{"env": lua.LString("prod")}),
		"meta": object(L, map[string]lua.LValue{
			"heavy": object(L, map[string]lua.LValue{"weight": lua.LNumber(9)}),
		}),
		"any": object(L, map[string]lua.LValue{
			"n":  lua.LNumber(1),
			"ok": lua.LBool(true),
		}),
	})

	var got payload
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	wantLabels := map[string]string{"env": "prod"}
	if !reflect.DeepEqual(got.Labels, wantLabels) {
		t.Errorf("Labels = %#v, want %#v", got.Labels, wantLabels)
	}

	wantMeta := map[string]meta{"heavy": {Weight: 9}}
	if !reflect.DeepEqual(got.Meta, wantMeta) {
		t.Errorf("Meta = %#v, want %#v", got.Meta, wantMeta)
	}

	wantAny := map[string]any{"n": int64(1), "ok": true}
	if !reflect.DeepEqual(got.Any, wantAny) {
		t.Errorf("Any = %#v, want %#v", got.Any, wantAny)
	}
}

func TestDecode_mapsRejectNonStringKeys(t *testing.T) {
	L := newState(t)

	t.Run("Go key type", func(t *testing.T) {
		got := map[int]string{}

		err := conv.Decode(object(L, map[string]lua.LValue{"a": lua.LString("x")}), &got)
		if err == nil {
			t.Fatal("Decode returned nil error for map[int]string")
		}

		if !strings.Contains(err.Error(), "unsupported map key type int") {
			t.Errorf("error = %v, want an unsupported-key-type message", err)
		}
	})

	t.Run("Lua key type", func(t *testing.T) {
		tbl := L.NewTable()
		tbl.RawSetInt(1, lua.LString("x"))

		got := map[string]string{}

		err := conv.Decode(tbl, &got)
		if err == nil {
			t.Fatal("Decode returned nil error for a numeric Lua key")
		}

		if !strings.Contains(err.Error(), "want string key, got number") {
			t.Errorf("error = %v, want a string-key message", err)
		}
	})
}

func TestDecode_numericEdges(t *testing.T) {
	tests := map[string]struct {
		out   any
		value lua.LValue
		want  any
		err   string
	}{
		"whole number":           {new(int), lua.LNumber(42), 42, ""},
		"whole float form":       {new(int), lua.LNumber(42.0), 42, ""},
		"negative":               {new(int), lua.LNumber(-7), -7, ""},
		"int8 minimum":           {new(int8), lua.LNumber(-128), int8(-128), ""},
		"int8 overflow":          {new(int8), lua.LNumber(128), nil, "128 overflows int8"},
		"fractional":             {new(int), lua.LNumber(42.5), nil, "want integer, got 42.5"},
		"string is not a number": {new(int), lua.LString("42"), nil, "want integer, got string"},
		"int64 ceiling":          {new(int64), lua.LNumber(9223372036854775808), nil, "out of range for int64"},
		"uint rejects negative":  {new(uint), lua.LNumber(-1), nil, "out of range for uint"},
		"uint8 overflow":         {new(uint8), lua.LNumber(256), nil, "256 overflows uint8"},
		"uint64 beyond int64": {
			new(uint64),
			lua.LNumber(10000000000000000000),
			uint64(10000000000000000000),
			"",
		},
		"number is not a string": {new(string), lua.LNumber(42), nil, "want string, got number"},
		"float32 overflow":       {new(float32), lua.LNumber(1e40), nil, "overflows float32"},
		"fractional float":       {new(float64), lua.LNumber(3.5), 3.5, ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := conv.Decode(tt.value, tt.out)

			if tt.err != "" {
				if err == nil {
					t.Fatalf("Decode returned nil error, want %q", tt.err)
				}

				if !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("error = %v, want %q", err, tt.err)
				}

				return
			}

			if err != nil {
				t.Fatalf("Decode: %v", err)
			}

			got := reflect.ValueOf(tt.out).Elem().Interface()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decode = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestDecode_unknownFields(t *testing.T) {
	L := newState(t)

	type options struct {
		Timeout int `lua:"timeout_ms"`
	}

	tbl := object(L, map[string]lua.LValue{
		"timeout_ms": lua.LNumber(300),
		"timout_ms":  lua.LNumber(1),
	})

	var strict options

	err := conv.Decode(tbl, &strict)
	if err == nil {
		t.Fatal("Decode returned nil error for an unknown field")
	}

	if !strings.Contains(err.Error(), `unknown field "timout_ms"`) {
		t.Errorf("error = %v, want an unknown-field message", err)
	}

	var lenient options
	if err := conv.DecodeWith(tbl, &lenient, conv.IgnoreUnknown()); err != nil {
		t.Fatalf("DecodeWith(IgnoreUnknown): %v", err)
	}

	if lenient.Timeout != 300 {
		t.Errorf("Timeout = %d, want 300", lenient.Timeout)
	}

	t.Run("propagates into nested structs", func(t *testing.T) {
		type inner struct {
			Timeout int `lua:"timeout_ms"`
		}

		type outer struct {
			Inner inner `lua:"inner"`
		}

		nested := object(L, map[string]lua.LValue{
			"inner": object(L, map[string]lua.LValue{
				"timeout_ms": lua.LNumber(300),
				"timout_ms":  lua.LNumber(1),
			}),
		})

		var strict outer
		if err := conv.Decode(nested, &strict); err == nil {
			t.Fatal("Decode returned nil error for a nested unknown field")
		}

		var lenientNested outer
		if err := conv.DecodeWith(nested, &lenientNested, conv.IgnoreUnknown()); err != nil {
			t.Fatalf("DecodeWith(IgnoreUnknown): %v", err)
		}

		if lenientNested.Inner.Timeout != 300 {
			t.Errorf("Inner.Timeout = %d, want 300", lenientNested.Inner.Timeout)
		}
	})
}

func TestDecode_skippedFieldCountsAsUnknown(t *testing.T) {
	L := newState(t)

	type options struct {
		Secret string `lua:"-"`
		Name   string `lua:"name"`
	}

	var got options

	err := conv.Decode(object(L, map[string]lua.LValue{"secret": lua.LString("x")}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a skipped field's key")
	}

	if !strings.Contains(err.Error(), `unknown field "secret"`) {
		t.Errorf("error = %v, want an unknown-field message", err)
	}
}

func TestDecode_embeddedStructs(t *testing.T) {
	L := newState(t)

	// The embedded type is unexported; its exported field still promotes.
	type base struct {
		ID string `lua:"id"`
	}

	type derived struct {
		base
		Extra int `lua:"extra"`
	}

	tbl := object(L, map[string]lua.LValue{"id": lua.LString("abc"), "extra": lua.LNumber(2)})

	var got derived
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.ID != "abc" || got.Extra != 2 {
		t.Errorf("Decode = %+v", got)
	}
}

func TestDecode_unexportedEmbeddedPointerErrors(t *testing.T) {
	L := newState(t)

	type base struct {
		ID string `lua:"id"`
	}

	type derived struct {
		*base
	}

	var got derived

	err := conv.Decode(object(L, map[string]lua.LValue{"id": lua.LString("abc")}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a nil unexported embedded pointer")
	}

	if !strings.Contains(err.Error(), "cannot allocate embedded pointer") {
		t.Errorf("error = %v, want an allocation message", err)
	}
}

func TestDecode_embeddedPointerAllocatedOnDemand(t *testing.T) {
	L := newState(t)

	type Base struct {
		ID string `lua:"id"`
	}

	type derived struct {
		*Base
		Extra int `lua:"extra"`
	}

	var untouched derived
	if err := conv.Decode(object(L, map[string]lua.LValue{"extra": lua.LNumber(2)}), &untouched); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if untouched.Base != nil {
		t.Errorf("Base = %+v, want nil when no key matched", untouched.Base)
	}

	var got derived
	if err := conv.Decode(object(L, map[string]lua.LValue{"id": lua.LString("abc")}), &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Base == nil || got.ID != "abc" {
		t.Fatalf("Decode = %+v, want an allocated Base", got)
	}
}

func TestDecode_taggedEmbeddedFieldNests(t *testing.T) {
	L := newState(t)

	type Base struct {
		ID string `lua:"id"`
	}

	type wrapper struct {
		Base `lua:"base"`
	}

	tbl := object(L, map[string]lua.LValue{
		"base": object(L, map[string]lua.LValue{"id": lua.LString("abc")}),
	})

	var got wrapper
	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.ID != "abc" {
		t.Errorf("ID = %q", got.ID)
	}
}

func TestDecode_ambiguousFieldsError(t *testing.T) {
	L := newState(t)

	type A struct {
		X int `lua:"x"`
	}

	type B struct {
		X int `lua:"x"`
	}

	type combined struct {
		A
		B
	}

	var got combined

	err := conv.Decode(object(L, map[string]lua.LValue{"x": lua.LNumber(1)}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for an ambiguous field")
	}

	if !strings.Contains(err.Error(), `ambiguous field "x"`) {
		t.Errorf("error = %v, want an ambiguity message", err)
	}
}

func TestDecode_errorPaths(t *testing.T) {
	L := newState(t)

	type job struct {
		Name string `lua:"name"`
	}

	type payload struct {
		Options struct {
			TimeoutMS int `lua:"timeout_ms"`
		} `lua:"options"`
		Jobs   []job             `lua:"jobs"`
		Labels map[string]string `lua:"labels"`
	}

	tests := map[string]struct {
		tbl  *lua.LTable
		want string
	}{
		"nested field": {
			tbl: object(L, map[string]lua.LValue{
				"options": object(L, map[string]lua.LValue{"timeout_ms": lua.LString("soon")}),
			}),
			want: "options.timeout_ms: want integer, got string",
		},
		"slice element": {
			tbl: object(L, map[string]lua.LValue{
				"jobs": array(L, object(L, map[string]lua.LValue{"name": lua.LNumber(5)})),
			}),
			want: "jobs[1].name: want string, got number",
		},
		"map value": {
			tbl: object(L, map[string]lua.LValue{
				"labels": object(L, map[string]lua.LValue{"env": lua.LNumber(3)}),
			}),
			want: `labels["env"]: want string, got number`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got payload

			err := conv.Decode(tt.tbl, &got)
			if err == nil {
				t.Fatalf("Decode returned nil error, want %q", tt.want)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}

			if !strings.HasPrefix(err.Error(), "conv: decode: ") {
				t.Errorf("error = %v, want the conv: decode prefix", err)
			}
		})
	}
}

func TestDecode_rootTypeMismatch(t *testing.T) {
	type options struct {
		Name string `lua:"name"`
	}

	var got options

	err := conv.Decode(lua.LString("nope"), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for a string into a struct")
	}

	if !strings.Contains(err.Error(), "want table, got string") {
		t.Errorf("error = %v, want a table-type message", err)
	}
}

func TestDecode_requiresNonNilPointer(t *testing.T) {
	L := newState(t)

	type options struct {
		Name string `lua:"name"`
	}

	tbl := object(L, map[string]lua.LValue{"name": lua.LString("alice")})

	var typedNil *options

	tests := map[string]any{
		"nil":           nil,
		"struct value":  options{},
		"typed nil ptr": typedNil,
	}

	for name, out := range tests {
		t.Run(name, func(t *testing.T) {
			err := conv.Decode(tbl, out)
			if err == nil {
				t.Fatal("Decode returned nil error")
			}

			if !strings.Contains(err.Error(), "want a non-nil pointer") {
				t.Errorf("error = %v, want a pointer message", err)
			}
		})
	}
}

func TestDecode_nonEmptyInterfaceRejected(t *testing.T) {
	L := newState(t)

	var got struct {
		Err error `lua:"err"`
	}

	err := conv.Decode(object(L, map[string]lua.LValue{"err": lua.LString("x")}), &got)
	if err == nil {
		t.Fatal("Decode returned nil error for an error field")
	}

	if !strings.Contains(err.Error(), "unsupported destination type error") {
		t.Errorf("error = %v, want an unsupported-destination message", err)
	}
}

func TestDecode_namedScalarTypes(t *testing.T) {
	L := newState(t)

	type count int64
	type label string
	type ratio float64
	type flag bool

	got := struct {
		Count count `lua:"count"`
		Label label `lua:"label"`
		Ratio ratio `lua:"ratio"`
		Flag  flag  `lua:"flag"`
	}{}

	tbl := object(L, map[string]lua.LValue{
		"count": lua.LNumber(3),
		"label": lua.LString("x"),
		"ratio": lua.LNumber(0.5),
		"flag":  lua.LBool(true),
	})

	if err := conv.Decode(tbl, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Count != 3 || got.Label != "x" || got.Ratio != 0.5 || !got.Flag {
		t.Errorf("Decode = %+v", got)
	}
}

func TestDecode_cyclicTablesError(t *testing.T) {
	L := newState(t)

	t.Run("self-referential field", func(t *testing.T) {
		type options struct {
			Name string   `lua:"name"`
			Self *options `lua:"self"`
		}

		tbl := object(L, map[string]lua.LValue{"name": lua.LString("alice")})
		tbl.RawSetString("self", tbl)

		var got options

		err := conv.Decode(tbl, &got)
		if err == nil {
			t.Fatal("Decode returned nil error for a self-referential table")
		}

		if !strings.Contains(err.Error(), "self: cyclic table") {
			t.Errorf("error = %v, want a path-carrying cyclic-table message", err)
		}
	})

	t.Run("nested field path", func(t *testing.T) {
		type inner struct {
			Self *inner `lua:"self"`
		}

		type outer struct {
			Items []inner `lua:"items"`
		}

		cyclic := L.NewTable()
		cyclic.RawSetString("self", cyclic)

		var got outer

		err := conv.Decode(object(L, map[string]lua.LValue{"items": array(L, cyclic)}), &got)
		if err == nil {
			t.Fatal("Decode returned nil error for a nested cycle")
		}

		if !strings.Contains(err.Error(), "items[1].self: cyclic table") {
			t.Errorf("error = %v, want the full field path", err)
		}
	})
}

func TestDecode_cyclicCollectionsError(t *testing.T) {
	L := newState(t)

	t.Run("array containing itself", func(t *testing.T) {
		cyclic := L.NewTable()
		cyclic.RawSetInt(1, cyclic)

		var got []any

		err := conv.Decode(cyclic, &got)
		if err == nil {
			t.Fatal("Decode returned nil error for a self-referential array")
		}

		if !strings.Contains(err.Error(), "cyclic table") {
			t.Errorf("error = %v, want a cyclic-table message", err)
		}
	})

	t.Run("map value cycle", func(t *testing.T) {
		type options struct {
			Meta map[string]any `lua:"meta"`
		}

		meta := L.NewTable()
		meta.RawSetString("self", meta)

		var got options

		err := conv.Decode(object(L, map[string]lua.LValue{"meta": meta}), &got)
		if err == nil {
			t.Fatal("Decode returned nil error for a cyclic map value")
		}

		want := `conv: decode: meta["self"]: cyclic table`
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})
}

func TestDecode_sharedTableDecodesTwice(t *testing.T) {
	L := newState(t)

	t.Run("shared table is not a cycle", func(t *testing.T) {
		type leaf struct {
			N int `lua:"n"`
		}

		type pair struct {
			A leaf `lua:"a"`
			B leaf `lua:"b"`
		}

		shared := object(L, map[string]lua.LValue{"n": lua.LNumber(1)})
		tbl := object(L, map[string]lua.LValue{"a": shared, "b": shared})

		var got pair
		if err := conv.Decode(tbl, &got); err != nil {
			t.Fatalf("Decode: %v", err)
		}

		want := pair{A: leaf{N: 1}, B: leaf{N: 1}}
		if got != want {
			t.Errorf("Decode = %+v, want %+v", got, want)
		}
	})

	t.Run("shared table through two interfaces", func(t *testing.T) {
		type pair struct {
			A any `lua:"a"`
			B any `lua:"b"`
		}

		shared := object(L, map[string]lua.LValue{"n": lua.LNumber(1)})
		tbl := object(L, map[string]lua.LValue{"a": shared, "b": shared})

		var got pair
		if err := conv.Decode(tbl, &got); err != nil {
			t.Fatalf("Decode: %v", err)
		}

		want := map[string]any{"n": int64(1)}
		if !reflect.DeepEqual(got.A, want) || !reflect.DeepEqual(got.B, want) {
			t.Errorf("Decode = %#v and %#v, want %#v twice", got.A, got.B, want)
		}
	})
}

func TestDecode_recursiveEmbeddedTypesTerminate(t *testing.T) {
	L := newState(t)

	// A pointer may embed its own type: legal Go, but the field scan must
	// not follow the recursion forever.
	type selfEmbed struct {
		*selfEmbed
		X int `lua:"x"`
	}

	var got selfEmbed
	if err := conv.Decode(object(L, map[string]lua.LValue{"x": lua.LNumber(1)}), &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.X != 1 || got.selfEmbed != nil {
		t.Errorf("Decode = %+v, want X=1 and no allocated embedding", got)
	}
}
