package outbox

import (
	"sync"
	"time"
)

// WorkerSnapshot captures operational counters and recent activity timestamps for health reporting.
type WorkerSnapshot struct {
	Running        bool       `json:"running"`
	LastPollAt     *time.Time `json:"lastPollAt,omitempty"`
	LastPublishAt  *time.Time `json:"lastPublishAt,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	PublishedTotal int64      `json:"publishedTotal"`
	RetryTotal     int64      `json:"retryTotal"`
	FailedTotal    int64      `json:"failedTotal"`
	PollErrorTotal int64      `json:"pollErrorTotal"`
}

// HealthTracker records thread-safe worker operational telemetry.
type HealthTracker struct {
	mu   sync.RWMutex
	snap WorkerSnapshot
}

// NewHealthTracker creates a zeroed HealthTracker.
func NewHealthTracker() *HealthTracker {
	return &HealthTracker{}
}

// SetRunning updates whether the polling loop is actively running.
func (h *HealthTracker) SetRunning(running bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.snap.Running = running
	h.mu.Unlock()
}

// RecordPoll records completion of a claim poll cycle.
func (h *HealthTracker) RecordPoll(ts time.Time, err error) {
	if h == nil {
		return
	}
	t := ts.UTC()
	h.mu.Lock()
	h.snap.LastPollAt = &t
	if err != nil {
		h.snap.PollErrorTotal++
		h.snap.LastError = err.Error()
	}
	h.mu.Unlock()
}

// RecordPublished increments successful publish telemetry and clears stale transient errors.
func (h *HealthTracker) RecordPublished(ts time.Time) {
	if h == nil {
		return
	}
	t := ts.UTC()
	h.mu.Lock()
	h.snap.LastPublishAt = &t
	h.snap.PublishedTotal++
	h.snap.LastError = ""
	h.mu.Unlock()
}

// RecordRetry increments retry scheduling telemetry and stores the latest delivery error.
func (h *HealthTracker) RecordRetry(_ time.Time, errMsg string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.snap.RetryTotal++
	h.snap.LastError = errMsg
	h.mu.Unlock()
}

// RecordFailed increments terminal failure telemetry and stores the latest delivery error.
func (h *HealthTracker) RecordFailed(_ time.Time, errMsg string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.snap.FailedTotal++
	h.snap.LastError = errMsg
	h.mu.Unlock()
}

// Snapshot returns a consistent copy of current worker telemetry.
func (h *HealthTracker) Snapshot() WorkerSnapshot {
	if h == nil {
		return WorkerSnapshot{}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.snap
}
