// Command worker sends the messages of approved campaigns.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/delivery"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "worker"))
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
	providerURL, err := service.RequireEnv("PROVIDER_URL")
	if err != nil {
		return err
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	// The default depends on the number of CPUs. Queries are short and nobody holds
	// a connection while waiting, so a few are enough for all senders.
	config.MaxConns = 10
	// If this process freezes in the middle of a transaction, Postgres ends it. The
	// locks would otherwise stay for as long as the process exists, and the campaign
	// could not complete. A transaction here never waits for anything but Postgres.
	config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "5s"
	// The pool connects on first use, so the process also starts and reports its
	// health while the database is down. It must not depend on ctx: results are
	// still stored after SIGTERM.
	db, err := pgxpool.NewWithConfig(context.Background(), config)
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

	var running sync.WaitGroup
	running.Go(func() { delivery.NewWorker(db, providerURL).Run(ctx) })
	err = service.Serve(ctx, listener, mux)
	// Serve can also end because of an error. The worker must stop in both cases,
	// and store its results before the database is closed.
	stop()
	running.Wait()
	return err
}
