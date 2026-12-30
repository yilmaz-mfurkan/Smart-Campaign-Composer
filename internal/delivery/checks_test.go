package delivery

import (
	"context"
	"fmt"
	"testing"
	"time"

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

// Several workers find the same expired lease before one of them has stored that.
func TestParallelLeaseChecksCountOnce(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	w.prepare()
	w.exec(`UPDATE messages SET lease_until = now()`)
	found := make([]claim, 5)
	for i := range found {
		expired, err := w.worker.expiredLeases(context.Background())
		if err != nil || len(expired) != 1 {
			t.Fatalf("got %d expired leases, error %v, want 1", len(expired), err)
		}
		found[i] = expired[0]
	}
	stored := make([]bool, len(found))
	testdb.Overlap(t, w.db, `SELECT 1 FROM messages FOR UPDATE`, len(found), func(i int) {
		var err error
		if stored[i], err = w.save(context.Background(), found[i], Result{Outcome: LeaseExpired}); err != nil {
			t.Error(err)
		}
	})
	sum := 0
	for _, s := range stored {
		if s {
			sum++
		}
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

// overdue adds one item for each check, all of them ready to be changed.
type overdue struct{ lease, deadline, campaign string }

func (w *testWorker) addOverdue(customer int) overdue {
	w.t.Helper()
	o := overdue{lease: w.add(customer, "sms"), deadline: w.add(customer, "email")}
	w.exec(`UPDATE messages SET status = 'sending', claim_no = 1, lease_until = now() - interval '1 second',
		retry_deadline = now() + interval '30 minutes' WHERE id = $1`, o.lease)
	w.exec(`INSERT INTO message_attempts (message_id, claim_no) VALUES ($1, 1)`, o.lease)
	w.exec(`UPDATE messages SET failure_count = 1, retry_deadline = now() WHERE id = $1`, o.deadline)
	w.scan(`INSERT INTO campaigns (brief, status) VALUES ('finished', 'sending') RETURNING id`, nil, &o.campaign)
	return o
}

// done lists what the checks have changed.
func (w *testWorker) done(o overdue) (lease, deadline, campaign bool) {
	w.t.Helper()
	w.scan(`SELECT (SELECT status <> 'sending' FROM messages WHERE id = $1),
	               (SELECT status = 'failed' FROM messages WHERE id = $2),
	               (SELECT status = 'completed' FROM campaigns WHERE id = $3)`,
		[]any{o.lease, o.deadline, o.campaign}, &lease, &deadline, &campaign)
	return lease, deadline, campaign
}

func (w *testWorker) waitUntilDone(o overdue, what string) {
	w.t.Helper()
	testdb.WaitFor(w.t, what, func() bool {
		lease, deadline, campaign := w.done(o)
		return lease && deadline && campaign
	})
}

func (w *testWorker) startChecks() {
	w.worker.checkInterval = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.worker.runChecks(ctx)
	}()
	w.t.Cleanup(func() {
		cancel()
		<-done
	})
}

// A worker that is frozen in the middle of a transaction keeps its locks. That must
// not stop the recovery of everything else.
func TestLockedRowDoesNotStopTheChecks(t *testing.T) {
	tests := []struct {
		name string
		lock func(overdue) string
	}{
		{"message with an expired lease", func(o overdue) string {
			return fmt.Sprintf(`SELECT 1 FROM messages WHERE id = '%s' FOR UPDATE`, o.lease)
		}},
		{"message past its deadline", func(o overdue) string {
			return fmt.Sprintf(`SELECT 1 FROM messages WHERE id = '%s' FOR UPDATE`, o.deadline)
		}},
		{"finished campaign", func(o overdue) string {
			return fmt.Sprintf(`SELECT 1 FROM campaigns WHERE id = '%s' FOR UPDATE`, o.campaign)
		}},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newTestWorker(t)
			locked := w.addOverdue(1)
			w.exec(`UPDATE messages SET lease_until = now() - interval '1 minute' WHERE id = $1`, locked.lease) // the first in line
			free := w.addOverdue(2)
			unlock := w.lock(tt.lock(locked))
			w.startChecks()

			w.waitUntilDone(free, "everything that is not locked")
			var got [3]bool
			got[0], got[1], got[2] = w.done(locked)
			if got[i] {
				t.Error("the locked row was changed")
			}
			unlock()
			w.waitUntilDone(locked, "the row that was locked")
		})
	}
}

// Skipping locked rows does not help against every lock.
func TestBlockedCheckDoesNotStopTheOthers(t *testing.T) {
	w := newTestWorker(t)
	w.worker.checkTimeout = 100 * time.Millisecond
	o := w.addOverdue(1)
	unlock := w.lock(`LOCK TABLE message_attempts IN ACCESS EXCLUSIVE MODE`) // needed to expire a lease
	w.startChecks()
	testdb.WaitFor(t, "the other checks", func() bool {
		_, deadline, campaign := w.done(o)
		return deadline && campaign
	})
	if lease, _, _ := w.done(o); lease {
		t.Error("the lease expired without its attempt")
	}
	unlock()
	w.waitUntilDone(o, "the check that was blocked")
}
