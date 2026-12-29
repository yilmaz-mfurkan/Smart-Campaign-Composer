package systemtest

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The application and the provider must not be able to read each other's data.
// This runs against databases created by the same init script as production.
func TestDatabaseIsolation(t *testing.T) {
	const insufficientPrivilege = "42501"

	tests := []struct {
		user, database string
		allowed        bool
	}{
		{"app", "app", true},
		{"provider", "provider", true},
		{"app", "provider", false},
		{"provider", "app", false},
	}
	for _, tt := range tests {
		t.Run(tt.user+" to "+tt.database, func(t *testing.T) {
			config, err := pgx.ParseConfig(os.Getenv("TEST_ADMIN_DATABASE_URL"))
			if err != nil {
				t.Fatal(err)
			}
			config.User, config.Password, config.Database = tt.user, tt.user, tt.database

			conn, err := pgx.ConnectConfig(context.Background(), config)
			if err == nil {
				conn.Close(context.Background())
			}

			if tt.allowed {
				if err != nil {
					t.Fatalf("own database refused: %v", err)
				}
				return
			}
			// Check the exact reason. A wrong password must not look like isolation.
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
				t.Fatalf("got %v, want a refusal with code %s", err, insufficientPrivilege)
			}
		})
	}
}
