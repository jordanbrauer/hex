package lua_test

import (
	"errors"
	"testing"

	"github.com/jordanbrauer/hex/events"
	eventslua "github.com/jordanbrauer/hex/events/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

func newEnv(t *testing.T, emitter eventslua.Emitter) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := eventslua.New(eventslua.Bindings{Emitter: emitter}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestNew_zeroBindingsBuildsSchemaWithoutAnEmitter(t *testing.T) {
	module := eventslua.New(eventslua.Bindings{})

	if module.Name != "events" {
		t.Fatalf("Name = %q, want events", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	funcs := module.Functions()
	if len(funcs) != 1 || funcs[0].Name != "emit" {
		t.Fatalf("functions = %+v, want emit", funcs)
	}

	emit := funcs[0]
	if emit.Doc == "" {
		t.Error("emit has no doc")
	}

	if len(emit.Params) != 2 || emit.Params[0].Name != "name" || !emit.Params[1].Optional || emit.Params[1].Name != "payload" {
		t.Errorf("emit params = %+v, want (name, payload?)", emit.Params)
	}

	if len(emit.Returns) != 2 || emit.Returns[0] != "boolean" {
		t.Errorf("emit returns = %v, want (boolean, string)", emit.Returns)
	}
}

func TestEmit_reachesGoSubscribers(t *testing.T) {
	bus := events.New()

	var receivedPayload any

	// Subscribe from Go, emit from Lua.
	bus.On("user.created", func(data ...any) error {
		if len(data) > 0 {
			receivedPayload = data[0]
		}

		return nil
	})

	env := newEnv(t, bus)

	err := env.ExecString(`
		local events = require("events")

		local ok, err = events.emit("user.created", { id = 1, name = "alice" })
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end
	`, "events_emit.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	payload, ok := receivedPayload.(map[string]any)
	if !ok {
		t.Fatalf("payload not a map: %T %v", receivedPayload, receivedPayload)
	}

	if payload["name"] != "alice" {
		t.Errorf("name: %v", payload["name"])
	}

	if payload["id"] != int64(1) {
		t.Errorf("id: %T %v", payload["id"], payload["id"])
	}
}

func TestEmit_withoutPayload(t *testing.T) {
	bus := events.New()

	var (
		fired    bool
		received []any
	)

	bus.On("ping", func(data ...any) error {
		fired = true
		received = data

		return nil
	})

	env := newEnv(t, bus)

	err := env.ExecString(`
		local events = require("events")

		local ok, err = events.emit("ping")
		if err ~= nil then error(err) end
		if not ok then error("ok=false") end
	`, "events_ping.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if !fired {
		t.Fatal("subscriber not fired")
	}

	// An absent payload still travels as one nil argument, so a subscriber's
	// vararg count matches the call shape.
	if len(received) != 1 || received[0] != nil {
		t.Errorf("received = %#v, want one nil argument", received)
	}
}

func TestEmit_subscriberErrorIsATuple(t *testing.T) {
	// events.Bus.Emit returns the first subscriber error, so a failing Go
	// subscriber surfaces as emit's error rather than disappearing.
	bus := events.New()

	subscriberErr := errors.New("subscriber exploded")
	bus.On("boom", func(...any) error { return subscriberErr })

	env := newEnv(t, bus)

	err := env.ExecString(`
		local events = require("events")

		local ok, err = events.emit("boom")
		if ok ~= nil then error("ok=" .. tostring(ok)) end
		if not string.find(tostring(err), "subscriber exploded", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "events_subscriber_error.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestEmit_noEmitterConfiguredIsAnErrorTuple(t *testing.T) {
	env := newEnv(t, nil)

	err := env.ExecString(`
		local events = require("events")

		local ok, err = events.emit("anything")
		if ok ~= nil then error("ok=" .. tostring(ok)) end
		if not string.find(tostring(err), "no emitter configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "events_unbound.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestEmit_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, events.New())

	err := env.ExecString(`
		local events = require("events")

		local v, err = events.emit()
		if v ~= nil then error("value not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local v2, err2 = events.emit(true)
		if v2 ~= nil then error("value not nil") end
		if not string.find(tostring(err2), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "events_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestEmit_installRegistersTypeStub(t *testing.T) {
	env := newEnv(t, events.New())

	if got := env.Types()["events"]; got != eventslua.TypeStub {
		t.Errorf("Types()[\"events\"] = %q, want the events stub", got)
	}
}
