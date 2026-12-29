package delivery

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// Every parallel call of a test waits for this lock.
const lockLimits = `SELECT 1 FROM channel_limits FOR UPDATE`

type testLimiter struct {
	t  *testing.T
	db *pgxpool.Pool
	*limiter
}

func newTestLimiter(t *testing.T) *testLimiter {
	t.Helper()
	db := testdb.New(t)
	return &testLimiter{t, db, &limiter{db}}
}

// pass moves every stored time into the past, as if the duration had passed.
func (l *testLimiter) pass(d time.Duration) {
	l.t.Helper()
	_, err := l.db.Exec(context.Background(), `
		UPDATE channel_limits
		SET next_slot = next_slot - $1::interval, cooldown_until = cooldown_until - $1::interval,
		    circuit_open_until = circuit_open_until - $1::interval`, d)
	if err != nil {
		l.t.Fatal(err)
	}
}

// try requests a permit when the last slot is certainly over.
func (l *testLimiter) try(channel string) (permit, bool) {
	l.t.Helper()
	l.pass(20 * time.Millisecond)
	p, granted, err := l.request(context.Background(), channel)
	if err != nil {
		l.t.Fatal(err)
	}
	return p, granted
}

func (l *testLimiter) mustGet(channel string) permit {
	l.t.Helper()
	p, granted := l.try(channel)
	if !granted {
		l.t.Fatalf("got no permit for %s", channel)
	}
	return p
}

func (l *testLimiter) wantBlocked(channel string) {
	l.t.Helper()
	if _, granted := l.try(channel); granted {
		l.t.Fatalf("got a permit for %s, want none", channel)
	}
}

func (l *testLimiter) mustReport(p permit, r Result) {
	l.t.Helper()
	if err := l.report(context.Background(), p, r); err != nil {
		l.t.Fatal(err)
	}
}

func (l *testLimiter) fail(channel string, times int) {
	l.t.Helper()
	for range times {
		l.mustReport(l.mustGet(channel), Result{Outcome: TemporaryError})
	}
}

// halfOpen opens the circuit of the sms channel and lets the pause pass.
func (l *testLimiter) halfOpen() {
	l.t.Helper()
	l.fail("sms", failuresToOpen)
	l.pass(openFor)
}

// The gap is measured by the database, for every permit it really granted.
func TestPermitsAreEvenlySpaced(t *testing.T) {
	ctx := context.Background()
	l := newTestLimiter(t)
	for _, sql := range []string{
		`CREATE TABLE slots (at timestamptz)`,
		`CREATE FUNCTION log_slot() RETURNS trigger LANGUAGE plpgsql AS
			'BEGIN INSERT INTO slots VALUES (NEW.next_slot); RETURN NULL; END'`,
		`CREATE TRIGGER log_slot AFTER UPDATE OF next_slot ON channel_limits
			FOR EACH ROW EXECUTE FUNCTION log_slot()`,
	} {
		if _, err := l.db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	end := time.Now().Add(500 * time.Millisecond)
	for range 10 {
		wg.Go(func() {
			for time.Now().Before(end) {
				if _, _, err := l.request(ctx, "sms"); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()

	var permits, tooClose int
	err := l.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE gap < interval '10.526 ms')
		FROM (SELECT at - lag(at) OVER (ORDER BY at) AS gap FROM slots) s`).Scan(&permits, &tooClose)
	if err != nil {
		t.Fatal(err)
	}
	if permits < 5 || tooClose > 0 {
		t.Errorf("%d of %d permits came too early", tooClose, permits)
	}
}

func TestChannelsHaveSeparateSlots(t *testing.T) {
	l := newTestLimiter(t)
	for _, channel := range []string{"sms", "email"} {
		if _, granted, err := l.request(context.Background(), channel); err != nil || !granted {
			t.Errorf("%s: got granted %v, error %v", channel, granted, err)
		}
	}
}

// The clock starts before the query. Otherwise a permit that was stuck in a slow
// database would look fresh, and could be used together with many newer ones.
func TestPermitIsExpiredAfterASlowQuery(t *testing.T) {
	ctx := context.Background()
	l := newTestLimiter(t)
	if (permit{requestedAt: time.Now()}).expired() {
		t.Error("a new permit is already expired")
	}

	tx, err := l.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, lockLimits); err != nil {
		t.Fatal(err)
	}
	var p permit
	var granted bool
	var wg sync.WaitGroup
	requesting := make(chan struct{})
	wg.Go(func() {
		close(requesting)
		p, granted, err = l.request(ctx, "sms")
	})
	<-requesting
	time.Sleep(2 * permitLifetime) // the slow database
	tx.Rollback(ctx)
	wg.Wait()
	if err != nil || !granted {
		t.Fatalf("got granted %v, error %v", granted, err)
	}
	if !p.expired() {
		t.Error("the permit is still valid")
	}
}

func TestRateLimitedPausesOneChannel(t *testing.T) {
	l := newTestLimiter(t)
	l.mustReport(l.mustGet("sms"), Result{Outcome: RateLimited, RetryAfter: 10 * time.Second})
	l.pass(8 * time.Second)
	l.wantBlocked("sms")
	l.mustGet("email")
	l.pass(2 * time.Second)
	l.mustGet("sms")
}

// The channel waits for the latest end. The pauses are not added together.
func TestParallelRateLimitsDoNotAddUp(t *testing.T) {
	l := newTestLimiter(t)
	p := l.mustGet("sms")
	pauses := []time.Duration{10 * time.Second, 60 * time.Second, 20 * time.Second}
	testdb.Overlap(t, l.db, lockLimits, len(pauses), func(i int) {
		if err := l.report(context.Background(), p, Result{Outcome: RateLimited, RetryAfter: pauses[i]}); err != nil {
			t.Error(err)
		}
	})
	l.mustReport(p, Result{Outcome: RateLimited, RetryAfter: time.Second}) // does not shorten the pause
	l.pass(55 * time.Second)
	l.wantBlocked("sms")
	l.pass(5 * time.Second)
	l.mustGet("sms")
}

// The provider is not there. That is short and says nothing about the messages.
func TestFailedConnectionPausesWithoutOpeningTheCircuit(t *testing.T) {
	l := newTestLimiter(t)
	for range 2 * failuresToOpen {
		p := l.mustGet("sms")
		l.mustReport(p, Result{Outcome: ConnectionFailed})
		l.wantBlocked("sms")
		l.pass(connectionPause)
	}
	if p := l.mustGet("sms"); p.test {
		t.Error("failed connections opened the circuit")
	}
}

func TestCircuitOpensAfterFailuresInARow(t *testing.T) {
	l := newTestLimiter(t)
	l.fail("sms", failuresToOpen-1)
	l.mustReport(l.mustGet("sms"), Result{Outcome: Accepted})
	l.fail("sms", failuresToOpen-1)
	if p := l.mustGet("sms"); p.test {
		t.Fatal("the circuit opened although a success was in between")
	}

	l.mustReport(l.mustGet("sms"), Result{Outcome: Ambiguous})
	l.wantBlocked("sms")
	l.mustGet("email")
	l.pass(openFor - 5*time.Second)
	l.wantBlocked("sms")
	l.pass(5 * time.Second)
	if p := l.mustGet("sms"); !p.test {
		t.Error("the first permit after the pause is not a test")
	}
}

func TestParallelFailuresAreAllCounted(t *testing.T) {
	l := newTestLimiter(t)
	p := l.mustGet("sms")
	testdb.Overlap(t, l.db, lockLimits, failuresToOpen, func(int) {
		if err := l.report(context.Background(), p, Result{Outcome: TemporaryError}); err != nil {
			t.Error(err)
		}
	})
	l.wantBlocked("sms")
}

func TestOnlyOneTestRequest(t *testing.T) {
	l := newTestLimiter(t)
	l.halfOpen()
	l.pass(time.Second) // the slot is free as well
	var mu sync.Mutex
	granted := 0
	testdb.Overlap(t, l.db, lockLimits, 10, func(int) {
		_, ok, err := l.request(context.Background(), "sms")
		if err != nil {
			t.Error(err)
		}
		if ok {
			mu.Lock()
			granted++
			mu.Unlock()
		}
	})
	if granted != 1 {
		t.Errorf("got %d permits, want 1", granted)
	}
	l.wantBlocked("sms") // until the result of the test is known
}

func TestResultOfTheTestRequest(t *testing.T) {
	for _, outcome := range []Outcome{Accepted, Rejected, KeyConflict} {
		t.Run(string(outcome)+" resumes", func(t *testing.T) {
			l := newTestLimiter(t)
			l.halfOpen()
			l.mustReport(l.mustGet("sms"), Result{Outcome: outcome})
			for range 3 {
				if p := l.mustGet("sms"); p.test {
					t.Error("still testing")
				}
			}
		})
	}
	t.Run("rate_limited resumes after its pause", func(t *testing.T) {
		l := newTestLimiter(t)
		l.halfOpen()
		l.mustReport(l.mustGet("sms"), Result{Outcome: RateLimited, RetryAfter: 20 * time.Second})
		l.pass(15 * time.Second)
		l.wantBlocked("sms")
		l.pass(5 * time.Second)
		if p := l.mustGet("sms"); p.test {
			t.Error("still testing")
		}
	})
	for _, outcome := range []Outcome{TemporaryError, Ambiguous, ConnectionFailed} {
		t.Run(string(outcome)+" pauses again", func(t *testing.T) {
			l := newTestLimiter(t)
			l.halfOpen()
			l.mustReport(l.mustGet("sms"), Result{Outcome: outcome})
			l.pass(openFor - 5*time.Second)
			l.wantBlocked("sms")
			l.pass(5 * time.Second)
			if p := l.mustGet("sms"); !p.test {
				t.Error("want another test")
			}
		})
	}
	t.Run("no result allows another test", func(t *testing.T) {
		l := newTestLimiter(t)
		l.halfOpen()
		l.mustGet("sms") // the worker crashes
		l.pass(testFor - 5*time.Second)
		l.wantBlocked("sms")
		l.pass(5 * time.Second)
		if p := l.mustGet("sms"); !p.test {
			t.Error("want another test")
		}
	})
}

// Requests from before the pause say nothing about the provider now.
func TestLateResultsDoNotChangeTheCircuit(t *testing.T) {
	late := []Outcome{Accepted, Rejected, TemporaryError, Ambiguous, ConnectionFailed, NotSent}
	for _, outcome := range late {
		t.Run(string(outcome), func(t *testing.T) {
			l := newTestLimiter(t)
			old := l.mustGet("sms")
			l.fail("sms", failuresToOpen)
			l.mustReport(old, Result{Outcome: outcome})
			l.pass(openFor - 5*time.Second)
			l.wantBlocked("sms") // a success did not close it
			l.mustReport(old, Result{Outcome: outcome})
			l.pass(5 * time.Second)
			test := l.mustGet("sms") // a failure did not extend the pause
			l.mustReport(old, Result{Outcome: outcome})
			l.wantBlocked("sms") // the running test decides

			l.mustReport(test, Result{Outcome: Accepted})
			for range failuresToOpen {
				l.mustReport(old, Result{Outcome: outcome})
			}
			if p := l.mustGet("sms"); p.test {
				t.Error("late results opened the circuit again")
			}
		})
	}
}

// The worker with the first test was frozen, and a second test is running.
func TestLateTestResultDoesNotChangeTheCircuit(t *testing.T) {
	for _, outcome := range []Outcome{Accepted, TemporaryError, ConnectionFailed, NotSent} {
		t.Run(string(outcome), func(t *testing.T) {
			l := newTestLimiter(t)
			l.halfOpen()
			first := l.mustGet("sms")
			l.pass(testFor)
			second := l.mustGet("sms")
			l.mustReport(first, Result{Outcome: outcome})
			l.wantBlocked("sms")
			l.mustReport(second, Result{Outcome: Accepted})
			l.mustGet("sms")
		})
	}
}

// A worker was frozen while it could not connect. Since then a test request has
// shown that the provider is back.
func TestLateFailedConnectionDoesNotPauseAgain(t *testing.T) {
	l := newTestLimiter(t)
	old := l.mustGet("sms")
	l.halfOpen()
	l.mustReport(l.mustGet("sms"), Result{Outcome: Accepted})
	l.mustReport(old, Result{Outcome: ConnectionFailed})
	l.mustGet("sms")
}

// Retry-After is an instruction and not a guess about the provider's health.
func TestLateRateLimitStillPauses(t *testing.T) {
	l := newTestLimiter(t)
	old := l.mustGet("sms")
	l.fail("sms", failuresToOpen)
	l.mustReport(old, Result{Outcome: RateLimited, RetryAfter: time.Minute})
	l.pass(openFor + 5*time.Second)
	l.wantBlocked("sms")
	l.pass(time.Minute - openFor)
	l.mustGet("sms")
}

func TestUnusedTestPermitIsGivenBack(t *testing.T) {
	l := newTestLimiter(t)
	l.halfOpen()
	unused := l.mustGet("sms")
	l.mustReport(unused, Result{Outcome: NotSent})
	next := l.mustGet("sms")
	if !next.test {
		t.Error("giving the permit back closed the circuit")
	}
	// Giving it back twice does not free the test of somebody else.
	l.mustReport(unused, Result{Outcome: NotSent})
	l.wantBlocked("sms")
}
