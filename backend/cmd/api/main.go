// Command api is the Pulse HTTP API server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// A router of our own instead of the global default one,
	// so nothing else in the program can register routes on it by accident.
	mux := http.NewServeMux()

	// "GET /healthz": the method in the pattern (Go 1.22+) means other methods get 405.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
			slog.Error("write healthz response", "err", err)
		}
	})

	// An explicit server lets us set timeouts. http.ListenAndServe has none,
	// so a slow client could hold a connection open forever.
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ListenAndServe blocks, so it runs in its own goroutine.
	// That leaves main free to wait for a shutdown signal.
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Port already in use, permission denied, etc. Never ignore this error.
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	// ctx is cancelled when we receive Ctrl+C (SIGINT) or SIGTERM (what Docker sends on stop).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	// Graceful shutdown: stop accepting new connections and give
	// in-flight requests up to 10 seconds to finish.
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "err", err)
		os.Exit(1)
	}
	slog.Info("stopped cleanly")
}
