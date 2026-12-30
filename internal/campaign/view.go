package campaign

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// View is a campaign as the marketer sees it. Everything in it was read at the same
// moment.
type View struct {
	Campaign
	ReadAt     time.Time
	Title      string
	CreatedAt  time.Time
	ApprovedAt *time.Time
	Snapshot   *Snapshot // nil until the review
	Change     *Change
	Review     Review            // only in InReview
	Delivery   []ChannelDelivery // only after the approval
}

// Change is what is different from the count before, if that one was for the same
// rule.
type Change struct{ Added, Removed int }

// ChannelDelivery says how far a channel is.
type ChannelDelivery struct {
	Channel                                          string
	Pending, Sending, Sent, Failed, Skipped, Unknown int
	PausedUntil                                      time.Time // zero: not paused
}

// ListItem is a campaign in the list.
type ListItem struct {
	ID           string
	Title        string
	Status       string
	CreatedAt    time.Time
	UnknownCount int
}

// title is the goal of the message as soon as one was understood, and the brief until
// then. It is calculated, so it cannot be outdated.
const title = `coalesce(
	intent->>'message_goal',
	dialog->'current'->'intent'->>'message_goal',
	dialog->'history'->-1->'clarification'->'intent'->>'message_goal',
	brief)`

// List returns all campaigns, the newest first.
func (s *Service) List(ctx context.Context) ([]ListItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, `+title+`, status, created_at,
		       (SELECT count(*) FROM messages m WHERE m.campaign_id = c.id AND m.status = 'unknown')
		FROM campaigns c ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ListItem])
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	return list, nil
}

// View reads a campaign. Every answer and every event is a View, so they cannot
// disagree.
//
// The browser ignores a state with an earlier ReadAt. Postgres decides what a
// transaction sees in its first statement, so that statement also reads the time, and
// only one of them runs at once. Otherwise a slow one could see an older state and
// still get the later time. Whoever waits holds no connection.
func (s *Service) View(ctx context.Context, id string) (v View, err error) {
	select {
	case s.reading <- struct{}{}:
	case <-ctx.Done():
		return View{}, ctx.Err()
	}
	started := sync.OnceFunc(func() { <-s.reading })
	defer started()

	err = pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT clock_timestamp(), `+title+`, created_at, approved_at FROM campaigns WHERE id = $1`, id).
			Scan(&v.ReadAt, &v.Title, &v.CreatedAt, &v.ApprovedAt)
		started()
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("view campaign: %w", err)
		}
		if v.Campaign, err = read(ctx, tx, id, ""); err != nil {
			return err
		}
		if v.SnapshotID != 0 {
			snapshot, err := readSnapshot(ctx, tx, v.SnapshotID)
			if err != nil {
				return err
			}
			v.Snapshot = &snapshot
		}
		switch v.Status {
		case InReview:
			if v.Change, err = readChange(ctx, tx, id, *v.Snapshot); err != nil {
				return err
			}
			v.Review, err = CheckCampaign(ctx, tx, v.state(*v.Snapshot), v.ReadAt)
		case Sending, Completed:
			v.Delivery, err = readDelivery(ctx, tx, id, v.ReadAt)
		}
		return err
	})
	if err != nil {
		return View{}, err
	}
	return v, nil
}

// readChange compares a snapshot with the one before it.
func readChange(ctx context.Context, db queryer, campaignID string, s Snapshot) (*Change, error) {
	var before *int64
	err := db.QueryRow(ctx, `SELECT max(id) FROM audience_snapshots WHERE campaign_id = $1 AND rule_version = $2 AND id < $3`,
		campaignID, s.RuleVersion, s.ID).Scan(&before)
	if err != nil {
		return nil, fmt.Errorf("find the snapshot before: %w", err)
	}
	if before == nil {
		return nil, nil
	}
	var change Change
	change.Added, change.Removed, err = CompareSnapshots(ctx, db, *before, s.ID)
	return &change, err
}

// readDelivery returns the counts of every channel with messages. A channel without
// open messages is not paused, because nothing waits.
func readDelivery(ctx context.Context, db queryer, campaignID string, now time.Time) ([]ChannelDelivery, error) {
	rows, err := db.Query(ctx, `
		SELECT channel,
		       count(*) FILTER (WHERE status = 'pending'), count(*) FILTER (WHERE status = 'sending'),
		       count(*) FILTER (WHERE status = 'sent'), count(*) FILTER (WHERE status = 'failed'),
		       count(*) FILTER (WHERE status = 'skipped'), count(*) FILTER (WHERE status = 'unknown'),
		       (SELECT greatest(cooldown_until, circuit_open_until) FROM channel_limits l WHERE l.channel = m.channel)
		FROM messages m WHERE campaign_id = $1
		GROUP BY channel ORDER BY channel DESC`, campaignID) // SMS, then email
	if err != nil {
		return nil, fmt.Errorf("read delivery: %w", err)
	}
	var list []ChannelDelivery
	var d ChannelDelivery
	var paused *time.Time
	_, err = pgx.ForEachRow(rows, []any{&d.Channel, &d.Pending, &d.Sending, &d.Sent, &d.Failed, &d.Skipped, &d.Unknown, &paused}, func() error {
		d.PausedUntil = time.Time{}
		if paused != nil && paused.After(now) && d.Pending+d.Sending > 0 {
			d.PausedUntil = paused.UTC()
		}
		list = append(list, d)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read delivery: %w", err)
	}
	return list, nil
}
