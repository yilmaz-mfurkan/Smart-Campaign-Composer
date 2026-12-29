package migrations_test

import (
	"context"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// Once an attempt may have been accepted, no later event proves the opposite. The
// database refuses to say so, even if the code has a bug.
func TestAmbiguousMessageNeverEndsAsNotSent(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		status    string
		ambiguous bool
		allowed   bool
	}{
		{"failed", false, true},
		{"skipped", false, true},
		{"unknown", true, true},
		{"sent", true, true},
		{"failed", true, false},
		{"skipped", true, false},
	}
	for _, tt := range tests {
		name := tt.status
		if tt.ambiguous {
			name += " after an ambiguous attempt"
		}
		t.Run(name, func(t *testing.T) {
			db := testdb.New(t)
			campaign := newCampaign(t, db)
			if _, err := db.Exec(ctx, insertMessage, campaign, "sms", nil); err != nil {
				t.Fatal(err)
			}
			_, err := db.Exec(ctx, `UPDATE messages SET status = $1, has_ambiguous_attempt = $2`, tt.status, tt.ambiguous)
			if tt.allowed && err != nil {
				t.Fatal(err)
			}
			if !tt.allowed {
				wantCode(t, err, checkViolation)
			}
		})
	}
}
