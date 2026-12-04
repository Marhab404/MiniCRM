package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

// Chain wraps next with global observability, security, CORS, CSRF, timeout, and recovery middleware.
func Chain(next http.Handler, cfg core.Config, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = core.NewRequestID()
		}

		ctx, cancel := context.WithTimeout(
			core.WithRequestStart(core.WithRequestID(r.Context(), reqID), start),
			cfg.RequestTimeout,
		)
		defer cancel()
		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", reqID)
		core.ApplySecurityHeaders(w)

		origin := r.Header.Get("Origin")
		if core.IsOriginAllowed(origin, cfg.AllowedOrigins) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-CSRF-Protection")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if !core.ValidateCSRF(r, cfg.AllowedOrigins) {
			_ = core.WriteProblem(w, core.ProblemDetail{
				Type:     "about:blank",
				Title:    "Forbidden",
				Status:   http.StatusForbidden,
				Detail:   "CSRF validation failed.",
				Instance: r.URL.Path,
			})
			return
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if recov := recover(); recov != nil {
				logger.ErrorContext(ctx, "panic recovered",
					"request_id", reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"panic", recov,
				)
				_ = core.WriteProblem(rec, core.ProblemDetail{
					Type:     "about:blank",
					Title:    "Internal Server Error",
					Status:   http.StatusInternalServerError,
					Detail:   "An unexpected error occurred.",
					Instance: r.URL.Path,
				})
				rec.status = http.StatusInternalServerError
			}
		}()

		next.ServeHTTP(rec, r)

		logger.InfoContext(ctx, "http request",
			"request_id", reqID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
