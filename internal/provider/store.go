package provider

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

type result int

const (
	accepted result = iota // stored now
	replayed               // the same message was accepted earlier
	conflict               // the key was used for a different message
)

// accept stores the message under its key, unless the key was already used. It
// returns the ID of the message that owns the key.
//
// The INSERT decides, not a check before it. If two requests with one key arrive
// together, Postgres makes the second INSERT wait for the first and then reports
// a conflict, so exactly one of them is stored.
func accept(ctx context.Context, db *pgxpool.Pool, key string, m message) (result, string, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO accepted_messages (idempotency_key, campaign_id, channel, recipient, subject, body)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING provider_message_id`,
		key, m.CampaignID, m.Channel, m.To, m.Subject, m.Body).Scan(&id)
	if err == nil {
		return accepted, id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, "", fmt.Errorf("store message: %w", err)
	}

	// The key exists. Accepted messages are never changed or deleted, so reading
	// the row in a second statement is safe.
	var original message
	err = db.QueryRow(ctx, `
		SELECT provider_message_id, campaign_id, channel, recipient, subject, body
		FROM accepted_messages WHERE idempotency_key = $1`, key).
		Scan(&id, &original.CampaignID, &original.Channel, &original.To, &original.Subject, &original.Body)
	if err != nil {
		return 0, "", fmt.Errorf("read original message: %w", err)
	}
	if original != m {
		return conflict, "", nil
	}
	return replayed, id, nil
}
