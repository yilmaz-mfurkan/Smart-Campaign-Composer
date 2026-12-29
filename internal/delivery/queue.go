package delivery

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// queue is the messages table. The context of its methods should not end at
// shutdown: a claim or a result that is lost makes the message ambiguous.
type queue struct {
	db *pgxpool.Pool
}

// claim is the right to send a message once.
type claim struct {
	messageID, campaignID string // the message ID is also the idempotency key
	no                    int
	channel, recipient    string
	subject, body         string // no subject for sms
}

type claimResult int

const (
	nothingDue claimResult = iota
	claimed
	skipped // the next message must not be sent, and there may be more messages
)

// Due retries come first, because they have a deadline and new messages do not.
// Each kind has its own query so that each can read its own index in order.
const (
	dueRetry   = `m.retry_deadline > now()`
	newMessage = `m.retry_deadline IS NULL`
)

// claim takes the next message of a channel. When it returns, the attempt is
// already committed, so there is a trace of it even if the worker crashes.
func (q *queue) claim(ctx context.Context, channel string) (c claim, result claimResult, err error) {
	err = pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error {
		c, result, err = claimNext(ctx, tx, channel, dueRetry)
		if err == nil && result == nothingDue {
			c, result, err = claimNext(ctx, tx, channel, newMessage)
		}
		return err
	})
	if err != nil {
		return claim{}, nothingDue, fmt.Errorf("claim message: %w", err)
	}
	return c, result, nil
}

// hasDue says whether there is anything to claim, without changing anything.
func (q *queue) hasDue(ctx context.Context, channel string) (due bool, err error) {
	condition := func(kind string) string {
		return `EXISTS (SELECT 1 FROM messages m
			WHERE m.channel = $1 AND m.status = 'pending' AND m.next_attempt_at <= now() AND ` + kind + `)`
	}
	err = q.db.QueryRow(ctx, `SELECT `+condition(dueRetry)+` OR `+condition(newMessage), channel).Scan(&due)
	if err != nil {
		return false, fmt.Errorf("look for due messages: %w", err)
	}
	return due, nil
}

func claimNext(ctx context.Context, tx pgx.Tx, channel, kind string) (claim, claimResult, error) {
	c := claim{channel: channel}
	var ambiguous, hasConsent, sameDestination bool
	// SKIP LOCKED: another worker is already claiming a locked message.
	err := tx.QueryRow(ctx, `
		SELECT m.id, m.campaign_id, m.recipient, coalesce(m.subject, ''), m.body, m.has_ambiguous_attempt,
		       CASE m.channel WHEN 'sms' THEN c.sms_consent ELSE c.email_consent END,
		       CASE m.channel WHEN 'sms' THEN c.phone ELSE c.email END = m.recipient
		FROM messages m
		JOIN customers c ON c.id = m.customer_id
		WHERE m.channel = $1 AND m.status = 'pending' AND m.next_attempt_at <= now() AND `+kind+`
		ORDER BY m.next_attempt_at, m.id
		LIMIT 1
		FOR UPDATE OF m SKIP LOCKED`, channel).
		Scan(&c.messageID, &c.campaignID, &c.recipient, &c.subject, &c.body, &ambiguous, &hasConsent, &sameDestination)
	if errors.Is(err, pgx.ErrNoRows) {
		return claim{}, nothingDue, nil
	}
	if err != nil {
		return claim{}, nothingDue, err
	}

	if !hasConsent {
		return claim{}, skipped, skip(ctx, tx, c.messageID, ambiguous, reasonNoConsent)
	}
	if !sameDestination {
		return claim{}, skipped, skip(ctx, tx, c.messageID, ambiguous, reasonDestinationChanged)
	}

	err = tx.QueryRow(ctx, `
		UPDATE messages
		SET status = 'sending', claim_no = claim_no + 1,
		    lease_until = now() + interval '15 seconds',
		    retry_deadline = coalesce(retry_deadline, now() + interval '30 minutes')
		WHERE id = $1
		RETURNING claim_no`, c.messageID).Scan(&c.no)
	if err != nil {
		return claim{}, nothingDue, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO message_attempts (message_id, claim_no) VALUES ($1, $2)`, c.messageID, c.no)
	return c, claimed, err
}

// skip ends a message that must not be sent any more. After an ambiguous attempt
// we stop as well, but we do not know that nothing was sent.
func skip(ctx context.Context, tx pgx.Tx, messageID string, ambiguous bool, reason string) error {
	status := "skipped"
	if ambiguous {
		status = "unknown"
	}
	_, err := tx.Exec(ctx, `UPDATE messages SET status = $2, reason = $3 WHERE id = $1`, messageID, status, reason)
	return err
}

// save stores the result of a claim and decides what happens to the message.
// It returns false if the claim is no longer the current one, for example because
// the worker was frozen past its lease. Such a result is discarded.
func (q *queue) save(ctx context.Context, c claim, r Result) (stored bool, err error) {
	err = pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error {
		// The lock makes a second result for the same claim wait, and then find
		// that the message is not `sending` any more.
		var h history
		err := tx.QueryRow(ctx, `
			SELECT failure_count, has_ambiguous_attempt, retry_deadline - now()
			FROM messages
			WHERE id = $1 AND claim_no = $2 AND status = 'sending'
			FOR UPDATE`, c.messageID, c.no).Scan(&h.failures, &h.ambiguous, &h.untilDeadline)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		d := decide(h, r, rand.Float64())
		_, err = tx.Exec(ctx, `
			UPDATE messages
			SET status = $2, reason = nullif($3, ''), failure_count = $4, has_ambiguous_attempt = $5,
			    next_attempt_at = now() + $6::interval, lease_until = NULL
			WHERE id = $1`, c.messageID, d.status, d.reason, d.failures, d.ambiguous, d.delay)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE message_attempts
			SET finished_at = now(), outcome = $3, http_status = nullif($4, 0), error = nullif($5, '')
			WHERE message_id = $1 AND claim_no = $2`, c.messageID, c.no, r.Outcome, r.HTTPStatus, r.Error)
		stored = err == nil
		return err
	})
	if err != nil {
		return false, fmt.Errorf("save result: %w", err)
	}
	return stored, nil
}
