package delivery

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// These checks run in every worker at the same time. Each change has a condition
// that is only true once, so it does not matter which worker is first.
//
// They skip locked rows and look at them again in the next round. A row is normally
// locked only for a moment. But a worker that is frozen in the middle of a
// transaction keeps its locks, and waiting for it would stop the recovery of
// everything else.

// expireLeases finds messages whose worker never stored a result. The request may
// have been accepted, so this is an ambiguous attempt like a timeout.
func (w *Worker) expireLeases(ctx context.Context) (changed int, err error) {
	expired, err := w.expiredLeases(ctx)
	if err != nil {
		return 0, err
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

// expiredLeases keeps its locks only until it returns. Several workers can therefore
// find the same message, and save decides which of them is first.
func (w *Worker) expiredLeases(ctx context.Context) ([]claim, error) {
	// An error of Query is returned by CollectRows as well.
	rows, _ := w.queue.db.Query(ctx, `
		SELECT id, claim_no FROM messages
		WHERE status = 'sending' AND lease_until <= now()
		ORDER BY lease_until LIMIT 100
		FOR UPDATE SKIP LOCKED`)
	expired, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c claim, err error) {
		return c, row.Scan(&c.messageID, &c.no)
	})
	if err != nil {
		return nil, fmt.Errorf("find expired leases: %w", err)
	}
	return expired, nil
}

// passDeadlines ends messages that waited too long for a retry, for example during
// a long pause of the channel. Messages in flight end when their result is stored.
func (w *Worker) passDeadlines(ctx context.Context) (changed int, err error) {
	tag, err := w.queue.db.Exec(ctx, `
		UPDATE messages
		SET status = CASE WHEN has_ambiguous_attempt THEN 'unknown' ELSE 'failed' END, reason = $1
		WHERE id IN (
			SELECT id FROM messages
			WHERE status = 'pending' AND retry_deadline <= now()
			FOR UPDATE SKIP LOCKED)`, reasonDeadlinePassed)
	if err != nil {
		return 0, fmt.Errorf("end messages past their deadline: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// completeCampaigns ends campaigns without open messages. A campaign gets all its
// messages in the transaction that approves it, so none can be added later.
func (w *Worker) completeCampaigns(ctx context.Context) (changed int, err error) {
	tag, err := w.queue.db.Exec(ctx, `
		UPDATE campaigns
		SET status = 'completed', completed_at = now()
		WHERE id IN (
			SELECT id FROM campaigns c
			WHERE status = 'sending' AND NOT EXISTS (
				SELECT 1 FROM messages m WHERE m.campaign_id = c.id AND m.status IN ('pending', 'sending'))
			FOR UPDATE SKIP LOCKED)`)
	if err != nil {
		return 0, fmt.Errorf("complete campaigns: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
