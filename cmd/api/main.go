// Command api serves the campaign API and runs the calls of the LLM.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/httpapi"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service"
)

// mockPause makes a text of the mock take about a second, like a fast answer of a
// real model. Otherwise nobody would see that something is being written.
const mockPause = 50 * time.Millisecond

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "api"))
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
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	// The default depends on the number of CPUs. Nobody holds a connection while
	// waiting for the LLM or for a browser, so a few are enough.
	config.MaxConns = 10
	// The pool connects on first use, so the process also starts and reports its
	// health while the database is down. It must not depend on ctx: the end of a call
	// is still stored after SIGTERM.
	db, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return fmt.Errorf("configure database: %w", err)
	}
	defer db.Close()

	model := chooseModel(os.Getenv("ANTHROPIC_API_KEY"), os.Getenv("CLAUDE_MODEL"))
	slog.Info("LLM selected", "llm", model.Provider, "model", model.Name)
	campaigns := campaign.NewService(db, model, slog.Default())
	// At a signal, all calls and streams end at once. Otherwise the running streams
	// would use up the time for the shutdown.
	context.AfterFunc(ctx, campaigns.Stop)

	started := start(ctx, campaigns)
	mux := http.NewServeMux()
	service.AddHealthRoutes(mux, func(ctx context.Context) error {
		if !started.Load() {
			return errors.New("the calls of the last run are not cleaned up yet")
		}
		return db.Ping(ctx)
	})
	routes := http.NewServeMux()
	httpapi.New(campaigns, model.Provider, slog.Default()).AddRoutes(routes)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !started.Load() {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		routes.ServeHTTP(w, r)
	})

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		return err
	}
	err = service.Serve(ctx, listener, mux)
	// Serve can also end because of an error. The end of every call is stored before
	// the database is closed.
	stop()
	campaigns.Close()
	return err
}

// chooseModel is the only place that decides between Claude and the mock, once for
// the life of the process. An error of Claude therefore cannot end in the mock.
func chooseModel(key, claudeModel string) campaign.Model {
	if key = strings.TrimSpace(key); key != "" {
		claudeModel = cmp.Or(strings.TrimSpace(claudeModel), llm.DefaultClaudeModel)
		return campaign.Model{LLM: llm.NewClaude(key, claudeModel, ""), Provider: campaign.Claude, Name: claudeModel}
	}
	return campaign.Model{LLM: llm.Mock{Pause: mockPause}, Provider: campaign.Mock, Name: llm.MockModel}
}

// start ends what the last process has left behind, and tries again until the
// database is there. No request may come before that, because its new call would look
// like an old one.
func start(ctx context.Context, campaigns *campaign.Service) *atomic.Bool {
	var started atomic.Bool
	go func() {
		for ctx.Err() == nil {
			err := campaigns.Start(ctx)
			if err == nil {
				started.Store(true)
				return
			}
			slog.Error("cannot start", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}()
	return &started
}
