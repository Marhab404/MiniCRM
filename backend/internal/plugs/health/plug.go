package health

import (
	"net/http"

	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register mounts health endpoints onto mux using a PostgreSQL connection pool.
func Register(mux *http.ServeMux, environment string, pool *pgxpool.Pool) {
	RegisterWithPinger(mux, environment, poolPinger{pool: pool})
}

// RegisterWithPinger mounts health endpoints onto mux using an explicit DBPinger.
func RegisterWithPinger(mux *http.ServeMux, environment string, db healthmod.DBPinger) {
	handler := NewHandler(environment, db)
	mux.HandleFunc("GET /api/v1/health", handler.GetHealth)
}
