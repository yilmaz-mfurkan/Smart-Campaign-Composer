package systemtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/delivery"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// These tests stop, kill and freeze the real worker program. Nothing in the program
// helps them: the provider accepts a message and holds back its answer, which stops
// the worker at an exact moment.
//
// They do not run in parallel, because every worker listens on port 8080.
func TestWorkerProcess(t *testing.T) {
	program := filepath.Join(t.TempDir(), "worker")
	build := exec.Command("go", "build", "-race", "-buildvcs=false", "-o", program,
		"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/cmd/worker")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the worker: %v\n%s", err, output)
	}

	t.Run("stopped while a request is running", func(t *testing.T) {
		s := newSystem(t, 1)
		id := s.add(1)
		worker := s.start(program)
		s.waitForAnswer(0)
		worker.signal(syscall.SIGTERM)
		worker.waitForLog("shutting down")
		second := s.add(2)

		// The answer is still missing, so the process has to wait for it.
		select {
		case <-worker.exited:
			t.Fatal("the process ended before its request was finished")
		case <-time.After(500 * time.Millisecond):
		}
		s.release[0]()
		<-worker.exited
		if worker.err != nil {
			t.Errorf("the process ended with %v", worker.err)
		}
		s.wantMessage(id, "sent", "accepted")
		s.wantRequests(id, 1)
		s.wantMessage(second, "pending") // nothing new was started
		s.wantRequests(second, 0)
	})

	t.Run("killed after acceptance", func(t *testing.T) {
		s := newSystem(t, 1)
		id := s.add(1)
		worker := s.start(program)
		s.waitForAnswer(0)
		worker.signal(syscall.SIGKILL)
		<-worker.exited
		s.wantMessage(id, "sending", "?") // nobody knows what happened

		s.exec(`UPDATE messages SET lease_until = now()`) // instead of waiting 15 seconds
		s.start(program)
		s.waitForStatus(id, "sent")
		s.wantMessage(id, "sent", "lease_expired", "accepted")
		s.wantRequests(id, 2)
		s.wantReport(1)
	})

	t.Run("frozen past its lease", func(t *testing.T) {
		s := newSystem(t, 2)
		id := s.add(1)
		frozen := s.start(program)
		s.waitForAnswer(0)
		const others = 300
		s.exec(`INSERT INTO messages (campaign_id, customer_id, channel, recipient, body)
			SELECT $1, id, 'sms', phone, 'hello' FROM customers WHERE id BETWEEN 2 AND $2`, s.campaign, others+1)
		testdb.WaitFor(t, "the worker to be busy", func() bool { return s.count("sent") > 20 })
		frozen.freeze()
		var frozenAt time.Time
		s.scan(`SELECT now()`, nil, &frozenAt)
		s.exec(`UPDATE messages SET lease_until = now() WHERE id = $1`, id)

		// Another worker takes over. It has no process of its own, because the frozen
		// one still has the port.
		s.runWorker()
		s.waitForAnswer(1)
		s.wantMessage(id, "sending", "lease_expired", "?")

		// The frozen worker continues, and gets the answer to its old request while the
		// new one is still running.
		frozen.signal(syscall.SIGCONT)
		s.release[0]()
		frozen.waitForLog("result discarded", id)
		s.wantMessage(id, "sending", "lease_expired", "?")
		s.release[1]()
		s.waitForStatus(id, "sent")
		s.wantMessage(id, "sent", "lease_expired", "accepted")
		s.wantRequests(id, 2)

		// Both workers finish the rest together. If the worker was frozen while it stored
		// a result, that result is lost and only the lease helps. Its claims from before
		// the freeze therefore expire now, instead of after 15 seconds.
		testdb.WaitFor(t, "all messages to be sent", func() bool {
			s.exec(`UPDATE messages SET lease_until = now() WHERE id IN (
				SELECT id FROM messages WHERE status = 'sending' AND lease_until <= $1::timestamptz + interval '15 seconds'
				FOR UPDATE SKIP LOCKED)`, frozenAt)
			return s.count("sent") == others+1
		})
		s.wantReport(others + 1)
	})

	// The worst moment to freeze: the worker holds the lock of a message. Postgres ends
	// the transaction after 5 seconds, so the campaign does not wait for the worker.
	for _, tt := range []struct {
		name     string
		held     int
		lock     string // the query of the worker that waits for this is its last one
		attempts []string
		log      string // what the worker says about its lost transaction
	}{
		{"claiming a message", 0, `LOCK TABLE message_attempts IN SHARE MODE`,
			[]string{"accepted"}, "cannot get the next message"},
		{"storing a result", 1, `UPDATE messages SET lease_until = now()`,
			[]string{"lease_expired", "accepted"}, "not completely stored"},
	} {
		t.Run("frozen while "+tt.name, func(t *testing.T) {
			s := newSystem(t, tt.held)
			id := s.add(1)
			var frozen *process
			if tt.held > 0 {
				frozen = s.start(program)
				s.waitForAnswer(0)
			}
			tx, err := s.db.Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			if _, err := tx.Exec(context.Background(), tt.lock); err != nil {
				t.Fatal(err)
			}
			if tt.held > 0 {
				s.release[0]()
			} else {
				frozen = s.start(program)
			}
			s.waitForLock()
			frozen.freeze()
			if err := tx.Commit(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !s.isLocked(id) {
				t.Fatal("the frozen worker does not hold the lock")
			}

			// The campaign completes although the worker is still frozen.
			stop := s.runWorker()
			testdb.WaitFor(t, "the lock to end", func() bool { return !s.isLocked(id) })
			s.waitForStatus(id, "sent")
			testdb.WaitFor(t, "the campaign to complete", func() bool {
				var status string
				s.scan(`SELECT status FROM campaigns WHERE id = $1`, []any{s.campaign}, &status)
				return status == "completed"
			})
			if !frozen.isFrozen() {
				t.Fatal("the worker is not frozen any more")
			}

			// It continues, and notices that its transaction is gone.
			frozen.signal(syscall.SIGCONT)
			frozen.waitForLog(`"level":"ERROR"`, tt.log)
			s.wantMessage(id, "sent", tt.attempts...)
			s.wantRequests(id, len(tt.attempts))
			s.wantReport(1)

			// It still works, now without help.
			stop()
			s.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', 'sending') RETURNING id`, nil, &s.campaign)
			next := s.add(2)
			s.waitForStatus(next, "sent")
			s.wantRequests(next, 1)
			s.wantReport(2)
			s.wantRequests(id, len(tt.attempts)) // and nothing was sent late
		})
	}
}

// system is everything around the worker: a database with one approved campaign, and
// the real mock provider.
type system struct {
	t           *testing.T
	db          *pgxpool.Pool
	campaign    string
	providerURL string

	// The first answers to customer 1 are held back, each until its release.
	answered []chan struct{} // closed when the provider has accepted the message
	release  []func()
}

func newSystem(t *testing.T, held int) *system {
	t.Helper()
	s := &system{t: t, db: testdb.New(t)}
	s.exec(`
		INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
		SELECT n, 'Ayşe', 'Yılmaz', 'İzmir', '+90500' || lpad(n::text, 7, '0'), n || '@example.com', true, true, now()
		FROM generate_series(1, 500) n`)
	s.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', 'sending') RETURNING id`, nil, &s.campaign)

	server, err := provider.New(context.Background(), testdb.Connect(t, testdb.NewEmpty(t)), provider.Rates{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server.AddRoutes(mux)
	released := make([]chan struct{}, held)
	for i := range held {
		s.answered = append(s.answered, make(chan struct{}))
		released[i] = make(chan struct{})
		s.release = append(s.release, sync.OnceFunc(func() { close(released[i]) }))
	}
	var requests atomic.Int64
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		answer := httptest.NewRecorder()
		mux.ServeHTTP(answer, r)
		if bytes.Contains(body, []byte(`"+905000000001"`)) {
			if n := int(requests.Add(1)) - 1; n < held {
				close(s.answered[n])
				<-released[n]
			}
		}
		w.WriteHeader(answer.Code)
		_, _ = w.Write(answer.Body.Bytes())
	}))
	t.Cleanup(httpServer.Close)
	for _, release := range s.release {
		t.Cleanup(release) // otherwise Close would wait forever if a test fails early
	}
	s.providerURL = httpServer.URL
	return s
}

func (s *system) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.db.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func (s *system) scan(sql string, args []any, into ...any) {
	s.t.Helper()
	if err := s.db.QueryRow(context.Background(), sql, args...).Scan(into...); err != nil {
		s.t.Fatal(err)
	}
}

func (s *system) add(customer int) (id string) {
	s.t.Helper()
	s.scan(`INSERT INTO messages (campaign_id, customer_id, channel, recipient, body)
		SELECT $1, id, 'sms', phone, 'hello' FROM customers WHERE id = $2 RETURNING id`, []any{s.campaign, customer}, &id)
	return id
}

func (s *system) count(status string) (n int) {
	s.t.Helper()
	s.scan(`SELECT count(*) FROM messages WHERE status = $1`, []any{status}, &n)
	return n
}

func (s *system) waitForStatus(id, status string) {
	s.t.Helper()
	testdb.WaitFor(s.t, "the message to be "+status, func() bool {
		var got string
		s.scan(`SELECT status FROM messages WHERE id = $1`, []any{id}, &got)
		return got == status
	})
}

func (s *system) isLocked(id string) bool {
	s.t.Helper()
	var free int
	s.scan(`SELECT count(*) FROM (SELECT 1 FROM messages WHERE id = $1 FOR UPDATE SKIP LOCKED) x`, []any{id}, &free)
	return free == 0
}

// waitForLock waits until a query is blocked by a lock.
func (s *system) waitForLock() {
	s.t.Helper()
	testdb.WaitFor(s.t, "a query to wait for the lock", func() bool {
		var waiting int
		s.scan(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`, nil, &waiting)
		return waiting > 0
	})
}

func (s *system) waitForAnswer(n int) {
	s.t.Helper()
	testdb.WaitFor(s.t, fmt.Sprintf("request %d to be accepted", n+1), func() bool {
		select {
		case <-s.answered[n]:
			return true
		default:
			return false
		}
	})
}

// wantMessage compares the status and the outcomes of all attempts that could send
// something. "?" is an attempt without a result. On a slow machine a permit can expire
// at any time, and not_sent is then correct.
func (s *system) wantMessage(id, status string, attempts ...string) {
	s.t.Helper()
	var gotStatus string
	s.scan(`SELECT status FROM messages WHERE id = $1`, []any{id}, &gotStatus)
	rows, _ := s.db.Query(context.Background(), `SELECT coalesce(outcome, '?') FROM message_attempts
		WHERE message_id = $1 AND outcome IS DISTINCT FROM 'not_sent' ORDER BY claim_no`, id)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		s.t.Fatal(err)
	}
	if gotStatus != status || !slices.Equal(got, attempts) {
		s.t.Errorf("got status %q with attempts %q, want %q with %q", gotStatus, got, status, attempts)
	}
}

func (s *system) get(path string, into any) {
	s.t.Helper()
	resp, err := http.Get(s.providerURL + path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		s.t.Fatal(err)
	}
}

func (s *system) wantRequests(id string, want int) {
	s.t.Helper()
	var got struct{ Requests int }
	if s.get("/admin/keys/"+id, &got); got.Requests != want {
		s.t.Errorf("the provider got %d requests, want %d", got.Requests, want)
	}
}

// wantReport checks what the provider has seen, whatever the workers believe.
func (s *system) wantReport(accepted int) {
	s.t.Helper()
	var got struct {
		Channels map[string]struct {
			Accepted int
			Highest  int `json:"highest_per_second"`
		}
		Duplicates []any
	}
	s.get("/admin/report", &got)
	sms := got.Channels["sms"]
	if sms.Accepted != accepted || len(got.Duplicates) > 0 {
		s.t.Errorf("the provider accepted %d messages, want %d, duplicates: %v", sms.Accepted, accepted, got.Duplicates)
	}
	if sms.Highest > 100 {
		s.t.Errorf("%d requests in one second, want at most 100", sms.Highest)
	}
}

// runWorker runs a worker inside the test, until stop is called or the test ends.
func (s *system) runWorker() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		delivery.NewWorker(s.db, s.providerURL).Run(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	s.t.Cleanup(stop)
	return stop
}

type process struct {
	t      *testing.T
	cmd    *exec.Cmd
	output lockedBuffer
	exited chan struct{}
	err    error // read it only after exited is closed
}

func (s *system) start(program string, env ...string) *process {
	s.t.Helper()
	p := &process{t: s.t, cmd: exec.Command(program), exited: make(chan struct{})}
	p.cmd.Env = []string{"DATABASE_URL=" + s.db.Config().ConnString(), "PROVIDER_URL=" + s.providerURL,
		"GORACE=atexit_sleep_ms=0"} // otherwise the race detector delays the exit by a second
	p.cmd.Env = append(p.cmd.Env, env...)
	p.cmd.Stdout, p.cmd.Stderr = &p.output, &p.output
	if err := p.cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	go func() {
		p.err = p.cmd.Wait()
		close(p.exited)
	}()
	s.t.Cleanup(func() {
		_ = p.cmd.Process.Kill() // works for a frozen process, too
		<-p.exited
		if strings.Contains(p.output.String(), "+90500") {
			s.t.Error("the log contains a phone number")
		}
		if s.t.Failed() {
			s.t.Logf("output of the process:\n%s", p.output.String())
		}
	})
	return p
}

func (p *process) signal(signal syscall.Signal) {
	p.t.Helper()
	if err := p.cmd.Process.Signal(signal); err != nil {
		p.t.Fatal(err)
	}
}

func (p *process) freeze() {
	p.t.Helper()
	p.signal(syscall.SIGSTOP)
	testdb.WaitFor(p.t, "the process to be frozen", p.isFrozen)
}

func (p *process) isFrozen() bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p.cmd.Process.Pid))
	return err == nil && bytes.Contains(stat, []byte(") T ")) // the state follows the name
}

// waitForLog waits for a line that contains all parts.
func (p *process) waitForLog(parts ...string) {
	p.t.Helper()
	testdb.WaitFor(p.t, fmt.Sprintf("a log line with %q", parts), func() bool {
		for line := range strings.Lines(p.output.String()) {
			if !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(line, part) }) {
				return true
			}
		}
		return false
	})
}

// lockedBuffer is written by the process and read by the test at the same time.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
