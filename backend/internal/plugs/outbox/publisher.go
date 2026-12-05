package outbox

import (
	"context"
	"errors"
	"fmt"

	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// KafkaPublisher publishes outbox events synchronously to Apache Kafka using franz-go.
type KafkaPublisher struct {
	client *kgo.Client
}

// NewKafkaPublisher constructs a KafkaPublisher configured for at-least-once ISR-acked delivery.
func NewKafkaPublisher(brokers []string, clientID string) (*KafkaPublisher, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(clientID),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordRetries(3),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	return &KafkaPublisher{client: client}, nil
}

// EnsureTopic creates topic with the requested partition count if it does not already exist.
func (p *KafkaPublisher) EnsureTopic(ctx context.Context, topic string, partitions int32) error {
	admin := kadm.NewClient(p.client)
	resp, err := admin.CreateTopic(ctx, partitions, 1, nil, topic)
	if err != nil && !errors.Is(err, kerr.TopicAlreadyExists) {
		return fmt.Errorf("create kafka topic %q: %w", topic, err)
	}
	if resp.Err != nil && !errors.Is(resp.Err, kerr.TopicAlreadyExists) {
		return fmt.Errorf("create kafka topic %q response: %w", topic, resp.Err)
	}
	return nil
}

// BuildRecord constructs a Kafka record preserving exact payload bytes, key, and headers.
func BuildRecord(topic string, key, value []byte, headers []outboxmod.RecordHeader) *kgo.Record {
	kgoHeaders := make([]kgo.RecordHeader, 0, len(headers))
	for _, h := range headers {
		kgoHeaders = append(kgoHeaders, kgo.RecordHeader{
			Key:   h.Key,
			Value: h.Value,
		})
	}
	return &kgo.Record{
		Topic:   topic,
		Key:     key,
		Value:   value,
		Headers: kgoHeaders,
	}
}

// Publish writes one record synchronously to Kafka and awaits broker acknowledgment.
func (p *KafkaPublisher) Publish(ctx context.Context, topic string, key, value []byte, headers []outboxmod.RecordHeader) error {
	rec := BuildRecord(topic, key, value, headers)
	return p.client.ProduceSync(ctx, rec).FirstErr()
}

// Ping verifies connectivity to at least one Kafka broker.
func (p *KafkaPublisher) Ping(ctx context.Context) error {
	return p.client.Ping(ctx)
}

// Close flushes and closes the underlying Kafka client.
func (p *KafkaPublisher) Close() {
	if p != nil && p.client != nil {
		p.client.Close()
	}
}
