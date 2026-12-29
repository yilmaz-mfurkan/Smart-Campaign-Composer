// Command provider is the mock SMS and email provider.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider"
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
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	defer db.Close()

	var rates provider.Rates
	for name, rate := range map[string]*float64{
		"FAULT_TEMPORARY_ERROR":    &rates.TemporaryError,
		"FAULT_DROPPED_CONNECTION": &rates.DroppedConnection,
		"FAULT_DELAY":              &rates.Delay,
		"FAULT_RATE_LIMIT":         &rates.RateLimit,
	} {
		value := os.Getenv(name)
		if value == "" {
			continue // no faults unless they are configured
		}
		if *rate, err = strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("%s is not a number: %q", name, value)
		}
	}

	mux := http.NewServeMux()
	service.AddHealthRoutes(mux, db.Ping)
	server, err := provider.New(ctx, db, rates)
	if err != nil {
		return err
	}
	server.AddRoutes(mux)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		return err
	}
	return service.Serve(ctx, listener, mux)
}
