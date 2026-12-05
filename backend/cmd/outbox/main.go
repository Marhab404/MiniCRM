package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
	outboxplug "github.com/Marhab404/MiniCRM/backend/internal/plugs/outbox"
)

const topicInitTimeout = 15 * time.Second

func main() {
	cfg, err := core.LoadOutboxConfig()
	if err != nil {
		fallbackLogger := core.NewLogger(0)
		fallbackLogger.Error("failed to load outbox configuration", "error", err)
		os.Exit(1)
	}

	logger := core.NewLogger(cfg.Base.LogLevel)

	startupCtx, cancelDB := context.WithTimeout(context.Background(), cfg.Base.DBConnectTimeout)
	pool, err := core.NewPool(startupCtx, cfg.Base)
	cancelDB()
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := outboxplug.NewRepository(pool)

	pub, err := outboxplug.NewKafkaPublisher(cfg.KafkaBrokers, cfg.KafkaClientID)
	if err != nil {
		logger.Error("failed to create Kafka publisher", "error", err)
		os.Exit(1)
	}
	defer pub.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := ensureTopicWithRetry(ctx, pub, cfg.KafkaTopic, cfg.KafkaPartitions, logger); err != nil {
		logger.Error("failed to ensure Kafka topic", "topic", cfg.KafkaTopic, "partitions", cfg.KafkaPartitions, "error", err)
		os.Exit(1)
	}

	tracker := outboxmod.NewHealthTracker()
	worker := outboxmod.NewWorker(repo, pub, outboxmod.WorkerOptions{
		Topic:          cfg.KafkaTopic,
		BatchSize:      cfg.BatchSize,
		Workers:        cfg.Workers,
		PollInterval:   cfg.PollInterval,
		ClaimLease:     cfg.ClaimLease,
		RetryBaseDelay: cfg.RetryBaseDelay,
		RetryMaxDelay:  cfg.RetryMaxDelay,
	}, logger, tracker)

	var healthSrv *http.Server
	if addr := strings.TrimSpace(cfg.HealthAddr); addr != "" && addr != "off" && addr != "disabled" {
		healthSrv = &http.Server{
			Addr:              addr,
			Handler:           outboxplug.NewHealthHandler(repo, repo, pub, tracker),
			ReadHeaderTimeout: cfg.Base.ReadHeaderTimeout,
			ReadTimeout:       cfg.Base.ReadTimeout,
			WriteTimeout:      cfg.Base.WriteTimeout,
			IdleTimeout:       cfg.Base.IdleTimeout,
		}
		go func() {
			logger.Info("starting outbox health endpoint", "addr", addr)
			if srvErr := healthSrv.ListenAndServe(); srvErr != nil && !errors.Is(srvErr, http.ErrServerClosed) {
				logger.Error("outbox health server error", "error", srvErr)
			}
		}()
	}

	logger.Info("starting outbox publisher",
		"topic", cfg.KafkaTopic,
		"partitions", cfg.KafkaPartitions,
		"brokers", cfg.KafkaBrokers,
		"workers", cfg.Workers,
		"batch_size", cfg.BatchSize,
		"poll_interval", cfg.PollInterval.String(),
		"claim_lease", cfg.ClaimLease.String(),
	)

	worker.Run(ctx)
	logger.Info("shutting down outbox publisher")

	if healthSrv != nil {
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
		if srvErr := healthSrv.Shutdown(shutdownCtx); srvErr != nil {
			logger.Warn("health server shutdown incomplete", "error", srvErr)
		}
		cancelShutdown()
	}

	logger.Info("outbox publisher stopped")
}

func ensureTopicWithRetry(ctx context.Context, pub *outboxplug.KafkaPublisher, topic string, partitions int32, logger *slog.Logger) error {
	deadlineCtx, cancel := context.WithTimeout(ctx, topicInitTimeout)
	defer cancel()

	var lastErr error
	for {
		attemptCtx, cancelAttempt := context.WithTimeout(deadlineCtx, 5*time.Second)
		err := pub.EnsureTopic(attemptCtx, topic, partitions)
		cancelAttempt()
		if err == nil {
			logger.Info("verified Kafka topic", "topic", topic, "partitions", partitions)
			return nil
		}
		lastErr = err
		logger.Warn("waiting for Kafka topic initialization", "topic", topic, "error", err)

		timer := time.NewTimer(time.Second)
		select {
		case <-deadlineCtx.Done():
			timer.Stop()
			if lastErr != nil {
				return lastErr
			}
			return deadlineCtx.Err()
		case <-timer.C:
		}
	}
}
