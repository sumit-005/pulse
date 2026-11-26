package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// handleHealthz answers "is the process alive?" (liveness).
// It deliberately does NOT check the database: if Postgres has a blip,
// an orchestrator like Kubernetes would otherwise restart every healthy API
// instance at once, which fixes nothing.
func handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// pinger is the one thing readyz needs from the database.
// The interface is defined here, where it is used, and is as small as possible:
// *pgxpool.Pool satisfies it automatically, and a test can use a fake.
type pinger interface {
	Ping(ctx context.Context) error
}

// handleReadyz answers "can this instance serve traffic right now?" (readiness).
// A load balancer stops sending requests here while it returns 503.
//
// It returns a handler instead of being one, so the dependency (db)
// is passed in explicitly rather than read from a global variable.
func handleReadyz(db pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Derive from the request's context: if the client goes away, the ping stops too.
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			// The real error goes to the logs; the response stays vague,
			// because internal details (hosts, ports) shouldn't reach clients.
			slog.Error("readiness check failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":   "unavailable",
				"database": "down",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "up"})
	}
}

// writeJSON sends v as a JSON response with the given status code.
// Headers must be set before WriteHeader; after it, they are ignored.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Too late to change the status code; the best we can do is log it.
		slog.Error("write json response", "err", err)
	}
}
