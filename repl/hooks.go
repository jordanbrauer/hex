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

// hookEntry is one registered callback with a stable id so Subscribe can
// remove exactly that registration even when the same function was added
// more than once.
type hookEntry struct {
	id   uint64
	hook HookFunc
}

// HookRegistry stores lifecycle hooks by event name. It is safe for
// concurrent registration and emission by providers and future Lua adapters.
type HookRegistry struct {
	mu    sync.RWMutex
	next  uint64
	hooks map[string][]hookEntry
}

// NewHookRegistry creates an empty hook registry.
func NewHookRegistry() *HookRegistry {
	return &HookRegistry{hooks: map[string][]hookEntry{}}
}

// On registers a hook for the named lifecycle event. The event must be
// non-empty and hook must be non-nil.
func (r *HookRegistry) On(event string, hook HookFunc) error {
	_, err := r.Subscribe(event, hook)

	return err
}

// Subscribe registers a hook like On and returns a function that removes that
// exact registration. The returned unsubscribe function is idempotent. It is
// the lifecycle-cleanup seam used by adapters that scope hooks to a REPL
// session.
func (r *HookRegistry) Subscribe(event string, hook HookFunc) (func(), error) {
	event = strings.TrimSpace(event)
	if event == "" {
		return nil, errors.New("repl: hook event name cannot be empty")
	}

	if hook == nil {
		return nil, errors.New("repl: hook callback cannot be nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.hooks == nil {
		r.hooks = map[string][]hookEntry{}
	}

	r.next++
	id := r.next
	r.hooks[event] = append(r.hooks[event], hookEntry{id: id, hook: hook})

	var once sync.Once

	cancel := func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()

			entries := r.hooks[event]
			for i, entry := range entries {
				if entry.id != id {
					continue
				}

				r.hooks[event] = append(entries[:i], entries[i+1:]...)

				if len(r.hooks[event]) == 0 {
					delete(r.hooks, event)
				}

				return
			}
		})
	}

	return cancel, nil
}

// Emit invokes every hook registered for event in registration order and
// returns any errors they report.
func (r *HookRegistry) Emit(event string, ev HookEvent) []error {
	if r == nil {
		return nil
	}

	ev.Name = event

	r.mu.RLock()
	entries := append([]hookEntry(nil), r.hooks[event]...)
	r.mu.RUnlock()

	var errs []error

	for _, entry := range entries {
		if entry.hook == nil {
			continue
		}

		if err := entry.hook(ev); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}
