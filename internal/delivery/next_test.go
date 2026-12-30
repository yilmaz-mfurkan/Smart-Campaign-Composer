package delivery

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

type nextTest struct {
	*testQueue
	limits *testLimiter
}

// newNextTest has a half open circuit, so every permit is the only one.
func newNextTest(t *testing.T) *nextTest {
	t.Helper()
	q := newTestQueue(t)
	n := &nextTest{q, &testLimiter{t, q.db, &limiter{q.db}}}
	n.limits.halfOpen()
	return n
}

// testPermit returns a permit that does not expire, however slow the machine is.
// Tests about expiry set their own time.
func (n *nextTest) testPermit() permit {
	n.t.Helper()
	p := n.limits.mustGet("sms")
	if !p.test {
		n.t.Fatal("want a test permit")
	}
	p.requestedAt = time.Now().Add(time.Minute)
	return p
}

func (n *nextTest) next(p permit) (claim, bool) {
	n.t.Helper()
	c, found, err := nextMessage(context.Background(), context.Background(), n.queue, n.limits.limiter, p)
	if err != nil {
		n.t.Fatal(err)
	}
	return c, found
}

// wantGivenBack checks that nothing is sent and that the next request can be the
// test immediately, instead of after 10 seconds.
func (n *nextTest) wantGivenBack(p permit) {
	n.t.Helper()
	if c, found := n.next(p); found {
		n.t.Fatalf("got message %s, want none", c.messageID)
	}
	n.testPermit()
}

func TestPermitIsGivenBackIfNothingIsDue(t *testing.T) {
	n := newNextTest(t)
	n.wantGivenBack(n.testPermit())
}

func TestPermitIsGivenBackIfNothingMayBeSent(t *testing.T) {
	n := newNextTest(t)
	first, second := n.add(1, "sms"), n.add(2, "sms")
	n.exec(`UPDATE customers SET sms_consent = false`)
	n.wantGivenBack(n.testPermit())
	n.wantMessage(first, "skipped", "no_consent")
	n.wantMessage(second, "skipped", "no_consent")
}

// Skipping sends nothing, so the same permit is still good for the next message.
func TestPermitIsUsedForTheNextMessageAfterASkip(t *testing.T) {
	n := newNextTest(t)
	skippedID, id := n.add(1, "sms"), n.add(2, "sms")
	n.exec(`UPDATE messages SET next_attempt_at = now() - interval '1 minute' WHERE id = $1`, skippedID)
	n.exec(`UPDATE customers SET sms_consent = false WHERE id = 1`)

	c, found := n.next(n.testPermit())
	if !found || c.messageID != id {
		t.Fatalf("got message %q, found %v, want %s", c.messageID, found, id)
	}
	n.limits.wantBlocked("sms") // the permit is in use
}

// The permit was too old before a message was claimed.
func TestExpiredPermitClaimsNothing(t *testing.T) {
	n := newNextTest(t)
	id := n.add(1, "sms")
	p := n.testPermit()
	p.requestedAt = time.Now().Add(-2 * permitLifetime)
	n.wantGivenBack(p)
	n.wantMessage(id, "pending", "")
	n.wantAttempts(id)
}

// The permit expired while the message was claimed.
func TestPermitThatExpiresDuringTheClaim(t *testing.T) {
	ctx := context.Background()
	n := newNextTest(t)
	id := n.add(1, "sms")
	tx, err := n.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	p := n.testPermit()
	// Blocks the claim after it has selected the message.
	if _, err := tx.Exec(ctx, `LOCK TABLE messages IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	p.requestedAt = time.Now()
	done := make(chan bool)
	go func() {
		_, found, err := nextMessage(context.Background(), ctx, n.queue, n.limits.limiter, p)
		if err != nil {
			t.Error(err)
		}
		done <- found
	}()
	time.Sleep(2 * permitLifetime) // the slow database
	tx.Rollback(ctx)
	if <-done {
		t.Fatal("got a message with an expired permit")
	}

	// Nothing was sent, so nothing is ambiguous and no budget is used.
	n.wantMessage(id, "pending", "")
	n.wantAttempts(id, "not_sent")
	var failures int
	var ambiguous bool
	n.scan(`SELECT failure_count, has_ambiguous_attempt FROM messages`, nil, &failures, &ambiguous)
	if failures != 0 || ambiguous {
		t.Errorf("got %d failures, ambiguous %v", failures, ambiguous)
	}
	if c, found := n.next(n.testPermit()); !found || c.messageID != id {
		t.Error("the message cannot be claimed again immediately")
	}
}

func TestPermitIsGivenBackIfClaimingFails(t *testing.T) {
	n := newNextTest(t)
	p := n.testPermit()
	n.exec(`ALTER TABLE messages RENAME TO broken`)
	if _, found, err := nextMessage(context.Background(), context.Background(), n.queue, n.limits.limiter, p); err == nil || found {
		t.Fatalf("got found %v, error %v, want an error", found, err)
	}
	n.testPermit()
}

// The channel changes after the permit was granted, while the message is claimed.
func TestChannelIsCheckedAgainAfterTheClaim(t *testing.T) {
	ctx := context.Background()
	rateLimited := Result{Outcome: RateLimited, RetryAfter: time.Minute}
	tests := []struct {
		name     string
		halfOpen bool // the permit is a test
		change   func(l *testLimiter, earlier permit)
		want     bool // the message may be sent
	}{
		{"nothing changed", false, func(*testLimiter, permit) {}, true},
		{"nothing changed during a test", true, func(*testLimiter, permit) {}, true},
		{"another request succeeded", false, func(l *testLimiter, earlier permit) {
			l.mustReport(earlier, Result{Outcome: Accepted})
		}, true},
		{"another request got a 429", false, func(l *testLimiter, earlier permit) {
			l.mustReport(earlier, rateLimited)
		}, false},
		{"another request could not connect", false, func(l *testLimiter, earlier permit) {
			l.mustReport(earlier, Result{Outcome: ConnectionFailed})
		}, false},
		{"the circuit opened", false, func(l *testLimiter, earlier permit) {
			for range failuresToOpen {
				l.mustReport(earlier, Result{Outcome: TemporaryError})
			}
		}, false},
		{"a late 429 arrived during a test", true, func(l *testLimiter, earlier permit) {
			l.mustReport(earlier, rateLimited)
		}, false},
		{"another test started", true, func(l *testLimiter, _ permit) {
			l.pass(testFor)
			l.mustGet("sms")
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := newTestQueue(t)
			l := &testLimiter{t, q.db, &limiter{q.db}}
			id := q.add(1, "sms")
			earlier := l.mustGet("sms")
			if tt.halfOpen {
				l.halfOpen()
			}
			p := l.mustGet("sms")
			p.requestedAt = time.Now().Add(time.Minute) // this test is not about expiry

			// The claim has selected the message and waits for this lock.
			tx, err := q.db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, `LOCK TABLE messages IN SHARE MODE`); err != nil {
				t.Fatal(err)
			}
			done := make(chan bool, 1)
			go func() {
				_, found, err := nextMessage(context.Background(), ctx, q.queue, l.limiter, p)
				if err != nil {
					t.Error(err)
				}
				done <- found
			}()
			q.waitForLock()
			tt.change(l, earlier)
			tx.Rollback(ctx)

			if found := <-done; found != tt.want {
				t.Fatalf("got a message to send: %v, want %v", found, tt.want)
			}
			if tt.want {
				q.wantMessage(id, "sending", "")
				return
			}
			// Nothing was sent, so nothing is ambiguous and no budget is used.
			q.wantMessage(id, "pending", "")
			q.wantAttempts(id, "not_sent")
			var failures int
			var ambiguous bool
			q.scan(`SELECT failure_count, has_ambiguous_attempt FROM messages`, nil, &failures, &ambiguous)
			if failures != 0 || ambiguous {
				t.Errorf("got %d failures, ambiguous %v", failures, ambiguous)
			}
			l.wantBlocked("sms") // giving the permit back did not end the pause
		})
	}
}

// Without this, the message would stay `sending` until its lease expires, and then
// count as ambiguous although nothing was sent.
func TestMessageReturnsToTheQueueIfTheCheckFails(t *testing.T) {
	n := newNextTest(t)
	id := n.add(1, "sms")
	p := n.testPermit()
	n.exec(`ALTER TABLE channel_limits RENAME TO broken`)
	if _, found, err := nextMessage(context.Background(), context.Background(), n.queue, n.limits.limiter, p); err == nil || found {
		t.Fatalf("got found %v, error %v, want an error", found, err)
	}
	n.wantMessage(id, "pending", "")
	n.wantAttempts(id, "not_sent")
}

// The worker stops, or its time is up, while a message is being prepared. The
// cleanup still has to reach the database. Otherwise the message would stay
// `sending`, and later count as ambiguous although nothing was sent.
func TestCleanupWorksAfterCancellation(t *testing.T) {
	tests := []struct {
		name, lock string // what the cancelled query is waiting for
		attempts   []string
	}{
		{"during the claim", `LOCK TABLE messages IN SHARE MODE`, nil},
		{"during the check", `LOCK TABLE channel_limits IN ACCESS EXCLUSIVE MODE`, []string{"not_sent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newNextTest(t)
			id := n.add(1, "sms")
			err := n.cancelWhileWaiting(n.testPermit(), tt.lock, func(unlock func(), _ <-chan error) { unlock() })
			if !errors.Is(err, context.Canceled) {
				t.Errorf("got error %v, want the cancellation", err)
			}
			n.wantMessage(id, "pending", "")
			n.wantAttempts(id, tt.attempts...)
			n.testPermit() // the permit was given back
		})
	}
}

// The database is frozen. The worker must still be able to stop.
func TestCleanupHasATimeLimit(t *testing.T) {
	n := newNextTest(t)
	id := n.add(1, "sms")
	n.cancelWhileWaiting(n.testPermit(), `LOCK TABLE channel_limits IN ACCESS EXCLUSIVE MODE`,
		func(unlock func(), done <-chan error) {
			defer unlock()
			select {
			case err := <-done:
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("got error %v, want a cleanup that ran out of time", err)
				}
			case <-time.After(3 * cleanupTimeout):
				t.Error("the cleanup is still waiting")
			}
		})
	n.wantMessage(id, "pending", "") // this part of the cleanup was possible
}

// cancelWhileWaiting cancels nextMessage while it waits for the lock. Then it calls
// after, which must unlock. done receives the error of nextMessage.
func (n *nextTest) cancelWhileWaiting(p permit, lock string, after func(unlock func(), done <-chan error)) error {
	n.t.Helper()
	tx, err := n.db.Begin(context.Background())
	if err != nil {
		n.t.Fatal(err)
	}
	unlock := sync.OnceFunc(func() { tx.Rollback(context.Background()) })
	defer unlock()
	if _, err := tx.Exec(context.Background(), lock); err != nil {
		n.t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var result error
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, found, err := nextMessage(context.Background(), ctx, n.queue, n.limits.limiter, p)
		if found {
			n.t.Error("got a message after the cancellation")
		}
		result = err
		done <- err
	}()
	n.waitForLock()
	cancel()
	after(unlock, done)
	<-finished
	return result
}

// waitForLock waits until one query is blocked by a lock.
func (q *testQueue) waitForLock() {
	q.t.Helper()
	testdb.WaitFor(q.t, "a query to wait for the lock", func() bool {
		var waiting int
		err := q.db.QueryRow(context.Background(), `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		return err == nil && waiting == 1
	})
}

// The message cannot be returned to the queue in time. That is covered by its lease,
// and it must not keep the channel blocked as well.
func TestPermitIsGivenBackIfTheMessageIsLocked(t *testing.T) {
	n := newNextTest(t)
	n.add(1, "sms")
	p := n.testPermit()
	unlockChannel := n.lock(`LOCK TABLE channel_limits IN ACCESS EXCLUSIVE MODE`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		nextMessage(context.Background(), ctx, n.queue, n.limits.limiter, p)
	}()
	n.waitForLock() // the message is claimed, and the last check is waiting
	unlockMessage := n.lock(`SELECT 1 FROM messages FOR UPDATE`)
	cancel()
	unlockChannel()
	<-done
	n.testPermit()
	unlockMessage()
}

// Skipping can go on for many messages. If the shutdown starts in the meantime, the
// message that is being skipped is finished, and the next one is not claimed.
func TestShutdownWhileSkipping(t *testing.T) {
	n := newNextTest(t)
	skippedID, id := n.add(1, "sms"), n.add(2, "sms")
	n.exec(`UPDATE messages SET next_attempt_at = now() - interval '1 minute' WHERE id = $1`, skippedID)
	n.exec(`UPDATE customers SET sms_consent = false WHERE id = 1`)
	p := n.testPermit()
	unlock := n.lock(`LOCK TABLE customers IN ACCESS EXCLUSIVE MODE`)

	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	found := make(chan bool, 1)
	go func() {
		_, ok, err := nextMessage(ctx, context.Background(), n.queue, n.limits.limiter, p)
		if err != nil {
			t.Error(err)
		}
		found <- ok
	}()
	n.waitForLock()
	shutdown()
	unlock()
	if <-found {
		t.Error("got a message to send after the shutdown started")
	}
	n.wantMessage(skippedID, "skipped", "no_consent")
	n.wantMessage(id, "pending", "")
	n.wantAttempts(id)
	n.testPermit() // the permit was given back
}
