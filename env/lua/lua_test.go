package lua_test

import (
	"testing"

	"github.com/jordanbrauer/hex/env"
	envlua "github.com/jordanbrauer/hex/env/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// newEnv installs the env module for environment e on a fresh Environment.
func newEnv(t *testing.T, e env.Environment) *hexlua.Environment {
	t.Helper()

	lenv := hexlua.New()
	t.Cleanup(func() { _ = lenv.Close() })

	if err := envlua.New(envlua.Bindings{Environment: e}).Install(lenv); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return lenv
}

func TestNew_zeroBindingsBuildsSchemaWithoutAnEnvironment(t *testing.T) {
	module := envlua.New(envlua.Bindings{})

	if module.Name != "env" {
		t.Fatalf("Name = %q, want env", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != envlua.TypeStub {
		t.Errorf("Stub does not match TypeStub")
	}

	fields := module.Fields()
	if len(fields) != 1 || fields[0].Name != "name" || fields[0].Type != "string" {
		t.Fatalf("fields = %+v, want the name string field", fields)
	}

	want := []string{"current", "is_development", "is_test", "is_production"}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}
}

func TestEnv_current(t *testing.T) {
	cases := []struct {
		e    env.Environment
		want string
	}{
		{env.Development, "development"},
		{env.Test, "test"},
		{env.Production, "production"},
	}

	for _, tc := range cases {
		t.Run(string(tc.e), func(t *testing.T) {
			l := newEnv(t, tc.e)

			err := l.ExecString(`
				local env = require("env")

				local got, err = env.current()
				if err ~= nil then error(err) end
				if got ~= "`+tc.want+`" then
					error("current=" .. tostring(got))
				end

				if env.name ~= "`+tc.want+`" then
					error("name=" .. tostring(env.name))
				end
			`, "env_current.lua")
			if err != nil {
				t.Fatalf("Exec: %v", err)
			}
		})
	}
}

func TestEnv_predicates(t *testing.T) {
	l := newEnv(t, env.Production)

	err := l.ExecString(`
		local env = require("env")

		local production, err = env.is_production()
		if err ~= nil then error(err) end
		if not production then error("is_production=false") end

		local development, err2 = env.is_development()
		if err2 ~= nil then error(err2) end
		if development then error("is_development=true") end

		local test, err3 = env.is_test()
		if err3 ~= nil then error(err3) end
		if test then error("is_test=true") end
	`, "env_pred.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestEnv_fieldsAreSetAtInstallTime(t *testing.T) {
	// The field is captured from Bindings when New builds the descriptor, so
	// installing that descriptor reports the value it was built with.
	l := newEnv(t, env.Test)

	err := l.ExecString(`
		local env = require("env")
		if env.name ~= "test" then error("name=" .. tostring(env.name)) end
	`, "env_field.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestEnv_installRegistersTypeStub(t *testing.T) {
	shared := hexlua.New()
	t.Cleanup(func() { _ = shared.Close() })

	if err := envlua.New(envlua.Bindings{Environment: env.Development}).Install(shared); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if got := shared.Types()["env"]; got != envlua.TypeStub {
		t.Errorf("Types()[\"env\"] = %q, want the env stub", got)
	}
}

func TestEnv_zeroBindingsReportAnEmptyName(t *testing.T) {
	// New(Bindings{}) is the generator's path: it must still install and
	// answer, reporting the zero environment rather than panicking.
	l := newEnv(t, "")

	err := l.ExecString(`
		local env = require("env")

		local got, err = env.current()
		if err ~= nil then error(err) end
		if got ~= "" then error("current=" .. tostring(got)) end

		if env.name ~= "" then error("name=" .. tostring(env.name)) end
	`, "env_zero.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
