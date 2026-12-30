package campaign

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

var reference = time.Date(2020, 3, 1, 12, 0, 0, 0, time.UTC)

// testCampaign is a campaign in a database with 10 customers: 1 to 6 live in
// Ankara and 7 to 10 in Bursa. Odd ones agreed to SMS, and 1 to 3 to email.
type testCampaign struct {
	t  *testing.T
	db *pgxpool.Pool
	id string
}

func newTestCampaign(t *testing.T) *testCampaign {
	t.Helper()
	c := &testCampaign{t: t, db: testdb.New(t)}
	c.exec(insertCustomers, 1, 10, reference.Add(-24*time.Hour))
	c.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', 'review') RETURNING id`, nil, &c.id)
	return c
}

const insertCustomers = `
	INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
	SELECT n, 'First' || n, 'Last' || n, CASE WHEN n <= 6 THEN 'Ankara' ELSE 'Bursa' END,
	       '+90500' || lpad(n::text, 7, '0'), n || '@example.com', n % 2 = 1, n <= 3, $3
	FROM generate_series($1::int, $2::int) n`

func (c *testCampaign) exec(sql string, args ...any) {
	c.t.Helper()
	if _, err := c.db.Exec(context.Background(), sql, args...); err != nil {
		c.t.Fatal(err)
	}
}

func (c *testCampaign) scan(sql string, args []any, into ...any) {
	c.t.Helper()
	if err := c.db.QueryRow(context.Background(), sql, args...).Scan(into...); err != nil {
		c.t.Fatal(err)
	}
}

func (c *testCampaign) create(rule segment.Rule) (s Snapshot, err error) {
	ctx := context.Background()
	err = pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		s, err = CreateSnapshot(ctx, tx, c.id, rule, 7, reference)
		return err
	})
	return s, err
}

func (c *testCampaign) mustCreate(rule segment.Rule) Snapshot {
	c.t.Helper()
	s, err := c.create(rule)
	if err != nil {
		c.t.Fatal(err)
	}
	return s
}

// members counts the stored customers of a snapshot.
func (c *testCampaign) members(snapshotID int64) (a Audience) {
	c.t.Helper()
	c.scan(`SELECT count(*), count(*) FILTER (WHERE sms_consent), count(*) FILTER (WHERE email_consent)
		FROM snapshot_members WHERE snapshot_id = $1`, []any{snapshotID}, &a.Matched, &a.SMS, &a.Email)
	return a
}

func (c *testCampaign) wantNoSnapshot() {
	c.t.Helper()
	var snapshots, members int
	c.scan(`SELECT (SELECT count(*) FROM audience_snapshots), (SELECT count(*) FROM snapshot_members)`, nil, &snapshots, &members)
	if snapshots != 0 || members != 0 {
		c.t.Errorf("%d snapshots with %d members were stored", snapshots, members)
	}
}

func rule(t *testing.T, scope, conditions string) segment.Rule {
	t.Helper()
	r, err := segment.Parse(scope, []byte(conditions))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ankara(t *testing.T) segment.Rule {
	return rule(t, segment.Segment, `[{"type":"city","in":["Ankara"]}]`)
}

func TestCreateSnapshot(t *testing.T) {
	c := newTestCampaign(t)
	// Signed up after the reference time, so the audience does not know them. Counting
	// them would make the share smaller and could hide the large audience warning.
	c.exec(insertCustomers, 11, 12, reference.Add(time.Second))
	want := Audience{Customers: 10, Matched: 6, SMS: 3, Email: 3}

	s := c.mustCreate(ankara(t))
	if s.Audience != want || s.RuleVersion != 7 || !s.ReferenceTime.Equal(reference) {
		t.Errorf("got %+v, want the audience %+v", s, want)
	}

	var stored Snapshot
	c.scan(`SELECT s.id, s.rule_version, s.reference_time, s.customer_count, s.matched_count, s.sms_count, s.email_count
		FROM campaigns c JOIN audience_snapshots s ON s.id = c.current_snapshot_id WHERE c.id = $1`, []any{c.id},
		&stored.ID, &stored.RuleVersion, &stored.ReferenceTime, &stored.Customers, &stored.Matched, &stored.SMS, &stored.Email)
	stored.ReferenceTime = stored.ReferenceTime.UTC()
	if stored != s {
		t.Errorf("the current snapshot is %+v, want %+v", stored, s)
	}

	// The values that will be in the messages, for exactly these customers.
	var correct int
	c.scan(`SELECT count(*) FROM snapshot_members m JOIN customers c ON c.id = m.customer_id
		WHERE m.snapshot_id = $1 AND c.city = 'Ankara'
		  AND (m.first_name, m.last_name, m.city, m.sms_consent, m.email_consent)
		    = (c.first_name, c.last_name, c.city, c.sms_consent, c.email_consent)`, []any{s.ID}, &correct)
	if got := c.members(s.ID).Matched; got != 6 || correct != 6 {
		t.Errorf("%d members, %d of them correct, want 6", got, correct)
	}

	counted, err := CountAudience(context.Background(), c.db, ankara(t), reference)
	if err != nil || counted != want {
		t.Errorf("counted %+v, error %v, want %+v", counted, err, want)
	}
}

func TestSnapshotOfEmptyAudience(t *testing.T) {
	c := newTestCampaign(t)
	nobody := rule(t, segment.Segment, `[{"type":"city","in":["Van"]}]`)
	if s := c.mustCreate(nobody); s.Audience != (Audience{Customers: 10}) {
		t.Errorf("got %+v, want 10 customers and no match", s.Audience)
	}
}

// Rule{} was never validated. It must not become an audience, and above all not
// one with everybody in it.
func TestNoAudienceWithoutValidRule(t *testing.T) {
	c := newTestCampaign(t)
	if s, err := c.create(segment.Rule{}); err == nil {
		t.Errorf("got a snapshot %+v, want an error", s)
	}
	c.wantNoSnapshot()
	if a, err := CountAudience(context.Background(), c.db, segment.Rule{}, reference); err == nil || a.Matched != 0 {
		t.Errorf("counted %+v, error %v, want an error", a, err)
	}
}

// whileCreating makes a change that is committed in the middle of creating a
// snapshot: after the audience was read, and before the snapshot is stored.
func (c *testCampaign) whileCreating(change func()) (Snapshot, error) {
	c.t.Helper()
	ctx := context.Background()
	c.exec(`CREATE FUNCTION wait() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_advisory_xact_lock(1); RETURN NEW; END $$`)
	c.exec(`CREATE TRIGGER wait BEFORE INSERT ON audience_snapshots FOR EACH ROW EXECUTE FUNCTION wait()`)
	lock, err := c.db.Begin(ctx)
	if err != nil {
		c.t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		c.t.Fatal(err)
	}

	type result struct {
		s   Snapshot
		err error
	}
	done := make(chan result, 1)
	r := rule(c.t, segment.AllCustomers, "")
	go func() {
		s, err := c.create(r)
		done <- result{s, err}
	}()
	testdb.WaitFor(c.t, "the snapshot to be interrupted", func() bool {
		if len(done) > 0 {
			return true // it failed before, which the test will report
		}
		var waiting bool
		err := c.db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting)
		return err == nil && waiting
	})
	change()
	if err := lock.Commit(ctx); err != nil {
		c.t.Fatal(err)
	}
	got := <-done
	return got.s, got.err
}

// The number of customers, the matched ones and the members describe one state of
// the database, even if customers change in the meantime.
func TestSnapshotIsOneDatabaseState(t *testing.T) {
	c := newTestCampaign(t)
	s, err := c.whileCreating(func() {
		c.exec(insertCustomers, 11, 15, reference.Add(-time.Hour))
		c.exec(`UPDATE customers SET first_name = 'Changed', sms_consent = NOT sms_consent, email_consent = true`)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Audience{Customers: 10, Matched: 10, SMS: 5, Email: 3}
	if s.Audience != want {
		t.Errorf("got %+v, want %+v", s.Audience, want)
	}
	if got := c.members(s.ID); got.Matched != want.Matched || got.SMS != want.SMS || got.Email != want.Email {
		t.Errorf("the members are %+v, but the counts are %+v", got, want)
	}
	var changed int
	c.scan(`SELECT count(*) FROM snapshot_members WHERE first_name = 'Changed'`, nil, &changed)
	if changed > 0 {
		t.Errorf("%d members have a name from after the snapshot", changed)
	}
}

// A customer who is deleted in the meantime cannot be a member. The snapshot then
// fails as a whole and can be repeated.
func TestSnapshotOfDeletedCustomerLeavesNothing(t *testing.T) {
	c := newTestCampaign(t)
	if s, err := c.whileCreating(func() { c.exec(`DELETE FROM customers WHERE id = 1`) }); err == nil {
		t.Errorf("got snapshot %+v, want an error", s)
	}
	c.wantNoSnapshot()
}

// The interruption above happens at one moment. Here customers sign up all the
// time, so a gap between any two parts would be found as well.
func TestSnapshotsDuringSignups(t *testing.T) {
	c := newTestCampaign(t)
	ctx, stop := context.WithCancel(context.Background())
	var signups atomic.Int64
	done := make(chan error, 1)
	go func() {
		for id := 11; ctx.Err() == nil; id++ {
			if _, err := c.db.Exec(context.Background(), insertCustomers, id, id, reference); err != nil {
				done <- err
				return
			}
			signups.Add(1)
		}
		done <- nil
	}()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	everybody := rule(t, segment.AllCustomers, "")
	for range 20 {
		before := signups.Load()
		testdb.WaitFor(t, "another signup", func() bool { return signups.Load() > before })
		s := c.mustCreate(everybody)
		if members := c.members(s.ID); s.Customers != s.Matched || members.Matched != s.Matched || members.SMS != s.SMS {
			t.Fatalf("got counts %+v and members %+v, want one state", s.Audience, members)
		}
	}
}

// The number of matched customers stays the same here, but not the people.
func TestCompareSnapshots(t *testing.T) {
	c := newTestCampaign(t)
	ctx := context.Background()
	before := c.mustCreate(ankara(t))
	c.exec(`UPDATE customers SET city = 'Bursa' WHERE id IN (1, 2)`)
	c.exec(`UPDATE customers SET city = 'Ankara' WHERE id IN (7, 8)`)
	// Consent changes the counts per channel, but not who matches.
	c.exec(`UPDATE customers SET sms_consent = false`)
	after := c.mustCreate(ankara(t))
	empty := c.mustCreate(rule(t, segment.Segment, `[{"type":"city","in":["Van"]}]`))

	tests := []struct {
		name           string
		from, to       Snapshot
		added, removed int
	}{
		{"same size, other people", before, after, 2, 2},
		{"the other direction", after, before, 2, 2},
		{"no change", after, after, 0, 0},
		{"from nobody", empty, after, 6, 0},
		{"to nobody", before, empty, 0, 6},
	}
	for _, tt := range tests {
		added, removed, err := CompareSnapshots(ctx, c.db, tt.from.ID, tt.to.ID)
		if err != nil || added != tt.added || removed != tt.removed {
			t.Errorf("%s: got +%d -%d, error %v, want +%d -%d", tt.name, added, removed, err, tt.added, tt.removed)
		}
	}
}

func TestSnapshotExpiry(t *testing.T) {
	s := Snapshot{ReferenceTime: reference}
	for age, want := range map[time.Duration]bool{
		0:                                false,
		15*time.Minute - time.Nanosecond: false,
		15 * time.Minute:                 true,
		24 * time.Hour:                   true,
	} {
		if got := s.Expired(reference.Add(age)); got != want {
			t.Errorf("after %v: expired = %v, want %v", age, got, want)
		}
	}
	// A snapshot that was never created cannot be approved either.
	if !(Snapshot{}).Expired(reference) {
		t.Error("an empty snapshot is not expired")
	}
}
