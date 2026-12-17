// Package lua exposes hex/queue to Lua scripts as the "queue" module.
//
//	local queue = require("queue")
//
//	local id, err = queue.publish("send_email", '{"to":"a@b.c"}')
//
// v1 is publish-only. Subscribing from Lua ("queue.subscribe(topic,
// function(msg) ... end)") is a follow-up: bridging a long-running Go
// goroutine to a Lua callback needs LState serialisation (LStates are not
// thread-safe), which the REPL and scripting use cases don't need yet.
// Go-side subscribers see Lua-published messages immediately.
//
// Message bodies are strings on the Lua side; hex/queue stores raw []byte.
// Structured payloads should be JSON-encoded before publish — a gopher-json
// module is on the follow-up list.
//
// Every function follows the module-wide (value, err) convention recorded in
// ADR-0026: the published message ID and nil on success, nil and a structured error table on
// failure.
package lua

import (
	"context"
	"embed"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/queue"
)

// TypeStub is the Teal .d.tl source describing the `queue` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed queue.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'queue' module.
type Bindings struct {
	// Queue is the backend to publish against. Required at call time, not
	// at construction time — New(Bindings{}) builds the descriptor for stub
	// generation without a backend.
	Queue queue.Queue

	// Context, when non-nil, is used for every publish. Defaults to
	// context.Background().
	Context context.Context
}

// New returns the `queue` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("queue")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `queue` Lua module installed by hex/queue/provider."
	m.Stub = TypeStub

	return m.Func("publish", b.publish,
		hexlua.Doc(hexlua.FuncDoc(docsFS, "publish")),
		hexlua.Params(
			hexlua.Required("topic", "string"),
			hexlua.Required("body", "string"),
		),
		hexlua.Returns("string", "any"),
	)
}

// ctx returns the context to use for a publish, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// publish: queue.publish(topic, body) -> (string, err)
func (b Bindings) publish(c *hexlua.Call) (hexlua.Value, error) {
	if b.Queue == nil {
		return nil, c.Errorf("no backend configured")
	}

	topic, err := c.String(1)
	if err != nil {
		return nil, err
	}

	body, err := c.String(2)
	if err != nil {
		return nil, err
	}

	id, publishErr := b.Queue.Publish(b.ctx(), topic, []byte(body))
	if publishErr != nil {
		return nil, c.Errorf("%v", publishErr)
	}

	return id, nil
}
