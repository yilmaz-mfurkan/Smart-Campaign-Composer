// Package testdb gives every integration test its own migrated database.
//
// Applying the migrations for each test would be slow, so they are applied once
// to a template and each test gets a copy. Tests cannot affect each other, which
// matters because the rate limiter state is global within a database.
package testdb

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/database"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/migrations"
)

const (
	template = "app_template"
	// The template gets its final name only after the migrations succeeded, so a
	// failed migration can never be copied.
	unfinishedTemplate = "app_template_unfinished"

	// Any number works, as long as every test process uses the same one.
	templateLock = 7_201
)

// New returns a pool connected to a new database with an empty schema. The
// database is removed when the test ends.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return Connect(t, NewURL(t, template))
}

// NewEmpty returns the URL of a new database without any tables.
func NewEmpty(t *testing.T) string {
	t.Helper()
	return NewURL(t, "template1")
}

// Connect opens a pool that is closed when the test ends.
func Connect(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	// Enough for the parallel calls of a test on any machine. The default
	// depends on the number of CPUs.
	config.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("testdb: connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// NewURL copies the given template into a new database, owned by the same
// unprivileged user the application uses, and returns its URL.
func NewURL(t *testing.T, from string) string {
	t.Helper()
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL(t))
	if err != nil {
		t.Fatalf("testdb: connect as admin: %v", err)
	}
	defer admin.Close(ctx)

	if from == template {
		if err := ensureTemplate(ctx, admin, appURL(t, unfinishedTemplate)); err != nil {
			t.Fatalf("testdb: create template: %v", err)
		}
	}

	name := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+from+" OWNER app"); err != nil {
		t.Fatalf("testdb: create database: %v", err)
	}
	t.Cleanup(func() {
		admin, err := pgx.Connect(ctx, adminURL(t))
		if err != nil {
			t.Errorf("testdb: connect as admin: %v", err)
			return
		}
		defer admin.Close(ctx)
		// FORCE, because a test may have left connections open on purpose.
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("testdb: drop database: %v", err)
		}
	})
	return appURL(t, name)
}

// ensureTemplate creates the migrated template if it does not exist yet. `go
// test` runs packages as parallel processes, so an advisory lock lets one of them
// create it while the others wait.
func ensureTemplate(ctx context.Context, admin *pgx.Conn, buildURL string) (err error) {
	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)", templateLock); err != nil {
		return err
	}
	defer func() {
		_, unlockErr := admin.Exec(ctx, "SELECT pg_advisory_unlock($1)", templateLock)
		err = errors.Join(err, unlockErr)
	}()

	var exists bool
	err = admin.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", template).Scan(&exists)
	if err != nil || exists {
		return err
	}

	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+unfinishedTemplate); err != nil {
		return err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+unfinishedTemplate+" OWNER app"); err != nil {
		return err
	}
	if err := database.Migrate(ctx, buildURL, migrations.Files); err != nil {
		return err
	}
	_, err = admin.Exec(ctx, "ALTER DATABASE "+unfinishedTemplate+" RENAME TO "+template)
	return err
}

func adminURL(t *testing.T) string {
	t.Helper()
	value := os.Getenv("TEST_ADMIN_DATABASE_URL")
	if value == "" {
		t.Fatal("testdb: TEST_ADMIN_DATABASE_URL is not set, run the tests with `make test`")
	}
	return value
}

func appURL(t *testing.T, name string) string {
	t.Helper()
	u, err := url.Parse(adminURL(t))
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	u.User = url.UserPassword("app", "app")
	u.Path = "/" + name
	return u.String()
}
