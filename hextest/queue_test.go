package hextest_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/queue"
)

func TestNewRecordingQueue_capturesPublishesWithIDsAndOptions(t *testing.T) {
	q := hextest.NewRecordingQueue(t)
	ctx := t.Context()

	body := []byte("receipt")
	metadata := map[string]string{"trace": "abc"}
	firstID, err := q.Publish(ctx, "jobs", body, queue.PublishOptions{
		Delay:    5 * time.Second,
		DedupKey: "receipt-1",
		Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("Publish first: %v", err)
	}

	body[0] = 'X'
	metadata["trace"] = "mutated"

	secondID, err := q.Publish(ctx, "events", nil)
	if err != nil {
		t.Fatalf("Publish second: %v", err)
	}

	if firstID != "m1" || secondID != "m2" {
		t.Errorf("published IDs = %q, %q; want m1, m2", firstID, secondID)
	}

	messages := q.Messages()
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}

	first := messages[0]
	if first.ID != "m1" || first.Topic != "jobs" || string(first.Body) != "receipt" {
		t.Errorf("first message = ID %q topic %q body %q, want m1/jobs/receipt",
			first.ID, first.Topic, first.Body)
	}

	if first.Options.Delay != 5*time.Second || first.Options.DedupKey != "receipt-1" {
		t.Errorf("first options = %+v, want delay 5s and dedup receipt-1", first.Options)
	}

	if got := first.Options.Metadata["trace"]; got != "abc" {
		t.Errorf("first metadata trace = %q, want abc", got)
	}

	second := messages[1]
	if second.ID != "m2" || second.Topic != "events" || second.Body != nil {
		t.Errorf("second message = ID %q topic %q body %v, want m2/events/nil",
			second.ID, second.Topic, second.Body)
	}

	// Returned messages are copies, so caller mutation cannot corrupt records.
	messages[0].Body[0] = 'Y'
	messages[0].Options.Metadata["trace"] = "mutated-again"

	again := q.MessagesFor("jobs")
	if len(again) != 1 {
		t.Fatalf("jobs messages = %d, want 1", len(again))
	}

	if string(again[0].Body) != "receipt" || again[0].Options.Metadata["trace"] != "abc" {
		t.Errorf("stored message changed after caller mutation: %+v", again[0])
	}

	q.AssertPublished("jobs")
	q.AssertPublishedCount("events", 1)
}

func TestNewRecordingQueue_subscribeAndClose(t *testing.T) {
	q := hextest.NewRecordingQueue(t)
	ctx := t.Context()

	if _, err := q.Subscribe(ctx, "jobs", nil); err == nil {
		t.Fatal("Subscribe with nil handler returned nil error")
	}

	sub, err := q.Subscribe(ctx, "jobs", func(context.Context, *queue.Message) error { return nil })
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	if got := sub.Topic(); got != "jobs" {
		t.Errorf("subscription topic = %q, want jobs", got)
	}

	if err := sub.Close(ctx); err != nil {
		t.Errorf("subscription Close: %v", err)
	}

	if err := q.Close(ctx); err != nil {
		t.Errorf("Close: %v", err)
	}

	if err := q.Close(ctx); err != nil {
		t.Errorf("second Close: %v", err)
	}

	if _, err := q.Publish(ctx, "jobs", []byte("x")); !errors.Is(err, queue.ErrClosed) {
		t.Errorf("Publish after Close error = %v, want ErrClosed", err)
	}

	if _, err := q.Subscribe(ctx, "jobs", func(context.Context, *queue.Message) error { return nil }); !errors.Is(err, queue.ErrClosed) {
		t.Errorf("Subscribe after Close error = %v, want ErrClosed", err)
	}
}

func TestNewRecordingQueue_closesOnCleanup(t *testing.T) {
	var q *hextest.RecordingQueue

	t.Run("inner", func(t *testing.T) {
		q = hextest.NewRecordingQueue(t)
	})

	if _, err := q.Publish(context.Background(), "jobs", []byte("x")); !errors.Is(err, queue.ErrClosed) {
		t.Errorf("Publish after cleanup error = %v, want ErrClosed", err)
	}
}

func TestRecordingQueue_assertionsReportFailures(t *testing.T) {
	c := &captureTB{TB: t}
	q := hextest.NewRecordingQueue(c)
	ctx := t.Context()

	if _, err := q.Publish(ctx, "jobs", []byte("x")); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	q.AssertPublished("jobs")
	q.AssertPublishedCount("jobs", 1)

	if got := c.errorText(); got != "" {
		t.Fatalf("successful assertions reported errors: %s", got)
	}

	q.AssertPublished("missing")
	q.AssertPublishedCount("jobs", 2)

	got := c.errorText()
	for _, want := range []string{
		`no message published to topic "missing"`,
		"published topics: jobs",
		`topic "jobs" has 1 published message(s), want 2`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("errors missing %q:\n%s", want, got)
		}
	}

	c.cleanup()
}

func TestRecordingQueue_nilReceiverIsSafe(t *testing.T) {
	var q *hextest.RecordingQueue
	ctx := context.Background()

	if _, err := q.Publish(ctx, "jobs", []byte("x")); err == nil {
		t.Error("nil queue Publish returned nil error")
	}

	if _, err := q.Subscribe(ctx, "jobs", func(context.Context, *queue.Message) error { return nil }); err == nil {
		t.Error("nil queue Subscribe returned nil error")
	}

	if err := q.Close(ctx); err != nil {
		t.Errorf("nil queue Close = %v, want nil", err)
	}

	if got := q.Messages(); got != nil {
		t.Errorf("nil queue Messages = %#v, want nil", got)
	}

	if got := q.MessagesFor("jobs"); got != nil {
		t.Errorf("nil queue MessagesFor = %#v, want nil", got)
	}

	q.AssertPublished("jobs")
	q.AssertPublishedCount("jobs", 0)
}

func TestNewRecordingQueue_isSafeForConcurrentPublish(t *testing.T) {
	q := hextest.NewRecordingQueue(t)
	ctx := t.Context()

	const publishes = 50

	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		ids = make(map[string]struct{}, publishes)
	)

	for i := range publishes {
		wg.Add(1)

		go func() {
			defer wg.Done()

			id, err := q.Publish(ctx, "jobs", []byte(fmt.Sprintf("%d", i)))
			if err != nil {
				t.Errorf("Publish: %v", err)

				return
			}

			mu.Lock()
			ids[id] = struct{}{}
			mu.Unlock()
		}()
	}

	wg.Wait()

	if len(ids) != publishes {
		t.Errorf("unique IDs = %d, want %d", len(ids), publishes)
	}

	messages := q.Messages()
	if len(messages) != publishes {
		t.Errorf("messages = %d, want %d", len(messages), publishes)
	}

	q.AssertPublishedCount("jobs", publishes)
}
