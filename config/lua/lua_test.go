package lua_test

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/jordanbrauer/hex/config"
	configlua "github.com/jordanbrauer/hex/config/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

//go:embed testdata/*.toml
var testFS embed.FS

func newEnv(t *testing.T) (*hexlua.Environment, *config.Store) {
	t.Helper()

	store, err := config.Load(config.Config{
		Sources:    []fs.FS{testFS},
		SourcesDir: "testdata",
	})
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := configlua.New(configlua.Bindings{Store: store}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env, store
}

// newUnboundEnv installs the config module without a store, the descriptor
// the generator builds and the state of an app that never bound hex/config.
func newUnboundEnv(t *testing.T) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := configlua.New(configlua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestNew_zeroBindingsBuildsSchemaWithoutAStore(t *testing.T) {
	module := configlua.New(configlua.Bindings{})

	if module.Name != "config" {
		t.Fatalf("Name = %q, want config", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	want := []string{"string", "int", "bool", "float", "duration", "string_slice", "set", "has", "namespaces"}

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

func TestConfig_readTypedValues(t *testing.T) {
	env, _ := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local address, err = c.string("server.address")
		if err ~= nil then error(err) end
		if address ~= ":8080" then error("string: " .. address) end

		local maxOpen, err2 = c.int("db.pool.max_open")
		if err2 ~= nil then error(err2) end
		if maxOpen ~= 42 then error("int: " .. tostring(maxOpen)) end

		local debug, err3 = c.bool("app.debug")
		if err3 ~= nil then error(err3) end
		if debug ~= true then error("bool") end

		local mirrors, err4 = c.string_slice("app.mirrors")
		if err4 ~= nil then error(err4) end
		if #mirrors ~= 3 or mirrors[1] ~= "a" or mirrors[3] ~= "c" then error("string_slice") end

		local timeout, err5 = c.duration("http.timeout")
		if err5 ~= nil then error(err5) end
		if timeout ~= 30 then error("duration: " .. tostring(timeout)) end
	`, "config_read.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConfig_missingKeysYieldZeroValues(t *testing.T) {
	// A missing key is not an error: the getter returns the Go zero value and
	// a nil error, exactly like config.Store does.
	env, _ := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local s, err = c.string("no.such.key")
		if err ~= nil then error(err) end
		if s ~= "" then error("string=" .. tostring(s)) end

		local n, err2 = c.int("no.such.key")
		if err2 ~= nil then error(err2) end
		if n ~= 0 then error("int=" .. tostring(n)) end

		local b, err3 = c.bool("no.such.key")
		if err3 ~= nil then error(err3) end
		if b ~= false then error("bool=" .. tostring(b)) end

		local f, err4 = c.float("no.such.key")
		if err4 ~= nil then error(err4) end
		if f ~= 0 then error("float=" .. tostring(f)) end

		local d, err5 = c.duration("no.such.key")
		if err5 ~= nil then error(err5) end
		if d ~= 0 then error("duration=" .. tostring(d)) end

		local xs, err6 = c.string_slice("no.such.key")
		if err6 ~= nil then error(err6) end
		if #xs ~= 0 then error("string_slice len=" .. tostring(#xs)) end
	`, "config_missing.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConfig_setAndReadBack(t *testing.T) {
	env, store := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local ok, err = c.set("app.name", "renamed")
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end

		local name, err2 = c.string("app.name")
		if err2 ~= nil then error(err2) end
		if name ~= "renamed" then error("read: " .. name) end
	`, "config_set.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// Confirm from the Go side.
	if got := store.String("app.name"); got != "renamed" {
		t.Errorf("Go side sees %q", got)
	}
}

func TestConfig_hasAndNamespaces(t *testing.T) {
	env, _ := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local has, err = c.has("server.address")
		if err ~= nil then error(err) end
		if not has then error("has: server.address") end

		local missing, err2 = c.has("no.such.key")
		if err2 ~= nil then error(err2) end
		if missing then error("has: no.such.key returned true") end

		local ns, err3 = c.namespaces()
		if err3 ~= nil then error(err3) end
		if type(ns) ~= "table" then error("namespaces not a table") end
	`, "config_meta.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConfig_noStoreConfiguredIsAnErrorTuple(t *testing.T) {
	env := newUnboundEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local s, err = c.string("server.address")
		if s ~= nil then error("string value=" .. tostring(s)) end
		if not string.find(tostring(err), "no store configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local ok, err2 = c.set("app.name", "x")
		if ok ~= nil then error("set value=" .. tostring(ok)) end
		if not string.find(tostring(err2), "no store configured", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local ns, err3 = c.namespaces()
		if ns ~= nil then error("namespaces value=" .. tostring(ns)) end
		if not string.find(tostring(err3), "no store configured", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end
	`, "config_unbound.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConfig_setConversionErrorIsATuple(t *testing.T) {
	// A Lua function has no Go equivalent, so the conversion fails before
	// config.Store.Set is reached.
	env, store := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local ok, err = c.set("app.name", function() end)
		if ok ~= nil then error("ok=" .. tostring(ok)) end
		if not string.find(tostring(err), "conv:", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "config_set_conv.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if got := store.String("app.name"); got != "" {
		t.Errorf("a failed set still wrote %q", got)
	}
}

func TestConfig_argumentErrorsAreTuples(t *testing.T) {
	env, _ := newEnv(t)

	err := env.ExecString(`
		local c = require("config")

		local v, err = c.string()
		if v ~= nil then error("value not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local h, err2 = c.has(true)
		if h ~= nil then error("value not nil") end
		if not string.find(tostring(err2), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "config_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConfig_installRegistersTypeStub(t *testing.T) {
	env, store := newEnv(t)

	if got := env.Types()["config"]; got != configlua.TypeStub {
		t.Errorf("Types()[\"config\"] = %q, want the config stub", got)
	}

	if store == nil {
		t.Error("store is nil")
	}
}
