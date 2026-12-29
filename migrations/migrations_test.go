package migrations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/database"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/migrations"
)

const (
	uniqueViolation = "23505"
	checkViolation  = "23514"

	insertMessage = `INSERT INTO messages (campaign_id, customer_id, channel, recipient, subject, body)
		VALUES ($1, 1, $2, 'recipient', $3, 'body')`
)

// newCampaign stores customers 1 and 2 and an empty campaign.
func newCampaign(t *testing.T, db *pgxpool.Pool) (campaignID string) {
	t.Helper()
	ctx := context.Background()
	_, err := db.Exec(ctx, `
		INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
		VALUES (1, 'Ayşe', 'Yılmaz', 'İstanbul', '+905000000001', 'a@example.com', true, true, now()),
		       (2, 'Can', 'Demir', 'Ankara', '+905000000002', 'b@example.com', true, true, now())`)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `INSERT INTO campaigns (brief, status) VALUES ('brief', 'review') RETURNING id`).Scan(&campaignID)
	if err != nil {
		t.Fatal(err)
	}
	return campaignID
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("got error %v, want Postgres error code %s", err, code)
	}
}

// One message means one idempotency key. A second row for the same customer
// would get a second key, and the provider would accept both.
func TestOneMessagePerCampaignCustomerAndChannel(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	campaign := newCampaign(t, db)

	if _, err := db.Exec(ctx, insertMessage, campaign, "sms", nil); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(ctx, insertMessage, campaign, "sms", nil)
	wantCode(t, err, uniqueViolation)

	// The other channel and another campaign are different messages.
	if _, err := db.Exec(ctx, insertMessage, campaign, "email", "subject"); err != nil {
		t.Fatalf("other channel: %v", err)
	}
	var other string
	err = db.QueryRow(ctx, `INSERT INTO campaigns (brief, status) VALUES ('other', 'review') RETURNING id`).Scan(&other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, insertMessage, other, "sms", nil); err != nil {
		t.Fatalf("other campaign: %v", err)
	}
}

// Recovery finds interrupted messages by their lease. A message that is
// `sending` without a lease would stay that way forever.
func TestSendingMessageAlwaysHasLease(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	campaign := newCampaign(t, db)
	if _, err := db.Exec(ctx, insertMessage, campaign, "sms", nil); err != nil {
		t.Fatal(err)
	}

	_, err := db.Exec(ctx, `UPDATE messages SET status = 'sending'`)
	wantCode(t, err, checkViolation)

	if _, err := db.Exec(ctx, `UPDATE messages SET status = 'sending', lease_until = now() + interval '15 seconds'`); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `UPDATE messages SET status = 'sent'`)
	wantCode(t, err, checkViolation)
}

// Phone and email are compared with the approved destination on every claim, so
// a value that is not normalized must never be stored.
func TestDestinationsAreStoredNormalized(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	newCampaign(t, db)

	for _, update := range []string{
		`UPDATE customers SET phone = '0500 000 00 01' WHERE id = 1`,
		`UPDATE customers SET email = 'A@Example.com' WHERE id = 1`,
	} {
		_, err := db.Exec(ctx, update)
		wantCode(t, err, checkViolation)
	}
}

func TestMigrationsCreateLimiterRows(t *testing.T) {
	db := testdb.New(t)
	var channels int
	err := db.QueryRow(context.Background(), `SELECT count(*) FROM channel_limits WHERE channel IN ('sms', 'email')`).Scan(&channels)
	if err != nil {
		t.Fatal(err)
	}
	if channels != 2 {
		t.Fatalf("got %d limiter rows, want one per channel", channels)
	}
}

func TestMigrateTwice(t *testing.T) {
	ctx := context.Background()
	url := testdb.NewEmpty(t)
	for range 2 {
		if err := database.Migrate(ctx, url, migrations.Files); err != nil {
			t.Fatal(err)
		}
	}
}
