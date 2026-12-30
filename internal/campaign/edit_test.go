package campaign

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// What a marketer writes without the LLM.
const manualIntent = `{"offer":{"type":"none"},"tone":"formal","language":"tr","message_goal":"Duyuru"}`

func (s *serviceTest) mustEdit(version int, e Edit) Campaign {
	s.t.Helper()
	if err := s.Edit(context.Background(), s.id, version, e); err != nil {
		s.t.Fatal(err)
	}
	return s.load()
}

func TestManualEntryAfterAFailedAnalysis(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, fails(errors.New("outage")))
	s.mustCreate(ankaraBrief)
	s.wait(AnalysisFailed)
	ctx := context.Background()
	for what, e := range map[string]Edit{
		"no rule":       {Intent: []byte(manualIntent)},
		"no intent":     {Rule: []byte(segmentOf(inAnkaraRule))},
		"an empty rule": {Rule: []byte(segmentOf(`[]`)), Intent: []byte(manualIntent)},
	} {
		s.unchanged(what, func() {
			var invalid InvalidInput
			if err := s.Edit(ctx, s.id, 1, e); !errors.As(err, &invalid) {
				t.Errorf("%s: got %v", what, err)
			}
		})
	}
	c := s.mustEdit(1, Edit{Rule: []byte(segmentOf(inAnkaraRule)), Intent: []byte(manualIntent)})
	if c.Status != InReview || c.Version != 2 || len(c.Channels) != 2 || c.Failure != "" {
		t.Errorf("got %+v", c)
	}
	if n := c.Notes(); n.Assumptions != nil || n.Evidence != nil || s.snapshot().Matched != 6 {
		t.Errorf("got notes %+v, snapshot %+v", n, s.snapshot())
	}
}

func TestEdit(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	first := s.snapshot()
	ctx := context.Background()

	c := s.mustEdit(1, Edit{Rule: []byte(segmentOf(`[{"type":"city","in":["Bursa"]}]`))})
	second := s.snapshot()
	if c.Version != 2 || c.RuleVersion != 2 || c.Intent.OfferPercent != 20 || second.ID == first.ID || second.Matched != 4 || second.RuleVersion != 2 {
		t.Errorf("another rule: got %+v, snapshot %+v", c, second)
	}
	// The same audience again. A new snapshot would look like a change of the rule.
	c = s.mustEdit(2, Edit{Rule: []byte(segmentOf(`[{"type":"city","in":["BURSA"]}]`)), Intent: []byte(manualIntent), Channels: []string{}})
	if c.Version != 3 || c.RuleVersion != 2 || s.snapshot() != second || c.Intent.OfferPercent != 0 || len(c.Channels) != 0 {
		t.Errorf("the same rule: got %+v", c)
	}
	c = s.mustEdit(3, Edit{Rule: []byte(everyone), Channels: []string{"email", "sms"}})
	if s.snapshot().Matched != 10 || !slices.Equal(c.Channels, []string{"sms", "email"}) {
		t.Errorf("every customer: got %+v, snapshot %+v", c, s.snapshot())
	}

	for what, e := range map[string]Edit{
		"empty rule": {Rule: []byte(segmentOf(`[]`))}, "no scope": {Rule: []byte(`{"conditions":[]}`)},
		"invalid intent": {Intent: []byte(`{}`)}, "unknown channel": {Channels: []string{"push"}}, "channel twice": {Channels: []string{"sms", "sms"}},
		"one valid part": {Intent: []byte(manualIntent), Channels: []string{"push"}},
	} {
		s.unchanged(what, func() {
			var invalid InvalidInput
			if err := s.Edit(ctx, s.id, 4, e); !errors.As(err, &invalid) {
				t.Errorf("%s: got %v", what, err)
			}
		})
	}
	s.unchanged("an edit of an old version", func() {
		if err := s.Edit(ctx, s.id, 3, Edit{Rule: []byte(everyone)}); !errors.Is(err, ErrVersionConflict) {
			t.Errorf("got %v", err)
		}
	})
	s.exec(`UPDATE campaigns SET status = 'sending' WHERE id = $1`, s.id)
	s.unchanged("an edit after the approval", func() {
		if err := s.Edit(ctx, s.id, 4, Edit{Rule: []byte(everyone)}); !errors.Is(err, ErrApproved) {
			t.Errorf("edit: got %v", err)
		}
		if err := s.Refresh(ctx, s.id, 4); !errors.Is(err, ErrApproved) {
			t.Errorf("refresh: got %v", err)
		}
	})
}

// The review shows which values nobody wrote and what was left out. Changing a
// value and undoing it must show the same notes again.
func TestNotesAfterEditAndUndo(t *testing.T) {
	t.Parallel()
	s := newQuestions(t)
	c := s.load()
	if err := s.submit(1, submit(c.AnalysisID, q1a+","+without)); err != nil {
		t.Fatal(err)
	}
	c = s.load()
	original, err := c.Rule.JSON()
	if err != nil {
		t.Fatal(err)
	}
	intent, err := c.Intent.JSON()
	if err != nil {
		t.Fatal(err)
	}

	check := func(what string, c Campaign, assumptions, evidence bool) {
		t.Helper()
		n := c.Notes()
		if got := len(n.Assumptions) == 1 && n.Assumptions[0].Equal(segment.Assumption{Condition: "signed_up", Field: "within_days", Value: 90}); got != assumptions || !assumptions && n.Assumptions != nil {
			t.Errorf("%s: got assumptions %+v", what, n.Assumptions)
		}
		if got := n.Evidence != nil && *n.Evidence == (Evidence{Quote: "%20 indirimi", Source: "brief"}); got != evidence {
			t.Errorf("%s: got evidence %+v", what, n.Evidence)
		}
		if !slices.Equal(n.Ignored, []string{"VIP"}) {
			t.Errorf("%s: got ignored criteria %q", what, n.Ignored)
		}
	}
	check("before", c, true, true)
	c = s.mustEdit(2, Edit{Rule: []byte(segmentOf(`[{"type":"city","in":["Ankara"]},{"type":"signed_up","within_days":60}]`))})
	check("another period", c, false, true)
	c = s.mustEdit(3, Edit{Rule: original})
	check("undo of the period", c, true, true)
	c = s.mustEdit(4, Edit{Intent: []byte(strings.Replace(manualIntent, `{"type":"none"}`, `{"type":"percent","value":25}`, 1))})
	check("another offer", c, true, false)
	c = s.mustEdit(5, Edit{Intent: intent})
	check("undo of the offer", c, true, true)
	if len(c.Dialog.History) != 1 || c.Dialog.History[0].Clarification.Counts == nil {
		t.Errorf("the history changed: %+v", c.Dialog.History)
	}
}

// A recount waits while another transaction changes the rule. It must count the new
// rule, at a time after that change. With the start of its own transaction as the
// reference time, the newer snapshot would have the older time.
func TestSnapshotUsesWhatIsTrueAfterTheLock(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.waitText("sms", Ready) // storing it needs the same lock

	ctx := context.Background()
	tx, err := s.testCampaign.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET rule = '[{"type":"city","in":["Bursa"]}]', rule_version = 2`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Refresh(ctx, s.id, 1) }()
	testdb.WaitFor(t, "the recount to wait for the lock", func() bool {
		return len(done) > 0 || s.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1
	})
	var changed time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&changed); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got := s.snapshot()
	if got.RuleVersion != 2 || got.Matched != 4 {
		t.Errorf("got %+v, want the audience of the new rule", got)
	}
	if !got.ReferenceTime.After(changed) {
		t.Errorf("the reference time %v is before the change at %v", got.ReferenceTime, changed)
	}
	if c := s.load(); c.RuleVersion != 2 || c.Version != 2 {
		t.Errorf("got %+v", c)
	}
}

// Whoever comes second has seen an older state, so it is refused.
func TestEditAndRefreshAtTheSameTime(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.waitText("sms", Ready) // storing it needs the same lock
	var refused atomic.Int32
	testdb.Overlap(t, s.testCampaign.db, `SELECT FROM campaigns FOR UPDATE`, 2, func(i int) {
		var err error
		if i == 0 {
			err = s.Edit(context.Background(), s.id, 1, Edit{Rule: []byte(everyone)})
		} else {
			err = s.Refresh(context.Background(), s.id, 1)
		}
		if errors.Is(err, ErrVersionConflict) {
			refused.Add(1)
		} else if err != nil {
			t.Error(err)
		}
	})
	if c, got := s.load(), s.snapshot(); refused.Load() != 1 || got.RuleVersion != c.RuleVersion || c.Version != 2 {
		t.Errorf("%d refused, campaign %+v, snapshot %+v", refused.Load(), c, got)
	}
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	before := s.snapshot()
	s.exec(`UPDATE customers SET city = 'Van' WHERE id = 1`)
	if err := s.Refresh(context.Background(), s.id, 1); err != nil {
		t.Fatal(err)
	}
	after := s.snapshot()
	if after.ID == before.ID || after.Matched != 5 || after.RuleVersion != 1 || !after.ReferenceTime.After(before.ReferenceTime) || s.load().Version != 2 {
		t.Errorf("got %+v after %+v", after, before)
	}
}
