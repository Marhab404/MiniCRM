package health

import "net/http"

// Register mounts health endpoints onto mux.
func Register(mux *http.ServeMux, environment string) {
	handler := NewHandler(environment)
	mux.HandleFunc("GET /api/v1/health", handler.GetHealth)
}
