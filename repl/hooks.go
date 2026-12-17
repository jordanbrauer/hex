package repl

import (
	"errors"
	"strings"
	"sync"
)

const (
	// EventStart fires once when the component handles its first update.
	EventStart = "start"
	// EventSubmit fires after a line has been evaluated.
	EventSubmit = "submit"
	// EventModeChange fires when the active language/mode changes.
	EventModeChange = "mode.change"
	// EventReset fires after a colon :reset command clears session state.
	EventReset = "reset"
	// EventShutdown fires once when the component is quitting.
	EventShutdown = "shutdown"
)

// HookEvent is the payload passed to lifecycle hooks. Input and Err are set
// for submit hooks; Mode is set for every event.
type HookEvent struct {
	// Name is the lifecycle event name that fired.
	Name string
	// Input is the submitted line or multi-line buffer for submit events.
	Input string
	// Mode is the active mode name when the event fired.
	Mode string
	// Err carries a submission error, when the evaluator reported one.
	Err error
}

// HookFunc is a Go lifecycle hook callback. Returning an error surfaces the
// message in the REPL transcript without crashing the UI.
type HookFunc func(HookEvent) error

// HookRegistry stores lifecycle hooks by event name. It is safe for
// concurrent registration and emission by providers and future Lua adapters.
type HookRegistry struct {
	mu    sync.RWMutex
	hooks map[string][]HookFunc
}

// NewHookRegistry creates an empty hook registry.
func NewHookRegistry() *HookRegistry {
	return &HookRegistry{hooks: map[string][]HookFunc{}}
}

// On registers a hook for the named lifecycle event. The event must be
// non-empty and hook must be non-nil.
func (r *HookRegistry) On(event string, hook HookFunc) error {
	event = strings.TrimSpace(event)
	if event == "" {
		return errors.New("repl: hook event name cannot be empty")
	}

	if hook == nil {
		return errors.New("repl: hook callback cannot be nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.hooks == nil {
		r.hooks = map[string][]HookFunc{}
	}

	r.hooks[event] = append(r.hooks[event], hook)

	return nil
}

// Emit invokes every hook registered for event in registration order and
// returns any errors they report.
func (r *HookRegistry) Emit(event string, ev HookEvent) []error {
	if r == nil {
		return nil
	}

	ev.Name = event

	r.mu.RLock()
	hooks := append([]HookFunc(nil), r.hooks[event]...)
	r.mu.RUnlock()

	var errs []error

	for _, hook := range hooks {
		if hook == nil {
			continue
		}

		if err := hook(ev); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}
