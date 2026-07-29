package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter creates and configures the chi router with all API routes.
func NewRouter(h *APIHandler) chi.Router {
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	r.Get("/api/health", h.HealthHandler)
	r.Post("/api/route/shortest", h.ShortestRouteHandler)
	r.Post("/api/route/interesting", h.InterestingRouteHandler)
	r.Post("/api/poi-along-route", h.POIAlongRouteHandler)
	r.Post("/api/ahp/validate", h.ValidateAHPHandler)

	// Serve static files from web/ directory.
	fs := http.FileServer(http.Dir("web"))
	r.Handle("/*", fs)

	return r
}

// corsMiddleware adds CORS headers to every response.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
