package repl

import (
	"errors"
	"sort"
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
	// Error carries structured canonical error metadata for the event, when
	// available.
	Error *ErrorView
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

// HookEventCount is a read-only snapshot of one lifecycle or custom hook event
// and its current subscriber count.
type HookEventCount struct {
	// Event is the normalized hook event name.
	Event string
	// Subscribers is the number of registered callbacks for Event.
	Subscribers int
}

// lifecycleEvents lists the built-in REPL hook events in canonical display
// order.
var lifecycleEvents = []string{
	EventStart,
	EventSubmit,
	EventModeChange,
	EventReset,
	EventShutdown,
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

// EventCounts returns a deterministic, read-only snapshot of hook subscriber
// counts. Built-in lifecycle events are always included in canonical order,
// followed by custom events in lexical order. It is safe for concurrent
// registration, unsubscribe, emission, and inspection.
func (r *HookRegistry) EventCounts() []HookEventCount {
	counts := map[string]int{}

	if r != nil {
		r.mu.RLock()
		for event, entries := range r.hooks {
			counts[event] = len(entries)
		}
		r.mu.RUnlock()
	}

	return orderedHookEventCounts(counts)
}

// normalizedHookEventCounts folds a snapshot back into deterministic order so
// command handlers stay pure even for manually constructed contexts.
func normalizedHookEventCounts(snapshot []HookEventCount) []HookEventCount {
	counts := make(map[string]int, len(snapshot))

	for _, item := range snapshot {
		if item.Event == "" {
			continue
		}

		counts[item.Event] = item.Subscribers
	}

	return orderedHookEventCounts(counts)
}

// orderedHookEventCounts builds the canonical lifecycle plus sorted custom
// event snapshot.
func orderedHookEventCounts(counts map[string]int) []HookEventCount {
	out := make([]HookEventCount, 0, len(lifecycleEvents)+len(counts))
	seen := make(map[string]bool, len(lifecycleEvents))

	for _, event := range lifecycleEvents {
		out = append(out, HookEventCount{Event: event, Subscribers: counts[event]})
		seen[event] = true
	}

	custom := make([]string, 0, len(counts))
	for event := range counts {
		if seen[event] {
			continue
		}

		custom = append(custom, event)
	}

	sort.Strings(custom)

	for _, event := range custom {
		out = append(out, HookEventCount{Event: event, Subscribers: counts[event]})
	}

	return out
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

		if err := invokeHook(entry.hook, ev, event); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}

// invokeHook runs one hook with a last-resort recover so a panicking hook
// becomes a canonical internal error instead of crashing the UI.
func invokeHook(hook HookFunc, ev HookEvent, event string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = panicError("repl: "+event+" hook", recovered)
		}
	}()

	return hook(ev)
}
