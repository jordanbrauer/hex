package lua_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex/ai"
	ailua "github.com/jordanbrauer/hex/ai/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// stubAgent records every Generate call and returns a canned response.
type stubAgent struct {
	mu    sync.Mutex
	calls []ai.Call
	ctxs  []context.Context
	reply string
	usage ai.Usage
	steps int
	err   error
}

var _ ai.Agent = (*stubAgent)(nil)

func (s *stubAgent) Generate(ctx context.Context, c ai.Call) (*ai.Result, error) {
	s.mu.Lock()
	s.calls = append(s.calls, c)
	s.ctxs = append(s.ctxs, ctx)
	s.mu.Unlock()

	if s.err != nil {
		return nil, s.err
	}

	reply := s.reply
	if reply == "" {
		reply = "ok: " + c.Prompt
	}

	result := &ai.Result{
		Response: fantasy.Response{
			Content: fantasy.ResponseContent{
				fantasy.TextContent{Text: reply},
			},
			FinishReason: fantasy.FinishReasonStop,
			Usage:        s.usage,
		},
		TotalUsage: s.usage,
	}

	for i := 0; i < s.steps; i++ {
		result.Steps = append(result.Steps, ai.StepResult{})
	}

	return result, nil
}

func (s *stubAgent) Stream(context.Context, ai.StreamCall) (*ai.Result, error) {
	return nil, nil
}

func (s *stubAgent) got() []ai.Call {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]ai.Call, len(s.calls))
	copy(out, s.calls)

	return out
}

func (s *stubAgent) contexts() []context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]context.Context, len(s.ctxs))
	copy(out, s.ctxs)

	return out
}

// setup wires a Lua env with the ai module installed through
// Module.Install, the same call the provider makes.
func setup(t *testing.T, b ailua.Bindings) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := ailua.New(b).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func exec(t *testing.T, env *hexlua.Environment, script string) {
	t.Helper()

	if err := env.ExecString(script, "test.lua"); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

// failingStore is a ConversationStore whose Save and Load can fail, so the
// module's error paths are reachable from a script.
type failingStore struct {
	loadErr   error
	saveErr   error
	deleteErr error

	saved map[string][]ai.Message
}

var _ ai.ConversationStore = (*failingStore)(nil)

func (s *failingStore) Load(_ context.Context, id string) ([]ai.Message, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}

	return s.saved[id], nil
}

func (s *failingStore) Save(_ context.Context, id string, messages []ai.Message) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	if s.saved == nil {
		s.saved = make(map[string][]ai.Message)
	}

	s.saved[id] = messages

	return nil
}

func (s *failingStore) Delete(_ context.Context, id string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}

	delete(s.saved, id)

	return nil
}

func TestAsk_simplePrompt(t *testing.T) {
	agent := &stubAgent{reply: "hi human"}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("session-1", "hello")
		if err ~= nil then error(err) end
		if response.text ~= "hi human" then
			error("bad text: " .. response.text)
		end
	`)

	calls := agent.got()
	if len(calls) != 1 {
		t.Fatalf("want 1 call, got %d", len(calls))
	}

	if calls[0].Prompt != "hello" {
		t.Errorf("prompt = %q, want %q", calls[0].Prompt, "hello")
	}

	if calls[0].Messages != nil {
		t.Errorf("Messages should be nil for single-turn (no store), got %v", calls[0].Messages)
	}

	if calls[0].Temperature != nil || calls[0].TopP != nil || calls[0].MaxOutputTokens != nil {
		t.Errorf("absent opts should leave call knobs nil, got %+v", calls[0])
	}

	if calls[0].ActiveTools != nil {
		t.Errorf("ActiveTools = %v, want nil when opts omits tools", calls[0].ActiveTools)
	}
}

func TestAsk_returnsUsageAndStepCount(t *testing.T) {
	agent := &stubAgent{
		reply: "answer",
		usage: ai.Usage{InputTokens: 11, OutputTokens: 22, TotalTokens: 33},
		steps: 2,
	}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("s", "question")
		if err ~= nil then error(err) end
		if response.usage.input_tokens ~= 11 then error("input_tokens: " .. tostring(response.usage.input_tokens)) end
		if response.usage.output_tokens ~= 22 then error("output_tokens: " .. tostring(response.usage.output_tokens)) end
		if response.usage.total_tokens ~= 33 then error("total_tokens: " .. tostring(response.usage.total_tokens)) end
		if response.steps ~= 2 then error("steps: " .. tostring(response.steps)) end
	`)
}

func TestAsk_decodesTheOptionsTable(t *testing.T) {
	agent := &stubAgent{}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("s", "compute", {
		    temperature = 0.25,
		    top_p = 0.75,
		    max_tokens = 42,
		    tools = { "get_incident", "post_slack" },
		})
		if err ~= nil then error(err) end
	`)

	calls := agent.got()
	if len(calls) != 1 {
		t.Fatalf("want 1 call, got %d", len(calls))
	}

	c := calls[0]

	if c.Temperature == nil || *c.Temperature != 0.25 {
		t.Errorf("Temperature = %v, want 0.25", c.Temperature)
	}

	if c.TopP == nil || *c.TopP != 0.75 {
		t.Errorf("TopP = %v, want 0.75", c.TopP)
	}

	if c.MaxOutputTokens == nil || *c.MaxOutputTokens != 42 {
		t.Errorf("MaxOutputTokens = %v, want 42", c.MaxOutputTokens)
	}

	wantTools := []string{"get_incident", "post_slack"}
	if len(c.ActiveTools) != len(wantTools) {
		t.Fatalf("ActiveTools len = %d, want %d", len(c.ActiveTools), len(wantTools))
	}

	for i, name := range wantTools {
		if c.ActiveTools[i] != name {
			t.Errorf("ActiveTools[%d] = %q, want %q", i, c.ActiveTools[i], name)
		}
	}
}

func TestAsk_ignoresUnknownOptionKeys(t *testing.T) {
	agent := &stubAgent{}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("s", "compute", {
		    temperature = 0.25,
		    trace_id = "abc-123",
		    nested = { anything = true },
		})
		if err ~= nil then error(err) end
	`)

	calls := agent.got()
	if len(calls) != 1 {
		t.Fatalf("want 1 call, got %d", len(calls))
	}

	if calls[0].Temperature == nil || *calls[0].Temperature != 0.25 {
		t.Errorf("Temperature = %v, want 0.25", calls[0].Temperature)
	}
}

func TestAsk_rejectsAMistypedOption(t *testing.T) {
	agent := &stubAgent{}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("s", "compute", { temperature = "hot" })
		if response ~= nil then error("expected nil response on a decode error") end
		if err == nil or not string.find(tostring(err), "temperature") then
			error("err: " .. tostring(err))
		end
	`)

	if got := len(agent.got()); got != 0 {
		t.Errorf("agent calls = %d, want 0: a decode error must not reach the model", got)
	}
}

func TestAsk_requiresAnOptionsTable(t *testing.T) {
	agent := &stubAgent{}

	env := setup(t, ailua.Bindings{Agent: agent})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("s", "compute", 42)
		if response ~= nil then error("expected nil response when opts is not a table") end
		if err == nil or not string.find(tostring(err), "expected table") then
			error("err: " .. tostring(err))
		end
	`)

	if got := len(agent.got()); got != 0 {
		t.Errorf("agent calls = %d, want 0: an argument error must not reach the model", got)
	}
}

func TestAsk_persistsConversationHistory(t *testing.T) {
	agent := &stubAgent{reply: "second"}
	store := ai.NewMemoryConversationStore()

	env := setup(t, ailua.Bindings{Agent: agent, Store: store})

	// First turn: no prior history.
	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("thread-1", "first message")
		if err ~= nil then error(err) end
	`)

	// Second turn: should carry the first turn as prior context.
	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("thread-1", "second message")
		if err ~= nil then error(err) end
	`)

	calls := agent.got()
	if len(calls) != 2 {
		t.Fatalf("want 2 calls, got %d", len(calls))
	}

	// First call: no history yet.
	if got := len(calls[0].Messages); got != 0 {
		t.Errorf("first call Messages len = %d, want 0", got)
	}

	// Second call: should see user+assistant from first turn.
	if got := len(calls[1].Messages); got != 2 {
		t.Fatalf("second call Messages len = %d, want 2 (user+assistant)", got)
	}

	if calls[1].Messages[0].Role != fantasy.MessageRoleUser {
		t.Errorf("history[0].Role = %v, want user", calls[1].Messages[0].Role)
	}

	if calls[1].Messages[1].Role != fantasy.MessageRoleAssistant {
		t.Errorf("history[1].Role = %v, want assistant", calls[1].Messages[1].Role)
	}
}

func TestAsk_logsASaveFailureAndStillReturnsTheResponse(t *testing.T) {
	agent := &stubAgent{reply: "answered anyway"}
	store := &failingStore{saveErr: errors.New("disk full")}

	env := setup(t, ailua.Bindings{Agent: agent, Store: store})

	var logs bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("thread-1", "hi")
		if err ~= nil then error("save failure must not surface as an error: " .. tostring(err)) end
		if response == nil or response.text ~= "answered anyway" then
			error("expected the response to survive the save failure")
		end
	`)

	logged := logs.String()
	if !strings.Contains(logged, "ai.ask: save history") {
		t.Errorf("save failure was not logged through hex/log:\n%s", logged)
	}

	if !strings.Contains(logged, "disk full") {
		t.Errorf("warning does not carry the store error:\n%s", logged)
	}
}

func TestAsk_reportsAHistoryLoadFailure(t *testing.T) {
	agent := &stubAgent{}
	store := &failingStore{loadErr: errors.New("store offline")}

	env := setup(t, ailua.Bindings{Agent: agent, Store: store})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("thread-1", "hi")
		if response ~= nil then error("expected nil response on a load error") end
		if err == nil or not string.find(tostring(err), "load history") then
			error("err: " .. tostring(err))
		end
	`)
}

func TestAsk_requiresAnAgent(t *testing.T) {
	env := setup(t, ailua.Bindings{})

	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("s", "hi")
		if response ~= nil then error("expected nil response without an agent") end
		if err == nil or not string.find(tostring(err), "no agent configured") then
			error("err: " .. tostring(err))
		end
	`)
}

func TestAsk_reportsAgentErrorsAsTuples(t *testing.T) {
	agent := &stubAgent{err: errFake("network down")}

	env := setup(t, ailua.Bindings{Agent: agent})

	// Lua should receive (nil, error string) and NOT panic.
	exec(t, env, `
		local ai = require("ai")
		local response, err = ai.ask("s", "hi")
		if response ~= nil then error("response should be nil on error") end
		if err == nil or not string.find(tostring(err), "network down") then
			error("bad err: " .. tostring(err))
		end
	`)
}

func TestAsk_usesTheConfiguredContext(t *testing.T) {
	type ctxKey struct{}

	agent := &stubAgent{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "request-42")

	env := setup(t, ailua.Bindings{Agent: agent, Context: ctx})

	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("s", "hi")
		if err ~= nil then error(err) end
	`)

	got := agent.contexts()
	if len(got) != 1 {
		t.Fatalf("contexts = %d, want 1", len(got))
	}

	if value, _ := got[0].Value(ctxKey{}).(string); value != "request-42" {
		t.Errorf("agent context value = %q, want request-42", value)
	}
}

func TestTools_listsRegistryNames(t *testing.T) {
	agent := &stubAgent{}

	getWeather := ai.NewTool("get_weather", "look up weather",
		func(_ context.Context, _ struct{}, _ ai.ToolCall) (ai.ToolResponse, error) {
			return ai.ToolResponse{}, nil
		})
	postSlack := ai.NewTool("post_slack", "post to slack",
		func(_ context.Context, _ struct{}, _ ai.ToolCall) (ai.ToolResponse, error) {
			return ai.ToolResponse{}, nil
		})

	registry := ai.NewToolRegistry(getWeather, postSlack)

	env := setup(t, ailua.Bindings{Agent: agent, Registry: registry})

	// ai.tools() should return both, sorted alphabetically.
	exec(t, env, `
		local ai = require("ai")
		local tools, err = ai.tools()
		if err ~= nil then error(err) end
		if #tools ~= 2 then
			error("want 2 tools, got " .. #tools)
		end
		if tools[1] ~= "get_weather" then
			error("tools[1] = " .. tools[1])
		end
		if tools[2] ~= "post_slack" then
			error("tools[2] = " .. tools[2])
		end
	`)
}

func TestTools_returnsAnEmptyTableWithoutARegistry(t *testing.T) {
	env := setup(t, ailua.Bindings{Agent: &stubAgent{}})

	exec(t, env, `
		local ai = require("ai")
		local tools, err = ai.tools()
		if err ~= nil then error(err) end
		if tools == nil then error("expected an empty table, got nil") end
		if #tools ~= 0 then error("want 0 tools, got " .. #tools) end
	`)
}

func TestForget_clearsHistory(t *testing.T) {
	agent := &stubAgent{}
	store := ai.NewMemoryConversationStore()

	env := setup(t, ailua.Bindings{Agent: agent, Store: store})

	exec(t, env, `
		local ai = require("ai")
		local _, err = ai.ask("thread-1", "hi")
		if err ~= nil then error(err) end

		local ok, forgetErr = ai.forget("thread-1")
		if forgetErr ~= nil then error(forgetErr) end
		if ok ~= true then error("forget returned " .. tostring(ok)) end

		local _, err2 = ai.ask("thread-1", "hi again")
		if err2 ~= nil then error(err2) end
	`)

	calls := agent.got()
	if len(calls) != 2 {
		t.Fatalf("want 2 calls, got %d", len(calls))
	}

	if got := len(calls[1].Messages); got != 0 {
		t.Errorf("second call after forget: Messages len = %d, want 0", got)
	}
}

func TestForget_succeedsWithoutAStore(t *testing.T) {
	env := setup(t, ailua.Bindings{Agent: &stubAgent{}})

	exec(t, env, `
		local ai = require("ai")
		local ok, err = ai.forget("thread-1")
		if err ~= nil then error(err) end
		if ok ~= true then error("forget returned " .. tostring(ok)) end
	`)
}

func TestForget_reportsStoreErrorsAsTuples(t *testing.T) {
	store := &failingStore{deleteErr: errors.New("permission denied")}

	env := setup(t, ailua.Bindings{Agent: &stubAgent{}, Store: store})

	exec(t, env, `
		local ai = require("ai")
		local ok, err = ai.forget("thread-1")
		if ok ~= nil then error("expected nil value on a delete error") end
		if err == nil or not string.find(tostring(err), "permission denied") then
			error("err: " .. tostring(err))
		end
	`)
}

func TestModule_doesNotExposeTheLegacyAgentName(t *testing.T) {
	env := setup(t, ailua.Bindings{Agent: &stubAgent{}})

	err := env.ExecString(`require("agent")`, "legacy.lua")
	if err == nil {
		t.Fatal(`require("agent") still resolves; the module was renamed to "ai" with no alias`)
	}
}

func TestAsk_mutexSerialisesConcurrentCalls(t *testing.T) {
	// Two goroutines. Each runs its own script that calls ai.ask.
	// Without a mutex around LState use, gopher-lua would race.
	agent := &stubAgent{}
	mu := &sync.Mutex{}

	// Two SEPARATE envs (each goroutine owns its LState) using the
	// same agent + mutex around Generate. This models the pattern
	// where hex/lua/provider runs one env per handler dispatch.
	envA := hexlua.New()
	envB := hexlua.New()
	t.Cleanup(func() { _ = envA.Close(); _ = envB.Close() })

	module := ailua.New(ailua.Bindings{Agent: agent, Mutex: mu})

	if err := module.Install(envA); err != nil {
		t.Fatalf("Install envA: %v", err)
	}

	if err := module.Install(envB); err != nil {
		t.Fatalf("Install envB: %v", err)
	}

	script := `
		local ai = require("ai")
		for i = 1, 10 do
			local _, err = ai.ask("s", "call " .. i)
			if err ~= nil then error(err) end
		end
	`

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()

		if err := envA.ExecString(script, "a.lua"); err != nil {
			t.Errorf("envA: %v", err)
		}
	}()

	go func() {
		defer wg.Done()

		if err := envB.ExecString(script, "b.lua"); err != nil {
			t.Errorf("envB: %v", err)
		}
	}()

	wg.Wait()

	if got := len(agent.got()); got != 20 {
		t.Errorf("total calls = %d, want 20", got)
	}
}

// errFake is a stand-in error type used only in tests.
type errFake string

func (e errFake) Error() string { return string(e) }
