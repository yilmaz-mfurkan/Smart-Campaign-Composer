package delivery

import (
	"context"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// mustChange runs one check and compares how many rows it changed.
func (w *testWorker) mustChange(want int, check func(context.Context) (int, error)) {
	w.t.Helper()
	got, err := check(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	if got != want {
		w.t.Errorf("changed %d rows, want %d", got, want)
	}
}

// The worker crashed after the provider accepted the message. Nobody stored the
// result, so the next attempt must use the same key.
func TestCrashAfterAcceptance(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	c, _ := w.prepare()
	if r := w.worker.provider.send(context.Background(), c); r.Outcome != Accepted {
		t.Fatalf("got %+v", r)
	}

	w.mustChange(0, w.worker.expireLeases) // the lease is still valid
	w.wantMessage(id, "sending", "")
	w.exec(`UPDATE messages SET lease_until = now()`)
	w.mustChange(1, w.worker.expireLeases)
	w.wantMessage(id, "pending", "")
	w.wantClaimResult("sms", nothingDue) // there is a backoff

	w.deliver(1)
	w.wantMessage(id, "sent", "")
	w.wantAttempts(id, "lease_expired", "accepted")
	w.wantAtProvider(id, 2, true)
}

func TestExpiredLeasesUseTheBudget(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	for range maxFailures {
		w.prepare()
		w.exec(`UPDATE messages SET lease_until = now()`)
		w.mustChange(1, w.worker.expireLeases)
	}
	w.wantMessage(id, "unknown", "retries_exhausted")
}

// Several workers find the same expired lease.
func TestParallelLeaseChecksCountOnce(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	w.prepare()
	w.exec(`UPDATE messages SET lease_until = now()`)
	changed := make([]int, 5)
	testdb.Overlap(t, w.db, `SELECT 1 FROM messages FOR UPDATE`, len(changed), func(i int) {
		var err error
		if changed[i], err = w.worker.expireLeases(context.Background()); err != nil {
			t.Error(err)
		}
	})
	sum := 0
	for _, n := range changed {
		sum += n
	}
	var failures int
	w.scan(`SELECT failure_count FROM messages WHERE id = $1`, []any{id}, &failures)
	if sum != 1 || failures != 1 {
		t.Errorf("%d checks changed the message, %d failures, want 1 and 1", sum, failures)
	}
}

func TestPassedDeadlines(t *testing.T) {
	w := newTestWorker(t)
	refused, ambiguous, fresh, inFlight := w.add(1, "sms"), w.add(2, "sms"), w.add(3, "sms"), w.add(4, "sms")
	w.exec(`UPDATE messages SET retry_deadline = now(), failure_count = 1 WHERE id = $1`, refused)
	w.exec(`UPDATE messages SET retry_deadline = now(), failure_count = 1, has_ambiguous_attempt = true WHERE id = $1`, ambiguous)
	w.exec(`UPDATE messages SET retry_deadline = now(), status = 'sending', lease_until = now() + interval '10 seconds' WHERE id = $1`, inFlight)
	waiting := w.add(5, "sms")
	w.exec(`UPDATE messages SET retry_deadline = now() + interval '1 minute' WHERE id = $1`, waiting)
	w.exec(`UPDATE channel_limits SET cooldown_until = now() + interval '1 hour'`) // must not matter

	w.mustChange(2, w.worker.passDeadlines)
	w.wantMessage(refused, "failed", "retry_deadline_passed")
	w.wantMessage(ambiguous, "unknown", "retry_deadline_passed")
	w.wantMessage(fresh, "pending", "")
	w.wantMessage(waiting, "pending", "")
	w.wantMessage(inFlight, "sending", "")
}

func TestCompleteCampaigns(t *testing.T) {
	w := newTestWorker(t)
	statusOf := func(campaign string) (status string, completed bool) {
		t.Helper()
		w.scan(`SELECT status, completed_at IS NOT NULL FROM campaigns WHERE id = $1`, []any{campaign}, &status, &completed)
		return status, completed
	}
	var draft string
	w.scan(`INSERT INTO campaigns (brief, status) VALUES ('draft', 'review') RETURNING id`, nil, &draft)

	first, second := w.add(1, "sms"), w.add(2, "email")
	w.exec(`UPDATE messages SET status = 'sent' WHERE id = $1`, first)
	w.mustChange(0, w.worker.completeCampaigns) // one is pending
	w.exec(`UPDATE messages SET status = 'sending', lease_until = now() WHERE id = $1`, second)
	w.mustChange(0, w.worker.completeCampaigns) // one is being sent
	if status, _ := statusOf(w.campaign); status != "sending" {
		t.Errorf("got status %q too early", status)
	}
	w.exec(`UPDATE messages SET status = 'unknown', lease_until = NULL WHERE id = $1`, second)
	w.mustChange(1, w.worker.completeCampaigns)
	if status, completed := statusOf(w.campaign); status != "completed" || !completed {
		t.Errorf("got status %q, completed_at set: %v", status, completed)
	}
	if status, _ := statusOf(draft); status != "review" {
		t.Errorf("a campaign that was never approved is now %q", status)
	}
	w.mustChange(0, w.worker.completeCampaigns) // and only once
}
