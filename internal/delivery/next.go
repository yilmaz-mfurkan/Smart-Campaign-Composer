package delivery

import (
	"context"
	"errors"
)

// nextMessage finds a message to send with this permit. It returns false if there
// is nothing to send. The permit has then been given back.
//
// ctx ends when the shutdown starts. It is checked before every claim, because many
// messages can be skipped one after the other. A claim that has started belongs to
// work: it is finished, and its message is sent within the lifetime of the permit.
func nextMessage(ctx, work context.Context, q *queue, l *limiter, p permit) (c claim, found bool, err error) {
	// Skipping a message sends nothing, so the same permit is used for the next one.
	result := skipped
	for err == nil && result == skipped && !p.expired() && ctx.Err() == nil {
		c, result, err = q.claim(work, p.channel)
	}
	if err == nil && result == claimed {
		// The claim took some time. Another worker may have paused the channel, or
		// the permit may be too old by now. Expiry comes last, because the check
		// takes time as well.
		var valid bool
		valid, err = l.stillValid(work, p)
		if err == nil && valid && !p.expired() {
			return c, true, nil
		}
	}

	// Nothing will be sent, so everything goes back.
	giveBack := func(ctx context.Context) error { return l.giveBack(ctx, p) }
	if result != claimed {
		return claim{}, false, errors.Join(err, cleanUp(work, giveBack))
	}
	return claim{}, false, errors.Join(err, cleanUp(work, giveBack, func(ctx context.Context) error {
		_, err := q.save(ctx, c, Result{Outcome: NotSent})
		return err
	}))
}
