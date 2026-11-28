// Command api is the Pulse HTTP API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sumit-005/pulse/backend/internal/auth"
	"github.com/sumit-005/pulse/backend/internal/store"
)

// main stays tiny: set up the shutdown signal, call run, turn an error into an exit code.
// All real work is in run, which returns errors instead of calling os.Exit,
// so deferred cleanup (closing the pool) always happens.
func main() {
	// ctx is cancelled on Ctrl+C (SIGINT) or SIGTERM (what Docker sends on stop).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("api stopped with error", "err", err)
		os.Exit(1)
	}
}

// run takes getenv as a parameter instead of calling os.Getenv directly,
// so a test can pass in its own environment without touching the real one.
func run(ctx context.Context, getenv func(string) string) error {
	dbURL := getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	addr := getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	tokens, err := auth.NewTokenIssuer([]byte(getenv("JWT_SECRET")))
	if err != nil {
		return fmt.Errorf("JWT_SECRET: %w", err)
	}
	// Secure cookies by default; only an explicit "false" turns it off
	// (needed for browsers that don't treat http://localhost as secure).
	secureCookies := getenv("COOKIE_SECURE") != "false"

	// A pool keeps a set of open connections and lends one to each query.
	// Opening a fresh Postgres connection per request would cost a TCP + auth
	// handshake every time. pgxpool.New does not connect yet; it is lazy.
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("create db pool: %w", err)
	}
	defer pool.Close()

	// Fail fast: if the database is unreachable at startup, say so now
	// rather than on the first user request.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	slog.Info("connected to database")

	srv := &http.Server{
		Addr:              addr,
		Handler:           newRouter(pool, tokens, secureCookies),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ListenAndServe blocks, so it runs in a goroutine. If it fails (port in use),
	// it reports the error on this channel instead of killing the process directly.
	// Buffered with size 1 so the goroutine can send and exit even if nobody is reading.
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	// Wait for whichever happens first: a shutdown signal or the server failing.
	select {
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting new connections and give
	// in-flight requests up to 10 seconds to finish.
	// A fresh context, because ctx is already cancelled.
	slog.Info("shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	slog.Info("stopped cleanly")
	return nil
}

// newRouter wires every route in one place, so the full API surface is easy to see.
func newRouter(pool *pgxpool.Pool, tokens *auth.TokenIssuer, secureCookies bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(pool))

	st := store.New(pool)
	mux.HandleFunc("POST /auth/signup", handleSignup(st))
	mux.HandleFunc("POST /auth/login", handleLogin(st, tokens, secureCookies))
	mux.HandleFunc("POST /auth/refresh", handleRefresh(st, tokens, secureCookies))
	mux.HandleFunc("POST /auth/logout", handleLogout(st, secureCookies))

	// Protected routes: wrap each handler with requireAuth.
	// chi (Week 3) will let us apply it to a whole group of routes at once.
	authed := requireAuth(tokens)
	mux.Handle("GET /me", authed(handleMe(st)))
	return mux
}
