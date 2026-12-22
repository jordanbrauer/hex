package hextest_test

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/events"
	"github.com/jordanbrauer/hex/hextest"
)

func TestNewEventRecorder_recordsNamedEventsWithPayloadArgs(t *testing.T) {
	bus := events.New()
	rid := 0
	bus.On("order.paid", func(...any) error {
		rid++

		return nil
	})

	rec := hextest.NewEventRecorder(t, bus, "order.paid", "order.refunded")

	if err := bus.Emit("order.paid", "ord-1", 42); err != nil {
		t.Fatalf("Emit order.paid: %v", err)
	}

	if err := bus.Emit("order.refunded", "ord-1"); err != nil {
		t.Fatalf("Emit order.refunded: %v", err)
	}

	if err := bus.Emit("order.paid", "ord-2", 7); err != nil {
		t.Fatalf("Emit order.paid again: %v", err)
	}

	if rid != 2 {
		t.Errorf("existing subscriber calls = %d, want 2", rid)
	}

	paid := rec.Records("order.paid")
	if len(paid) != 2 {
		t.Fatalf("order.paid records = %d, want 2", len(paid))
	}

	if paid[0].Name != "order.paid" {
		t.Errorf("first record name = %q, want order.paid", paid[0].Name)
	}

	if want := []any{"ord-1", 42}; !reflect.DeepEqual(paid[0].Args, want) {
		t.Errorf("first order.paid args = %#v, want %#v", paid[0].Args, want)
	}

	if want := []any{"ord-2", 7}; !reflect.DeepEqual(paid[1].Args, want) {
		t.Errorf("second order.paid args = %#v, want %#v", paid[1].Args, want)
	}

	all := rec.All()
	if len(all) != 3 {
		t.Fatalf("all records = %d, want 3", len(all))
	}

	wantNames := []string{"order.paid", "order.refunded", "order.paid"}
	for i, want := range wantNames {
		if all[i].Name != want {
			t.Errorf("record %d name = %q, want %q", i, all[i].Name, want)
		}
	}

	if got := rec.Count("order.paid"); got != 2 {
		t.Errorf("order.paid count = %d, want 2", got)
	}

	// Returned arg slices are copies, so a caller cannot corrupt the log.
	all[0].Args[0] = "mutated"

	if got := rec.Records("order.paid")[0].Args[0]; got != "ord-1" {
		t.Errorf("recorded arg changed after caller mutation: %v", got)
	}
}

func TestNewEventRecorder_deduplicatesNamesAndUnsubscribesOnCleanup(t *testing.T) {
	bus := events.New()

	t.Run("inner", func(t *testing.T) {
		rec := hextest.NewEventRecorder(t, bus, "a", "a", "b", "b")
		if got := bus.Size(); got != 2 {
			t.Errorf("bus size with recorder = %d, want 2", got)
		}

		if err := bus.Emit("a", 1); err != nil {
			t.Fatalf("Emit a: %v", err)
		}

		if got := rec.Count("a"); got != 1 {
			t.Errorf("event a count = %d, want 1", got)
		}
	})

	if got := bus.Size(); got != 0 {
		t.Errorf("bus size after cleanup = %d, want 0", got)
	}
}

func TestNewEventRecorder_assertionsReportFailures(t *testing.T) {
	c := &captureTB{TB: t}
	bus := events.New()
	rec := hextest.NewEventRecorder(c, bus, "order.paid", "order.refunded")

	if err := bus.Emit("order.paid", "ord-1"); err != nil {
		t.Fatalf("Emit: %v", err)
	}

	rec.AssertEmitted("order.paid")
	rec.AssertEmittedCount("order.paid", 1)
	rec.AssertNotEmitted("order.refunded")

	if got := c.errorText(); got != "" {
		t.Fatalf("successful assertions reported errors: %s", got)
	}

	rec.AssertEmitted("missing")
	rec.AssertEmittedCount("order.paid", 2)
	rec.AssertNotEmitted("order.paid")

	got := c.errorText()
	for _, want := range []string{
		`event "missing" was not emitted`,
		"emitted events: order.paid",
		`event "order.paid" emitted 1 time(s), want 2`,
		`event "order.paid" emitted 1 time(s), want 0`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("errors missing %q:\n%s", want, got)
		}
	}

	c.cleanup()
}

func TestNewEventRecorder_rejectsNilBusAndIsNilSafe(t *testing.T) {
	c := &captureTB{TB: t}
	rec := hextest.NewEventRecorder(c, nil, "order.paid")

	if got := c.fatalText(); !strings.Contains(got, "Bus is nil") {
		t.Errorf("nil bus fatal = %q, want Bus is nil", got)
	}

	if got := rec.Records("order.paid"); got != nil {
		t.Errorf("nil bus recorder records = %#v, want nil", got)
	}

	var nilRec *hextest.EventRecorder
	if got := nilRec.Records("order.paid"); got != nil {
		t.Errorf("nil recorder records = %#v, want nil", got)
	}

	if got := nilRec.Count("order.paid"); got != 0 {
		t.Errorf("nil recorder count = %d, want 0", got)
	}

	nilRec.AssertEmitted("order.paid")
	nilRec.AssertNotEmitted("order.paid")
}

func TestNewEventRecorder_isSafeForConcurrentEmits(t *testing.T) {
	bus := events.New()
	rec := hextest.NewEventRecorder(t, bus, "tick")

	const emits = 50

	var wg sync.WaitGroup

	for i := range emits {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if err := bus.Emit("tick", i); err != nil {
				t.Errorf("Emit: %v", err)
			}
		}()
	}

	wg.Wait()

	rec.AssertEmittedCount("tick", emits)
}
