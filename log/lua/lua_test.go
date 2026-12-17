package lua_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	loglua "github.com/jordanbrauer/hex/log/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// captureSlog swaps slog.Default() for a text handler writing into buf.
func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func newEnv(t *testing.T) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := loglua.New(loglua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestNew_zeroBindingsBuildsTheWholeSurface(t *testing.T) {
	module := loglua.New(loglua.Bindings{})

	if module.Name != "log" {
		t.Fatalf("Name = %q, want log", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	want := []string{"debug", "info", "warn", "error"}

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

		if len(fn.Params) != 2 || !fn.Params[1].Optional || fn.Params[1].Name != "attrs" {
			t.Errorf("%s params = %+v, want (msg, attrs?)", fn.Name, fn.Params)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}
}

func TestLog_infoWritesToSlog(t *testing.T) {
	buf := captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local ok, err = log.info("hello from lua", { user = "alice", count = 42 })
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end
	`, "log_info.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "hello from lua") {
		t.Errorf("msg missing: %s", out)
	}

	if !strings.Contains(out, "user=alice") {
		t.Errorf("user attr missing: %s", out)
	}

	if !strings.Contains(out, "count=42") {
		t.Errorf("count attr missing: %s", out)
	}
}

func TestLog_allLevels(t *testing.T) {
	buf := captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local d, err = log.debug("d")
		if err ~= nil or not d then error("debug failed") end

		local i, err2 = log.info("i")
		if err2 ~= nil or not i then error("info failed") end

		local w, err3 = log.warn("w")
		if err3 ~= nil or not w then error("warn failed") end

		local e, err4 = log.error("e")
		if err4 ~= nil or not e then error("error failed") end
	`, "log_levels.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	out := buf.String()
	for _, want := range []string{"level=DEBUG", "level=INFO", "level=WARN", "level=ERROR"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
}

func TestLog_messageOnlyIsFine(t *testing.T) {
	buf := captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local ok, err = log.info("no attrs")
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end
	`, "log_no_attrs.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if !strings.Contains(buf.String(), "no attrs") {
		t.Errorf("msg missing: %s", buf.String())
	}
}

func TestLog_attrsArgumentMustBeATable(t *testing.T) {
	captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local ok, err = log.info("hello", "not a table")
		if ok ~= nil then error("ok=" .. tostring(ok)) end
		if not string.find(tostring(err), "argument #2", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
		if not string.find(tostring(err), "expected table", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "log_bad_attrs.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestLog_messageArgumentErrorsAreTuples(t *testing.T) {
	captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local ok, err = log.warn()
		if ok ~= nil then error("ok=" .. tostring(ok)) end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local ok2, err2 = log.error(true)
		if ok2 ~= nil then error("ok2=" .. tostring(ok2)) end
		if not string.find(tostring(err2), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "log_bad_msg.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestLog_unrepresentableAttrFallsBackToString(t *testing.T) {
	// Logging is best-effort: a value lua/conv cannot represent is rendered
	// as its Lua string form instead of failing the call.
	buf := captureSlog(t)
	env := newEnv(t)

	err := env.ExecString(`
		local log = require("log")

		local ok, err = log.info("fallback", { fn = function() end })
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end
	`, "log_attr_fallback.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// gopher-lua renders a function as "function: 0x…", so the attribute
	// reached slog as that Lua string form rather than being dropped or
	// rendered as a placeholder.
	if !strings.Contains(buf.String(), "function: 0x") {
		t.Errorf("fallback attr is not the Lua string form: %s", buf.String())
	}
}

func TestLog_installRegistersTypeStub(t *testing.T) {
	env := newEnv(t)

	if got := env.Types()["log"]; got != loglua.TypeStub {
		t.Errorf("Types()[\"log\"] = %q, want the log stub", got)
	}
}
