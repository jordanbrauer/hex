// Package provider is the service provider that installs the hex/ai `ai` Lua
// module into the shared hex/lua environment.
//
// Add to app/boot.go AFTER both hex/ai/provider (binds "ai") and
// hex/lua/provider (binds "lua"):
//
//	provider.Config(),
//	provider.Log(),
//	provider.Lua(),        // hex/lua/provider
//	provider.AI(),         // hex/ai/provider
//	provider.LuaAI(),      // this package — bridges the two
//
// Register order: hex/ai/provider must have Registered before this
// provider's Register runs, because the "ai" agent binding has to exist.
// A missing "lua" environment is a silent no-op instead, so an application
// can register this provider unconditionally.
package provider

import (
	"fmt"
	"sync"

	"github.com/jordanbrauer/hex/ai"
	ailua "github.com/jordanbrauer/hex/ai/lua"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
)

// Provider wires the `ai` Lua module into hex/lua's shared env.
type Provider struct {
	provider.Base

	// LuaBinding is the container key for the *hex/lua.Environment.
	// Defaults to "lua".
	LuaBinding string

	// AgentBinding is the container key for the ai.Agent. Defaults to
	// "ai".
	AgentBinding string

	// RegistryBinding is the container key for the ai.ToolRegistry.
	// Defaults to "ai.tools". Falls back to Registry when the binding
	// is missing.
	RegistryBinding string

	// ModuleName is the Lua module name registered via
	// env.PreloadModule. Defaults to "ai". Change when the consumer
	// wants to expose multiple agents under distinct names; the name
	// must be snake_case, because the descriptor validates its
	// Lua-visible surface (ADR-0026).
	ModuleName string

	// Registry is a fallback exposed to Lua via ai.tools() when the
	// container has no RegistryBinding. Typical usage relies on the
	// container-bound registry from hex/ai/provider; this field is
	// only useful when wiring the Lua module without the standard AI
	// provider.
	Registry ai.ToolRegistry

	// Store persists conversation history keyed by the first argument
	// to ai.ask. Optional; when nil each call is single-turn.
	// hex/ai ships only ai.NewMemoryConversationStore, whose history is
	// process-local (lost on restart, not shared across instances);
	// supply any ai.ConversationStore to change that. Persistent
	// drivers are tracked as TASK-95.
	Store ai.ConversationStore

	// Mutex is locked around every Generate call so concurrent
	// ai.ask invocations from event handlers do not race on the
	// shared *lua.LState. When nil, the provider allocates its own
	// mutex — this is the correct default for event-bus dispatched
	// scripts (see PLAT-3545).
	Mutex *sync.Mutex
}

// Register resolves the agent and registry, builds the `ai` module descriptor,
// and installs it against the shared *hex/lua.Environment. Without a bound Lua
// environment it silently no-ops — hex/ai is usable without Lua.
func (p *Provider) Register(app provider.Application) error {
	luaBinding := p.LuaBinding
	if luaBinding == "" {
		luaBinding = "lua"
	}

	env, err := container.Make[*hexlua.Environment](app, luaBinding)
	if err != nil || env == nil {
		return nil
	}

	agentBinding := p.AgentBinding
	if agentBinding == "" {
		agentBinding = "ai"
	}

	agent, err := container.Make[ai.Agent](app, agentBinding)
	if err != nil {
		return fmt.Errorf("ai/lua/provider: resolve %q: %w", agentBinding, err)
	}

	registryBinding := p.RegistryBinding
	if registryBinding == "" {
		registryBinding = "ai.tools"
	}

	registry := p.Registry
	if r, err := container.Make[ai.ToolRegistry](app, registryBinding); err == nil {
		registry = r
	}

	mu := p.Mutex
	if mu == nil {
		mu = &sync.Mutex{}
	}

	module := ailua.New(ailua.Bindings{
		Agent:    agent,
		Registry: registry,
		Store:    p.Store,
		Mutex:    mu,
	})

	moduleName := p.ModuleName
	if moduleName == "" {
		moduleName = "ai"
	}

	module.Name = moduleName

	if err := module.Install(env); err != nil {
		return fmt.Errorf("ai/lua/provider: %w", err)
	}

	return nil
}

// Compile-time check the provider does not need Shutdowner semantics —
// the shared Lua env is closed by hex/lua/provider; conversation store
// cleanup is the store's own concern.
var _ provider.Service = (*Provider)(nil)
