package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const foreignKeyViolation = "23503"

// campaignRecords are the records that belong to one campaign.
type campaignRecords struct {
	campaign, analysis, smsGeneration string
	snapshot                          int64
}

func newCampaignRecords(t *testing.T, db *pgxpool.Pool) campaignRecords {
	t.Helper()
	ctx := context.Background()
	var r campaignRecords

	err := db.QueryRow(ctx, `INSERT INTO campaigns (brief, status) VALUES ('brief', 'review') RETURNING id`).Scan(&r.campaign)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `
		INSERT INTO audience_snapshots (campaign_id, rule_version, reference_time, customer_count, matched_count, sms_count, email_count)
		VALUES ($1, 1, now(), 1, 1, 1, 1) RETURNING id`, r.campaign).Scan(&r.snapshot)
	if err != nil {
		t.Fatal(err)
	}
	insertGeneration := `
		INSERT INTO llm_generations (campaign_id, kind, provider, model, status)
		VALUES ($1, $2, 'mock', 'mock', 'running') RETURNING id`
	if err := db.QueryRow(ctx, insertGeneration, r.campaign, "analysis").Scan(&r.analysis); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, insertGeneration, r.campaign, "sms").Scan(&r.smsGeneration); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO campaign_contents (campaign_id, channel) VALUES ($1, 'sms')`, r.campaign)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A snapshot of another campaign would send messages to people nobody approved.
// Results of another campaign's LLM calls would show the wrong rule or text.
func TestCampaignOnlyReferencesItsOwnRecords(t *testing.T) {
	tests := []struct {
		name   string
		update string
		record func(campaignRecords) any
	}{
		{
			name:   "snapshot",
			update: `UPDATE campaigns SET current_snapshot_id = $2 WHERE id = $1`,
			record: func(r campaignRecords) any { return r.snapshot },
		},
		{
			name:   "analysis",
			update: `UPDATE campaigns SET current_analysis_id = $2 WHERE id = $1`,
			record: func(r campaignRecords) any { return r.analysis },
		},
		{
			name:   "content generation",
			update: `UPDATE campaign_contents SET current_generation_id = $2 WHERE campaign_id = $1`,
			record: func(r campaignRecords) any { return r.smsGeneration },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			db := testdb.New(t)
			own, other := newCampaignRecords(t, db), newCampaignRecords(t, db)

			tag, err := db.Exec(ctx, tt.update, own.campaign, tt.record(own))
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("own record: %d rows updated, error %v", tag.RowsAffected(), err)
			}

			_, err = db.Exec(ctx, tt.update, own.campaign, tt.record(other))
			wantCode(t, err, foreignKeyViolation)

			// Nothing is referenced before the first analysis or snapshot.
			if _, err := db.Exec(ctx, tt.update, own.campaign, nil); err != nil {
				t.Fatalf("no record: %v", err)
			}
		})
	}
}
