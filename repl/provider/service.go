package provider

import (
	"errors"
	"sync"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

// Service is the container-bound REPL surface service. It owns the shared
// command, HUD, hook, keymap, and browser metadata registries that Go providers
// and Lua hook scripts write into, plus the runtime adapter and scope resolved
// during Boot.
type Service struct {
	mu sync.RWMutex

	commands *repl.CommandRegistry
	hud      *repl.HUDRegistry
	hooks    *repl.HookRegistry
	keymaps  *repl.KeymapRegistry
	browser  *repl.BrowserRegistry

	runtime runtimeState
	booted  bool
}

// Commands returns the shared colon-command registry.
func (s *Service) Commands() *repl.CommandRegistry {
	if s == nil {
		return nil
	}

	return s.commands
}

// HUD returns the shared HUD segment registry.
func (s *Service) HUD() *repl.HUDRegistry {
	if s == nil {
		return nil
	}

	return s.hud
}

// Browser returns the shared provider-contributed model/action metadata
// registry used by the REPL browser panel.
func (s *Service) Browser() *repl.BrowserRegistry {
	if s == nil {
		return nil
	}

	return s.browser
}

// Hooks returns the shared lifecycle hook registry.
func (s *Service) Hooks() *repl.HookRegistry {
	if s == nil {
		return nil
	}

	return s.hooks
}

// Keymaps returns the shared global keymap registry.
func (s *Service) Keymaps() *repl.KeymapRegistry {
	if s == nil {
		return nil
	}

	return s.keymaps
}

// Adapter returns the repl/lua adapter created during Boot, or nil before Boot
// or after Shutdown.
func (s *Service) Adapter() *repllua.Adapter {
	if s == nil {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.adapter
}

// Scope returns the repl/lua hook scope created during Boot, or nil before Boot
// or after Shutdown.
func (s *Service) Scope() *repllua.Scope {
	if s == nil {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.scope
}

// Env returns the shared Lua environment resolved during Boot, or nil before
// Boot or after Shutdown.
func (s *Service) Env() *hexlua.Environment {
	if s == nil {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.env
}

// Catalog returns the optional model catalog metadata source resolved during
// Boot, or nil when the app has no model catalog.
func (s *Service) Catalog() repl.Catalog {
	if s == nil {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.catalog
}

// AppName returns the application name resolved during Boot.
func (s *Service) AppName() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.appName
}

// EnvLabel returns the environment label resolved during Boot.
func (s *Service) EnvLabel() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.envLabel
}

// Mode returns the default REPL language resolved during Boot.
func (s *Service) Mode() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.mode
}

// Banner returns the startup banner resolved during Boot.
func (s *Service) Banner() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.runtime.banner
}

// Booted reports whether the service currently holds a live runtime adapter and
// hook scope.
func (s *Service) Booted() bool {
	if s == nil {
		return false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.booted
}

// setRuntime installs the resolved Boot runtime.
func (s *Service) setRuntime(state runtimeState) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.runtime = state
	s.booted = true
}

// Close releases the hook scope (unregistering its commands, HUD segments,
// keymaps, hooks, and require("repl") preload) and closes the Lua adapter's
// sessions without closing the shared Lua environment. It is idempotent.
func (s *Service) Close() error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	state := s.runtime
	s.runtime = runtimeState{}
	s.booted = false
	s.mu.Unlock()

	var errs []error

	if state.scope != nil {
		if err := state.scope.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if state.adapter != nil {
		if err := state.adapter.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// ComponentOptions builds the repl.Options wired from the service's resolved
// runtime and shared registries. modeOverride, when non-empty and valid,
// becomes the default mode. It returns an error before Boot or after Shutdown.
func (s *Service) ComponentOptions(modeOverride string) (repl.Options, error) {
	if s == nil {
		return repl.Options{}, errors.New("repl/provider: nil REPL service")
	}

	s.mu.RLock()
	state := s.runtime
	booted := s.booted
	s.mu.RUnlock()

	if !booted || state.adapter == nil || state.scope == nil {
		return repl.Options{}, errors.New("repl/provider: REPL service is not booted")
	}

	mode := state.mode
	if parsed, ok := parseMode(modeOverride); ok {
		mode = parsed
	}

	opts := repl.Options{
		AppName:         state.appName,
		Env:             state.envLabel,
		Banner:          state.banner,
		Evaluator:       state.adapter,
		Completer:       state.adapter.Completer(),
		Modes:           reorderModes(state.adapter.Modes(), mode),
		Catalog:         state.catalog,
		Browser:         s.browser,
		CommandRegistry: s.commands,
		HUD:             s.hud,
		Hooks:           s.hooks,
		Keymaps:         s.keymaps,
	}

	return opts, nil
}

// reorderModes moves the selected default mode to the front while preserving
// the order of the remaining modes.
func reorderModes(modes []repl.Mode, defaultMode string) []repl.Mode {
	out := append([]repl.Mode(nil), modes...)

	for i, mode := range out {
		if mode.Name != defaultMode {
			continue
		}

		copy(out[1:i+1], out[:i])
		out[0] = mode

		break
	}

	return out
}
