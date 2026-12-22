package hextest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/queue"
)

// PublishedMessage is one Publish call captured by a RecordingQueue. Body and
// Options are copies, so mutating the caller's slices or maps after Publish
// does not change the recorded message.
type PublishedMessage struct {
	ID      string
	Topic   string
	Body    []byte
	Options queue.PublishOptions
}

// RecordingQueue is an in-memory queue.Queue test double that records Publish
// calls and returns deterministic sequential IDs ("m1", "m2", ...). It accepts
// subscriptions for wiring compatibility but does not deliver messages; use
// hex/queue/memory when a test needs delivery, retries, or consumers.
//
// Publish, Subscribe, Close, and the read/assertion methods are safe for
// concurrent use. Close runs in t.Cleanup.
type RecordingQueue struct {
	t testing.TB

	mu        sync.Mutex
	messages  []PublishedMessage
	sequence  uint64
	closeDone bool
}

type recordingSubscription struct {
	topic string
}

func (s *recordingSubscription) Close(context.Context) error { return nil }

func (s *recordingSubscription) Topic() string { return s.topic }

// NewRecordingQueue returns an empty RecordingQueue. Close is scheduled in
// t.Cleanup and is idempotent, so tests may close the queue earlier.
func NewRecordingQueue(t testing.TB) *RecordingQueue {
	if t != nil {
		t.Helper()
	}

	q := &RecordingQueue{t: t}

	if t != nil {
		t.Cleanup(func() {
			_ = q.Close(context.Background())
		})
	}

	return q
}

// Publish records the message without delivering it. Only the first
// PublishOptions value is captured, matching the memory backend's behaviour.
// Bodies and metadata are copied defensively.
func (q *RecordingQueue) Publish(_ context.Context, topic string, body []byte, opts ...queue.PublishOptions) (string, error) {
	if q == nil {
		return "", errors.New("hextest: queue: nil RecordingQueue")
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closeDone {
		return "", queue.ErrClosed
	}

	var options queue.PublishOptions
	if len(opts) > 0 {
		options = clonePublishOptions(opts[0])
	}

	q.sequence++

	id := fmt.Sprintf("m%d", q.sequence)
	q.messages = append(q.messages, PublishedMessage{
		ID:      id,
		Topic:   topic,
		Body:    bytes.Clone(body),
		Options: options,
	})

	return id, nil
}

// Subscribe registers a handler for interface compatibility; the recording
// queue never invokes it. It still rejects nil handlers and calls after Close
// the way real backends do.
func (q *RecordingQueue) Subscribe(_ context.Context, topic string, handler queue.Handler) (queue.Subscription, error) {
	if q == nil {
		return nil, errors.New("hextest: queue: nil RecordingQueue")
	}

	if handler == nil {
		return nil, errors.New("hextest: queue: nil handler")
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closeDone {
		return nil, queue.ErrClosed
	}

	return &recordingSubscription{topic: topic}, nil
}

// Close marks the queue closed. It is idempotent; subsequent Publish and
// Subscribe calls return queue.ErrClosed.
func (q *RecordingQueue) Close(context.Context) error {
	if q == nil {
		return nil
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	q.closeDone = true

	return nil
}

// Messages returns every captured message in publish order. Bodies and option
// metadata are copied defensively.
func (q *RecordingQueue) Messages() []PublishedMessage {
	if q == nil {
		return nil
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	return clonePublishedMessages(q.messages)
}

// MessagesFor returns the captured messages published to topic, in publish
// order. Bodies and option metadata are copied defensively.
func (q *RecordingQueue) MessagesFor(topic string) []PublishedMessage {
	if q == nil {
		return nil
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	var out []PublishedMessage

	for _, message := range q.messages {
		if message.Topic == topic {
			out = append(out, clonePublishedMessage(message))
		}
	}

	return out
}

// AssertPublished fails the test unless at least one message was published to
// topic, and returns that topic's messages in publish order.
func (q *RecordingQueue) AssertPublished(topic string) []PublishedMessage {
	if q != nil && q.t != nil {
		q.t.Helper()
	}

	messages := q.MessagesFor(topic)
	if len(messages) == 0 {
		q.failf("no message published to topic %q; published topics: %s", topic, q.publishedTopics())
	}

	return messages
}

// AssertPublishedCount fails the test unless exactly want messages were
// published to topic, and returns that topic's messages in publish order.
func (q *RecordingQueue) AssertPublishedCount(topic string, want int) []PublishedMessage {
	if q != nil && q.t != nil {
		q.t.Helper()
	}

	messages := q.MessagesFor(topic)
	if len(messages) != want {
		q.failf("topic %q has %d published message(s), want %d", topic, len(messages), want)
	}

	return messages
}

func (q *RecordingQueue) publishedTopics() string {
	if q == nil {
		return "none"
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.messages) == 0 {
		return "none"
	}

	seen := make(map[string]struct{}, len(q.messages))
	topics := make([]string, 0, len(q.messages))

	for _, message := range q.messages {
		if _, ok := seen[message.Topic]; ok {
			continue
		}

		seen[message.Topic] = struct{}{}
		topics = append(topics, message.Topic)
	}

	return strings.Join(topics, ", ")
}

func (q *RecordingQueue) failf(format string, args ...any) {
	if q == nil || q.t == nil {
		return
	}

	q.t.Helper()
	q.t.Errorf("hextest: queue: "+format, args...)
}

func clonePublishOptions(options queue.PublishOptions) queue.PublishOptions {
	cloned := options
	cloned.Metadata = cloneMetadata(options.Metadata)

	return cloned
}

func cloneMetadata(metadata map[string]string) map[string]string {
	if len(metadata) == 0 {
		return nil
	}

	cloned := make(map[string]string, len(metadata))
	for key, value := range metadata {
		cloned[key] = value
	}

	return cloned
}

func clonePublishedMessages(messages []PublishedMessage) []PublishedMessage {
	if len(messages) == 0 {
		return nil
	}

	cloned := make([]PublishedMessage, len(messages))
	for i, message := range messages {
		cloned[i] = clonePublishedMessage(message)
	}

	return cloned
}

func clonePublishedMessage(message PublishedMessage) PublishedMessage {
	return PublishedMessage{
		ID:      message.ID,
		Topic:   message.Topic,
		Body:    bytes.Clone(message.Body),
		Options: clonePublishOptions(message.Options),
	}
}

// Compile-time proof of interface conformance.
var _ queue.Queue = (*RecordingQueue)(nil)
