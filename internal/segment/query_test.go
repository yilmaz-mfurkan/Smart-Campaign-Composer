package segment

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// reference is far in the past, so a query that uses the clock of the database
// instead finds nothing or too much.
var reference = time.Date(2020, 3, 1, 12, 0, 0, 0, time.UTC)

const (
	day  = 24 * time.Hour
	tick = time.Microsecond // the smallest step of a Postgres timestamp
)

type testCustomer struct {
	name     string
	city     string        // Ankara if empty
	signedUp time.Duration // before the reference time, 1000 days if 0
	events   []testEvent
}

type testEvent struct {
	kind   string
	age    time.Duration // before the reference time
	amount string
}

func insertCustomers(t *testing.T, customers []testCustomer) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	db := testdb.New(t)
	for i, c := range customers {
		if c.city == "" {
			c.city = "Ankara"
		}
		if c.signedUp == 0 {
			c.signedUp = 1000 * day
		}
		_, err := db.Exec(ctx, `
			INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
			VALUES ($1, $2, 'Test', $3, $4, $5, true, true, $6)`,
			i+1, c.name, c.city, fmt.Sprintf("+90500%07d", i+1), fmt.Sprintf("%d@example.com", i+1), reference.Add(-c.signedUp))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range c.events {
			if e.amount == "" {
				e.amount = "100"
			}
			_, err := db.Exec(ctx, `INSERT INTO customer_events (customer_id, type, amount, occurred_at) VALUES ($1, $2, $3, $4)`,
				i+1, e.kind, e.amount, reference.Add(-e.age))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return db
}

func matching(t *testing.T, db *pgxpool.Pool, r Rule) []string {
	t.Helper()
	where, args, err := r.Where(reference)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(context.Background(), `SELECT c.first_name FROM customers c WHERE `+where+` ORDER BY c.id`, args...)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func wantMatches(t *testing.T, db *pgxpool.Pool, conditions string, want ...string) {
	t.Helper()
	if got := matching(t, db, mustParse(t, conditions)); !slices.Equal(got, want) {
		t.Errorf("%s\ngot  %q\nwant %q", conditions, got, want)
	}
}

// The most dangerous mistake would be a query without a restriction. A rule that
// was never validated must not select anyone, not even if the error is ignored.
func TestInvalidRuleNeverSelectsAnyone(t *testing.T) {
	db := insertCustomers(t, []testCustomer{{name: "anyone"}})
	unlimited := []condition{{kind: totalSpent}}
	for name, r := range map[string]Rule{
		"never validated":                   {},
		"segment without conditions":        {scope: Segment},
		"conditions without a scope":        {conditions: []condition{{kind: purchased, withinDays: 30}}},
		"unknown scope":                     {scope: "EVERYONE"},
		"unknown condition":                 {scope: Segment, conditions: []condition{{kind: "gender"}}},
		"empty condition":                   {scope: Segment, conditions: []condition{{}}},
		"unknown condition after a valid":   {scope: Segment, conditions: []condition{{kind: city, cities: []string{"Ankara"}}, {}}},
		"spending without a limit":          {scope: Segment, conditions: unlimited},
		"no cities":                         {scope: Segment, conditions: []condition{{kind: city}}},
		"not purchased in the last 0 days":  {scope: Segment, conditions: []condition{{kind: notPurchased}}},
		"all customers, but also a segment": {scope: AllCustomers, conditions: []condition{{kind: purchased, withinDays: 30}}},
	} {
		t.Run(name, func(t *testing.T) {
			where, args, err := r.Where(reference)
			if err == nil {
				t.Errorf("got SQL %q, want an error", where)
			}
			// Somebody ignores the error and continues.
			var selected int
			err = db.QueryRow(context.Background(), `SELECT count(*) FROM customers c WHERE `+where, args...).Scan(&selected)
			if err == nil && selected > 0 {
				t.Errorf("the query selects %d customers", selected)
			}
		})
	}
}

// The same for the error of a failed validation.
func TestIgnoredValidationErrorSelectsNobody(t *testing.T) {
	r, _ := ParseSegment([]byte(`[]`))
	if where, _, err := r.Where(reference); err == nil {
		t.Fatalf("got SQL %q, want an error", where)
	}
}

func TestAllCustomers(t *testing.T) {
	db := insertCustomers(t, []testCustomer{
		{name: "old"},
		{name: "at the reference time"},
		{name: "signed up later", signedUp: -tick},
	})
	all, err := Parse(AllCustomers, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The helper cannot insert this one, because 0 is its default.
	_, err = db.Exec(context.Background(), `UPDATE customers SET signed_up_at = $1 WHERE id = 2`, reference)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := matching(t, db, all), []string{"old", "at the reference time"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Values never become part of the SQL text. Validation would reject this city, so
// the rule is built by hand to test the second line of defence alone.
func TestValuesAreOnlyParameters(t *testing.T) {
	const hostile = `x') OR true --`
	db := insertCustomers(t, []testCustomer{{name: "anyone"}})
	r := Rule{scope: Segment, conditions: []condition{{kind: city, cities: []string{hostile}}}}
	where, _, err := r.Where(reference)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(where, "OR true") {
		t.Errorf("the value is part of the SQL: %s", where)
	}
	if got := matching(t, db, r); len(got) > 0 {
		t.Errorf("got %q, want nobody", got)
	}
}

func TestCity(t *testing.T) {
	db := insertCustomers(t, []testCustomer{
		{name: "istanbul", city: "İstanbul"}, {name: "izmir", city: "İzmir"}, {name: "isparta", city: "Isparta"},
	})
	wantMatches(t, db, `[{"type":"city","in":["Istanbul"]}]`, "istanbul")
	wantMatches(t, db, `[{"type":"city","in":["ısparta","IZMIR"]}]`, "izmir", "isparta")
	wantMatches(t, db, `[{"type":"city","in":["Van"]}]`)
}

// A window starts N days before the reference time, without that exact moment,
// and ends at the reference time. Later events are ignored.
func TestWindowEdges(t *testing.T) {
	at := func(kind string, age time.Duration) []testEvent { return []testEvent{{kind: kind, age: age}} }
	db := insertCustomers(t, []testCustomer{
		{name: "nothing"},
		{name: "bought too early", events: at("purchase", 30*day)},
		{name: "bought first moment", events: at("purchase", 30*day-tick)},
		{name: "bought last moment", events: at("purchase", 0)},
		{name: "bought later", events: at("purchase", -tick)},
		{name: "cart too early", events: at("cart_add", 30*day)},
		{name: "cart first moment", events: at("cart_add", 30*day-tick)},
		{name: "cart later", events: at("cart_add", -tick)},
	})
	wantMatches(t, db, `[{"type":"purchased","within_days":30}]`, "bought first moment", "bought last moment")
	wantMatches(t, db, `[{"type":"not_purchased","within_days":30}]`,
		"nothing", "bought too early", "bought later", "cart too early", "cart first moment", "cart later")
	wantMatches(t, db, `[{"type":"added_to_cart","within_days":30}]`, "cart first moment")
	wantMatches(t, db, `[{"type":"abandoned_cart","within_days":30}]`, "cart first moment")
}

func TestSignedUp(t *testing.T) {
	db := insertCustomers(t, []testCustomer{
		{name: "too early", signedUp: 7 * day},
		{name: "first moment", signedUp: 7*day - tick},
		{name: "last moment", signedUp: tick},
		{name: "later", signedUp: -tick},
	})
	wantMatches(t, db, `[{"type":"signed_up","within_days":7}]`, "first moment", "last moment")
}

func TestAbandonedCart(t *testing.T) {
	db := insertCustomers(t, []testCustomer{
		{name: "bought before", events: []testEvent{{"purchase", 20 * day, ""}, {"cart_add", 10 * day, ""}}},
		{name: "bought after", events: []testEvent{{"cart_add", 20 * day, ""}, {"purchase", 10 * day, ""}}},
		{name: "bought between two carts", events: []testEvent{{"cart_add", 20 * day, ""}, {"purchase", 15 * day, ""}, {"cart_add", 10 * day, ""}}},
		{name: "old cart, bought in window", events: []testEvent{{"cart_add", 40 * day, ""}, {"purchase", 10 * day, ""}}},
		{name: "bought after the reference time", events: []testEvent{{"cart_add", 10 * day, ""}, {"purchase", -tick, ""}}},
	})
	const cart = `[{"type":"abandoned_cart","within_days":30}]`
	wantMatches(t, db, cart, "bought before", "bought between two carts", "bought after the reference time")
	// The other reading of "added to cart but did not purchase".
	wantMatches(t, db, `[{"type":"added_to_cart","within_days":30},{"type":"not_purchased","within_days":30}]`,
		"bought after the reference time")
}

func TestTotalSpentBoundaries(t *testing.T) {
	bought := func(amounts ...string) (events []testEvent) {
		for _, a := range amounts {
			events = append(events, testEvent{"purchase", 10 * day, a})
		}
		return events
	}
	db := insertCustomers(t, []testCustomer{
		{name: "nothing"},
		{name: "only a cart", events: []testEvent{{"cart_add", 10 * day, "5000"}}},
		{name: "0.30 in three parts", events: bought("0.10", "0.10", "0.10")}, // 0.30000000000000004 as a float
		{name: "4999.99", events: bought("4999.99")},
		{name: "5000.00", events: bought("4999.90", "0.10")},
		{name: "5000.01", events: bought("5000.01")},
		{name: "5000 after the reference time", events: []testEvent{{"purchase", -tick, "5000"}}},
		{name: "5000 long ago", events: []testEvent{{"purchase", 900 * day, "5000"}}},
	})
	none := []string{"nothing", "only a cart", "5000 after the reference time"}

	wantMatches(t, db, `[{"type":"total_spent","min":5000}]`, "5000.00", "5000.01", "5000 long ago")
	wantMatches(t, db, `[{"type":"total_spent","min":5000.01}]`, "5000.01")
	wantMatches(t, db, `[{"type":"total_spent","min":4999.99,"max":5000}]`, "4999.99", "5000.00", "5000 long ago")
	wantMatches(t, db, `[{"type":"total_spent","min":4999.99,"max":4999.99}]`, "4999.99")
	wantMatches(t, db, `[{"type":"total_spent","min":0.30,"max":0.3}]`, "0.30 in three parts")
	wantMatches(t, db, `[{"type":"total_spent","min":0.31,"max":4999.98}]`)
	wantMatches(t, db, `[{"type":"total_spent","max":0}]`, none...)
	wantMatches(t, db, `[{"type":"total_spent","max":0.29}]`, none...)
}

// All conditions must be true, and each keeps its own parameters.
func TestConditionsAreJoinedWithAnd(t *testing.T) {
	recent := []testEvent{{"purchase", 5 * day, "600"}, {"cart_add", 1 * day, ""}}
	db := insertCustomers(t, []testCustomer{
		{name: "all", signedUp: 50 * day, events: recent},
		{name: "wrong city", city: "Bursa", signedUp: 50 * day, events: recent},
		{name: "signed up too early", signedUp: 61 * day, events: recent},
		{name: "spent too little", signedUp: 50 * day, events: []testEvent{{"purchase", 5 * day, "400"}, {"cart_add", 1 * day, ""}}},
		{name: "spent too much", signedUp: 50 * day, events: []testEvent{{"purchase", 5 * day, "701"}, {"cart_add", 1 * day, ""}}},
		{name: "bought too early", signedUp: 50 * day, events: []testEvent{{"purchase", 12 * day, "600"}, {"cart_add", 1 * day, ""}}},
		{name: "bought too late", signedUp: 50 * day, events: []testEvent{{"purchase", 2 * day, "600"}, {"cart_add", 1 * day, ""}}},
		{name: "no cart", signedUp: 50 * day, events: recent[:1]},
	})
	wantMatches(t, db, `[
		{"type":"signed_up","within_days":60},
		{"type":"purchased","within_days":10},
		{"type":"not_purchased","within_days":3},
		{"type":"city","in":["Ankara","Van"]},
		{"type":"total_spent","min":500,"max":700},
		{"type":"added_to_cart","within_days":2},
		{"type":"abandoned_cart","within_days":4}]`, "all")
}
