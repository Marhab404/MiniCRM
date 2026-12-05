package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
)

type publishedCall struct {
	topic   string
	key     string
	value   string
	headers map[string]string
}

type fakeStore struct {
	mu        sync.Mutex
	msgs      map[string]outbox.Message
	published []string
	retried   map[string]time.Time
	failed    []string
	released  []string
}

func newFakeStore(items ...outbox.Message) *fakeStore {
	m := make(map[string]outbox.Message, len(items))
	for _, it := range items {
		m[it.ID] = it
	}
	return &fakeStore{
		msgs:    m,
		retried: make(map[string]time.Time),
	}
}

func (f *fakeStore) ClaimPending(_ context.Context, limit int, now, leaseUntil time.Time) ([]outbox.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]outbox.Message, 0, limit)
	for id, msg := range f.msgs {
		if len(out) >= limit {
			break
		}
		if !msg.NextAttemptAt.After(now) {
			msg.NextAttemptAt = leaseUntil
			f.msgs[id] = msg
			out = append(out, msg)
		}
	}
	return out, nil
}

func (f *fakeStore) MarkPublished(_ context.Context, id string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.msgs, id)
	f.published = append(f.published, id)
	return nil
}

func (f *fakeStore) MarkRetry(_ context.Context, id string, attempts int, nextAttemptAt time.Time, _ string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	msg := f.msgs[id]
	msg.Attempts = attempts
	msg.NextAttemptAt = nextAttemptAt
	f.msgs[id] = msg
	f.retried[id] = nextAttemptAt
	return nil
}

func (f *fakeStore) MarkFailed(_ context.Context, id string, attempts int, _ string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	msg := f.msgs[id]
	msg.Attempts = attempts
	delete(f.msgs, id)
	f.failed = append(f.failed, id)
	return nil
}

func (f *fakeStore) ReleaseLease(_ context.Context, id string, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if msg, ok := f.msgs[id]; ok {
		msg.NextAttemptAt = now
		f.msgs[id] = msg
		f.released = append(f.released, id)
	}
	return nil
}

type fakePublisher struct {
	mu        sync.Mutex
	calls     []publishedCall
	failTimes int
	err       error
}

func (p *fakePublisher) Publish(_ context.Context, topic string, key, value []byte, headers []outbox.RecordHeader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	hdrs := make(map[string]string, len(headers))
	for _, h := range headers {
		hdrs[h.Key] = string(h.Value)
	}
	p.calls = append(p.calls, publishedCall{
		topic:   topic,
		key:     string(key),
		value:   string(value),
		headers: hdrs,
	})
	if p.failTimes > 0 {
		p.failTimes--
		return p.err
	}
	return nil
}

func TestExponentialBackoff(t *testing.T) {
	base := time.Second
	maxDelay := 10 * time.Second

	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 1 * time.Second},
		{1, 1 * time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{4, 8 * time.Second},
		{5, 10 * time.Second},
		{50, 10 * time.Second},
	}
	for _, tc := range cases {
		if got := outbox.NextRetryDelay(tc.attempt, base, maxDelay); got != tc.want {
			t.Fatalf("attempt %d = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestWorkerRetryPreservesEventIDAndMarksTerminalFailed(t *testing.T) {
	now := time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC)
	tenantID := "11111111-1111-4111-8111-111111111111"
	eventID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

	store := newFakeStore(outbox.Message{
		ID:            "row-1",
		EventID:       eventID,
		TenantID:      &tenantID,
		Topic:         outbox.DefaultTopic,
		PartitionKey:  tenantID,
		EventType:     "deal.create",
		Payload:       []byte(`{"event_id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}`),
		Attempts:      0,
		MaxAttempts:   3,
		NextAttemptAt: now,
	})
	pub := &fakePublisher{
		failTimes: 2,
		err:       errors.New("broker unavailable"),
	}

	worker := outbox.NewWorker(store, pub, outbox.WorkerOptions{
		Topic:          outbox.DefaultTopic,
		BatchSize:      10,
		Workers:        2,
		ClaimLease:     30 * time.Second,
		RetryBaseDelay: 2 * time.Second,
		RetryMaxDelay:  16 * time.Second,
		Now:            func() time.Time { return now },
	}, nil, nil)

	// Attempt 1 fails -> scheduled retry +2s.
	sum1, err := worker.ProcessOnce(context.Background())
	if err != nil || sum1.Retried != 1 || sum1.Published != 0 {
		t.Fatalf("unexpected first attempt summary: %+v err=%v", sum1, err)
	}
	if !store.retried["row-1"].Equal(now.Add(2 * time.Second)) {
		t.Fatalf("expected +2s backoff, got %v", store.retried["row-1"])
	}

	// Attempt 2 fails after advancing clock -> scheduled retry +4s, still preserves event_id.
	now = now.Add(2 * time.Second)
	sum2, err := worker.ProcessOnce(context.Background())
	if err != nil || sum2.Retried != 1 {
		t.Fatalf("unexpected second attempt summary: %+v err=%v", sum2, err)
	}
	if !store.retried["row-1"].Equal(now.Add(4 * time.Second)) {
		t.Fatalf("expected +4s backoff, got %v", store.retried["row-1"])
	}

	// Attempt 3 succeeds -> published with tenant_id key and source=REAL + event_id headers.
	now = now.Add(4 * time.Second)
	sum3, err := worker.ProcessOnce(context.Background())
	if err != nil || sum3.Published != 1 {
		t.Fatalf("unexpected third attempt summary: %+v err=%v", sum3, err)
	}
	if len(pub.calls) != 3 {
		t.Fatalf("expected 3 delivery calls, got %d", len(pub.calls))
	}
	for i, call := range pub.calls {
		if call.topic != outbox.DefaultTopic || call.key != tenantID {
			t.Fatalf("call %d wrong topic/key: %+v", i, call)
		}
		if call.headers["source"] != "REAL" || call.headers["event_id"] != eventID {
			t.Fatalf("call %d missing required headers: %+v", i, call.headers)
		}
	}

	snap := worker.Health().Snapshot()
	if snap.RetryTotal != 2 || snap.PublishedTotal != 1 || snap.FailedTotal != 0 {
		t.Fatalf("unexpected health telemetry: %+v", snap)
	}

	// Verify terminal FAILED transition once attempts reach max_attempts.
	poisonStore := newFakeStore(outbox.Message{
		ID:            "row-poison",
		EventID:       eventID,
		TenantID:      &tenantID,
		Payload:       []byte(`{"event_id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}`),
		Attempts:      2,
		MaxAttempts:   3,
		NextAttemptAt: now,
	})
	poisonPub := &fakePublisher{failTimes: 10, err: errors.New("permanent failure")}
	poisonWorker := outbox.NewWorker(poisonStore, poisonPub, outbox.WorkerOptions{Now: func() time.Time { return now }}, nil, nil)

	sumPoison, err := poisonWorker.ProcessOnce(context.Background())
	if err != nil || sumPoison.Failed != 1 || len(poisonStore.failed) != 1 {
		t.Fatalf("expected terminal FAILED row, got sum=%+v failed=%v err=%v", sumPoison, poisonStore.failed, err)
	}
}
