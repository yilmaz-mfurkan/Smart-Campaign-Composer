package delivery

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// start runs a worker. stop asks it to end and waits until it has.
func start(t *testing.T, w *Worker) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func (q *testQueue) count(status string) (n int) {
	q.t.Helper()
	q.scan(`SELECT count(*) FROM messages WHERE status = $1`, []any{status}, &n)
	return n
}

func (q *testQueue) waitForStatus(id, status string) {
	q.t.Helper()
	testdb.WaitFor(q.t, "message to be "+status, func() bool {
		var got string
		q.scan(`SELECT status FROM messages WHERE id = $1`, []any{id}, &got)
		return got == status
	})
}

// wantRequests compares the outcomes of all attempts that could send something. On a
// slow machine a permit can expire at any time. The worker then records not_sent
// and tries again, which is correct and not what these tests are about.
func (q *testQueue) wantRequests(id string, want ...string) {
	q.t.Helper()
	q.exec(`DELETE FROM message_attempts WHERE outcome = 'not_sent'`)
	q.wantAttempts(id, want...)
}

// waitForRequest waits until the provider has received a request.
func (w *testWorker) waitForRequest(id string) {
	w.t.Helper()
	testdb.WaitFor(w.t, "a request at the provider", func() bool {
		requests, _ := w.atProvider(id)
		return requests > 0
	})
}

// Three workers at full speed, with faults. The provider counts, not the worker.
func TestWorkersSendEverythingOnce(t *testing.T) {
	w := newTestWorkerWithFaults(t, provider.Rates{TemporaryError: 0.05, DroppedConnection: 0.02})
	const campaigns = 3
	for i := range campaigns {
		if i > 0 {
			w.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', 'sending') RETURNING id`, nil, &w.campaign)
		}
		w.exec(`
			INSERT INTO messages (campaign_id, customer_id, channel, recipient, subject, body)
			SELECT $1::uuid, id, 'sms', phone, NULL, 'hello' FROM customers
			UNION ALL SELECT $1::uuid, id, 'email', email, 'subject', 'hello' FROM customers`, w.campaign)
	}
	for range 3 {
		start(t, NewWorker(w.db, w.providerURL))
	}
	deadline := time.Now().Add(40 * time.Second)
	for {
		var open int
		w.scan(`SELECT count(*) FROM campaigns WHERE status = 'sending'`, nil, &open)
		if open == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d campaigns are not completed, %d messages pending, %d sending", open, w.count("pending"), w.count("sending"))
		}
		time.Sleep(20 * time.Millisecond)
	}

	const total = campaigns * customers
	if sent := w.count("sent"); sent != 2*total {
		t.Errorf("%d messages are sent, want %d", sent, 2*total)
	}
	resp, err := http.Get(w.providerURL + "/admin/report")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var report struct {
		Channels map[string]struct {
			Requests, Accepted int
			Highest            int `json:"highest_per_second"`
		}
		Duplicates []any
	}
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"sms", "email"} {
		c := report.Channels[channel]
		t.Logf("%s: %d requests, highest %d per second", channel, c.Requests, c.Highest)
		if c.Accepted != total || c.Highest > 100 {
			t.Errorf("%s: %d accepted, want %d; highest %d per second, want at most 100", channel, c.Accepted, total, c.Highest)
		}
		// Every request has an attempt row. not_sent rows have no request.
		var attempts int
		w.scan(`SELECT count(*) FROM message_attempts a JOIN messages m ON m.id = a.message_id
			WHERE m.channel = $1 AND a.outcome <> 'not_sent'`, []any{channel}, &attempts)
		if attempts != c.Requests {
			t.Errorf("%s: %d attempts, but the provider got %d requests", channel, attempts, c.Requests)
		}
	}
	if len(report.Duplicates) > 0 {
		t.Errorf("duplicates: %v", report.Duplicates)
	}
}

func TestShutdownFinishesRunningRequests(t *testing.T) {
	w := newTestWorker(t)
	first := w.add(1, "sms")
	w.script(`{"after":{"delay_ms":500}}`)
	stop := start(t, w.worker)
	w.waitForRequest(first)
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	time.Sleep(100 * time.Millisecond) // the worker has noticed the shutdown
	second := w.add(2, "sms")
	<-stopped

	w.wantMessage(first, "sent", "")
	w.wantRequests(first, "accepted")
	w.wantAtProvider(first, 1, true)
	w.wantMessage(second, "pending", "")
	w.wantRequests(second)
}

// The provider needs longer than we have. The result is stored as unknown, and
// another worker can go on immediately instead of waiting for the lease.
func TestShutdownHasATimeLimit(t *testing.T) {
	w := newTestWorker(t)
	w.worker.finishTimeout = 100 * time.Millisecond
	id := w.add(1, "sms")
	w.script(`{"before":{"delay_ms":3000}}`)
	stop := start(t, w.worker)
	w.waitForRequest(id)
	before := time.Now()
	stop()
	if took := time.Since(before); took > 2*time.Second {
		t.Errorf("the shutdown took %s", took)
	}
	w.wantMessage(id, "pending", "")
	w.wantRequests(id, "ambiguous")
}

// A stopped provider costs nothing: no message, no retry, no ambiguity.
func TestProviderStartsLater(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	w := newTestWorker(t)
	id := w.add(1, "sms")
	start(t, NewWorker(w.db, "http://"+address))
	testdb.WaitFor(t, "a failed connection", func() bool {
		var n int
		w.scan(`SELECT count(*) FROM message_attempts WHERE outcome = 'connection_failed'`, nil, &n)
		return n == 1
	})

	if listener, err = net.Listen("tcp", address); err != nil {
		t.Fatal(err)
	}
	server, err := provider.New(context.Background(), testdb.Connect(t, testdb.NewEmpty(t)), provider.Rates{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server.AddRoutes(mux)
	httpServer := &http.Server{Handler: mux}
	go httpServer.Serve(listener)
	t.Cleanup(func() { httpServer.Close() })
	w.limits.pass(connectionPause)
	w.makeDue(id)

	w.waitForStatus(id, "sent")
	w.wantRequests(id, "connection_failed", "accepted")
	var failures int
	var ambiguous bool
	w.scan(`SELECT failure_count, has_ambiguous_attempt FROM messages`, nil, &failures, &ambiguous)
	if failures != 0 || ambiguous {
		t.Errorf("got %d failures, ambiguous %v", failures, ambiguous)
	}
}

func TestPausedChannelDoesNotStopTheOther(t *testing.T) {
	w := newTestWorker(t)
	sms, email := w.add(1, "sms"), w.add(1, "email")
	w.exec(`UPDATE channel_limits SET cooldown_until = now() + interval '1 hour' WHERE channel = 'sms'`)
	start(t, w.worker)
	w.waitForStatus(email, "sent")
	w.wantMessage(sms, "pending", "")
	w.wantRequests(sms)
}

func TestIdleWorkerRequestsNoPermits(t *testing.T) {
	w := newTestWorker(t)
	var before, after time.Time
	w.scan(`SELECT max(next_slot) FROM channel_limits`, nil, &before)
	stop := start(t, w.worker)
	time.Sleep(300 * time.Millisecond)
	stop()
	w.scan(`SELECT max(next_slot) FROM channel_limits`, nil, &after)
	if !after.Equal(before) {
		t.Error("a permit was used although there was nothing to send")
	}
}

func TestWorkerRunsThePeriodicChecks(t *testing.T) {
	w := newTestWorker(t)
	w.worker.checkInterval = 10 * time.Millisecond
	id := w.add(1, "sms")
	w.prepare()
	w.exec(`UPDATE messages SET lease_until = now()`)
	late := w.add(2, "sms")
	w.exec(`UPDATE messages SET retry_deadline = now() WHERE id = $1`, late)
	start(t, w.worker)
	w.waitForStatus(late, "failed")
	w.waitForStatus(id, "pending")
	w.makeDue(id)
	w.waitForStatus(id, "sent")
	testdb.WaitFor(t, "the campaign to be completed", func() bool {
		var status string
		w.scan(`SELECT status FROM campaigns`, nil, &status)
		return status == "completed"
	})
}
