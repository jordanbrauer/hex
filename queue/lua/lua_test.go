package lua_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/queue"
	queuelua "github.com/jordanbrauer/hex/queue/lua"
	"github.com/jordanbrauer/hex/queue/memory"
)

func newEnv(t *testing.T, backend queue.Queue) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := queuelua.New(queuelua.Bindings{Queue: backend}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

// errBackend is the failure failingQueue reports.
var errBackend = errors.New("backend down")

// failingQueue is a queue.Queue whose Publish always fails, so the module's
// error path is exercised without a real backend.
type failingQueue struct{}

func (failingQueue) Publish(context.Context, string, []byte, ...queue.PublishOptions) (string, error) {
	return "", errBackend
}

func (failingQueue) Subscribe(context.Context, string, queue.Handler) (queue.Subscription, error) {
	return nil, errBackend
}

func (failingQueue) Close(context.Context) error { return nil }

func TestNew_zeroBindingsBuildsSchemaWithoutABackend(t *testing.T) {
	module := queuelua.New(queuelua.Bindings{})

	if module.Name != "queue" {
		t.Fatalf("Name = %q, want queue", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	funcs := module.Functions()
	if len(funcs) != 1 || funcs[0].Name != "publish" {
		t.Fatalf("functions = %+v, want publish", funcs)
	}

	publish := funcs[0]
	if publish.Doc == "" {
		t.Error("publish has no doc")
	}

	if len(publish.Params) != 2 || publish.Params[0].Name != "topic" || publish.Params[1].Name != "body" {
		t.Errorf("publish params = %+v, want (topic, body)", publish.Params)
	}

	if len(publish.Returns) != 2 || publish.Returns[0] != "string" {
		t.Errorf("publish returns = %v, want (string, string)", publish.Returns)
	}
}

func TestPublish_reachesGoSubscriber(t *testing.T) {
	q := memory.New(memory.Options{})
	t.Cleanup(func() { _ = q.Close(context.Background()) })

	var (
		mu       sync.Mutex
		received string
		done     = make(chan struct{})
	)

	sub, err := q.Subscribe(context.Background(), "emails", func(_ context.Context, msg *queue.Message) error {
		mu.Lock()
		received = string(msg.Body)
		mu.Unlock()
		close(done)

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	t.Cleanup(func() { _ = sub.Close(context.Background()) })

	env := newEnv(t, q)

	err = env.ExecString(`
		local queue = require("queue")

		local id, err = queue.publish("emails", "hello")
		if err ~= nil then error(err) end
		if id == nil or #id == 0 then error("missing id") end
	`, "queue_publish.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber never fired")
	}

	mu.Lock()
	defer mu.Unlock()

	if received != "hello" {
		t.Errorf("received=%q", received)
	}
}

func TestPublish_backendErrorIsATuple(t *testing.T) {
	env := newEnv(t, failingQueue{})

	err := env.ExecString(`
		local queue = require("queue")

		local id, err = queue.publish("emails", "hello")
		if id ~= nil then error("id=" .. tostring(id)) end
		if not string.find(tostring(err), "backend down", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
		if not string.find(tostring(err), "queue.publish:", 1, true) then
			error("message is not qualified: " .. tostring(err))
		end
	`, "queue_backend_error.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPublish_noBackendConfiguredIsAnErrorTuple(t *testing.T) {
	env := newEnv(t, nil)

	err := env.ExecString(`
		local queue = require("queue")

		local id, err = queue.publish("emails", "hello")
		if id ~= nil then error("id=" .. tostring(id)) end
		if not string.find(tostring(err), "no backend configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "queue_unbound.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPublish_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, memory.New(memory.Options{}))

	err := env.ExecString(`
		local queue = require("queue")

		local id, err = queue.publish()
		if id ~= nil then error("id not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local id2, err2 = queue.publish("emails")
		if id2 ~= nil then error("id2 not nil") end
		if not string.find(tostring(err2), "argument #2", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local id3, err3 = queue.publish("emails", true)
		if id3 ~= nil then error("id3 not nil") end
		if not string.find(tostring(err3), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end
	`, "queue_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPublish_installRegistersTypeStub(t *testing.T) {
	env := newEnv(t, memory.New(memory.Options{}))

	if got := env.Types()["queue"]; got != queuelua.TypeStub {
		t.Errorf("Types()[\"queue\"] = %q, want the queue stub", got)
	}
}
