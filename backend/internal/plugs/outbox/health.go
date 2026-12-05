package outbox

import (
	"context"
	"net/http"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
)

const healthCheckTimeout = 3 * time.Second

// Pinger checks downstream connectivity.
type Pinger interface {
	Ping(ctx context.Context) error
}

// StatsReader reads outbox lifecycle counts.
type StatsReader interface {
	Stats(ctx context.Context) (outboxmod.QueueStats, error)
}

// ReadinessReport summarizes outbox worker dependency health and delivery telemetry.
type ReadinessReport struct {
	Status   string                   `json:"status"`
	Postgres string                   `json:"postgres"`
	Kafka    string                   `json:"kafka"`
	Queue    outboxmod.QueueStats     `json:"queue"`
	Worker   outboxmod.WorkerSnapshot `json:"worker"`
}

// NewHealthHandler mounts /health/live and /health/ready endpoints for the outbox worker.
func NewHealthHandler(db Pinger, stats StatsReader, kafka Pinger, tracker *outboxmod.HealthTracker) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		_ = core.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		defer cancel()

		pgStatus := "up"
		if db == nil || db.Ping(ctx) != nil {
			pgStatus = "down"
		}

		kafkaStatus := "up"
		if kafka == nil || kafka.Ping(ctx) != nil {
			kafkaStatus = "down"
		}

		var qStats outboxmod.QueueStats
		if stats != nil && pgStatus == "up" {
			if s, err := stats.Stats(ctx); err == nil {
				qStats = s
			}
		}

		workerSnap := tracker.Snapshot()
		ready := pgStatus == "up" && kafkaStatus == "up"
		status := "ok"
		code := http.StatusOK
		if !ready {
			status = "degraded"
			code = http.StatusServiceUnavailable
		}

		_ = core.WriteJSON(w, code, ReadinessReport{
			Status:   status,
			Postgres: pgStatus,
			Kafka:    kafkaStatus,
			Queue:    qStats,
			Worker:   workerSnap,
		})
	})
	return mux
}
