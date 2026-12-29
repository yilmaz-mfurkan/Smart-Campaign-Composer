package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	slot           = 10526 * time.Microsecond // 95 requests per second
	permitLifetime = 40 * time.Millisecond
	maxPermitWait  = 250 * time.Millisecond

	// Circuit breaker
	failuresToOpen = 10
	openFor        = 30 * time.Second
	testFor        = 10 * time.Second // longer than a request can take
)

// limiter decides when a channel may send. Its state is one row per channel in
// channel_limits, shared by all workers. Every method is a single UPDATE of that
// row: Postgres runs them one after the other, and no lock is held in between.
type limiter struct {
	db *pgxpool.Pool
}

// permit allows one request.
type permit struct {
	channel     string
	requestedAt time.Time // before the query, because the answer may be late
	circuitNo   int
	test        bool // the only request while the circuit is half open
}

func (p permit) expired() bool {
	return time.Since(p.requestedAt) > permitLifetime
}

// request asks for permission to send now. There are no reservations: if the
// answer is no, ask again later.
//
// While the circuit is half open, the permit is a test. Granting it blocks the
// channel until the result is reported, but not longer than testFor in case the
// worker crashes.
func (l *limiter) request(ctx context.Context, channel string) (p permit, granted bool, err error) {
	p = permit{channel: channel, requestedAt: time.Now()}
	err = l.db.QueryRow(ctx, `
		UPDATE channel_limits
		SET next_slot = clock_timestamp() + $2::interval,
		    circuit_no = circuit_no + CASE WHEN consecutive_failures >= $3 THEN 1 ELSE 0 END,
		    circuit_open_until = CASE WHEN consecutive_failures >= $3 THEN clock_timestamp() + $4::interval END
		WHERE channel = $1
		  AND next_slot <= clock_timestamp()
		  AND (cooldown_until IS NULL OR cooldown_until <= clock_timestamp())
		  AND (circuit_open_until IS NULL OR circuit_open_until <= clock_timestamp())
		RETURNING circuit_no, consecutive_failures >= $3`,
		channel, slot, failuresToOpen, testFor).Scan(&p.circuitNo, &p.test)
	if errors.Is(err, pgx.ErrNoRows) {
		return permit{}, false, nil
	}
	if err != nil {
		return permit{}, false, fmt.Errorf("request permit: %w", err)
	}
	return p, true, nil
}

// waitingTime says when to ask again after a permit was refused. It is not a
// reservation, and a pause can also end early.
func (l *limiter) waitingTime(ctx context.Context, channel string) (d time.Duration, err error) {
	err = l.db.QueryRow(ctx, `
		SELECT greatest(next_slot, cooldown_until, circuit_open_until) - clock_timestamp()
		FROM channel_limits WHERE channel = $1`, channel).Scan(&d)
	if err != nil {
		return 0, fmt.Errorf("read waiting time: %w", err)
	}
	return min(max(d, time.Millisecond), maxPermitWait), nil
}

// report tells the limiter how a request ended. It is separate from storing the
// result of the message: what we know about a message never depends on the circuit.
func (l *limiter) report(ctx context.Context, p permit, r Result) error {
	switch r.Outcome {
	case NotSent:
		return l.giveBack(ctx, p)
	case RateLimited:
		// The pause comes first. Otherwise the channel would be open in between.
		if err := l.pause(ctx, p.channel, r.RetryAfter); err != nil {
			return err
		}
		return l.succeeded(ctx, p)
	case ConnectionFailed:
		if err := l.pauseIfCurrent(ctx, p, connectionPause); err != nil || !p.test {
			return err
		}
		return l.failed(ctx, p)
	case Accepted, Rejected, KeyConflict:
		return l.succeeded(ctx, p)
	default: // TemporaryError, Ambiguous
		return l.failed(ctx, p)
	}
}

// giveBack returns a permit that was not used. Without it, a test that sends
// nothing would block the channel until testFor has passed. The slot of a normal
// permit is simply lost.
func (l *limiter) giveBack(ctx context.Context, p permit) error {
	if !p.test {
		return nil
	}
	return l.update(ctx, "give back permit", `
		UPDATE channel_limits SET circuit_open_until = clock_timestamp()
		WHERE channel = $1 AND circuit_no = $2`, p.channel, p.circuitNo)
}

// stillValid checks right before sending that the channel has not been paused since
// the permit was granted. A new circuit number means that the circuit opened or that
// another test started. It does not read circuit_open_until, because a test permit
// blocks the channel itself.
func (l *limiter) stillValid(ctx context.Context, p permit) (valid bool, err error) {
	err = l.db.QueryRow(ctx, `
		SELECT circuit_no = $2 AND (cooldown_until IS NULL OR cooldown_until <= clock_timestamp())
		FROM channel_limits WHERE channel = $1`, p.channel, p.circuitNo).Scan(&valid)
	if err != nil {
		return false, fmt.Errorf("check permit: %w", err)
	}
	return valid, nil
}

// pause stops the channel after a 429. This is the only result that counts even if
// it is late, because it is an instruction from the provider. GREATEST ignores null.
func (l *limiter) pause(ctx context.Context, channel string, d time.Duration) error {
	return l.update(ctx, "pause channel", `
		UPDATE channel_limits SET cooldown_until = greatest(cooldown_until, clock_timestamp() + $2::interval)
		WHERE channel = $1`, channel, d)
}

// pauseIfCurrent stops the channel because of something we observed ourselves. An
// old observation must not pause a channel that a test request has just reopened.
func (l *limiter) pauseIfCurrent(ctx context.Context, p permit, d time.Duration) error {
	return l.update(ctx, "pause channel", `
		UPDATE channel_limits SET cooldown_until = greatest(cooldown_until, clock_timestamp() + $3::interval)
		WHERE channel = $1 AND circuit_no = $2`, p.channel, p.circuitNo, d)
}

// succeeded closes the circuit: the provider gave a clear answer. With no failure
// to forget, which is the normal case, it changes no row.
func (l *limiter) succeeded(ctx context.Context, p permit) error {
	return l.update(ctx, "record success", `
		UPDATE channel_limits SET consecutive_failures = 0, circuit_open_until = NULL
		WHERE channel = $1 AND circuit_no = $2 AND consecutive_failures > 0`, p.channel, p.circuitNo)
}

// failed counts a failure and opens the circuit if there were enough in a row.
// The new number makes the results of all requests still in flight outdated.
func (l *limiter) failed(ctx context.Context, p permit) error {
	return l.update(ctx, "record failure", `
		UPDATE channel_limits
		SET consecutive_failures = consecutive_failures + 1,
		    circuit_no = circuit_no + CASE WHEN consecutive_failures + 1 >= $3 THEN 1 ELSE 0 END,
		    circuit_open_until = CASE WHEN consecutive_failures + 1 >= $3 THEN clock_timestamp() + $4::interval END
		WHERE channel = $1 AND circuit_no = $2`, p.channel, p.circuitNo, failuresToOpen, openFor)
}

func (l *limiter) update(ctx context.Context, what, sql string, args ...any) error {
	if _, err := l.db.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
