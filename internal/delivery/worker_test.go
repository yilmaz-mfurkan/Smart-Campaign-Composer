package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// testWorker is a worker with the real mock provider, which has its own database.
type testWorker struct {
	*testQueue
	limits      *testLimiter
	worker      *Worker
	providerURL string
	channel     string // of the messages that prepare claims
	recipient   string // of customer 1
}

func newTestWorker(t *testing.T) *testWorker {
	t.Helper()
	return newTestWorkerWithFaults(t, provider.Rates{})
}

func newTestWorkerWithFaults(t *testing.T, rates provider.Rates) *testWorker {
	t.Helper()
	server, err := provider.New(context.Background(), testdb.Connect(t, testdb.NewEmpty(t)), rates)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server.AddRoutes(mux)
	httpServer := httptest.NewServer(mux)
	t.Cleanup(httpServer.Close)

	q := newTestQueue(t)
	w := NewWorker(q.db, httpServer.URL)
	t.Cleanup(w.provider.http.CloseIdleConnections)
	return &testWorker{q, &testLimiter{t, q.db, w.limiter}, w, httpServer.URL, "sms", "+905000000001"}
}

// script decides what goes wrong with the next requests to customer 1.
func (w *testWorker) script(steps string) {
	w.t.Helper()
	body := `{"recipient":"` + w.recipient + `","steps":[` + steps + `]}`
	req, err := http.NewRequest("PUT", w.providerURL+"/admin/scripts", strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		w.t.Fatalf("the provider refused the script: %s", resp.Status)
	}
}

// atProvider reports what really arrived, instead of what the worker believes.
func (w *testWorker) atProvider(id string) (requests int, accepted bool) {
	w.t.Helper()
	resp, err := http.Get(w.providerURL + "/admin/keys/" + id)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	var got struct {
		Requests int
		Accepted bool
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		w.t.Fatal(err)
	}
	return got.Requests, got.Accepted
}

func (w *testWorker) wantAtProvider(id string, wantRequests int, wantAccepted bool) {
	w.t.Helper()
	if requests, accepted := w.atProvider(id); requests != wantRequests || accepted != wantAccepted {
		w.t.Errorf("the provider got %d requests, accepted %v, want %d, %v", requests, accepted, wantRequests, wantAccepted)
	}
}

// prepare claims the next message, whatever its waiting time.
func (w *testWorker) prepare() (claim, permit) {
	w.t.Helper()
	w.exec(`UPDATE messages SET next_attempt_at = now() WHERE status = 'pending'`)
	p := w.limits.mustGet(w.channel)
	p.requestedAt = time.Now().Add(time.Minute)
	c, found, err := nextMessage(context.Background(), context.Background(), w.queue, w.worker.limiter, p)
	if err != nil || !found {
		w.t.Fatalf("got found %v, error %v, want a message", found, err)
	}
	return c, p
}

func (w *testWorker) deliver(times int) {
	w.t.Helper()
	for range times {
		c, p := w.prepare()
		w.worker.deliver(context.Background(), c, p)
	}
}

const (
	lostBefore = `{"before":{"fault":"drop"}}`
	lostAfter  = `{"after":{"fault":"drop"}}`
	refused    = `{"before":{"fault":"503"}}`
	rejected   = `{"before":{"fault":"400"}}`
	normal     = `{}`
)

func TestDeliver(t *testing.T) {
	repeat := func(step string, n int) string { return strings.Repeat(step+",", n-1) + step }
	tests := []struct {
		name, script   string
		attempts       int
		status, reason string
		accepted       bool
	}{
		{"accepted", normal, 1, "sent", "", true},
		{"rejected", rejected, 1, "failed", "rejected", false},
		{"503, then accepted", refused + "," + normal, 2, "sent", "", true},
		{"lost before acceptance", lostBefore + "," + normal, 2, "sent", "", true},
		{"lost after acceptance", lostAfter + "," + normal, 2, "sent", "", true},
		{"503 until the budget is used", repeat(refused, 10), 10, "failed", "retries_exhausted", false},

		// We cannot know, so we must not say that it failed.
		{"accepted and lost, then rejected", lostAfter + "," + rejected, 2, "unknown", "rejected", true},
		{"accepted and lost, then 503 until the budget is used", lostAfter + "," + repeat(refused, 9), 10, "unknown", "retries_exhausted", true},
		{"every response lost", repeat(lostAfter, 10), 10, "unknown", "retries_exhausted", true},
		{"no request ever arrived", repeat(lostBefore, 10), 10, "unknown", "retries_exhausted", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newTestWorker(t)
			id := w.add(1, "sms")
			w.script(tt.script)
			w.deliver(tt.attempts)
			w.wantMessage(id, tt.status, tt.reason)
			w.wantAtProvider(id, tt.attempts, tt.accepted)
		})
	}
}

// These answers do not say whether the message was accepted. Both cases look the same
// to the worker, and only one of them was.
func TestAmbiguousStatuses(t *testing.T) {
	for _, status := range []string{"500", "502", "504"} {
		for _, accepted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s accepted %v", status, accepted), func(t *testing.T) {
				w := newTestWorker(t)
				id := w.add(1, "sms")
				when := "before"
				if accepted {
					when = "after"
				}
				w.script(`{"` + when + `":{"fault":"` + status + `"}}`)
				w.deliver(1)
				w.wantMessage(id, "pending", "")
				w.wantAttempts(id, "ambiguous")
				w.wantAtProvider(id, 1, accepted)
				var ambiguous bool
				w.scan(`SELECT has_ambiguous_attempt FROM messages`, nil, &ambiguous)
				if !ambiguous {
					t.Error("the message is not marked as ambiguous")
				}
				w.deliver(1)
				w.wantMessage(id, "sent", "")
				w.wantAtProvider(id, 2, true)
			})
		}
	}
}

func TestDeliverReportsToTheLimiter(t *testing.T) {
	w := newTestWorker(t)
	w.add(1, "sms")
	w.script(`{"before":{"fault":"429"},"retry_after":"20"}`)
	w.deliver(1)
	w.limits.pass(15 * time.Second)
	w.limits.wantBlocked("sms")
	w.limits.pass(5 * time.Second)
	w.deliver(1)
	w.wantAttempts(w.onlyMessage(), "rate_limited", "accepted")
}

func (q *testQueue) onlyMessage() (id string) {
	q.t.Helper()
	q.scan(`SELECT id FROM messages`, nil, &id)
	return id
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The provider has accepted the message and we know it. If the worker stops now,
// that knowledge must not be lost.
func TestSuccessIsStoredAfterCancellation(t *testing.T) {
	t.Run("before storing starts", func(t *testing.T) {
		w := newTestWorker(t)
		id := w.add(1, "sms")
		w.limits.halfOpen() // the result must reach the limiter as well
		c, p := w.prepare()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		real := w.worker.provider.http.Transport
		w.worker.provider.http.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
			resp, err := real.RoundTrip(r)
			cancel()
			return resp, err
		})
		w.worker.deliver(ctx, c, p)
		w.wantMessage(id, "sent", "")
		w.wantAttempts(id, "accepted")
		w.wantAtProvider(id, 1, true)
		if p := w.limits.mustGet("sms"); p.test {
			t.Error("the circuit is still half open")
		}
	})
	t.Run("while storing", func(t *testing.T) {
		w := newTestWorker(t)
		id := w.add(1, "sms")
		c, p := w.prepare()
		tx, err := w.db.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		if _, err := tx.Exec(context.Background(), `SELECT 1 FROM messages FOR UPDATE`); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var wg sync.WaitGroup
		wg.Go(func() { w.worker.deliver(ctx, c, p) })
		w.waitForLock()
		cancel()
		tx.Rollback(context.Background())
		wg.Wait()
		w.wantMessage(id, "sent", "")
		w.wantAttempts(id, "accepted")
	})
}

// We stopped waiting for the answer. The provider still accepts the message.
func TestCancelledRequestIsAmbiguous(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	w.script(`{"before":{"delay_ms":300}}`)
	c, p := w.prepare()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	w.worker.deliver(ctx, c, p)
	w.wantMessage(id, "pending", "")
	w.wantAttempts(id, "ambiguous")

	w.deliver(1)
	w.wantMessage(id, "sent", "")
	w.wantAttempts(id, "ambiguous", "accepted")
	w.wantAtProvider(id, 2, true)
}

// captureLogs is for tests that do not run in parallel. Read the logs only when
// nothing is running any more.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &logs
}

func TestLogsContainNoCustomerData(t *testing.T) {
	for channel, recipient := range map[string]string{"sms": "+905000000001", "email": "1@example.com"} {
		t.Run(channel, func(t *testing.T) {
			logs := captureLogs(t)
			w := newTestWorker(t)
			w.channel, w.recipient = channel, recipient
			id := w.add(1, channel)
			w.exec(`UPDATE messages SET body = 'secret text'`)
			w.exec(`UPDATE messages SET subject = 'secret subject' WHERE channel = 'email'`)
			w.script(strings.Join([]string{lostAfter, refused, `{"before":{"fault":"429"},"retry_after":"1"}`}, ","))
			for range 3 {
				w.limits.pass(time.Minute)
				w.deliver(1)
			}
			// The same key with a different text is a bug, and somebody has to look at it.
			w.exec(`UPDATE messages SET body = 'other secret text'`)
			w.limits.pass(time.Minute)
			w.deliver(1)
			w.wantMessage(id, "unknown", "key_conflict")
			// A result that comes too late is discarded.
			c := claim{messageID: id, no: 1, channel: channel, recipient: recipient, subject: "secret subject", body: "secret text"}
			p := permit{channel: channel, requestedAt: time.Now().Add(time.Minute)}
			w.worker.deliver(context.Background(), c, p)
			// The result cannot be stored.
			w.exec(`ALTER TABLE messages RENAME TO broken`)
			w.worker.deliver(context.Background(), c, p)

			got := logs.String()
			for _, secret := range []string{"secret", recipient, strings.TrimPrefix(recipient, "+")} {
				if strings.Contains(got, secret) {
					t.Errorf("the log contains %q:\n%s", secret, got)
				}
			}
			for _, want := range []string{`"level":"ERROR"`, "key_conflict", "discarded", "not completely stored", id} {
				if !strings.Contains(got, want) {
					t.Errorf("the log does not contain %q:\n%s", want, got)
				}
			}
		})
	}
}

// lock holds a lock until unlock is called or the test ends.
func (q *testQueue) lock(sql string) (unlock func()) {
	q.t.Helper()
	tx, err := q.db.Begin(context.Background())
	if err != nil {
		q.t.Fatal(err)
	}
	unlock = sync.OnceFunc(func() { tx.Rollback(context.Background()) })
	q.t.Cleanup(unlock)
	if _, err := tx.Exec(context.Background(), sql); err != nil {
		q.t.Fatal(err)
	}
	return unlock
}

// The message and the channel are two separate things to store. If one of them is
// blocked until the time is up, the other one must still be stored.
func TestOneBlockedResultDoesNotLoseTheOther(t *testing.T) {
	t.Run("the message is locked", func(t *testing.T) {
		t.Parallel()
		w := newTestWorker(t)
		id := w.add(1, "sms")
		w.script(`{"before":{"fault":"429"},"retry_after":"60"}`)
		c, p := w.prepare()
		unlock := w.lock(`SELECT 1 FROM messages FOR UPDATE`)
		w.worker.deliver(context.Background(), c, p)
		unlock()
		w.wantMessage(id, "sending", "") // the lease covers this
		w.limits.pass(55 * time.Second)
		w.limits.wantBlocked("sms")
	})
	t.Run("the channel is locked", func(t *testing.T) {
		t.Parallel()
		w := newTestWorker(t)
		id := w.add(1, "sms")
		c, p := w.prepare()
		unlock := w.lock(lockLimits)
		w.worker.deliver(context.Background(), c, p)
		unlock()
		w.wantMessage(id, "sent", "")
	})
}

// The goroutine of the request was scheduled late. Sending now would break the
// guarantee that requests cannot bunch up.
func TestPermitThatExpiresBeforeSending(t *testing.T) {
	w := newTestWorker(t)
	id := w.add(1, "sms")
	w.limits.halfOpen()
	c, p := w.prepare()
	p.requestedAt = time.Now().Add(-permitLifetime - time.Millisecond)
	w.worker.deliver(context.Background(), c, p)
	w.wantAtProvider(id, 0, false)
	w.wantMessage(id, "pending", "")
	w.wantAttempts(id, "not_sent")
	if p := w.limits.mustGet("sms"); !p.test { // it was given back
		t.Error("the circuit is closed although nothing was sent")
	}
}

// The shutdown starts while the worker is looking for work. Whatever it was waiting
// for, it must not start with a new message afterwards.
func TestShutdownWhileWaitingForAMessage(t *testing.T) {
	tests := []struct{ name, lock string }{
		{"looking for due messages", `LOCK TABLE messages IN ACCESS EXCLUSIVE MODE`},
		{"requesting a permit", lockLimits},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newTestWorker(t)
			id := w.add(1, "sms")
			w.limits.halfOpen()
			w.limits.pass(time.Second) // the slot is free as well
			unlock := w.lock(tt.lock)

			ctx, shutdown := context.WithCancel(context.Background())
			defer shutdown()
			found := make(chan bool, 1)
			go func() {
				_, _, ok := w.worker.waitForMessage(ctx, context.Background(), "sms")
				found <- ok
			}()
			w.waitForLock()
			shutdown()
			unlock()
			if <-found {
				t.Error("got a message to send after the shutdown started")
			}
			w.wantMessage(id, "pending", "")
			w.wantAttempts(id)
			if p := w.limits.mustGet("sms"); !p.test {
				t.Error("want the unused test permit")
			}
		})
	}
}

// Nobody else can see why the channel stays blocked for up to 10 seconds. A normal
// shutdown is not an error, however.
func TestFailedCleanupDuringShutdownIsLogged(t *testing.T) {
	for _, blocked := range []bool{true, false} {
		t.Run(fmt.Sprintf("blocked %v", blocked), func(t *testing.T) {
			logs := captureLogs(t)
			w := newTestWorker(t)
			w.add(1, "sms")
			w.exec(`UPDATE customers SET sms_consent = false`)
			w.limits.halfOpen()
			w.limits.pass(time.Second)
			unlockClaim := w.lock(`LOCK TABLE customers IN ACCESS EXCLUSIVE MODE`)

			ctx, shutdown := context.WithCancel(context.Background())
			defer shutdown()
			done := make(chan struct{})
			go func() {
				defer close(done)
				w.worker.waitForMessage(ctx, context.Background(), "sms")
			}()
			w.waitForLock() // the permit was granted, and the claim is waiting
			if blocked {
				w.lock(lockLimits)
			}
			shutdown()
			unlockClaim()
			<-done
			got := logs.String()
			if logged := strings.Contains(got, `"level":"ERROR"`) && strings.Contains(got, "give back permit"); logged != blocked {
				t.Errorf("logged %v, want %v:\n%s", logged, blocked, got)
			}
		})
	}
}

// The shutdown cancels the search for messages. That is expected.
func TestCancelledSearchIsNotAnError(t *testing.T) {
	logs := captureLogs(t)
	w := newTestWorker(t)
	unlock := w.lock(`LOCK TABLE messages IN ACCESS EXCLUSIVE MODE`)
	defer unlock()
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.worker.waitForMessage(ctx, context.Background(), "sms")
	}()
	w.waitForLock()
	shutdown()
	<-done
	if got := logs.String(); strings.Contains(got, `"level":"ERROR"`) {
		t.Errorf("want no error:\n%s", got)
	}
}
