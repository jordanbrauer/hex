// Package lua exposes hex/ai's default agent to Lua scripts as the "ai"
// module.
//
// The module is a lua.Module descriptor (ADR-0026): its runtime table, Teal
// type stub and hex(3) section all derive from one New call.
// hex/ai/lua/provider installs it against the shared *hex/lua.Environment in
// Register; consumers wiring it manually use New(bindings).Loader() or
// New(bindings).Install(env).
//
//	local ai = require("ai")
//
//	-- One prompt, no conversation history:
//	local response, err = ai.ask("session-1", "Summarise this incident.")
//
//	-- With options: a tool subset, temperature and an output budget.
//	local response, err = ai.ask(thread_ts, event.text, {
//	    tools       = { "get_incident", "post_slack" },
//	    temperature = 0.3,
//	    max_tokens  = 500,
//	})
//
//	-- Introspection and cleanup:
//	local names, err = ai.tools()
//	local ok, err = ai.forget(thread_ts)
//
// Response tables carry the assistant's `text`, its `usage` (`input_tokens`,
// `output_tokens`, `total_tokens`) and `steps`.
//
// Every function follows the module-wide (value, err) convention: the result
// and nil on success, nil and a structured error table on failure. A conversation-store write
// failure does not break that convention — the module logs a warning and still
// returns the answer, because the model already answered.
//
// Concurrency: *lua.LState is not thread-safe. When multiple goroutines may
// call ai.ask through the same environment (event bus handlers, web request
// handlers), pass Bindings.Mutex so the module guards the Generate call.
package lua

import (
	"context"
	"embed"
	"sync"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex/ai"
	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// typeStub is the generated Teal .d.tl source describing the `ai` module. It
// is rendered from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed ai.d.tl
var typeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the `ai` module.
type Bindings struct {
	// Agent is the fantasy.Agent to call. Required at call time, not at
	// construction time — New(Bindings{}) builds the descriptor for schema
	// and stub generation without an agent.
	Agent ai.Agent

	// Registry is consulted for tool introspection (ai.tools()) and
	// documents the names ai.ask's tools option accepts. Optional; when nil
	// the module trusts whatever tool names Lua supplies.
	Registry ai.ToolRegistry

	// Store persists multi-turn conversation history keyed by the first
	// argument to ai.ask. Optional; when nil each call is a fresh
	// single-turn interaction (Prompt only, no Messages).
	// hex/ai ships only the in-process ai.NewMemoryConversationStore, so
	// with it history is lost on restart and not shared across instances;
	// any ai.ConversationStore implementation can be supplied instead
	// (persistent drivers are tracked as TASK-95).
	Store ai.ConversationStore

	// Mutex, when non-nil, is locked around every Generate call. Use this
	// to serialise concurrent ai.ask invocations that share the same
	// *lua.LState (event bus subscribers, web handlers).
	Mutex *sync.Mutex

	// Context, when non-nil, is used for every agent call and for the
	// conversation store. Defaults to context.Background(). Consumers who
	// need per-call ctx (e.g. from an HTTP request) install a fresh
	// Bindings per request or stash the ctx in the LState registry
	// themselves.
	Context context.Context
}

// askOptions is the typed shape of ai.ask's optional third argument. Every
// field is a pointer so an absent key leaves the corresponding ai.Call field
// nil — the agent's own default applies — rather than zeroing it.
type askOptions struct {
	Temperature *float64 `lua:"temperature"`
	TopP        *float64 `lua:"top_p"`
	MaxTokens   *int64   `lua:"max_tokens"`
	Tools       []string `lua:"tools"`
}

// New returns the `ai` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("ai")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `ai` Lua module installed by hex/ai/lua/provider."
	m.Stub = typeStub

	m.Record("ai_usage", hexlua.FuncDoc(docsFS, "ai_usage"),
		hexlua.RecordField{Name: "input_tokens", Type: "integer"},
		hexlua.RecordField{Name: "output_tokens", Type: "integer"},
		hexlua.RecordField{Name: "total_tokens", Type: "integer"},
	).Record("ai_response", hexlua.FuncDoc(docsFS, "ai_response"),
		hexlua.RecordField{Name: "text", Type: "string"},
		hexlua.RecordField{Name: "usage", Type: "ai_usage"},
		hexlua.RecordField{Name: "steps", Type: "integer"},
	)

	return m.
		Func("ask", b.ask,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "ask")),
			hexlua.Params(
				hexlua.Required("conversation_id", "string"),
				hexlua.Required("text", "string"),
				hexlua.Optional("opts", "{string:any}"),
			),
			hexlua.Returns("ai_response", "any"),
		).
		Func("tools", b.tools,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "tools")),
			hexlua.Returns("{string}", "any"),
		).
		Func("forget", b.forget,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "forget")),
			hexlua.Params(hexlua.Required("conversation_id", "string")),
			hexlua.Returns("boolean", "any"),
		)
}

// ask: ai.ask(conversation_id, text, opts?) -> (ai_response, err)
func (b Bindings) ask(c *hexlua.Call) (hexlua.Value, error) {
	if b.Agent == nil {
		return nil, c.Errorf("no agent configured")
	}

	convID, err := c.String(1)
	if err != nil {
		return nil, err
	}

	text, err := c.String(2)
	if err != nil {
		return nil, err
	}

	call := ai.Call{Prompt: text}

	var opts askOptions
	if err := c.OptDecodeWith(3, &opts, conv.IgnoreUnknown()); err != nil {
		return nil, err
	}

	call.Temperature = opts.Temperature
	call.TopP = opts.TopP
	call.MaxOutputTokens = opts.MaxTokens
	call.ActiveTools = opts.Tools

	ctx := b.ctx()

	// Prepend prior history when a store is configured.
	if b.Store != nil {
		history, loadErr := b.Store.Load(ctx, convID)
		if loadErr != nil {
			return nil, c.Errorf("load history: %v", loadErr)
		}

		call.Messages = history
	}

	if b.Mutex != nil {
		b.Mutex.Lock()
		defer b.Mutex.Unlock()
	}

	result, err := b.Agent.Generate(ctx, call)
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	if b.Store != nil {
		updated := appendTurn(call.Messages, text, result)
		if saveErr := b.Store.Save(ctx, convID, updated); saveErr != nil {
			// The model already answered, so a failed save must not
			// discard the response. Under the (value, err) convention a
			// non-nil error would replace the value with nil, so the
			// failure is reported as a warning instead.
			hexlog.Warn("ai.ask: save history",
				"conversation_id", convID, "error", saveErr)
		}
	}

	return marshalResult(result), nil
}

// tools: ai.tools() -> ({name, name, ...}, err)
func (b Bindings) tools(c *hexlua.Call) (hexlua.Value, error) {
	if b.Registry == nil {
		return []string{}, nil
	}

	return b.Registry.Names(), nil
}

// forget: ai.forget(conversation_id) -> (true, err)
func (b Bindings) forget(c *hexlua.Call) (hexlua.Value, error) {
	id, err := c.String(1)
	if err != nil {
		return nil, err
	}

	// No store means no history to drop; ConversationStore.Delete also
	// treats a missing conversation as success.
	if b.Store == nil {
		return true, nil
	}

	if err := b.Store.Delete(b.ctx(), id); err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// ctx returns the context to use for an agent or store call, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// marshalResult flattens an ai.Result into the Lua-visible ai_response table:
// the assistant's text, token usage and step count. Only the number of steps
// crosses the boundary; the raw per-step trace stays in Go.
func marshalResult(result *ai.Result) map[string]any {
	return map[string]any{
		"text": result.Response.Content.Text(),
		"usage": map[string]any{
			"input_tokens":  result.TotalUsage.InputTokens,
			"output_tokens": result.TotalUsage.OutputTokens,
			"total_tokens":  result.TotalUsage.TotalTokens,
		},
		"steps": len(result.Steps),
	}
}

// appendTurn builds the new history slice: prior messages, the user's
// current turn as a user message, and the assistant's response derived from
// the final step's content.
func appendTurn(history []ai.Message, userText string, result *ai.Result) []ai.Message {
	msgs := make([]ai.Message, 0, len(history)+2)
	msgs = append(msgs, history...)

	msgs = append(msgs, ai.Message{
		Role: fantasy.MessageRoleUser,
		Content: []ai.MessagePart{
			fantasy.TextPart{Text: userText},
		},
	})

	if txt := result.Response.Content.Text(); txt != "" {
		msgs = append(msgs, ai.Message{
			Role: fantasy.MessageRoleAssistant,
			Content: []ai.MessagePart{
				fantasy.TextPart{Text: txt},
			},
		})
	}

	return msgs
}
