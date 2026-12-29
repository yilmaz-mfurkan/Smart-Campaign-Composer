package provider

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// A step describes what goes wrong with one request, before and after the
// message is accepted. The zero value is a normal request.
type step struct {
	Before phase `json:"before"`
	After  phase `json:"after"`
	// RetryAfter is the exact header value of a 429, so that a script can also
	// send an invalid one. Empty means no header.
	RetryAfter string `json:"retry_after"`
}

// A phase waits first and then fails, if it has a fault.
type phase struct {
	DelayMS int    `json:"delay_ms"`
	Fault   string `json:"fault"`
}

const (
	faultDrop      = "drop" // close the connection without an answer
	faultRateLimit = "429"
	faultTemporary = "503"
	faultRejected  = "400" // for example because the rules of the provider changed

	maxDelayMS = 60_000
)

// The contract of the provider: 400, 429 and 503 mean that this request did not cause
// an acceptance, so they can only happen before it. They say nothing about
// earlier requests with the same key. All other failures say nothing at all.
var (
	faultsBefore = []string{"", faultDrop, "500", "502", "504", faultRateLimit, faultTemporary, faultRejected}
	faultsAfter  = []string{"", faultDrop, "500", "502", "504"}
)

func (s step) validate() error {
	if !slices.Contains(faultsBefore, s.Before.Fault) {
		return fmt.Errorf("fault %q is not possible before acceptance", s.Before.Fault)
	}
	if !slices.Contains(faultsAfter, s.After.Fault) {
		return fmt.Errorf("fault %q is not possible after acceptance", s.After.Fault)
	}
	for _, delay := range []int{s.Before.DelayMS, s.After.DelayMS} {
		if delay < 0 || delay > maxDelayMS {
			return fmt.Errorf("delay_ms must be between 0 and %d", maxDelayMS)
		}
	}
	return nil
}

// scripts holds the next steps for single recipients. Tests use it to produce an
// exact sequence of failures.
type scripts struct {
	mu    sync.Mutex
	steps map[string][]step
}

func (s *scripts) set(recipient string, steps []step) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps[recipient] = steps
}

// next takes the next step of a recipient. Reading and removing it happen under
// one lock, so parallel requests never get the same step.
func (s *scripts) next(recipient string) (step, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	remaining := s.steps[recipient]
	if len(remaining) == 0 {
		return step{}, false
	}
	s.steps[recipient] = remaining[1:]
	return remaining[0], true
}

// Rates are the probabilities of random faults, from 0 to 1. The zero value
// never fails.
type Rates struct {
	TemporaryError    float64
	DroppedConnection float64
	Delay             float64
	RateLimit         float64
}

func (r Rates) validate() error {
	sum := 0.0
	for _, rate := range []float64{r.TemporaryError, r.DroppedConnection, r.Delay, r.RateLimit} {
		if !(rate >= 0 && rate <= 1) { // also false for NaN
			return fmt.Errorf("fault rate %v is not between 0 and 1", rate)
		}
		sum += rate
	}
	if sum > 1 {
		return errors.New("the fault rates add up to more than 1")
	}
	return nil
}

// randomStep chooses at most one fault. random returns numbers from 0 up to but
// not including 1.
func (r Rates) randomStep(random func() float64, now time.Time) step {
	// Half of the faults that can happen on both sides happen before acceptance.
	beforeOrAfter := func(p phase) step {
		if random() < 0.5 {
			return step{Before: p}
		}
		return step{After: p}
	}

	x := random()
	if x < r.TemporaryError {
		return step{Before: phase{Fault: faultTemporary}}
	}
	x -= r.TemporaryError
	if x < r.DroppedConnection {
		return beforeOrAfter(phase{Fault: faultDrop})
	}
	x -= r.DroppedConnection
	if x < r.Delay {
		return beforeOrAfter(phase{DelayMS: 500 + int(random()*2500)}) // 0.5 to 3 seconds
	}
	x -= r.Delay
	if x < r.RateLimit {
		seconds := 1 + int(random()*3)
		retryAfter := strconv.Itoa(seconds)
		if random() < 0.5 {
			retryAfter = httpDate(now.Add(time.Duration(seconds) * time.Second))
		}
		return step{Before: phase{Fault: faultRateLimit}, RetryAfter: retryAfter}
	}
	return step{}
}

// httpDate formats the other allowed form of Retry-After. It has no fractions of
// a second, so it is rounded up. Rounded down, it could ask for a retry too early.
func httpDate(t time.Time) string {
	if rounded := t.Truncate(time.Second); rounded.Before(t) {
		t = rounded.Add(time.Second)
	}
	return t.UTC().Format(http.TimeFormat)
}
