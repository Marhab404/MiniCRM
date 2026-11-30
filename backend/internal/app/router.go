package app

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/health"
)

// NewRouter constructs the root HTTP handler with all registered feature plugs and global middleware.
func NewRouter(cfg core.Config, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	health.Register(mux, cfg.Environment)
	return Chain(mux, cfg, logger)
}
