package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InsertIfEmpty stores the demo data unless customers already exist. It reports
// whether it inserted anything.
//
// Everything happens in one transaction. A crash therefore leaves either no
// customers or all of them, and the check for existing customers can be trusted
// on the next start.
func InsertIfEmpty(ctx context.Context, db *pgxpool.Pool) (inserted bool, err error) {
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM customers)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return nil
		}
		inserted = true
		return insert(ctx, tx)
	})
	if err != nil {
		return false, fmt.Errorf("seed: %w", err)
	}
	return inserted, nil
}

func insert(ctx context.Context, tx pgx.Tx) error {
	// The database clock is the reference for everything else, so also here.
	var reference time.Time
	if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&reference); err != nil {
		return err
	}
	data := Generate(reference)

	_, err := tx.CopyFrom(ctx, pgx.Identifier{"customers"},
		[]string{"id", "first_name", "last_name", "city", "phone", "email", "sms_consent", "email_consent", "signed_up_at"},
		pgx.CopyFromSlice(len(data.Customers), func(i int) ([]any, error) {
			c := data.Customers[i]
			return []any{c.ID, c.FirstName, c.LastName, c.City, c.Phone, c.Email, c.SMSConsent, c.EmailConsent, c.SignedUpAt}, nil
		}))
	if err != nil {
		return fmt.Errorf("customers: %w", err)
	}

	_, err = tx.CopyFrom(ctx, pgx.Identifier{"customer_events"},
		[]string{"customer_id", "type", "amount", "occurred_at"},
		pgx.CopyFromSlice(len(data.Events), func(i int) ([]any, error) {
			e := data.Events[i]
			return []any{e.CustomerID, e.Type, e.Amount, e.OccurredAt}, nil
		}))
	if err != nil {
		return fmt.Errorf("customer events: %w", err)
	}

	// The customers were inserted with explicit IDs, which does not advance the
	// sequence. Without this, the next generated ID would already be taken.
	_, err = tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('customers', 'id'), max(id)) FROM customers`)
	return err
}
