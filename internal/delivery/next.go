package delivery

import (
	"context"
	"errors"
)

// nextMessage finds a message to send with this permit. It returns false if there
// is nothing to send. The permit has then been given back.
//
// Skipping a message sends nothing, so the same permit is used for the one after it.
func nextMessage(ctx context.Context, q *queue, l *limiter, p permit) (c claim, found bool, err error) {
	result := skipped
	for result == skipped && !p.expired() {
		c, result, err = q.claim(ctx, p.channel)
		if err != nil {
			return claim{}, false, errors.Join(err, l.giveBack(ctx, p))
		}
	}
	if result != claimed {
		return claim{}, false, l.giveBack(ctx, p)
	}
	if p.expired() {
		// The claim took too long. The message returns to the queue.
		_, err = q.save(ctx, c, Result{Outcome: NotSent})
		return claim{}, false, errors.Join(err, l.giveBack(ctx, p))
	}
	return c, true, nil
}
