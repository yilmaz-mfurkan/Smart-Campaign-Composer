package provider

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

var (
	normal         = step{}
	dropBefore     = step{Before: phase{Fault: faultDrop}}
	dropAfter      = step{After: phase{Fault: faultDrop}}
	temporaryError = step{Before: phase{Fault: faultTemporary}}
	delayBefore    = step{Before: phase{DelayMS: 1}}
	delayAfter     = step{After: phase{DelayMS: 1}}
)

const connectionLost = 0

// blockDelays makes every delay last until release is called. started receives a
// value each time a delay begins.
func (p *testProvider) blockDelays() (started chan struct{}, release func()) {
	started, released := make(chan struct{}, 10), make(chan struct{})
	p.sleep = func(time.Duration) {
		started <- struct{}{}
		<-released
	}
	release = sync.OnceFunc(func() { close(released) })
	// Also when the test fails early. Otherwise closing the test server would
	// wait forever for the blocked request.
	p.t.Cleanup(release)
	return started, release
}

func (p *testProvider) wantStatuses(key string, want ...int) {
	p.t.Helper()
	for i, status := range want {
		if got := p.send(key, sms("hello")); got.status != status {
			p.t.Fatalf("request %d: got status %d, want %d", i+1, got.status, status)
		}
	}
}

func TestDroppedConnection(t *testing.T) {
	t.Run("before acceptance", func(t *testing.T) {
		p := newTestProvider(t)
		p.scripts.set(sms("").To, []step{dropBefore})
		p.wantStatuses("key-1", connectionLost)
		p.wantAcceptances("key-1", 0)
		p.wantStatuses("key-1", http.StatusAccepted)
		p.wantAcceptances("key-1", 1)
	})
	t.Run("after acceptance", func(t *testing.T) {
		p := newTestProvider(t)
		p.scripts.set(sms("").To, []step{dropAfter})
		p.wantStatuses("key-1", connectionLost)
		p.wantAcceptances("key-1", 1)
		p.wantStatuses("key-1", http.StatusOK)
		p.wantAcceptances("key-1", 1)
	})
}

// The client must see exactly the status that was asked for. A 502 that arrives as a
// 503 would tell it that nothing was accepted.
func TestStatusFaults(t *testing.T) {
	tests := []struct {
		when     string
		faults   []string
		step     func(fault string) step
		accepted int
		next     int
	}{
		{"before acceptance", faultsBefore, func(f string) step { return step{Before: phase{Fault: f}} }, 0, http.StatusAccepted},
		{"after acceptance", faultsAfter, func(f string) step { return step{After: phase{Fault: f}} }, 1, http.StatusOK},
	}
	for _, tt := range tests {
		for _, fault := range tt.faults {
			status, err := strconv.Atoi(fault)
			if err != nil {
				continue // no fault, or a dropped connection
			}
			t.Run(fault+" "+tt.when, func(t *testing.T) {
				p := newTestProvider(t)
				p.scripts.set(sms("").To, []step{tt.step(fault)})
				p.wantStatuses("key-1", status)
				p.wantAcceptances("key-1", tt.accepted)
				p.wantStatuses("key-1", tt.next)
				p.wantAcceptances("key-1", 1)
			})
		}
	}
}

// Without this, a second attempt would always succeed, and the application could
// never be tested against several lost responses in a row.
func TestFaultsAlsoHitReplays(t *testing.T) {
	p := newTestProvider(t)
	p.scripts.set(sms("").To, []step{dropAfter, dropAfter, dropAfter, dropAfter, dropAfter})
	p.wantStatuses("key-1", connectionLost, connectionLost, connectionLost, connectionLost, connectionLost, http.StatusOK)
	p.wantAcceptances("key-1", 1)
}

// A conflict accepts nothing, so there is no "after acceptance". If a fault hid the
// 422, the application would retry a mistake that should raise an alert.
func TestConflictIsNotHiddenByFaultAfterAcceptance(t *testing.T) {
	for _, fault := range faultsAfter[1:] { // the first one is "no fault"
		t.Run(fault, func(t *testing.T) {
			p := newTestProvider(t)
			delays := 0
			p.sleep = func(time.Duration) { delays++ }
			p.wantStatus(p.send("key-1", sms("hello")), http.StatusAccepted)

			p.scripts.set(sms("").To, []step{{After: phase{DelayMS: 1, Fault: fault}}})
			p.wantStatus(p.send("key-1", sms("something else")), http.StatusUnprocessableEntity)
			if delays != 0 {
				t.Error("the conflict was delayed")
			}
			p.wantAcceptances("key-1", 1)
		})
	}
}

// 503 is about one request. Here the message was accepted before the 503, so a
// client that reads 503 as "this message was not accepted" is wrong.
func TestTemporaryErrorSaysNothingAboutEarlierRequests(t *testing.T) {
	p := newTestProvider(t)
	p.scripts.set(sms("").To, []step{temporaryError, dropAfter, temporaryError})

	p.wantStatuses("key-1", http.StatusServiceUnavailable)
	p.wantAcceptances("key-1", 0) // this request caused no acceptance

	p.wantStatuses("key-1", connectionLost, http.StatusServiceUnavailable)
	p.wantAcceptances("key-1", 1)
	p.wantStatuses("key-1", http.StatusOK)
}

// The first request is stuck in the provider while a second one with the same
// key is accepted. Then the first one continues.
func TestDelayedRequestResumesAfterAcceptance(t *testing.T) {
	tests := []struct {
		name          string
		secondBody    string
		wantForSecond int
		wantForFirst  int
	}{
		{"same payload", "hello", http.StatusAccepted, http.StatusOK},
		{"different payload", "something else", http.StatusAccepted, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestProvider(t)
			started, release := p.blockDelays()
			p.scripts.set(sms("").To, []step{delayBefore, normal})

			firstDone := make(chan response, 1)
			go func() { firstDone <- p.send("key-1", sms("hello")) }()
			<-started

			second := p.send("key-1", sms(tt.secondBody))
			release()
			first := <-firstDone

			p.wantAcceptances("key-1", 1)
			p.wantStatus(second, tt.wantForSecond)
			p.wantStatus(first, tt.wantForFirst)
			if tt.wantForFirst == http.StatusOK && first.id != second.id {
				t.Errorf("message IDs %q and %q, want the same", first.id, second.id)
			}
		})
	}
}

// The client gives up while its request is delayed. The provider must still
// accept the message, because this is what a timeout looks like in reality.
func TestAcceptanceContinuesAfterClientDisconnects(t *testing.T) {
	p := newTestProvider(t)
	started, release := p.blockDelays()
	p.scripts.set(sms("").To, []step{delayBefore})
	requests := make(chan context.Context, 1)
	p.onRequest = func(ctx context.Context) { requests <- ctx }

	ctx, giveUp := context.WithCancel(context.Background())
	clientDone := make(chan response, 1)
	go func() { clientDone <- p.sendContext(ctx, "key-1", sms("hello")) }()
	<-started
	p.wantAcceptances("key-1", 0)

	giveUp()
	p.wantStatus(<-clientDone, connectionLost)
	// Continue only when the server has noticed. Otherwise the acceptance could
	// succeed just because it was faster.
	<-(<-requests).Done()
	release()

	testdb.WaitFor(t, "the acceptance", func() bool {
		var count int
		err := p.db.QueryRow(context.Background(), `SELECT count(*) FROM accepted_messages`).Scan(&count)
		return err == nil && count == 1
	})
	p.onRequest = nil
	p.wantStatuses("key-1", http.StatusOK)
}

// Later tests kill a worker in this moment: accepted, but no answer yet.
func TestDelayAfterAcceptance(t *testing.T) {
	p := newTestProvider(t)
	started, release := p.blockDelays()
	p.scripts.set(sms("").To, []step{delayAfter})

	done := make(chan response, 1)
	go func() { done <- p.send("key-1", sms("hello")) }()
	<-started
	p.wantAcceptances("key-1", 1)
	release()
	p.wantStatus(<-done, http.StatusAccepted)
}

func TestScriptOrder(t *testing.T) {
	p := newTestProvider(t)
	p.scripts.set(sms("").To, []step{
		{Before: phase{Fault: faultRateLimit}, RetryAfter: "2"},
		dropAfter,
		normal,
	})

	other := sms("hello")
	other.To = "+905000000002"
	p.wantStatus(p.send("other", other), http.StatusAccepted) // has no script

	limited := p.send("key-1", sms("hello"))
	p.wantStatus(limited, http.StatusTooManyRequests)
	if got := limited.header.Get("Retry-After"); got != "2" {
		t.Errorf("Retry-After %q, want 2", got)
	}
	p.wantStatuses("key-1", connectionLost, http.StatusOK, http.StatusOK)
	p.wantAcceptances("key-1", 1)
}

func TestParallelRequestsShareOneScript(t *testing.T) {
	const n = 1000
	s := scripts{steps: map[string][]step{}}
	var steps []step
	for i := range n {
		steps = append(steps, step{RetryAfter: strconv.Itoa(i)})
	}
	s.set("recipient", steps)

	got := make([]string, n)
	parallel(n, func(i int) {
		next, _ := s.next("recipient")
		got[i] = next.RetryAfter
	})
	seen := map[string]bool{}
	for _, value := range got {
		seen[value] = true
	}
	if len(seen) != n {
		t.Fatalf("%d requests got %d different steps", n, len(seen))
	}
	if _, more := s.next("recipient"); more {
		t.Fatal("the script has steps left")
	}
}

func TestScriptValidation(t *testing.T) {
	p := newTestProvider(t)
	put := func(body string) int {
		mux := http.NewServeMux()
		p.AddRoutes(mux)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest("PUT", "/admin/scripts", strings.NewReader(body)))
		return recorder.Code
	}

	tests := []struct {
		name, body string
		want       int
	}{
		{"valid", `{"recipient":"r","steps":[{"before":{"fault":"429"},"retry_after":"soon"},{"after":{"delay_ms":100,"fault":"502"}},{}]}`, http.StatusNoContent},
		{"400", `{"recipient":"r","steps":[{"before":{"fault":"400"}}]}`, http.StatusNoContent},
		// The contract: these three are only possible before acceptance.
		{"400 after acceptance", `{"recipient":"r","steps":[{"after":{"fault":"400"}}]}`, http.StatusBadRequest},
		{"503 after acceptance", `{"recipient":"r","steps":[{"after":{"fault":"503"}}]}`, http.StatusBadRequest},
		{"429 after acceptance", `{"recipient":"r","steps":[{"after":{"fault":"429"}}]}`, http.StatusBadRequest},
		{"unknown fault", `{"recipient":"r","steps":[{"before":{"fault":"fire"}}]}`, http.StatusBadRequest},
		{"negative delay", `{"recipient":"r","steps":[{"before":{"delay_ms":-1}}]}`, http.StatusBadRequest},
		{"unknown field", `{"recipient":"r","steps":[{"befor":{}}]}`, http.StatusBadRequest},
		{"no recipient", `{"steps":[]}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := put(tt.body); got != tt.want {
				t.Errorf("got status %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRandomStep(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, int(300*time.Millisecond), time.UTC)
	rates := Rates{TemporaryError: 0.1, DroppedConnection: 0.1, Delay: 0.1, RateLimit: 0.1}
	tests := []struct {
		name   string
		random []float64 // the numbers in the order they are used
		want   step
	}{
		{"temporary error", []float64{0.05}, temporaryError},
		{"drop before", []float64{0.15, 0.4}, dropBefore},
		{"drop after", []float64{0.15, 0.6}, dropAfter},
		{"shortest delay", []float64{0.25, 0, 0.4}, step{Before: phase{DelayMS: 500}}},
		{"longest delay", []float64{0.25, 0.9999, 0.6}, step{After: phase{DelayMS: 2999}}},
		{"429 in seconds", []float64{0.35, 0.9999, 0.6}, step{Before: phase{Fault: faultRateLimit}, RetryAfter: "3"}},
		{"429 as a date, rounded up", []float64{0.35, 0, 0.4},
			step{Before: phase{Fault: faultRateLimit}, RetryAfter: "Thu, 01 Jan 2026 12:00:02 GMT"}},
		{"no fault", []float64{0.45}, normal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			numbers := tt.random
			got := rates.randomStep(func() float64 {
				next := numbers[0]
				numbers = numbers[1:]
				return next
			}, now)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if err := got.validate(); err != nil {
				t.Errorf("the step breaks the contract: %v", err)
			}
		})
	}
}

func TestRates(t *testing.T) {
	for _, rates := range []Rates{{Delay: -0.1}, {Delay: 1.1}, {Delay: math.NaN()}, {Delay: 0.6, RateLimit: 0.6}} {
		if _, err := New(context.Background(), nil, rates); err == nil {
			t.Errorf("%+v was accepted", rates)
		}
	}
	// Automated tests rely on this.
	if got := (Rates{}).randomStep(func() float64 { return 0 }, time.Now()); got != normal {
		t.Errorf("without rates there was a fault: %+v", got)
	}
}
