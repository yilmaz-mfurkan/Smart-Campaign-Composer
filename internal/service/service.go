// Package service contains what every long-running program needs: configuration
// from the environment, health checks and an orderly shutdown.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"
)

const (
	// Docker sends SIGKILL 10 seconds after SIGTERM. This must be shorter.
	shutdownTimeout = 8 * time.Second
	readyTimeout    = 2 * time.Second
)

// RequireEnv returns the value of a variable the program cannot run without.
func RequireEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("environment variable %s is not set", name)
	}
	return value, nil
}

// AddHealthRoutes registers /healthz and /readyz.
//
// They answer different questions. /healthz says that the process runs. /readyz
// says that it can do its work now. A database outage makes the service not
// ready, but restarting the process would not help.
func AddHealthRoutes(mux *http.ServeMux, pingDatabase func(context.Context) error) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeStatus(w, http.StatusOK, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		// Shorter than the timeout of the container health check, so a frozen
		// database produces an answer instead of a hanging request.
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := pingDatabase(ctx); err != nil {
			slog.Warn("not ready", "error", err)
			writeStatus(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		writeStatus(w, http.StatusOK, "ready")
	})
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	fmt.Fprintf(w, "{\"status\":%q}\n", status)
}

// Serve handles requests until ctx is cancelled. It then stops accepting new
// connections and returns once the running requests are finished.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Serve blocks, so it runs in its own goroutine. The channel has room for its
	// one result. Without that, the goroutine could never end if nobody received.
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	slog.Info("listening", "address", listener.Addr().String())

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	// ctx is already cancelled, so the shutdown needs a context of its own.
	// Using ctx here would abandon the running requests immediately.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
