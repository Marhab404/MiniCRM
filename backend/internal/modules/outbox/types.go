package outbox

import "time"

const (
	DefaultTopic                 = "saas_events"
	DefaultTopicPartitions int32 = 3
	HeaderSourceKey              = "source"
	HeaderSourceReal             = "REAL"
	HeaderEventIDKey             = "event_id"
	HeaderEventTypeKey           = "event_type"
)

// RecordHeader represents a Kafka record metadata header.
type RecordHeader struct {
	Key   string
	Value []byte
}

// Message represents a single outbox record claimed from event_outbox.
type Message struct {
	ID            string
	EventID       string
	TenantID      *string
	Topic         string
	PartitionKey  string
	EventType     string
	Payload       []byte
	Attempts      int
	MaxAttempts   int
	NextAttemptAt time.Time
	CreatedAt     time.Time
}

// QueueStats summarizes current database outbox counts by lifecycle status.
type QueueStats struct {
	Pending   int64 `json:"pending"`
	Published int64 `json:"published"`
	Failed    int64 `json:"failed"`
}

// BatchSummary reports the outcome counts of a single outbox polling batch.
type BatchSummary struct {
	Claimed   int
	Published int
	Retried   int
	Failed    int
}

// WorkerOptions configures polling cadence, concurrency, lease duration, and retry backoff.
type WorkerOptions struct {
	Topic          string
	BatchSize      int
	Workers        int
	PollInterval   time.Duration
	ClaimLease     time.Duration
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
	Now            func() time.Time
}

// EffectivePartitionKey chooses tenant_id when present, falling back to partition_key or "global".
func EffectivePartitionKey(msg Message) string {
	if msg.TenantID != nil && *msg.TenantID != "" {
		return *msg.TenantID
	}
	if msg.PartitionKey != "" {
		return msg.PartitionKey
	}
	return "global"
}

// BuildHeaders attaches source=REAL and event identification headers for downstream deduplication.
func BuildHeaders(msg Message) []RecordHeader {
	headers := []RecordHeader{
		{Key: HeaderSourceKey, Value: []byte(HeaderSourceReal)},
		{Key: HeaderEventIDKey, Value: []byte(msg.EventID)},
	}
	if msg.EventType != "" {
		headers = append(headers, RecordHeader{
			Key:   HeaderEventTypeKey,
			Value: []byte(msg.EventType),
		})
	}
	return headers
}
