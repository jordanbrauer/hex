package provider_test

import (
	"context"
	"strings"
	"testing"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/ai"
	ailuaprovider "github.com/jordanbrauer/hex/ai/lua/provider"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/provider"
)

// injectAgent is a tiny provider that binds a caller-supplied ai.Agent
// under "ai" so we can run the LuaAI provider without spinning up a
// real fantasy.Provider. Purely a test helper.
type injectAgent struct {
	provider.Base

	Agent    ai.Agent
	Registry ai.ToolRegistry
}

func (p *injectAgent) Register(app provider.Application) error {
	app.Singleton("ai", func(*container.Container) (any, error) {
		return p.Agent, nil
	})

	if p.Registry != nil {
		app.Singleton("ai.tools", func(*container.Container) (any, error) {
			return p.Registry, nil
		})
	}

	return nil
}

// recorderAgent captures every Generate call.
type recorderAgent struct {
	calls []ai.Call
}

var _ ai.Agent = (*recorderAgent)(nil)

func (r *recorderAgent) Generate(_ context.Context, c ai.Call) (*ai.Result, error) {
	r.calls = append(r.calls, c)

	return &ai.Result{
		Response: fantasy.Response{
			Content: fantasy.ResponseContent{
				fantasy.TextContent{Text: "ack: " + c.Prompt},
			},
			FinishReason: fantasy.FinishReasonStop,
		},
	}, nil
}

func (r *recorderAgent) Stream(context.Context, ai.StreamCall) (*ai.Result, error) {
	return nil, nil
}

// boot registers the Lua, agent and LuaAI providers and returns the kernel's
// shared Lua environment.
func boot(t *testing.T, luaAI *ailuaprovider.Provider, agent ai.Agent, registry ai.ToolRegistry) *hexlua.Environment {
	t.Helper()

	kernel := hex.New()

	err := kernel.Register(
		&luaprovider.Provider{},
		&injectAgent{Agent: agent, Registry: registry},
		luaAI,
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	envAny, err := kernel.Make("lua")
	if err != nil {
		t.Fatalf("Make lua: %v", err)
	}

	env, ok := envAny.(*hexlua.Environment)
	if !ok {
		t.Fatalf("lua binding = %T, want *hexlua.Environment", envAny)
	}

	return env
}

func TestProvider_installsTheAIModuleByDefault(t *testing.T) {
	agent := &recorderAgent{}
	registry := ai.NewToolRegistry(
		ai.NewTool("noop", "does nothing",
			func(_ context.Context, _ struct{}, _ ai.ToolCall) (ai.ToolResponse, error) {
				return ai.ToolResponse{}, nil
			}),
	)

	env := boot(t, &ailuaprovider.Provider{}, agent, registry)

	err := env.ExecString(`
		local ai = require("ai")

		local tools, toolsErr = ai.tools()
		if toolsErr ~= nil then error(toolsErr) end
		if #tools ~= 1 or tools[1] ~= "noop" then
			error("bad tools: " .. table.concat(tools, ","))
		end

		local response, err = ai.ask("session-x", "ping")
		if err ~= nil then error(err) end

		if response.text ~= "ack: ping" then
			error("bad text: " .. response.text)
		end
	`, "boot_test.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if len(agent.calls) != 1 {
		t.Fatalf("agent calls = %d, want 1", len(agent.calls))
	}
}

func TestProvider_doesNotRegisterTheLegacyAgentModule(t *testing.T) {
	env := boot(t, &ailuaprovider.Provider{}, &recorderAgent{}, nil)

	if err := env.ExecString(`require("agent")`, "legacy.lua"); err == nil {
		t.Fatal(`the provider still registers "agent"; the module was renamed to "ai" with no alias`)
	}
}

func TestProvider_honoursTheConfiguredModuleName(t *testing.T) {
	env := boot(t, &ailuaprovider.Provider{ModuleName: "assistant"}, &recorderAgent{}, nil)

	err := env.ExecString(`
		local assistant = require("assistant")

		local response, err = assistant.ask("s", "ping")
		if err ~= nil then error(err) end
		if response.text ~= "ack: ping" then
			error("bad text: " .. response.text)
		end

		if pcall(require, "ai") then error("the default name should not be registered") end
	`, "module_name_test.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_noOpsWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&ailuaprovider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// Providers register during Bootstrap, so that is where the missing
	// lua binding must turn into a silent no-op rather than an error.
	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap without hex/lua/provider = %v, want a silent no-op", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := kernel.Make("lua"); err == nil {
		t.Fatal("a lua environment was bound; the provider must not bind one")
	}
}

func TestProvider_requiresARegisteredAgentWithLua(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&luaprovider.Provider{},
		&ailuaprovider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded without an ai.Agent binding")
	}

	if !strings.Contains(err.Error(), `resolve "ai"`) {
		t.Errorf("error does not name the missing agent binding: %v", err)
	}
}
