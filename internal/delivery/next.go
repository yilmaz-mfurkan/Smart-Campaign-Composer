package delivery

import (
	"context"
	"errors"
)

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

	// Nothing will be sent, so everything goes back.
	giveBack := func(ctx context.Context) error { return l.giveBack(ctx, p) }
	if result != claimed {
		return claim{}, false, errors.Join(err, cleanUp(ctx, giveBack))
	}
	return claim{}, false, errors.Join(err, cleanUp(ctx, giveBack, func(ctx context.Context) error {
		_, err := q.save(ctx, c, Result{Outcome: NotSent})
		return err
	}))
}
