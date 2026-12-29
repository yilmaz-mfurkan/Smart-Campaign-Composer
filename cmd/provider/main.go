// Command provider is the mock SMS and email provider. So far it only has health checks.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "provider"))
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL, err := service.RequireEnv("DATABASE_URL")
	if err != nil {
		return err
	}
	// The pool connects on first use, so the process also starts and reports its
	// health while the database is down.
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	defer db.Close()

	mux := http.NewServeMux()
	service.AddHealthRoutes(mux, db.Ping)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		return err
	}
	return service.Serve(ctx, listener, mux)
}
