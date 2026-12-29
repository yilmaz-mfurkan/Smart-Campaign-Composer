package delivery

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const customers = 100

// testQueue is a queue with one approved campaign and 100 customers who agreed
// to both channels.
type testQueue struct {
	t  *testing.T
	db *pgxpool.Pool
	*queue
	campaign string
}

func newTestQueue(t *testing.T) *testQueue {
	t.Helper()
	db := testdb.New(t)
	q := &testQueue{t: t, db: db, queue: &queue{db}}
	q.exec(`
		INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
		SELECT n, 'Ayşe', 'Yılmaz', 'İzmir', '+90500' || lpad(n::text, 7, '0'), n || '@example.com', true, true, now()
		FROM generate_series(1, $1) n`, customers)
	q.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', 'sending') RETURNING id`, nil, &q.campaign)
	return q
}

func (q *testQueue) exec(sql string, args ...any) {
	q.t.Helper()
	if _, err := q.db.Exec(context.Background(), sql, args...); err != nil {
		q.t.Fatal(err)
	}
}

func (q *testQueue) scan(sql string, args []any, into ...any) {
	q.t.Helper()
	if err := q.db.QueryRow(context.Background(), sql, args...).Scan(into...); err != nil {
		q.t.Fatal(err)
	}
}

// add stores a message for a customer and returns its ID.
func (q *testQueue) add(customer int, channel string) (id string) {
	q.t.Helper()
	q.scan(`
		INSERT INTO messages (campaign_id, customer_id, channel, recipient, subject, body)
		SELECT $1, id, $3, CASE $3 WHEN 'sms' THEN phone ELSE email END,
		       CASE $3 WHEN 'email' THEN 'subject' END, 'hello'
		FROM customers WHERE id = $2 RETURNING id`, []any{q.campaign, customer, channel}, &id)
	return id
}

func (q *testQueue) mustClaim(channel string) claim {
	q.t.Helper()
	c, result, err := q.claim(context.Background(), channel)
	if err != nil || result != claimed {
		q.t.Fatalf("got result %v, error %v, want a claimed message", result, err)
	}
	return c
}

func (q *testQueue) wantClaimResult(channel string, want claimResult) {
	q.t.Helper()
	if _, got, err := q.claim(context.Background(), channel); err != nil || got != want {
		q.t.Fatalf("got claim result %v, error %v, want %v", got, err, want)
	}
}

func (q *testQueue) mustSave(c claim, r Result) {
	q.t.Helper()
	if stored, err := q.save(context.Background(), c, r); err != nil || !stored {
		q.t.Fatalf("got stored %v, error %v, want a stored result", stored, err)
	}
}

// makeDue ends the wait before the next attempt.
func (q *testQueue) makeDue(id string) {
	q.t.Helper()
	q.exec(`UPDATE messages SET next_attempt_at = now() WHERE id = $1`, id)
}

func (q *testQueue) wantMessage(id, status, reason string) {
	q.t.Helper()
	var gotStatus, gotReason string
	q.scan(`SELECT status, coalesce(reason, '') FROM messages WHERE id = $1`, []any{id}, &gotStatus, &gotReason)
	if gotStatus != status || gotReason != reason {
		q.t.Errorf("got status %q, reason %q, want %q, %q", gotStatus, gotReason, status, reason)
	}
}

// wantAttempts compares the outcomes of all attempts, oldest first. An attempt
// without a result is "?".
func (q *testQueue) wantAttempts(id string, want ...string) {
	q.t.Helper()
	var got []string
	q.scan(`
		SELECT coalesce(array_agg(coalesce(outcome, '?') ORDER BY claim_no), '{}')
		FROM message_attempts WHERE message_id = $1`, []any{id}, &got)
	if !slices.Equal(got, want) {
		q.t.Errorf("got attempts %q, want %q", got, want)
	}
}

func TestClaim(t *testing.T) {
	q := newTestQueue(t)
	id := q.add(1, "email")
	q.wantClaimResult("sms", nothingDue)

	got := q.mustClaim("email")
	want := claim{messageID: id, campaignID: q.campaign, no: 1, channel: "email",
		recipient: "1@example.com", subject: "subject", body: "hello"}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// The attempt is stored before anything is sent.
	q.wantMessage(id, "sending", "")
	q.wantAttempts(id, "?")
	q.wantClaimResult("email", nothingDue)
}

// All claims are held between reading the next message and changing it.
func TestParallelClaimsGetDifferentMessages(t *testing.T) {
	q := newTestQueue(t)
	const workers = 10
	for i := range workers {
		q.add(i+1, "sms")
	}
	claims := make([]claim, workers)
	testdb.Overlap(t, q.db, `LOCK TABLE messages IN SHARE MODE`, workers, func(i int) {
		var err error
		if claims[i], _, err = q.claim(context.Background(), "sms"); err != nil {
			t.Error(err)
		}
	})
	seen := map[string]bool{}
	for _, c := range claims {
		seen[c.messageID] = true
	}
	if len(seen) != workers {
		t.Errorf("%d workers claimed %d different messages", workers, len(seen))
	}
}

func TestEveryMessageIsClaimedOnce(t *testing.T) {
	q := newTestQueue(t)
	for i := range customers {
		q.add(i+1, "sms")
	}
	var mu sync.Mutex
	count := map[string]int{}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for {
				c, result, err := q.claim(context.Background(), "sms")
				if err != nil {
					t.Error(err)
				}
				if result != claimed {
					return
				}
				mu.Lock()
				count[c.messageID]++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	repeated := 0
	for _, n := range count {
		if n != 1 {
			repeated++
		}
	}
	if len(count) != customers || repeated != 0 {
		t.Errorf("claimed %d of %d messages, %d of them more than once", len(count), customers, repeated)
	}
}

// A retry has a deadline, and new messages do not. So the retry goes first,
// even if the new messages have been waiting for longer.
func TestDueRetryGoesBeforeNewMessages(t *testing.T) {
	q := newTestQueue(t)
	retry := q.add(1, "sms")
	q.mustSave(q.mustClaim("sms"), Result{Outcome: TemporaryError})
	for i := range 20 {
		q.add(i+2, "sms")
	}
	q.exec(`UPDATE messages SET next_attempt_at = now() - interval '1 hour' WHERE id <> $1`, retry)

	if c := q.mustClaim("sms"); c.messageID == retry {
		t.Error("the retry was claimed before it was due")
	}
	q.makeDue(retry)
	if c := q.mustClaim("sms"); c.messageID != retry {
		t.Error("a new message was claimed before the due retry")
	}
}

// The periodic check ends these messages. Claiming must not depend on it.
func TestMessagePastItsDeadlineIsNotClaimed(t *testing.T) {
	q := newTestQueue(t)
	id := q.add(1, "sms")
	q.mustSave(q.mustClaim("sms"), Result{Outcome: TemporaryError})
	q.exec(`UPDATE messages SET next_attempt_at = now(), retry_deadline = now()`)
	q.wantClaimResult("sms", nothingDue)
	q.wantAttempts(id, "temporary_error")
}

// The deadline counts from the first claim. If every retry moved it, a message
// could be retried after the provider has forgotten its key.
func TestRetryDoesNotMoveTheDeadline(t *testing.T) {
	q := newTestQueue(t)
	id := q.add(1, "sms")
	q.mustSave(q.mustClaim("sms"), Result{Outcome: TemporaryError})
	q.exec(`UPDATE messages SET next_attempt_at = now(), retry_deadline = now() + interval '1 minute'`)
	q.mustClaim("sms")
	var moved bool
	q.scan(`SELECT retry_deadline > now() + interval '1 minute' FROM messages WHERE id = $1`, []any{id}, &moved)
	if moved {
		t.Error("the second claim moved the retry deadline")
	}
}

func TestConsentAndDestinationAreCheckedOnEveryClaim(t *testing.T) {
	changes := []struct{ name, channel, change, reason string }{
		{"no sms consent", "sms", `UPDATE customers SET sms_consent = false`, "no_consent"},
		{"no email consent", "email", `UPDATE customers SET email_consent = false`, "no_consent"},
		{"new phone", "sms", `UPDATE customers SET phone = '+905559999999' WHERE id = 1`, "destination_changed"},
		{"new email", "email", `UPDATE customers SET email = 'new@example.com' WHERE id = 1`, "destination_changed"},
	}
	for _, tt := range changes {
		t.Run(tt.name, func(t *testing.T) {
			q := newTestQueue(t)
			id := q.add(1, tt.channel)
			q.exec(tt.change)
			q.wantClaimResult(tt.channel, skipped)
			q.wantMessage(id, "skipped", tt.reason)
			q.wantAttempts(id)
			q.wantClaimResult(tt.channel, nothingDue)
		})
		t.Run(tt.name+" before a retry", func(t *testing.T) {
			q := newTestQueue(t)
			id := q.add(1, tt.channel)
			q.mustSave(q.mustClaim(tt.channel), Result{Outcome: TemporaryError})
			q.makeDue(id)
			q.exec(tt.change)
			q.wantClaimResult(tt.channel, skipped)
			q.wantMessage(id, "skipped", tt.reason)
			q.wantAttempts(id, "temporary_error")
		})
		// We stop sending, but the first request may have been accepted.
		t.Run(tt.name+" after an ambiguous attempt", func(t *testing.T) {
			q := newTestQueue(t)
			id := q.add(1, tt.channel)
			q.mustSave(q.mustClaim(tt.channel), Result{Outcome: Ambiguous})
			q.makeDue(id)
			q.exec(tt.change)
			q.wantClaimResult(tt.channel, skipped)
			q.wantMessage(id, "unknown", tt.reason)
			q.wantAttempts(id, "ambiguous")
		})
	}
	t.Run("the other channel is not affected", func(t *testing.T) {
		q := newTestQueue(t)
		q.add(1, "email")
		q.exec(`UPDATE customers SET sms_consent = false`)
		q.mustClaim("email")
	})
}

func TestSave(t *testing.T) {
	q := newTestQueue(t)
	id := q.add(1, "sms")
	q.mustSave(q.mustClaim("sms"), Result{Outcome: Ambiguous, Error: "timeout"})
	q.wantMessage(id, "pending", "")
	q.wantClaimResult("sms", nothingDue) // not before the backoff has passed

	q.makeDue(id)
	q.mustSave(q.mustClaim("sms"), Result{Outcome: Accepted, HTTPStatus: 200})
	q.wantMessage(id, "sent", "")
	q.wantAttempts(id, "ambiguous", "accepted")

	var failures, status int
	var errorCode string
	q.scan(`SELECT failure_count FROM messages`, nil, &failures)
	q.scan(`SELECT error FROM message_attempts WHERE claim_no = 1`, nil, &errorCode)
	q.scan(`SELECT http_status FROM message_attempts WHERE claim_no = 2`, nil, &status)
	if failures != 1 || errorCode != "timeout" || status != 200 {
		t.Errorf("got %d failures, error %q, status %d", failures, errorCode, status)
	}
}

// A worker was frozen past its lease. Meanwhile the message was taken over.
func TestResultOfAnOldClaimIsDiscarded(t *testing.T) {
	for _, late := range []Outcome{Accepted, Rejected, Ambiguous, NotSent} {
		t.Run(string(late), func(t *testing.T) {
			q := newTestQueue(t)
			id := q.add(1, "sms")
			old := q.mustClaim("sms")
			q.mustSave(old, Result{Outcome: LeaseExpired})

			check := func(when, status string, attempts ...string) {
				t.Helper()
				stored, err := q.save(context.Background(), old, Result{Outcome: late})
				if err != nil || stored {
					t.Errorf("%s: got stored %v, error %v, want a discarded result", when, stored, err)
				}
				q.wantMessage(id, status, "")
				q.wantAttempts(id, attempts...)
			}
			check("waiting for the retry", "pending", "lease_expired")
			q.makeDue(id)
			current := q.mustClaim("sms")
			check("during the retry", "sending", "lease_expired", "?")
			q.mustSave(current, Result{Outcome: Accepted})
			check("after the retry", "sent", "lease_expired", "accepted")
		})
	}
}

// The worker and the lease check want to store a result at the same moment.
func TestOneAttemptHasOneResult(t *testing.T) {
	q := newTestQueue(t)
	id := q.add(1, "sms")
	c := q.mustClaim("sms")
	stored := make([]bool, 2)
	testdb.Overlap(t, q.db, `SELECT 1 FROM messages FOR UPDATE`, 2, func(i int) {
		var err error
		if stored[i], err = q.save(context.Background(), c, Result{Outcome: []Outcome{Accepted, LeaseExpired}[i]}); err != nil {
			t.Error(err)
		}
	})
	if stored[0] == stored[1] {
		t.Fatalf("got stored %v, want exactly one", stored)
	}
	if stored[0] {
		q.wantMessage(id, "sent", "")
		q.wantAttempts(id, "accepted")
	} else {
		q.wantMessage(id, "pending", "")
		q.wantAttempts(id, "lease_expired")
	}
}

// Every response is lost, or the provider is unavailable after one lost response.
func TestBudgetEndsWithTheHonestStatus(t *testing.T) {
	tests := []struct {
		name, status string
		first, rest  Outcome
	}{
		{"never accepted", "failed", TemporaryError, TemporaryError},
		{"every result ambiguous", "unknown", Ambiguous, Ambiguous},
		{"one ambiguous result, then only 503", "unknown", Ambiguous, TemporaryError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := newTestQueue(t)
			id := q.add(1, "sms")
			for i := range maxFailures {
				outcome := tt.rest
				if i == 0 {
					outcome = tt.first
				}
				q.makeDue(id)
				q.mustSave(q.mustClaim("sms"), Result{Outcome: outcome})
			}
			q.wantMessage(id, tt.status, "retries_exhausted")
			q.makeDue(id)
			q.wantClaimResult("sms", nothingDue)
			var attempts int
			q.scan(`SELECT count(*) FROM message_attempts WHERE message_id = $1`, []any{id}, &attempts)
			if attempts != maxFailures {
				t.Errorf("got %d attempts, want %d", attempts, maxFailures)
			}
		})
	}
}
