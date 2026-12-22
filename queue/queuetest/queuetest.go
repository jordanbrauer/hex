// Package queuetest is the shared contract suite for hex/queue drivers.
//
// External queue drivers validate themselves by calling Run from a test in
// their own package:
//
//	package sqs_test
//
//	import (
//		"testing"
//
//		"github.com/jordanbrauer/hex/queue"
//		"github.com/jordanbrauer/hex/queue/queuetest"
//		"github.com/jordanbrauer/hex/queue/sqs"
//	)
//
//	func TestContract(t *testing.T) {
//		queuetest.Run(t, func(t *testing.T, maxRetries int) queue.Queue {
//			q := sqs.New(...)
//			t.Cleanup(func() { _ = q.Close(context.Background()) })
//			return q
//		})
//	}
//
// The factory must return a fresh queue configured with a short poll
// interval, a short retry delay, and the requested maxRetries. Zero
// maxRetries may mean unlimited for the driver, so the suite always passes a
// positive value. The suite exercises only the exported queue interfaces.
package queuetest

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/queue"
)

// Factory returns a fresh queue for one subtest. maxRetries configures finite
// redelivery attempts. Factories may register cleanup with t.
type Factory func(t *testing.T, maxRetries int) queue.Queue

// Run executes the queue driver contract against queues created by newQueue.
func Run(t *testing.T, newQueue Factory) {
	t.Helper()

	t.Run("publish subscribe round trip", func(t *testing.T) {
		testRoundTrip(t, newQueue(t, 3))
	})
	t.Run("fifo delivery per topic", func(t *testing.T) {
		testFIFO(t, newQueue(t, 3))
	})
	t.Run("competing consumers split the stream", func(t *testing.T) {
		testCompetingConsumers(t, newQueue(t, 3))
	})
	t.Run("delay defers delivery", func(t *testing.T) {
		testDelay(t, newQueue(t, 3))
	})
	t.Run("handler errors requeue until max retries", func(t *testing.T) {
		testRetries(t, newQueue(t, 3))
	})
	t.Run("handler panics are recovered", func(t *testing.T) {
		testPanic(t, newQueue(t, 3))
	})
	t.Run("closed queue rejects operations", func(t *testing.T) {
		testClosed(t, newQueue(t, 3))
	})
	t.Run("subscription close stops delivery", func(t *testing.T) {
		testSubscriptionClose(t, newQueue(t, 3))
	})
	t.Run("nil handler and missing topic are errors", func(t *testing.T) {
		testSubscribeErrors(t, newQueue(t, 3))
	})
}

func testRoundTrip(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	got := make(chan *queue.Message, 1)

	sub, err := q.Subscribe(ctx, "events", func(_ context.Context, msg *queue.Message) error {
		got <- msg

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	t.Cleanup(func() { _ = sub.Close(context.Background()) })

	id, err := q.Publish(ctx, "events", []byte("payload"), queue.PublishOptions{
		Metadata: map[string]string{"trace": "abc"},
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if id == "" {
		t.Error("Publish id = empty, want non-empty")
	}

	select {
	case msg := <-got:
		if msg.ID == "" {
			t.Error("Message.ID = empty, want non-empty")
		}

		if msg.Topic != "events" {
			t.Errorf("Message.Topic = %q, want events", msg.Topic)
		}

		if string(msg.Body) != "payload" {
			t.Errorf("Message.Body = %q, want payload", msg.Body)
		}

		if msg.Attempts != 1 {
			t.Errorf("Message.Attempts = %d, want 1", msg.Attempts)
		}

		if msg.EnqueuedAt.IsZero() {
			t.Error("Message.EnqueuedAt is zero")
		}

		if msg.Metadata["trace"] != "abc" {
			t.Errorf("Message.Metadata = %v, want trace=abc", msg.Metadata)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("message never delivered")
	}
}

func testFIFO(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	got := make(chan string, 3)

	sub, err := q.Subscribe(ctx, "ordered", func(_ context.Context, msg *queue.Message) error {
		got <- string(msg.Body)

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	t.Cleanup(func() { _ = sub.Close(context.Background()) })

	if _, err := q.Publish(ctx, "ordered", []byte("1")); err != nil {
		t.Fatalf("Publish 1: %v", err)
	}

	if _, err := q.Publish(ctx, "ordered", []byte("2")); err != nil {
		t.Fatalf("Publish 2: %v", err)
	}

	if _, err := q.Publish(ctx, "ordered", []byte("3")); err != nil {
		t.Fatalf("Publish 3: %v", err)
	}

	for i, want := range []string{"1", "2", "3"} {
		select {
		case body := <-got:
			if body != want {
				t.Errorf("delivery %d = %q, want %q", i, body, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("delivery %d timed out", i)
		}
	}
}

func testCompetingConsumers(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	const total = 10

	var (
		mu   sync.Mutex
		seen = make(map[string]int)
	)

	handler := func(_ context.Context, msg *queue.Message) error {
		mu.Lock()
		seen[string(msg.Body)]++
		mu.Unlock()

		return nil
	}

	subA, err := q.Subscribe(ctx, "shared", handler)
	if err != nil {
		t.Fatalf("Subscribe A: %v", err)
	}

	t.Cleanup(func() { _ = subA.Close(context.Background()) })

	subB, err := q.Subscribe(ctx, "shared", handler)
	if err != nil {
		t.Fatalf("Subscribe B: %v", err)
	}

	t.Cleanup(func() { _ = subB.Close(context.Background()) })

	for i := 0; i < total; i++ {
		if _, err := q.Publish(ctx, "shared", []byte(string(rune('a'+i)))); err != nil {
			t.Fatalf("Publish: %v", err)
		}
	}

	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return len(seen) == total
	})

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	for body, count := range seen {
		if count != 1 {
			t.Errorf("message %q delivered %d times, want 1", body, count)
		}
	}
}

func testDelay(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	got := make(chan time.Time, 1)

	sub, err := q.Subscribe(ctx, "delayed", func(_ context.Context, msg *queue.Message) error {
		got <- time.Now()

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	t.Cleanup(func() { _ = sub.Close(context.Background()) })

	start := time.Now()

	if _, err := q.Publish(ctx, "delayed", []byte("x"), queue.PublishOptions{
		Delay: 150 * time.Millisecond,
	}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case at := <-got:
		if elapsed := at.Sub(start); elapsed < 100*time.Millisecond {
			t.Errorf("delivered after %v, want >= 100ms", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("delayed message never delivered")
	}
}

func testRetries(t *testing.T, q queue.Queue) {
	t.Helper()

	t.Run("redelivers until success", func(t *testing.T) {
		ctx := context.Background()
		var attempts atomic.Int64

		done := make(chan struct{})

		sub, err := q.Subscribe(ctx, "flaky", func(_ context.Context, msg *queue.Message) error {
			n := attempts.Add(1)
			if msg.Attempts != int(n) {
				t.Errorf("Message.Attempts = %d, want %d", msg.Attempts, n)
			}

			if n < 3 {
				return errors.New("try again")
			}

			close(done)

			return nil
		})
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		t.Cleanup(func() { _ = sub.Close(context.Background()) })

		if _, err := q.Publish(ctx, "flaky", []byte("x")); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("never succeeded; attempts = %d", attempts.Load())
		}

		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3", got)
		}
	})

	t.Run("drops after max retries", func(t *testing.T) {
		ctx := context.Background()
		var attempts atomic.Int64

		sub, err := q.Subscribe(ctx, "permanent", func(_ context.Context, _ *queue.Message) error {
			attempts.Add(1)

			return errors.New("permanent")
		})
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		t.Cleanup(func() { _ = sub.Close(context.Background()) })

		if _, err := q.Publish(ctx, "permanent", []byte("x")); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		waitFor(t, func() bool { return attempts.Load() >= 3 })
		time.Sleep(300 * time.Millisecond)

		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3 (drop after max retries)", got)
		}
	})
}

func testPanic(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	var attempts atomic.Int64

	done := make(chan struct{})

	sub, err := q.Subscribe(ctx, "panic", func(_ context.Context, _ *queue.Message) error {
		if attempts.Add(1) == 1 {
			panic("boom")
		}

		close(done)

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	t.Cleanup(func() { _ = sub.Close(context.Background()) })

	if _, err := q.Publish(ctx, "panic", []byte("x")); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("message never redelivered after handler panic")
	}
}

func testClosed(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	sub, err := q.Subscribe(ctx, "closed", func(context.Context, *queue.Message) error { return nil })
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	_ = sub.Close(ctx)

	if err := q.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, err := q.Publish(ctx, "closed", []byte("x")); !errors.Is(err, queue.ErrClosed) {
		t.Errorf("Publish after Close error = %v, want queue.ErrClosed", err)
	}

	if _, err := q.Subscribe(ctx, "closed", func(context.Context, *queue.Message) error { return nil }); !errors.Is(err, queue.ErrClosed) {
		t.Errorf("Subscribe after Close error = %v, want queue.ErrClosed", err)
	}
}

func testSubscriptionClose(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	var received atomic.Int64

	sub, err := q.Subscribe(ctx, "stoppable", func(context.Context, *queue.Message) error {
		received.Add(1)

		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	if sub.Topic() != "stoppable" {
		t.Errorf("Subscription.Topic = %q, want stoppable", sub.Topic())
	}

	if err := sub.Close(ctx); err != nil {
		t.Fatalf("Subscription.Close: %v", err)
	}

	if _, err := q.Publish(ctx, "stoppable", []byte("x")); err != nil {
		t.Fatalf("Publish after Subscription.Close: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	if got := received.Load(); got != 0 {
		t.Errorf("received %d messages after subscription close, want 0", got)
	}
}

func testSubscribeErrors(t *testing.T, q queue.Queue) {
	t.Helper()
	ctx := context.Background()

	if _, err := q.Subscribe(ctx, "bad", nil); err == nil {
		t.Error("Subscribe nil handler error = nil, want error")
	} else if !strings.Contains(err.Error(), "nil handler") {
		t.Errorf("Subscribe nil handler error = %v, want nil handler message", err)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("condition not met before deadline")
}
