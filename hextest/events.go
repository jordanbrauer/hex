package hextest

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/events"
)

// EventRecord is one event emission captured by an EventRecorder. Args holds
// the payload arguments in the order the emitter passed them.
type EventRecord struct {
	Name string
	Args []any
}

// EventRecorder records emissions of named events on a *events.Bus without
// replacing the bus or installing package-level state. Create one with
// NewEventRecorder; it subscribes through the normal Bus.On path and removes
// those subscriptions in t.Cleanup.
type EventRecorder struct {
	t testing.TB

	mu      sync.Mutex
	records []EventRecord
	unsubs  []func()
}

// NewEventRecorder subscribes to each distinct name on bus and records every
// emission of those names in emission order. Subscriptions are removed in
// t.Cleanup, so the bus returns to its previous size when the test ends.
//
// NewEventRecorder fails the test immediately when bus is nil. The recorder
// never replaces the bus: existing subscribers still run, and an emission is
// captured by copying its argument slice only (payload values are not deep
// copied).
func NewEventRecorder(t testing.TB, bus *events.Bus, names ...string) *EventRecorder {
	if t != nil {
		t.Helper()
	}

	rec := &EventRecorder{t: t}

	if bus == nil {
		if t != nil {
			t.Fatalf("hextest: events: Bus is nil")
		}

		return rec
	}

	seen := make(map[string]struct{}, len(names))

	for _, name := range names {
		if _, ok := seen[name]; ok {
			continue
		}

		seen[name] = struct{}{}

		eventName := name
		rec.unsubs = append(rec.unsubs, bus.On(eventName, func(args ...any) error {
			rec.record(EventRecord{Name: eventName, Args: slices.Clone(args)})

			return nil
		}))
	}

	if t != nil {
		t.Cleanup(func() {
			for i := len(rec.unsubs) - 1; i >= 0; i-- {
				rec.unsubs[i]()
			}
		})
	}

	return rec
}

func (r *EventRecorder) record(record EventRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.records = append(r.records, record)
}

// Records returns the captured emissions of name in emission order. The
// returned records and their argument slices are copies; mutating them does
// not affect the recorder.
func (r *EventRecorder) Records(name string) []EventRecord {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var out []EventRecord

	for _, record := range r.records {
		if record.Name == name {
			out = append(out, cloneEventRecord(record))
		}
	}

	return out
}

// All returns every captured emission across every watched event, in global
// emission order. The returned records and their argument slices are copies.
func (r *EventRecorder) All() []EventRecord {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]EventRecord, len(r.records))
	for i, record := range r.records {
		out[i] = cloneEventRecord(record)
	}

	return out
}

// Count returns how many times name was emitted while watched.
func (r *EventRecorder) Count(name string) int {
	if r == nil {
		return 0
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	count := 0

	for _, record := range r.records {
		if record.Name == name {
			count++
		}
	}

	return count
}

// AssertEmitted fails the test unless name was emitted at least once, and
// returns the captured emissions in order.
func (r *EventRecorder) AssertEmitted(name string) []EventRecord {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	records := r.Records(name)
	if len(records) == 0 {
		r.failf("event %q was not emitted; emitted events: %s", name, r.emittedNames())
	}

	return records
}

// AssertNotEmitted fails the test when name was emitted at least once.
func (r *EventRecorder) AssertNotEmitted(name string) {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	if got := r.Count(name); got > 0 {
		r.failf("event %q emitted %d time(s), want 0", name, got)
	}
}

// AssertEmittedCount fails the test unless name was emitted exactly want
// times, and returns the captured emissions in order.
func (r *EventRecorder) AssertEmittedCount(name string, want int) []EventRecord {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	records := r.Records(name)
	if len(records) != want {
		r.failf("event %q emitted %d time(s), want %d", name, len(records), want)
	}

	return records
}

func (r *EventRecorder) emittedNames() string {
	if r == nil {
		return "none"
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.records) == 0 {
		return "none"
	}

	seen := make(map[string]struct{}, len(r.records))
	names := make([]string, 0, len(r.records))

	for _, record := range r.records {
		if _, ok := seen[record.Name]; ok {
			continue
		}

		seen[record.Name] = struct{}{}
		names = append(names, record.Name)
	}

	return strings.Join(names, ", ")
}

func (r *EventRecorder) failf(format string, args ...any) {
	if r == nil || r.t == nil {
		return
	}

	r.t.Helper()
	r.t.Errorf("hextest: events: "+format, args...)
}

func cloneEventRecord(record EventRecord) EventRecord {
	return EventRecord{Name: record.Name, Args: slices.Clone(record.Args)}
}
