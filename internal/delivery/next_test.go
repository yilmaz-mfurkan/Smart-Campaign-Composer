package delivery

import (
	"context"
	"testing"
	"time"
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
	c, found, err := nextMessage(context.Background(), n.queue, n.limits.limiter, p)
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
		_, found, err := nextMessage(ctx, n.queue, n.limits.limiter, p)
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
	if _, found, err := nextMessage(context.Background(), n.queue, n.limits.limiter, p); err == nil || found {
		t.Fatalf("got found %v, error %v, want an error", found, err)
	}
	n.testPermit()
}
