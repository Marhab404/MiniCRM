package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/app"
	"github.com/Marhab404/MiniCRM/backend/internal/core"
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
	outboxplug "github.com/Marhab404/MiniCRM/backend/internal/plugs/outbox"
	"github.com/Marhab404/MiniCRM/backend/migrations"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestOutboxPostgreSQLClaimsConcurrencyAndLeaseRecovery(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping outbox PostgreSQL store test")
	}

	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := core.NewPool(ctx, cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer pool.Close()

	if _, err := core.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	repo := outboxplug.NewRepository(pool)
	ev1 := core.NewUUID()
	ev2 := core.NewUUID()
	evFuture := core.NewUUID()
	tenant1 := core.NewUUID()

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM event_outbox WHERE event_id IN ($1::uuid, $2::uuid, $3::uuid)`, ev1, ev2, evFuture)
	}()

	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, item := range []struct {
		evID string
		due  time.Time
	}{
		{ev1, now.Add(-2 * time.Second)},
		{ev2, now.Add(-1 * time.Second)},
		{evFuture, now.Add(10 * time.Minute)},
	} {
		payload, _ := core.MarshalOutboxPayload(core.ActivityEvent{
			EventID:      item.evID,
			TenantID:     &tenant1,
			ResourceType: "company",
			Action:       "company.create",
			Status:       core.AuditStatusSuccess,
			DurationMS:   4,
			EventTime:    item.due,
		})
		if _, err := pool.Exec(ctx, `
			INSERT INTO event_outbox (event_id, tenant_id, topic, partition_key, event_type, payload, status, attempts, max_attempts, next_attempt_at, created_at, updated_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, 'company.create', $5::jsonb, 'PENDING', 0, 3, $6, $6, $6)
		`, item.evID, tenant1, outboxmod.DefaultTopic, tenant1, string(payload), item.due); err != nil {
			t.Fatalf("seed outbox event %s: %v", item.evID, err)
		}
	}

	// Concurrent claims with SKIP LOCKED: worker A claims both due rows, worker B gets empty slice.
	claimedA, err := repo.ClaimPending(ctx, 10, now, now.Add(30*time.Second))
	if err != nil {
		t.Fatalf("claim worker A: %v", err)
	}
	var mineCount int
	var row1, row2 outboxmod.Message
	for _, c := range claimedA {
		if c.EventID == ev1 {
			row1 = c
			mineCount++
		}
		if c.EventID == ev2 {
			row2 = c
			mineCount++
		}
		if c.EventID == evFuture {
			t.Fatalf("future event %s should not have been claimed early", evFuture)
		}
	}
	if mineCount != 2 {
		t.Fatalf("expected worker A to claim both test rows, got %d (%+v)", mineCount, claimedA)
	}

	claimedB, err := repo.ClaimPending(ctx, 10, now, now.Add(30*time.Second))
	if err != nil {
		t.Fatalf("claim worker B: %v", err)
	}
	for _, c := range claimedB {
		if c.EventID == ev1 || c.EventID == ev2 {
			t.Fatalf("worker B double-claimed leased event %s", c.EventID)
		}
	}

	// Simulate crash before completion: once lease expires (now + 31s), row1 is recoverable!
	recovered, err := repo.ClaimPending(ctx, 10, now.Add(31*time.Second), now.Add(61*time.Second))
	if err != nil {
		t.Fatalf("lease recovery claim: %v", err)
	}
	var recoveredRow1 bool
	for _, c := range recovered {
		if c.ID == row1.ID {
			recoveredRow1 = true
		}
	}
	if !recoveredRow1 {
		t.Fatalf("expected row1 %s to recover after lease expiration", row1.ID)
	}

	if err := repo.MarkPublished(ctx, row1.ID, now.Add(32*time.Second)); err != nil {
		t.Fatalf("mark published: %v", err)
	}
	if err := repo.MarkFailed(ctx, row2.ID, 3, "broker rejected", now.Add(32*time.Second)); err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	var status1, status2 string
	_ = pool.QueryRow(ctx, `SELECT status FROM event_outbox WHERE id = $1::uuid`, row1.ID).Scan(&status1)
	_ = pool.QueryRow(ctx, `SELECT status FROM event_outbox WHERE id = $1::uuid`, row2.ID).Scan(&status2)
	if status1 != "PUBLISHED" || status2 != "FAILED" {
		t.Fatalf("unexpected final statuses: row1=%q row2=%q", status1, status2)
	}
}

type flakyOncePublisher struct {
	mu       sync.Mutex
	delegate outboxmod.Publisher
	failed   bool
}

func (f *flakyOncePublisher) Publish(ctx context.Context, topic string, key, value []byte, headers []outboxmod.RecordHeader) error {
	f.mu.Lock()
	shouldFail := !f.failed
	if shouldFail {
		f.failed = true
	}
	f.mu.Unlock()
	if shouldFail {
		return errors.New("simulated transient kafka error")
	}
	return f.delegate.Publish(ctx, topic, key, value, headers)
}

func TestOutboxKafkaPublishingEndToEnd(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" || os.Getenv("KAFKA_BROKERS") == "" {
		t.Skip("DATABASE_URL or KAFKA_BROKERS not set; skipping live Kafka outbox integration test")
	}

	outboxCfg, err := core.LoadOutboxConfig()
	if err != nil {
		t.Fatalf("load outbox config: %v", err)
	}
	outboxCfg.Base.AuthRateLimit = 100

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pool, err := core.NewPool(ctx, outboxCfg.Base)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer pool.Close()

	if _, err := core.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	repo := outboxplug.NewRepository(pool)
	pub, err := outboxplug.NewKafkaPublisher(outboxCfg.KafkaBrokers, "minicrm-outbox-test")
	if err != nil {
		t.Fatalf("new kafka publisher: %v", err)
	}
	defer pub.Close()

	if err := pub.EnsureTopic(ctx, outboxCfg.KafkaTopic, outboxCfg.KafkaPartitions); err != nil {
		t.Fatalf("ensure topic %s: %v", outboxCfg.KafkaTopic, err)
	}

	// Verify topic exists with exact 3 partitions via Kafka Admin API.
	adminClient, err := kgo.NewClient(kgo.SeedBrokers(outboxCfg.KafkaBrokers...))
	if err != nil {
		t.Fatalf("new kafka admin raw client: %v", err)
	}
	defer adminClient.Close()

	details, err := kadm.NewClient(adminClient).ListTopics(ctx, outboxCfg.KafkaTopic)
	if err != nil {
		t.Fatalf("list kafka topics: %v", err)
	}
	topicMeta, ok := details[outboxCfg.KafkaTopic]
	if !ok || len(topicMeta.Partitions) != 3 {
		t.Fatalf("expected %s with 3 partitions, got %+v", outboxCfg.KafkaTopic, details)
	}

	// Clear any unrelated pre-existing pending rows only created by this test's own workspace later,
	// while exercising HTTP API -> PostgreSQL -> Outbox -> Kafka flow.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(app.NewRouter(outboxCfg.Base, logger, pool))
	defer srv.Close()

	suffix := time.Now().Format("150405.000000")
	email := "ob-e2e-" + suffix + "@example.com"
	slug := "ob-ws-" + time.Now().Format("150405")
	var userID, wsID string

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM companies WHERE tenant_id = $1::uuid`, nullSafeUUID(wsID))
		_, _ = pool.Exec(ctx, `DELETE FROM event_outbox WHERE tenant_id = $1::uuid OR payload::text LIKE '%' || $2 || '%'`,
			nullSafeUUID(wsID), nullSafeUUID(userID))
		_, _ = pool.Exec(ctx, `DELETE FROM activity_events WHERE tenant_id = $1::uuid OR user_id = $2::uuid`,
			nullSafeUUID(wsID), nullSafeUUID(userID))
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1::uuid`, nullSafeUUID(wsID))
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug = $1`, slug)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	}()

	jar, _ := cookiejar.New(nil)
	httpClient := &http.Client{Jar: jar}

	doReq := func(method, path string, payload any, tenantID string) *http.Response {
		var bodyReader io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			bodyReader = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bodyReader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", outboxCfg.Base.AllowedOrigins[0])
		req.Header.Set("X-CSRF-Protection", "1")
		if tenantID != "" {
			req.Header.Set("X-Tenant-ID", tenantID)
		}
		resp, reqErr := httpClient.Do(req)
		if reqErr != nil {
			t.Fatalf("%s %s failed: %v", method, path, reqErr)
		}
		return resp
	}

	regResp := doReq(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"name":     "Outbox User",
		"email":    email,
		"password": "Password123!",
	}, "")
	var regOut struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&regOut)
	regResp.Body.Close()
	userID = regOut.ID

	wsResp := doReq(http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Outbox Workspace",
		"slug": slug,
	}, "")
	var wsOut struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsResp.Body).Decode(&wsOut)
	wsResp.Body.Close()
	wsID = wsOut.ID

	compResp := doReq(http.MethodPost, "/api/v1/workspaces/current/companies", compmod.CompanyFields{
		Name:     "Kafka Labs",
		Industry: "Software",
	}, wsID)
	compResp.Body.Close()
	if compResp.StatusCode != http.StatusCreated {
		t.Fatalf("create company status = %d", compResp.StatusCode)
	}

	var expectedEventID string
	if err := pool.QueryRow(ctx, `
		SELECT event_id::text
		FROM event_outbox
		WHERE tenant_id = $1::uuid AND event_type = 'company.create'
	`, wsID).Scan(&expectedEventID); err != nil {
		t.Fatalf("query pending outbox event: %v", err)
	}

	// Simulate transient first publish error, then retry delivery to real Kafka.
	flakyPub := &flakyOncePublisher{delegate: pub}
	tracker := outboxmod.NewHealthTracker()
	worker := outboxmod.NewWorker(repo, flakyPub, outboxmod.WorkerOptions{
		Topic:          outboxCfg.KafkaTopic,
		BatchSize:      20,
		Workers:        2,
		PollInterval:   100 * time.Millisecond,
		ClaimLease:     15 * time.Second,
		RetryBaseDelay: 250 * time.Millisecond,
		RetryMaxDelay:  1 * time.Second,
	}, logger, tracker)

	workerCtx, stopWorker := context.WithCancel(ctx)
	var workerWG sync.WaitGroup
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		worker.Run(workerCtx)
	}()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		var attempts int
		_ = pool.QueryRow(ctx, `SELECT status, attempts FROM event_outbox WHERE event_id = $1::uuid`, expectedEventID).Scan(&status, &attempts)
		if status == "PUBLISHED" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	// Verify readiness endpoint reports healthy live dependencies before shutdown.
	healthHandler := outboxplug.NewHealthHandler(repo, repo, pub, tracker)
	rrReady := httptest.NewRecorder()
	healthHandler.ServeHTTP(rrReady, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rrReady.Code != http.StatusOK {
		t.Fatalf("ready endpoint = %d (%s)", rrReady.Code, rrReady.Body.String())
	}

	// Graceful shutdown completes cleanly.
	stopWorker()
	workerWG.Wait()

	var finalStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM event_outbox WHERE event_id = $1::uuid`, expectedEventID).Scan(&finalStatus); err != nil {
		t.Fatalf("query final status: %v", err)
	}
	if finalStatus != "PUBLISHED" {
		t.Fatalf("expected PUBLISHED status for %s, got %q", expectedEventID, finalStatus)
	}

	// Consume from saas_events to verify record key, headers, and payload contract.
	consumer, err := kgo.NewClient(
		kgo.SeedBrokers(outboxCfg.KafkaBrokers...),
		kgo.ConsumeTopics(outboxCfg.KafkaTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("new kafka consumer: %v", err)
	}
	defer consumer.Close()

	var matchedRec *kgo.Record
	consumeCtx, cancelConsume := context.WithTimeout(ctx, 10*time.Second)
	defer cancelConsume()
	for matchedRec == nil {
		fetches := consumer.PollFetches(consumeCtx)
		if fetches.Err() != nil {
			t.Fatalf("poll kafka fetches: %v", fetches.Err())
		}
		fetches.EachRecord(func(rec *kgo.Record) {
			if strings.Contains(string(rec.Value), expectedEventID) {
				matchedRec = rec
			}
		})
	}

	if string(matchedRec.Key) != wsID {
		t.Fatalf("kafka partition key = %q, want tenant_id %q", string(matchedRec.Key), wsID)
	}
	hdrs := make(map[string]string, len(matchedRec.Headers))
	for _, h := range matchedRec.Headers {
		hdrs[h.Key] = string(h.Value)
	}
	if hdrs["source"] != "REAL" || hdrs["event_id"] != expectedEventID {
		t.Fatalf("unexpected kafka headers on %s: %+v", outboxCfg.KafkaTopic, hdrs)
	}

	var decoded core.ActivityEvent
	if err := json.Unmarshal(matchedRec.Value, &decoded); err != nil {
		t.Fatalf("unmarshal ActivityEvent from Kafka: %v", err)
	}
	if decoded.EventID != expectedEventID || decoded.TenantID == nil || *decoded.TenantID != wsID ||
		decoded.Action != "company.create" || decoded.ResourceType != "company" || decoded.Status != core.AuditStatusSuccess {
		t.Fatalf("unexpected decoded ActivityEvent: %+v", decoded)
	}
	if strings.Contains(string(matchedRec.Value), "Kafka Labs") || strings.Contains(string(matchedRec.Value), email) {
		t.Fatalf("sensitive company/email data leaked into Kafka payload: %s", string(matchedRec.Value))
	}
}
