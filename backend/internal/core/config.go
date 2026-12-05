package core

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds validated runtime configuration for the backend server.
type Config struct {
	Port              string
	Environment       string
	AllowedOrigins    []string
	LogLevel          slog.Level
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	RequestTimeout    time.Duration
	DatabaseURL       string
	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration
	DBConnectTimeout  time.Duration
	SessionCookieName string
	TenantCookieName  string
	SessionTTL        time.Duration
	CookieSecure      bool
	AuthRateLimit     int
	AuthRateWindow    time.Duration
}

// OutboxConfig holds validated runtime configuration for the Kafka outbox publisher service.
type OutboxConfig struct {
	Base            Config
	KafkaBrokers    []string
	KafkaTopic      string
	KafkaPartitions int32
	KafkaClientID   string
	PollInterval    time.Duration
	BatchSize       int
	ClaimLease      time.Duration
	RetryBaseDelay  time.Duration
	RetryMaxDelay   time.Duration
	Workers         int
	HealthAddr      string
}

// LoadConfig reads environment variables, applies defaults, and validates values.
func LoadConfig() (Config, error) {
	port := envOrDefault("PORT", "8080")
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q: must be between 1 and 65535", port)
	}

	environment := envOrDefault("ENVIRONMENT", "development")
	origins := parseOrigins(envOrDefault("ALLOWED_ORIGINS", "http://localhost:3000"))
	if len(origins) == 0 {
		return Config{}, fmt.Errorf("ALLOWED_ORIGINS must contain at least one origin")
	}

	logLevel, err := parseLogLevel(envOrDefault("LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}

	readHeaderTimeout, err := parsePositiveDuration("READ_HEADER_TIMEOUT", "5s")
	if err != nil {
		return Config{}, err
	}
	readTimeout, err := parsePositiveDuration("READ_TIMEOUT", "15s")
	if err != nil {
		return Config{}, err
	}
	writeTimeout, err := parsePositiveDuration("WRITE_TIMEOUT", "15s")
	if err != nil {
		return Config{}, err
	}
	idleTimeout, err := parsePositiveDuration("IDLE_TIMEOUT", "60s")
	if err != nil {
		return Config{}, err
	}
	requestTimeout, err := parsePositiveDuration("REQUEST_TIMEOUT", "10s")
	if err != nil {
		return Config{}, err
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
		return Config{}, fmt.Errorf("invalid DATABASE_URL: must use postgres:// or postgresql:// scheme")
	}

	dbMaxConns, err := parseInt32("DB_MAX_CONNS", 10, 1)
	if err != nil {
		return Config{}, err
	}
	dbMinConns, err := parseInt32("DB_MIN_CONNS", 2, 0)
	if err != nil {
		return Config{}, err
	}
	if dbMinConns > dbMaxConns {
		return Config{}, fmt.Errorf("DB_MIN_CONNS (%d) cannot exceed DB_MAX_CONNS (%d)", dbMinConns, dbMaxConns)
	}
	dbMaxConnLifetime, err := parsePositiveDuration("DB_MAX_CONN_LIFETIME", "30m")
	if err != nil {
		return Config{}, err
	}
	dbMaxConnIdleTime, err := parsePositiveDuration("DB_MAX_CONN_IDLE_TIME", "5m")
	if err != nil {
		return Config{}, err
	}
	dbConnectTimeout, err := parsePositiveDuration("DB_CONNECT_TIMEOUT", "5s")
	if err != nil {
		return Config{}, err
	}

	sessionCookieName := envOrDefault("SESSION_COOKIE_NAME", "minicrm_session")
	tenantCookieName := envOrDefault("TENANT_COOKIE_NAME", "minicrm_tenant")
	sessionTTL, err := parsePositiveDuration("SESSION_TTL", "24h")
	if err != nil {
		return Config{}, err
	}
	cookieSecure, err := parseBool("COOKIE_SECURE", environment == "production")
	if err != nil {
		return Config{}, err
	}
	authRateLimit, err := parseInt32("AUTH_RATE_LIMIT", 10, 1)
	if err != nil {
		return Config{}, err
	}
	authRateWindow, err := parsePositiveDuration("AUTH_RATE_WINDOW", "1m")
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:              port,
		Environment:       environment,
		AllowedOrigins:    origins,
		LogLevel:          logLevel,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		RequestTimeout:    requestTimeout,
		DatabaseURL:       databaseURL,
		DBMaxConns:        dbMaxConns,
		DBMinConns:        dbMinConns,
		DBMaxConnLifetime: dbMaxConnLifetime,
		DBMaxConnIdleTime: dbMaxConnIdleTime,
		DBConnectTimeout:  dbConnectTimeout,
		SessionCookieName: sessionCookieName,
		TenantCookieName:  tenantCookieName,
		SessionTTL:        sessionTTL,
		CookieSecure:      cookieSecure,
		AuthRateLimit:     int(authRateLimit),
		AuthRateWindow:    authRateWindow,
	}, nil
}

// LoadOutboxConfig loads and validates configuration for the Kafka outbox publisher service.
func LoadOutboxConfig() (OutboxConfig, error) {
	base, err := LoadConfig()
	if err != nil {
		return OutboxConfig{}, err
	}

	brokers := parseOrigins(envOrDefault("KAFKA_BROKERS", "localhost:9094"))
	if len(brokers) == 0 {
		return OutboxConfig{}, fmt.Errorf("KAFKA_BROKERS must contain at least one broker")
	}

	topic := envOrDefault("KAFKA_TOPIC", OutboxTopicActivityEvents)
	partitions, err := parseInt32("KAFKA_TOPIC_PARTITIONS", 3, 1)
	if err != nil {
		return OutboxConfig{}, err
	}
	clientID := envOrDefault("KAFKA_CLIENT_ID", "minicrm-outbox")

	pollInterval, err := parsePositiveDuration("OUTBOX_POLL_INTERVAL", "1s")
	if err != nil {
		return OutboxConfig{}, err
	}
	batchSize, err := parseInt32("OUTBOX_BATCH_SIZE", 50, 1)
	if err != nil {
		return OutboxConfig{}, err
	}
	claimLease, err := parsePositiveDuration("OUTBOX_CLAIM_LEASE", "30s")
	if err != nil {
		return OutboxConfig{}, err
	}
	retryBaseDelay, err := parsePositiveDuration("OUTBOX_RETRY_BASE_DELAY", "1s")
	if err != nil {
		return OutboxConfig{}, err
	}
	retryMaxDelay, err := parsePositiveDuration("OUTBOX_RETRY_MAX_DELAY", "60s")
	if err != nil {
		return OutboxConfig{}, err
	}
	if retryMaxDelay < retryBaseDelay {
		return OutboxConfig{}, fmt.Errorf("OUTBOX_RETRY_MAX_DELAY (%s) cannot be less than OUTBOX_RETRY_BASE_DELAY (%s)", retryMaxDelay, retryBaseDelay)
	}
	workers, err := parseInt32("OUTBOX_WORKERS", 4, 1)
	if err != nil {
		return OutboxConfig{}, err
	}
	healthAddr := strings.TrimSpace(os.Getenv("OUTBOX_HEALTH_ADDR"))
	if _, isSet := os.LookupEnv("OUTBOX_HEALTH_ADDR"); !isSet {
		healthAddr = ":8085"
	}

	return OutboxConfig{
		Base:            base,
		KafkaBrokers:    brokers,
		KafkaTopic:      topic,
		KafkaPartitions: partitions,
		KafkaClientID:   clientID,
		PollInterval:    pollInterval,
		BatchSize:       int(batchSize),
		ClaimLease:      claimLease,
		RetryBaseDelay:  retryBaseDelay,
		RetryMaxDelay:   retryMaxDelay,
		Workers:         int(workers),
		HealthAddr:      healthAddr,
	}, nil
}

func envOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid LOG_LEVEL %q: must be debug, info, warn, or error", raw)
	}
}

func parsePositiveDuration(key, fallback string) (time.Duration, error) {
	raw := envOrDefault(key, fallback)
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive duration", key, raw)
	}
	return d, nil
}

func parseInt32(key string, fallback int32, minVal int32) (int32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || int32(v) < minVal {
		return 0, fmt.Errorf("invalid %s %q: must be an integer >= %d", key, raw, minVal)
	}
	return int32(v), nil
}

func parseBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s %q: must be true or false", key, raw)
	}
	return v, nil
}
