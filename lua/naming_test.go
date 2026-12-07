package lua_test

import (
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/lua"
)

// okHandler is a valid handler for descriptors that only exercise naming.
func okHandler(*lua.Call) (lua.Value, error) { return nil, nil }

func TestModule_validateAcceptsSnakeCaseNames(t *testing.T) {
	// The accepted corpus covers the shapes in the framework today: a module
	// name with digits (i18n), short function names, snake_case verbs, and
	// params/records whose names carry digits.
	module := lua.NewModule("i18n").
		Field("locale_name", "string", "en").
		Func("t", okHandler,
			lua.Params(lua.Required("msgid", "string")),
			lua.Returns("string", "string"),
		).
		Func("is_translated", okHandler,
			lua.Params(lua.Required("ttl_seconds", "number")),
			lua.Returns("boolean", "string"),
		).
		Func("string_slice", okHandler,
			lua.Params(lua.Required("query_one", "string")),
			lua.Variadic("document_result"),
			lua.Returns("{string}", "string"),
		).
		Record("document_result", "One result.",
			lua.RecordField{Name: "last_insert_id", Type: "integer"},
			lua.RecordField{Name: "i18n_tag", Type: "string"},
		)

	if err := module.Validate(); err != nil {
		t.Errorf("Validate rejected snake_case names: %v", err)
	}
}

func TestModule_validateRejectsNonSnakeCaseNames(t *testing.T) {
	tests := map[string]struct {
		module *lua.Module
		want   string
	}{
		"module name": {
			module: lua.NewModule("stringUtils"),
			want:   `module name "stringUtils"`,
		},
		"function": {
			module: lua.NewModule("probe").Func("stringSlice", okHandler),
			want:   `function "stringSlice"`,
		},
		"function with an upper-case initial": {
			module: lua.NewModule("probe").Func("QueryOne", okHandler),
			want:   `function "QueryOne"`,
		},
		"parameter": {
			module: lua.NewModule("probe").
				Func("fetch", okHandler, lua.Params(lua.Required("ttlSeconds", "number"))),
			want: `parameter "ttlSeconds"`,
		},
		"module field": {
			module: lua.NewModule("probe").Field("readOnly", "boolean", true),
			want:   `field "readOnly"`,
		},
		"record": {
			module: lua.NewModule("probe").
				Record("QueryResult", "One result.", lua.RecordField{Name: "id", Type: "string"}),
			want: `record "QueryResult"`,
		},
		"record field": {
			module: lua.NewModule("probe").
				Record("query_result", "One result.", lua.RecordField{Name: "lastInsertId", Type: "integer"}),
			want: `field "lastInsertId"`,
		},
		"leading underscore": {
			module: lua.NewModule("probe").Func("_private", okHandler),
			want:   `function "_private"`,
		},
		"trailing underscore": {
			module: lua.NewModule("probe").Func("fetch_", okHandler),
			want:   `function "fetch_"`,
		},
		"doubled underscore": {
			module: lua.NewModule("probe").Func("fetch__one", okHandler),
			want:   `function "fetch__one"`,
		},
		"hyphen": {
			module: lua.NewModule("probe").Func("fetch-one", okHandler),
			want:   `function "fetch-one"`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := tt.module.Validate()
			if err == nil {
				t.Fatalf("Validate accepted %s", name)
			}

			if !strings.Contains(err.Error(), "is not snake_case") {
				t.Errorf("error does not name the rule: %v", err)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not identify %s", err, tt.want)
			}
		})
	}
}

func TestModule_validateReportsEveryViolation(t *testing.T) {
	module := lua.NewModule("probe").
		Func("fetchOne", okHandler, lua.Params(lua.Required("ttlSeconds", "number"))).
		Record("QueryResult", "One result.", lua.RecordField{Name: "lastInsertId", Type: "integer"})

	err := module.Validate()
	if err == nil {
		t.Fatal("Validate accepted a descriptor with three violations")
	}

	for _, want := range []string{`"fetchOne"`, `"ttlSeconds"`, `"QueryResult"`, `"lastInsertId"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

// TestModule_validateRejectsBlankVariadicType pins the one type check
// Validate owns: the variadic type is a Teal type string, not a Lua-visible
// identifier, so snake_case does not apply to it — but a declared tail with no
// type is still a descriptor bug.
func TestModule_validateRejectsBlankVariadicType(t *testing.T) {
	module := lua.NewModule("probe").Func("tail", okHandler,
		func(f *lua.Function) { f.VariadicType = "  " })

	err := module.Validate()
	if err == nil {
		t.Fatal("Validate accepted a blank variadic type")
	}

	if !strings.Contains(err.Error(), "variadic type is blank") {
		t.Errorf("error does not name the problem: %v", err)
	}

	// The same descriptor with a real Teal type validates, including type
	// strings that are not snake_case identifiers.
	for _, typ := range []string{"any", "{string}", "document_result", "Result"} {
		if err := lua.NewModule("probe").Func("tail", okHandler, lua.Variadic(typ)).Validate(); err != nil {
			t.Errorf("Validate rejected variadic type %q: %v", typ, err)
		}
	}
}

func TestModule_installRejectsNonSnakeCaseNames(t *testing.T) {
	module := lua.NewModule("probe").Func("fetchOne", okHandler)

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	err := module.Install(env)
	if err == nil {
		t.Fatal("Install accepted a camelCase function name")
	}

	if !strings.Contains(err.Error(), `"fetchOne"`) {
		t.Errorf("Install error does not name the function: %v", err)
	}

	// The rejected descriptor must not leave a half-installed module behind.
	if _, ok := env.Types()["probe"]; ok {
		t.Error("Install registered a type stub for a rejected descriptor")
	}
}
