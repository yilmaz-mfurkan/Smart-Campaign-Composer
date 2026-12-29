// Command setup prepares the application database and exits. It runs before the
// api and the workers on every start and is safe to repeat.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/database"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/seed"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "setup"))
	if err := run(); err != nil {
		slog.Error("setup failed", "error", err)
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
	if err := database.Migrate(ctx, databaseURL, migrations.Files); err != nil {
		return err
	}
	slog.Info("migrations are up to date")

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	defer db.Close()

	inserted, err := seed.InsertIfEmpty(ctx, db)
	if err != nil {
		return err
	}
	if inserted {
		slog.Info("demo data inserted")
	} else {
		slog.Info("customers already exist, demo data skipped")
	}
	return nil
}
