package testdb

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Overlap calls f n times in parallel and makes sure that the calls really
// overlap in the database. Starting goroutines together is not enough: the first
// call can be finished before the second one has a connection.
//
// lock is a statement that takes a lock every call has to wait for. It is
// released once all n calls are waiting.
func Overlap(t *testing.T, db *pgxpool.Pool, lock string, n int, f func(i int)) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, lock); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { f(i) })
	}
	WaitFor(t, "all calls to wait for the lock", func() bool {
		// Not inside tx: a transaction only sees the activity of its first look.
		var waiting int
		err := db.QueryRow(ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		return err == nil && waiting == n
	})
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
}

// WaitFor waits until the condition is true, for at most 10 seconds.
func WaitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !condition(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}
