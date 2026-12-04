package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AuditStatus represents the outcome of an audited operation.
type AuditStatus string

const (
	AuditStatusSuccess AuditStatus = "SUCCESS"
	AuditStatusFailure AuditStatus = "FAILURE"
	AuditStatusDenied  AuditStatus = "DENIED"
)

// OutboxStatus represents the publication lifecycle of an outbox message.
type OutboxStatus string

const (
	OutboxStatusPending   OutboxStatus = "PENDING"
	OutboxStatusPublished OutboxStatus = "PUBLISHED"
	OutboxStatusFailed    OutboxStatus = "FAILED"
)

const (
	// OutboxTopicActivityEvents is the Kafka destination topic for activity events.
	OutboxTopicActivityEvents = "minicrm.activity.events"
	// DefaultOutboxMaxAttempts bounds retry attempts for outbox delivery workers.
	DefaultOutboxMaxAttempts = 5
)

// ActivityEvent defines the standardized append-only audit and outbox event contract.
type ActivityEvent struct {
	EventID      string      `json:"event_id"`
	TenantID     *string     `json:"tenant_id"`
	UserID       *string     `json:"user_id"`
	RoleID       *string     `json:"role_id"`
	ResourceID   *string     `json:"resource_id"`
	ResourceType string      `json:"resource_type"`
	Action       string      `json:"action"`
	Status       AuditStatus `json:"status"`
	ErrorCode    *string     `json:"error_code"`
	DurationMS   int64       `json:"duration_ms"`
	EventTime    time.Time   `json:"event_time"`
}

// AuditRecorder persists append-only audit events and transactional outbox rows.
type AuditRecorder interface {
	RecordInTx(ctx context.Context, tx pgx.Tx, event ActivityEvent) error
	RecordStandalone(ctx context.Context, event ActivityEvent) error
}

type requestStartKeyType struct{}

var requestStartContextKey = requestStartKeyType{}

// WithRequestStart attaches the request start timestamp to ctx for duration tracking.
func WithRequestStart(ctx context.Context, start time.Time) context.Context {
	return context.WithValue(ctx, requestStartContextKey, start)
}

// DurationSinceStart returns elapsed milliseconds since request start, or 0 if unset.
func DurationSinceStart(ctx context.Context) int64 {
	if ctx == nil {
		return 0
	}
	start, ok := ctx.Value(requestStartContextKey).(time.Time)
	if !ok || start.IsZero() {
		return 0
	}
	elapsed := time.Since(start).Milliseconds()
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

// NewUUID generates an RFC 4122 version 4 UUID string using crypto/rand.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		now := time.Now().UTC().UnixNano()
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x",
			uint32(now>>32), uint16(now>>16), uint16(now)&0x0fff, uint16(now>>4)&0x0fff, uint64(now)&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// OptString trims raw and returns a pointer when non-empty, otherwise nil.
func OptString(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// OptUUID validates canonical UUID text and returns nil if empty or malformed.
func OptUUID(raw string) *string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if !isCanonicalUUID(trimmed) {
		return nil
	}
	return &trimmed
}

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

// NormalizeActivityEvent sanitizes optional fields and guarantees required contract metadata.
func NormalizeActivityEvent(event ActivityEvent) ActivityEvent {
	out := event
	if out.EventID == "" || OptUUID(out.EventID) == nil {
		out.EventID = NewUUID()
	} else {
		out.EventID = *OptUUID(out.EventID)
	}
	if out.TenantID != nil {
		out.TenantID = OptUUID(*out.TenantID)
	}
	if out.UserID != nil {
		out.UserID = OptUUID(*out.UserID)
	}
	if out.RoleID != nil {
		out.RoleID = OptString(*out.RoleID)
	}
	if out.ResourceID != nil {
		out.ResourceID = OptString(*out.ResourceID)
	}
	if out.ErrorCode != nil {
		out.ErrorCode = OptString(*out.ErrorCode)
	}
	out.ResourceType = strings.TrimSpace(out.ResourceType)
	out.Action = strings.TrimSpace(out.Action)
	if out.DurationMS < 0 {
		out.DurationMS = 0
	}
	if out.EventTime.IsZero() {
		out.EventTime = time.Now().UTC()
	} else {
		out.EventTime = out.EventTime.UTC()
	}
	return out
}

// PartitionKey selects a deterministic Kafka partition key for event.
func PartitionKey(event ActivityEvent) string {
	if event.TenantID != nil && *event.TenantID != "" {
		return *event.TenantID
	}
	if event.UserID != nil && *event.UserID != "" {
		return *event.UserID
	}
	return "global"
}

// MarshalOutboxPayload serializes ONLY the standardized ActivityEvent contract to JSON.
func MarshalOutboxPayload(event ActivityEvent) ([]byte, error) {
	return json.Marshal(NormalizeActivityEvent(event))
}

// RecordAuditInTx safely invokes recorder.RecordInTx when recorder is non-nil.
func RecordAuditInTx(ctx context.Context, recorder AuditRecorder, tx pgx.Tx, event ActivityEvent) error {
	if recorder == nil {
		return nil
	}
	return recorder.RecordInTx(ctx, tx, NormalizeActivityEvent(event))
}

// RecordAuditStandalone safely records an independent failure/denial audit event when recorder is non-nil.
func RecordAuditStandalone(ctx context.Context, recorder AuditRecorder, event ActivityEvent) {
	if recorder == nil {
		return
	}
	_ = recorder.RecordStandalone(ctx, NormalizeActivityEvent(event))
}
