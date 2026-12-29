// Package delivery sends approved messages through the provider.
package delivery

import "time"

// Outcome is what we know about one attempt after it ended.
type Outcome string

const (
	Accepted       Outcome = "accepted"        // the provider took the message
	Rejected       Outcome = "rejected"        // 400: this request will never be accepted
	RateLimited    Outcome = "rate_limited"    // 429
	TemporaryError Outcome = "temporary_error" // 503: this request was not accepted
	Ambiguous      Outcome = "ambiguous"       // may have been accepted: timeout, dropped connection, 500
	KeyConflict    Outcome = "key_conflict"    // 422: our key was used for a different message

	NotSent          Outcome = "not_sent"          // the permit expired, so we sent nothing
	ConnectionFailed Outcome = "connection_failed" // no connection, so we could not send anything
	LeaseExpired     Outcome = "lease_expired"     // the worker never stored a result
)

// Result describes how an attempt ended.
type Result struct {
	Outcome    Outcome
	HTTPStatus int           // 0 without a response
	Error      string        // a short code, never customer data or message text
	RetryAfter time.Duration // how long a 429 pauses the channel
}

const (
	maxFailures     = 10
	connectionPause = 5 * time.Second
)

// Reasons why a message ended without being sent.
const (
	reasonRejected           = "rejected"
	reasonKeyConflict        = "key_conflict"
	reasonRetriesExhausted   = "retries_exhausted"
	reasonDeadlinePassed     = "retry_deadline_passed"
	reasonNoConsent          = "no_consent"
	reasonDestinationChanged = "destination_changed"
)

// history is what earlier attempts tell us about a message.
type history struct {
	failures      int
	ambiguous     bool          // an attempt may have been accepted
	untilDeadline time.Duration // time left for retries
}

// decision is what happens to a message after an attempt.
type decision struct {
	status    string
	reason    string // empty unless the message ended without being sent
	failures  int
	ambiguous bool
	delay     time.Duration // until the next attempt, if the status is pending
}

// decide applies the retry rules. random is at least 0 and less than 1.
func decide(h history, r Result, random float64) decision {
	d := decision{status: "pending", failures: h.failures, ambiguous: h.ambiguous}
	switch r.Outcome {
	case Accepted:
		d.status = "sent"
		return d
	case Rejected:
		return d.end(reasonRejected)
	case KeyConflict:
		// Our key belongs to a different message, so we know nothing about this one.
		d.status, d.reason = "unknown", reasonKeyConflict
		return d

	// These say nothing about the message, so they do not use its budget.
	case NotSent:
		d.delay = 0
	case RateLimited:
		d.delay = r.RetryAfter
	case ConnectionFailed:
		d.delay = connectionPause

	case TemporaryError:
		d.failures++
		d.delay = backoff(d.failures, random)
	default: // Ambiguous and LeaseExpired. An outcome we do not know is ambiguous, too.
		d.ambiguous = true
		d.failures++
		d.delay = backoff(d.failures, random)
	}

	if d.failures >= maxFailures {
		return d.end(reasonRetriesExhausted)
	}
	if d.delay >= h.untilDeadline {
		return d.end(reasonDeadlinePassed)
	}
	return d
}

// end finishes a message that was not accepted as far as we know. Once an attempt
// was ambiguous, not even a 400 proves that the message was never accepted.
func (d decision) end(reason string) decision {
	d.status, d.reason, d.delay = "failed", reason, 0
	if d.ambiguous {
		d.status = "unknown"
	}
	return d
}

// backoff doubles from 1 second up to 2 minutes. Up to a quarter is added at
// random, so messages that failed together do not all come back together.
func backoff(failures int, random float64) time.Duration {
	delay := 2 * time.Minute
	if failures <= 7 {
		delay = time.Second << (failures - 1)
	}
	return delay + time.Duration(random*float64(delay)/4)
}
