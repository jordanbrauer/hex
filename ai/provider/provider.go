// Package provider is the default hex/ai service provider.
//
// It reads ai.provider + ai.model from hex/config, dispatches to the
// consumer-supplied Factory for that provider name, constructs a
// fantasy.Agent, binds Provider under "ai.provider" and Agent under
// "ai" in the container, and installs the agent as hex/ai's default.
// The agent's defaults come from ai.system_prompt, the tool registry,
// and the ai.settings block (temperature, max_output_tokens, top_p,
// top_k); Provider.AgentOptions are applied last and win.
//
// Consumer factories in app/provider/ai.go supply the map of provider
// names to factories:
//
//	func AI() *aiprovider.Provider {
//	    return &aiprovider.Provider{
//	        Factories: map[string]aiprovider.Factory{
//	            "openai":    openai.Factory,
//	            "anthropic": anthropic.Factory,
//	        },
//	        // Optional: Tools, extra AgentOptions, hooks.
//	    }
//	}
//
// Configs returns the embedded framework defaults + CUE schema for
// the "ai" namespace.
package provider

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex/ai"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("ai/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Factory constructs a fantasy.Provider from configuration. Each
// hex/ai/<provider> subpackage exports one Factory (openai.Factory,
// anthropic.Factory, ...).
type Factory func(ctx context.Context, store *config.Store) (fantasy.Provider, error)

// Provider wires the LLM stack into the container.
type Provider struct {
	provider.Base

	// Binding for the constructed Agent. Defaults to "ai".
	Binding string

	// ProviderBinding for the constructed fantasy.Provider. Defaults
	// to "ai.provider". Consumers who need to make additional
	// LanguageModel calls (multiple models from the same provider)
	// resolve this binding.
	ProviderBinding string

	// RegistryBinding for the ai.ToolRegistry. Defaults to
	// "ai.tools". Downstream providers (hex/ai/lua, future MCP
	// bridges) resolve this to look tools up by name.
	RegistryBinding string

	// Namespace is the config namespace read for ai settings
	// (provider, model, system_prompt, settings). Defaults to "ai".
	Namespace string

	// Factories maps a config value (from ai.provider) to a factory
	// function that constructs a fantasy.Provider. Consumer supplies
	// this in their app/provider/ai.go factory, importing the
	// hex/ai/<provider> subpackages they want available.
	Factories map[string]Factory

	// Tools is a shorthand for passing an unnamed ai.MemoryToolRegistry
	// constructed from these tools. Ignored when Registry is set.
	Tools []ai.Tool

	// Registry supplies the tools attached to the built agent and is
	// bound in the container under RegistryBinding so downstream
	// providers can look tools up by name. Optional; when nil the
	// provider builds an empty registry (populated from Tools if any).
	Registry ai.ToolRegistry

	// AgentOptions are appended to the fantasy.NewAgent call verbatim,
	// after the options derived from config (system prompt, tools, and
	// ai.settings). fantasy applies options in order, so a later option
	// for the same setting wins: these override ai.settings. Per-call
	// values (e.g. ai.Call.Temperature) still take precedence over
	// both. Use this for setting overrides and advanced knobs (stop
	// conditions, retries, custom tool choice, etc.).
	AgentOptions []fantasy.AgentOption

	// Configure, if non-nil, runs after the agent is built but before
	// it is installed as the default. Return an error to abort
	// Bootstrap.
	Configure func(ai.Agent) error

	agent    ai.Agent
	provider fantasy.Provider
	registry ai.ToolRegistry
}

// Register selects the configured factory, constructs the agent, and
// installs everything into the container + hex/ai default.
func (p *Provider) Register(app provider.Application) error {
	binding, providerBinding, registryBinding := p.bindingNames()

	if p.Factories == nil {
		return errors.New("ai/provider: Factories map is empty (import at least one hex/ai/<name> subpackage)")
	}

	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("ai/provider: resolve config: %w", err)
	}

	resolved, err := p.resolveModel(store)
	if err != nil {
		return err
	}

	agent, tools := p.buildAgent(store, resolved)

	if p.Configure != nil {
		if err := p.Configure(agent); err != nil {
			return fmt.Errorf("ai/provider: Configure: %w", err)
		}
	}

	p.agent = agent
	p.provider = resolved.provider

	ai.SetDefault(agent)

	p.bind(app, binding, providerBinding, registryBinding)

	hexlog.Info("ai/provider: ready",
		hexlog.String("provider", resolved.name),
		hexlog.String("model", resolved.modelID),
		hexlog.Int("tools", len(tools)),
	)

	return nil
}

// bindingNames returns the container names Register binds, applying the
// documented defaults.
func (p *Provider) bindingNames() (binding, providerBinding, registryBinding string) {
	binding = p.Binding
	if binding == "" {
		binding = "ai"
	}

	providerBinding = p.ProviderBinding
	if providerBinding == "" {
		providerBinding = "ai.provider"
	}

	registryBinding = p.RegistryBinding
	if registryBinding == "" {
		registryBinding = "ai.tools"
	}

	return binding, providerBinding, registryBinding
}

// namespace returns the config namespace the provider reads, defaulting to
// "ai".
func (p *Provider) namespace() string {
	if p.Namespace == "" {
		return "ai"
	}

	return p.Namespace
}

// resolvedAI is the provider + model pair the config points at.
type resolvedAI struct {
	name     string
	provider fantasy.Provider
	model    ai.LanguageModel
	modelID  string
}

// resolveModel picks the configured factory, builds the provider, and loads
// the language model named by <namespace>.model.
func (p *Provider) resolveModel(store *config.Store) (*resolvedAI, error) {
	ns := p.namespace()

	name := store.String(ns + ".provider")
	if name == "" {
		return nil, fmt.Errorf("ai/provider: %s.provider is unset", ns)
	}

	factory, ok := p.Factories[name]
	if !ok {
		return nil, fmt.Errorf("ai/provider: no factory registered for %q (known: %v)", name, factoryNames(p.Factories))
	}

	ctx := context.Background()

	provider, err := factory(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("ai/provider: factory %q: %w", name, err)
	}

	modelID := store.String(ns + ".model")
	if modelID == "" {
		return nil, fmt.Errorf("ai/provider: %s.model is unset", ns)
	}

	model, err := provider.LanguageModel(ctx, modelID)
	if err != nil {
		return nil, fmt.Errorf("ai/provider: language model %q: %w", modelID, err)
	}

	return &resolvedAI{name: name, provider: provider, model: model, modelID: modelID}, nil
}

// buildAgent assembles the agent from the resolved model, the tool registry
// and the config-derived options. Consumer options are applied last so they
// win.
func (p *Provider) buildAgent(store *config.Store, resolved *resolvedAI) (ai.Agent, []ai.Tool) {
	// Resolve the tool registry. If the consumer supplied one, honour it;
	// otherwise build a memory registry from Tools (which may be empty).
	registry := p.Registry
	if registry == nil {
		registry = ai.NewToolRegistry(p.Tools...)
	}

	p.registry = registry

	tools := registry.All()

	ns := p.namespace()

	opts := make([]fantasy.AgentOption, 0, 6+len(p.AgentOptions))

	if sp := store.String(ns + ".system_prompt"); sp != "" {
		opts = append(opts, ai.WithSystemPrompt(sp))
	}

	if len(tools) > 0 {
		opts = append(opts, ai.WithTools(tools...))
	}

	opts = append(opts, settingsOptions(store, ns)...)
	opts = append(opts, p.AgentOptions...)

	return ai.NewAgent(resolved.model, opts...), tools
}

// bind registers the agent, provider and registry singletons under the
// resolved binding names.
func (p *Provider) bind(app provider.Application, binding, providerBinding, registryBinding string) {
	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.agent, nil
	})

	app.Singleton(providerBinding, func(*container.Container) (any, error) {
		return p.provider, nil
	})

	app.Singleton(registryBinding, func(*container.Container) (any, error) {
		return p.registry, nil
	})
}

// Shutdown clears the package-level default so tests / repeated
// bootstraps don't see stale state.
func (p *Provider) Shutdown(ctx context.Context, app provider.Application) error {
	if ai.Default() == p.agent {
		ai.SetDefault(nil)
	}

	return nil
}

// settingsOptions maps the ai.settings block onto fantasy agent
// options. Only keys the merged config actually carries are applied, so
// an unset top_p/top_k stays unset rather than being forced to zero.
func settingsOptions(store *config.Store, ns string) []fantasy.AgentOption {
	var opts []fantasy.AgentOption

	if store.Has(ns + ".settings.temperature") {
		opts = append(opts, fantasy.WithTemperature(store.Float64(ns+".settings.temperature")))
	}

	if store.Has(ns + ".settings.max_output_tokens") {
		opts = append(opts, fantasy.WithMaxOutputTokens(int64(store.Int(ns+".settings.max_output_tokens"))))
	}

	if store.Has(ns + ".settings.top_p") {
		opts = append(opts, fantasy.WithTopP(store.Float64(ns+".settings.top_p")))
	}

	if store.Has(ns + ".settings.top_k") {
		opts = append(opts, fantasy.WithTopK(int64(store.Int(ns+".settings.top_k"))))
	}

	return opts
}

// factoryNames returns the sorted list of registered factory keys for
// error messages.
func factoryNames(m map[string]Factory) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}

	return names
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider)(nil)
