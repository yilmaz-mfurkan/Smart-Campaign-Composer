package seed

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

func TestGenerateIsRepeatable(t *testing.T) {
	reference := time.Date(2026, 1, 1, 12, 0, 0, 123, time.UTC)
	first, second := Generate(reference), Generate(reference)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two runs with the same reference time differ")
	}
	if len(first.Customers) != customerCount {
		t.Fatalf("got %d customers, want %d", len(first.Customers), customerCount)
	}

	// A later reference time moves the dates and changes nothing else.
	later := Generate(reference.Add(day))
	for i := range later.Events {
		later.Events[i].OccurredAt = later.Events[i].OccurredAt.Add(-day)
	}
	if !reflect.DeepEqual(first.Events, later.Events) {
		t.Fatal("events depend on more than the reference time")
	}
}

func TestInsertIfEmptyTwice(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	if inserted, err := InsertIfEmpty(ctx, db); err != nil || !inserted {
		t.Fatalf("first run: inserted=%v err=%v", inserted, err)
	}
	// A change made while using the application must survive a restart.
	if _, err := db.Exec(ctx, `UPDATE customers SET sms_consent = false WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	before := checksum(t, db)

	if inserted, err := InsertIfEmpty(ctx, db); err != nil || inserted {
		t.Fatalf("second run: inserted=%v err=%v", inserted, err)
	}
	if after := checksum(t, db); after != before {
		t.Fatal("the second run changed existing data")
	}

	// New customers must still get a free ID.
	_, err := db.Exec(ctx, `
		INSERT INTO customers (first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
		VALUES ('New', 'Customer', 'Ankara', '+905999999999', 'new@example.com', true, true, now())`)
	if err != nil {
		t.Fatalf("insert after seeding: %v", err)
	}
}

// If a failure left some customers behind, the next start would find them, skip
// seeding and continue with incomplete data.
func TestInterruptedSeedLeavesNothing(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	// Customers are inserted first, so this fails halfway.
	mustExec(t, db, `ALTER TABLE customer_events RENAME TO unavailable`)
	if _, err := InsertIfEmpty(ctx, db); err == nil {
		t.Fatal("seeding succeeded without the events table")
	}
	var customers int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM customers`).Scan(&customers); err != nil {
		t.Fatal(err)
	}
	if customers != 0 {
		t.Fatalf("%d customers were left behind", customers)
	}

	mustExec(t, db, `ALTER TABLE unavailable RENAME TO customer_events`)
	if inserted, err := InsertIfEmpty(ctx, db); err != nil || !inserted {
		t.Fatalf("after recovery: inserted=%v err=%v", inserted, err)
	}
}

// Checked in the database and not only on the generated values, because that is
// what the segment queries read.
func TestNoEventBeforeSignup(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	if _, err := InsertIfEmpty(ctx, db); err != nil {
		t.Fatal(err)
	}

	var events, tooEarly, customers int
	err := db.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE e.occurred_at < c.signed_up_at),
		       count(DISTINCT c.id) FILTER (WHERE e.occurred_at < c.signed_up_at)
		FROM customer_events e JOIN customers c ON c.id = e.customer_id`).Scan(&events, &tooEarly, &customers)
	if err != nil {
		t.Fatal(err)
	}
	if events == 0 {
		t.Fatal("there are no events to check")
	}
	if tooEarly > 0 {
		t.Fatalf("%d events of %d customers happened before the signup", tooEarly, customers)
	}
}

// A rule selects customers by the spelling of the city in our list. A customer
// with any other spelling could never be selected.
func TestEveryCityCanBeSelected(t *testing.T) {
	cities := map[string]bool{}
	for _, c := range Generate(time.Now()).Customers {
		cities[c.City] = true
	}
	for city := range cities {
		rule, err := segment.ParseSegment([]byte(`[{"type":"city","in":["` + city + `"]}]`))
		if err != nil {
			t.Errorf("%s: %v", city, err)
			continue
		}
		stored, err := rule.ConditionsJSON()
		if want := `[{"type":"city","in":["` + city + `"]}]`; err != nil || string(stored) != want {
			t.Errorf("got %s, error %v, want the same spelling as in %s", stored, err, want)
		}
	}
}

// "Added to cart but did not purchase in the last 30 days" has two readings. The
// data must contain customers that tell them apart. Otherwise a wrong rule could
// select the right customers by luck.
func TestDataSeparatesSimilarRules(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	if _, err := InsertIfEmpty(ctx, db); err != nil {
		t.Fatal(err)
	}

	abandonedCart := edgeCasesMatching(t, db, `
		EXISTS (SELECT FROM customer_events a
		        WHERE a.customer_id = c.id AND a.type = 'cart_add' AND a.occurred_at > now() - interval '30 days'
		          AND NOT EXISTS (SELECT FROM customer_events p
		                          WHERE p.customer_id = c.id AND p.type = 'purchase' AND p.occurred_at > a.occurred_at))`)
	cartAndNotPurchased := edgeCasesMatching(t, db, `
		EXISTS (SELECT FROM customer_events a
		        WHERE a.customer_id = c.id AND a.type = 'cart_add' AND a.occurred_at > now() - interval '30 days')
		AND NOT EXISTS (SELECT FROM customer_events p
		                WHERE p.customer_id = c.id AND p.type = 'purchase' AND p.occurred_at > now() - interval '30 days')`)

	tests := []struct {
		name                                  string
		wantAbandoned, wantCartAndNotPurchase bool
	}{
		{"cart, never purchased", true, true},
		{"purchased before the cart addition", true, false},
		{"purchased after the cart addition", false, false},
		{"cart addition outside the window", false, false},
		{"purchase outside the window, cart inside", true, true},
		{"no shopping history", false, false},
	}
	for _, tt := range tests {
		if got := slices.Contains(abandonedCart, tt.name); got != tt.wantAbandoned {
			t.Errorf("%s: abandoned cart = %v, want %v", tt.name, got, tt.wantAbandoned)
		}
		if got := slices.Contains(cartAndNotPurchased, tt.name); got != tt.wantCartAndNotPurchase {
			t.Errorf("%s: cart and not purchased = %v, want %v", tt.name, got, tt.wantCartAndNotPurchase)
		}
	}
}

// edgeCasesMatching returns the names of the edge cases that match a condition.
func edgeCasesMatching(t *testing.T, db *pgxpool.Pool, condition string) []string {
	t.Helper()
	rows, err := db.Query(context.Background(),
		`SELECT c.id FROM customers c WHERE c.id <= $1 AND `+condition, len(edgeCases))
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, id := range ids {
		names = append(names, edgeCases[id-1].name)
	}
	return names
}

func checksum(t *testing.T, db *pgxpool.Pool) (sum string) {
	t.Helper()
	err := db.QueryRow(context.Background(), `
		SELECT md5((SELECT string_agg(c::text, '|' ORDER BY id) FROM customers c)
		        || (SELECT string_agg(e::text, '|' ORDER BY id) FROM customer_events e))`).Scan(&sum)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func mustExec(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := db.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}
