// Package campaign holds the state of a campaign before it is approved.
package campaign

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// snapshotValidity is how long an audience may be used for an approval.
const snapshotValidity = 15 * time.Minute

// Audience is the size of an audience at one moment.
type Audience struct {
	Customers int // everybody, whether they match or not
	Matched   int // customers who match the rule, whether they agreed or not
	SMS       int // matched customers who agreed to receive SMS
	Email     int // the same for email
}

// Snapshot is a stored audience: exactly these customers can get the campaign.
type Snapshot struct {
	ID            int64
	RuleVersion   int
	ReferenceTime time.Time
	Audience
}

// queryer is a connection pool or a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CountAudience returns the size of an audience without storing it. It uses one
// statement, so the numbers belong together.
func CountAudience(ctx context.Context, db queryer, rule segment.Rule, reference time.Time) (a Audience, err error) {
	where, args, err := rule.Where(reference)
	if err != nil {
		return Audience{}, fmt.Errorf("count audience: %w", err)
	}
	err = db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM customers c WHERE `+segment.Everyone+`),
		       count(*), count(*) FILTER (WHERE c.sms_consent), count(*) FILTER (WHERE c.email_consent)
		FROM customers c
		WHERE `+where, args...).Scan(&a.Customers, &a.Matched, &a.SMS, &a.Email)
	if err != nil {
		return Audience{}, fmt.Errorf("count audience: %w", err)
	}
	return a, nil
}

// storeSnapshot stores the audience of a rule and makes it the current one of
// the campaign.
//
// Counting and storing is one statement on purpose. By default, every statement
// of a transaction sees what others have committed by then. With two statements,
// a customer who signs up in between would be stored without being counted, and
// the marketer would approve a number that is wrong.
//
// Only locked.snapshot may call it, because an older calculation could otherwise
// replace a newer one.
func storeSnapshot(ctx context.Context, tx pgx.Tx, campaignID string, rule segment.Rule, ruleVersion int, reference time.Time) (Snapshot, error) {
	where, args, err := rule.Where(reference)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create snapshot: %w", err)
	}
	s := Snapshot{RuleVersion: ruleVersion, ReferenceTime: reference}
	n := len(args) // $1 is the reference time
	args = append(args, campaignID, ruleVersion)

	// matched is used twice, so Postgres evaluates it once and keeps the result.
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		WITH matched AS (
			SELECT c.id, c.first_name, c.last_name, c.city, c.sms_consent, c.email_consent
			FROM customers c
			WHERE %s
		), snapshot AS (
			INSERT INTO audience_snapshots
				(campaign_id, rule_version, reference_time, customer_count, matched_count, sms_count, email_count)
			SELECT $%d::uuid, $%d::integer, $1, (SELECT count(*) FROM customers c WHERE %s),
			       count(*), count(*) FILTER (WHERE sms_consent), count(*) FILTER (WHERE email_consent)
			FROM matched
			RETURNING id, customer_count, matched_count, sms_count, email_count
		), members AS (
			INSERT INTO snapshot_members
				(snapshot_id, customer_id, first_name, last_name, city, sms_consent, email_consent)
			SELECT s.id, m.id, m.first_name, m.last_name, m.city, m.sms_consent, m.email_consent
			FROM snapshot s, matched m
		)
		SELECT id, customer_count, matched_count, sms_count, email_count FROM snapshot`,
		where, n+1, n+2, segment.Everyone), args...).
		Scan(&s.ID, &s.Customers, &s.Matched, &s.SMS, &s.Email)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create snapshot: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE campaigns SET current_snapshot_id = $2 WHERE id = $1`, campaignID, s.ID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("make snapshot current: %w", err)
	}
	return s, nil
}

func readSnapshot(ctx context.Context, db queryer, id int64) (Snapshot, error) {
	s := Snapshot{ID: id}
	err := db.QueryRow(ctx, `
		SELECT rule_version, reference_time, customer_count, matched_count, sms_count, email_count
		FROM audience_snapshots WHERE id = $1`, id).
		Scan(&s.RuleVersion, &s.ReferenceTime, &s.Customers, &s.Matched, &s.SMS, &s.Email)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	return s, nil
}

// CompareSnapshots returns how many customers are only in the new snapshot and
// how many are only in the old one.
func CompareSnapshots(ctx context.Context, db queryer, oldID, newID int64) (added, removed int, err error) {
	err = db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE o.customer_id IS NULL), count(*) FILTER (WHERE n.customer_id IS NULL)
		FROM (SELECT customer_id FROM snapshot_members WHERE snapshot_id = $1) o
		FULL JOIN (SELECT customer_id FROM snapshot_members WHERE snapshot_id = $2) n USING (customer_id)`,
		oldID, newID).Scan(&added, &removed)
	if err != nil {
		return 0, 0, fmt.Errorf("compare snapshots: %w", err)
	}
	return added, removed, nil
}

// Expired says whether the snapshot is too old to be approved. Its age counts from
// the reference time, because that is the moment the audience describes.
func (s Snapshot) Expired(now time.Time) bool {
	return !now.Before(s.Expires())
}

// Expires is the first moment at which the snapshot is too old.
func (s Snapshot) Expires() time.Time { return s.ReferenceTime.Add(snapshotValidity) }
