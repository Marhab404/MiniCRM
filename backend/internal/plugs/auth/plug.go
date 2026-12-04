package auth

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	authmod "github.com/Marhab404/MiniCRM/backend/internal/modules/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

type argonHasher struct{}

func (argonHasher) Hash(password string) (string, error) {
	return core.HashPassword(password)
}

func (argonHasher) Verify(password, encodedHash string) bool {
	return core.VerifyPassword(password, encodedHash)
}

type coreTokenIssuer struct{}

func (coreTokenIssuer) Issue() (string, string, error) {
	raw, err := core.GenerateSessionToken()
	if err != nil {
		return "", "", err
	}
	return raw, core.HashToken(raw), nil
}

// Register wires PostgreSQL auth dependencies, mounts routes, and returns RequireAuth middleware.
func Register(
	mux *http.ServeMux,
	cfg core.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	audit core.AuditRecorder,
) func(http.HandlerFunc) http.HandlerFunc {
	repo := NewRepository(pool, audit)
	return RegisterWithPorts(mux, cfg, logger, repo, repo, audit)
}

// RegisterWithPorts mounts authentication and account routes using explicit ReadPort and WritePort.
func RegisterWithPorts(
	mux *http.ServeMux,
	cfg core.Config,
	logger *slog.Logger,
	reads authmod.ReadPort,
	writes authmod.WritePort,
	audit core.AuditRecorder,
) func(http.HandlerFunc) http.HandlerFunc {
	commands := authmod.NewCommands(reads, writes, argonHasher{}, coreTokenIssuer{}, cfg.SessionTTL)
	queries := authmod.NewQueries(reads)
	limiter := core.NewRateLimiter(cfg.AuthRateLimit, cfg.AuthRateWindow)

	handler := NewHandler(commands, queries, limiter, logger, audit, cfg.SessionCookieName, cfg.TenantCookieName, cfg.CookieSecure)

	mux.HandleFunc("POST /api/v1/auth/register", handler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", handler.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", handler.Logout)
	mux.HandleFunc("GET /api/v1/auth/me", handler.RequireAuth(handler.Me))
	mux.HandleFunc("PATCH /api/v1/account/profile", handler.RequireAuth(handler.UpdateProfile))
	mux.HandleFunc("PUT /api/v1/account/password", handler.RequireAuth(handler.ChangePassword))

	return handler.RequireAuth
}
