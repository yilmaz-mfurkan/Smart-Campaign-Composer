package delivery

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// These checks run in every worker at the same time. Each change has a condition
// that is only true once, so it does not matter which worker is first.

// expireLeases finds messages whose worker never stored a result. The request may
// have been accepted, so this is an ambiguous attempt like a timeout.
func (w *Worker) expireLeases(ctx context.Context) (changed int, err error) {
	// An error of Query is returned by CollectRows as well.
	rows, _ := w.queue.db.Query(ctx, `
		SELECT id, claim_no FROM messages
		WHERE status = 'sending' AND lease_until <= now()
		ORDER BY lease_until LIMIT 100`)
	expired, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c claim, err error) {
		return c, row.Scan(&c.messageID, &c.no)
	})
	if err != nil {
		return 0, fmt.Errorf("find expired leases: %w", err)
	}
	for _, c := range expired {
		// Not stored if the worker was faster after all.
		stored, err := w.queue.save(ctx, c, Result{Outcome: LeaseExpired})
		if err != nil {
			return changed, err
		}
		if stored {
			changed++
		}
	}
	return changed, nil
}

// passDeadlines ends messages that waited too long for a retry, for example during
// a long pause of the channel. Messages in flight end when their result is stored.
func (w *Worker) passDeadlines(ctx context.Context) (changed int, err error) {
	tag, err := w.queue.db.Exec(ctx, `
		UPDATE messages
		SET status = CASE WHEN has_ambiguous_attempt THEN 'unknown' ELSE 'failed' END, reason = $1
		WHERE status = 'pending' AND retry_deadline <= now()`, reasonDeadlinePassed)
	if err != nil {
		return 0, fmt.Errorf("end messages past their deadline: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// completeCampaigns ends campaigns without open messages. A campaign gets all its
// messages in the transaction that approves it, so none can be added later.
func (w *Worker) completeCampaigns(ctx context.Context) (changed int, err error) {
	tag, err := w.queue.db.Exec(ctx, `
		UPDATE campaigns c
		SET status = 'completed', completed_at = now()
		WHERE status = 'sending' AND NOT EXISTS (
			SELECT 1 FROM messages m WHERE m.campaign_id = c.id AND m.status IN ('pending', 'sending'))`)
	if err != nil {
		return 0, fmt.Errorf("complete campaigns: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
