package delivery

import (
	"testing"
	"time"
)

const plenty = 30 * time.Minute

func TestDecide(t *testing.T) {
	tests := []struct {
		name    string
		history history
		result  Result
		want    decision // delay is only compared if it is not zero
	}{
		{"accepted", history{failures: 3, ambiguous: true, untilDeadline: plenty}, Result{Outcome: Accepted},
			decision{status: "sent", failures: 3, ambiguous: true}},
		{"rejected", history{untilDeadline: plenty}, Result{Outcome: Rejected},
			decision{status: "failed", reason: "rejected"}},
		{"key conflict", history{untilDeadline: plenty}, Result{Outcome: KeyConflict},
			decision{status: "unknown", reason: "key_conflict"}},

		// A 400 is about this request. An earlier one may have been accepted.
		{"rejected after an ambiguous attempt", history{failures: 1, ambiguous: true, untilDeadline: plenty}, Result{Outcome: Rejected},
			decision{status: "unknown", reason: "rejected", failures: 1, ambiguous: true}},

		{"temporary error", history{untilDeadline: plenty}, Result{Outcome: TemporaryError},
			decision{status: "pending", failures: 1}},
		{"ambiguous", history{untilDeadline: plenty}, Result{Outcome: Ambiguous},
			decision{status: "pending", failures: 1, ambiguous: true}},
		{"lease expired", history{untilDeadline: plenty}, Result{Outcome: LeaseExpired},
			decision{status: "pending", failures: 1, ambiguous: true}},
		{"temporary error does not clear the ambiguity", history{failures: 1, ambiguous: true, untilDeadline: plenty}, Result{Outcome: TemporaryError},
			decision{status: "pending", failures: 2, ambiguous: true}},
		{"rate limited does not clear the ambiguity", history{ambiguous: true, untilDeadline: plenty}, Result{Outcome: RateLimited, RetryAfter: time.Second},
			decision{status: "pending", ambiguous: true, delay: time.Second}},

		{"ninth failure", history{failures: 8, untilDeadline: plenty}, Result{Outcome: TemporaryError},
			decision{status: "pending", failures: 9}},
		{"budget used", history{failures: 9, untilDeadline: plenty}, Result{Outcome: TemporaryError},
			decision{status: "failed", reason: "retries_exhausted", failures: 10}},
		{"budget used after an ambiguous attempt", history{failures: 9, ambiguous: true, untilDeadline: plenty}, Result{Outcome: TemporaryError},
			decision{status: "unknown", reason: "retries_exhausted", failures: 10, ambiguous: true}},
		{"budget used by an ambiguous attempt", history{failures: 9, untilDeadline: plenty}, Result{Outcome: Ambiguous},
			decision{status: "unknown", reason: "retries_exhausted", failures: 10, ambiguous: true}},

		// These say nothing about the message, so they do not use its budget.
		{"rate limited", history{failures: 9, untilDeadline: plenty}, Result{Outcome: RateLimited, RetryAfter: 7 * time.Second},
			decision{status: "pending", failures: 9, delay: 7 * time.Second}},
		{"not sent", history{failures: 9, untilDeadline: plenty}, Result{Outcome: NotSent},
			decision{status: "pending", failures: 9}},
		{"connection failed", history{failures: 9, untilDeadline: plenty}, Result{Outcome: ConnectionFailed},
			decision{status: "pending", failures: 9, delay: 5 * time.Second}},

		{"next attempt after the deadline", history{untilDeadline: 500 * time.Millisecond}, Result{Outcome: TemporaryError},
			decision{status: "failed", reason: "retry_deadline_passed", failures: 1}},
		{"next attempt after the deadline, ambiguous", history{untilDeadline: 500 * time.Millisecond}, Result{Outcome: Ambiguous},
			decision{status: "unknown", reason: "retry_deadline_passed", failures: 1, ambiguous: true}},
		{"rate limited until after the deadline", history{untilDeadline: time.Minute}, Result{Outcome: RateLimited, RetryAfter: time.Hour},
			decision{status: "failed", reason: "retry_deadline_passed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decide(tt.history, tt.result, 0)
			if tt.want.delay == 0 {
				got.delay = 0
			}
			if got != tt.want {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// Whatever happens, an ambiguous message must not be reported as not sent.
func TestAmbiguityIsNeverLost(t *testing.T) {
	outcomes := []Outcome{Accepted, Rejected, RateLimited, TemporaryError, Ambiguous,
		KeyConflict, NotSent, ConnectionFailed, LeaseExpired}
	for _, outcome := range outcomes {
		for failures := range maxFailures {
			for _, left := range []time.Duration{0, plenty} {
				d := decide(history{failures, true, left}, Result{Outcome: outcome}, 1)
				if !d.ambiguous || d.status == "failed" || d.status == "skipped" {
					t.Errorf("%s after %d failures, %s left: got %+v", outcome, failures, left, d)
				}
			}
		}
	}
}

func TestBackoff(t *testing.T) {
	want := []time.Duration{1, 2, 4, 8, 16, 32, 64, 120, 120}
	for i, seconds := range want {
		if got := backoff(i+1, 0); got != seconds*time.Second {
			t.Errorf("failure %d: got %s, want %ds", i+1, got, seconds)
		}
		// Messages that failed together should not all come back together.
		if low, high := backoff(i+1, 0), backoff(i+1, 1); high <= low || high > low*5/4 {
			t.Errorf("failure %d: jitter from %s to %s", i+1, low, high)
		}
	}
}
