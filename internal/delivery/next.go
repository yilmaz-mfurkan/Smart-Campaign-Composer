package delivery

import (
	"context"
	"errors"
	"time"
)

// cleanupTimeout keeps shutdown short if the database does not answer. A cleanup
// that fails is covered by the lease and by testFor.
const cleanupTimeout = 2 * time.Second

// nextMessage finds a message to send with this permit. It returns false if there
// is nothing to send. The permit has then been given back.
func nextMessage(ctx context.Context, q *queue, l *limiter, p permit) (c claim, found bool, err error) {
	// Skipping a message sends nothing, so the same permit is used for the next one.
	result := skipped
	for err == nil && result == skipped && !p.expired() {
		c, result, err = q.claim(ctx, p.channel)
	}
	if err == nil && result == claimed {
		// The claim took some time. Another worker may have paused the channel, or
		// the permit may be too old by now. Expiry comes last, because the check
		// takes time as well.
		var valid bool
		valid, err = l.stillValid(ctx, p)
		if err == nil && valid && !p.expired() {
			return c, true, nil
		}
	}

	// Nothing will be sent. If ctx was cancelled, the cleanup would fail as well, so
	// it gets its own context.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if result == claimed {
		_, saveErr := q.save(cleanup, c, Result{Outcome: NotSent})
		err = errors.Join(err, saveErr)
	}
	return claim{}, false, errors.Join(err, l.giveBack(cleanup, p))
}
