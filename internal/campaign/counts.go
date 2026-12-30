package campaign

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Counts are the recipients for every way to answer the questions about the
// audience, all at the same moment.
type Counts struct {
	ReferenceTime time.Time          `json:"reference_time"`
	Customers     int                `json:"customers"`
	Combinations  []CombinationCount `json:"combinations"`
}

// CombinationCount is the audience for one combination of answers.
type CombinationCount struct {
	Choice  map[string]string `json:"choice"` // question ID to option ID
	Matched int               `json:"matched"`
	SMS     int               `json:"sms"`
	Email   int               `json:"email"`
}

// CountCombinations counts all of them, or returns nil without a question about the
// audience.
//
// The numbers are compared with each other on the screen, so they need the same
// reference time and the same state of the database. By default, every statement
// would see what others have committed by then.
func CountCombinations(ctx context.Context, db *pgxpool.Pool, c Clarification) (*Counts, error) {
	combinations, err := c.Combinations()
	if err != nil || len(combinations) == 0 {
		return nil, err
	}
	var counts Counts
	err = pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&counts.ReferenceTime); err != nil {
			return fmt.Errorf("count combinations: %w", err)
		}
		counts.ReferenceTime = counts.ReferenceTime.UTC()
		for _, combination := range combinations {
			a, err := CountAudience(ctx, tx, combination.Rule, counts.ReferenceTime)
			if err != nil {
				return err
			}
			counts.Customers = a.Customers
			counts.Combinations = append(counts.Combinations, CombinationCount{combination.Choice, a.Matched, a.SMS, a.Email})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &counts, nil
}
