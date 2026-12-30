package campaign

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Status of a campaign.
const (
	Analyzing      = "analyzing"
	NeedsInput     = "needs_input"
	AnalysisFailed = "analysis_failed"
	InReview       = "review"
	Sending        = "sending"
	Completed      = "completed"
)

// Why a request is refused. None of them changes anything.
var (
	ErrNotFound        = errors.New("there is no such campaign")
	ErrApproved        = errors.New("the campaign is approved and cannot change")
	ErrVersionConflict = errors.New("the campaign has another version")
	ErrWrongStatus     = errors.New("not possible in this status of the campaign")
	ErrGenerating      = errors.New("a text for this channel is being written")
	ErrNotSelected     = errors.New("the channel is not selected")
)

// Campaign is a campaign before its approval.
type Campaign struct {
	ID          string
	Brief       string
	Status      string
	Version     int          // rises with every change a person requests
	Rule        segment.Rule // the zero rule until the review
	RuleVersion int
	Intent      content.Intent
	Channels    []string
	Dialog      Dialog
	AnalysisID  string
	Failure     string // why the analysis failed, only in AnalysisFailed
	SnapshotID  int64
	Texts       []Text // always SMS, then email
}

// Notes are what the marketer should know about the rule on the screen.
type Notes struct {
	Assumptions []segment.Assumption // values in the rule that nobody wrote
	Ignored     []string             // criteria of the brief that are not in the rule
	Evidence    *Evidence            // where the offer is written, nil if a person decided about it
}

// Notes compares the current values with the result of the questions, which later
// edits never change. An assumption disappears when the marketer changes its value,
// and is there again after an undo. The same is true for the evidence of the offer.
func (c Campaign) Notes() Notes {
	n := Notes{Ignored: c.Dialog.Decisions.Unsupported}
	if c.Dialog.Result == nil {
		return n
	}
	values := c.Rule.Assumptions() // without a text, this is every value of the rule
	for _, a := range c.Dialog.Result.Assumptions {
		if slices.ContainsFunc(values, a.Equal) {
			n.Assumptions = append(n.Assumptions, a)
		}
	}
	if c.Dialog.Result.OfferPercent == c.Intent.OfferPercent {
		n.Evidence = c.Dialog.Result.Evidence
	}
	return n
}

// Load reads a campaign without locking it.
func Load(ctx context.Context, db queryer, id string) (Campaign, error) {
	return read(ctx, db, id, "")
}

func read(ctx context.Context, db queryer, id, locking string) (Campaign, error) {
	c := Campaign{ID: id}
	var scope string
	var rule, intent, dialog []byte
	err := db.QueryRow(ctx, `
		SELECT brief, status, version, coalesce(audience_scope, ''), rule, rule_version, intent, channels, dialog,
		       coalesce(current_analysis_id::text, ''), coalesce(current_snapshot_id, 0),
		       CASE status WHEN 'analysis_failed' THEN coalesce((
		           SELECT error->>'code' FROM llm_generations g WHERE g.id = current_analysis_id), '') ELSE '' END
		FROM campaigns WHERE id = $1 `+locking, id).
		Scan(&c.Brief, &c.Status, &c.Version, &scope, &rule, &c.RuleVersion, &intent, &c.Channels, &dialog,
			&c.AnalysisID, &c.SnapshotID, &c.Failure)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, ErrNotFound
	}
	if err == nil && scope != "" {
		c.Rule, err = segment.Parse(scope, rule)
	}
	if err == nil && intent != nil {
		c.Intent, _, err = content.ParseIntent(intent)
	}
	if err == nil {
		err = json.Unmarshal(dialog, &c.Dialog)
	}
	if err != nil {
		return Campaign{}, fmt.Errorf("read campaign: %w", err)
	}
	// With the lock, nobody can change the texts in between.
	c.Texts, err = readTexts(ctx, db, id)
	return c, err
}

// locked is a campaign whose row is locked by a transaction. Only lock returns
// one, so there is no way to store a campaign or a snapshot without the lock.
type locked struct {
	Campaign
	tx       pgx.Tx
	audience Audience // of the snapshot that this transaction created

	// What happens after the commit.
	start []writing
	stop  []string // the generations that nobody waits for any more
}

// lock waits for the row and reads what the transaction before has committed.
func lock(ctx context.Context, tx pgx.Tx, id string) (*locked, error) {
	c, err := read(ctx, tx, id, "FOR UPDATE")
	if err != nil {
		return nil, err
	}
	return &locked{Campaign: c, tx: tx}, nil
}

// check refuses a request for another version or status. Every request carries the
// version that was on the screen.
func (c *locked) check(version int, statuses ...string) error {
	switch {
	case c.Status == Sending || c.Status == Completed:
		return ErrApproved
	case c.Version != version:
		return ErrVersionConflict
	case !slices.Contains(statuses, c.Status):
		return ErrWrongStatus
	}
	return nil
}

// now is the time of the database at this moment. SQL now() would be the start of
// the transaction, which is before it waited for the lock.
func (c *locked) now(ctx context.Context) (now time.Time, err error) {
	err = c.tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), err
}

// save stores everything except the snapshot.
func (c *locked) save(ctx context.Context) error {
	var scope *string
	var rule, intent []byte
	var err error
	if s := c.Rule.Scope(); s != "" {
		scope = &s
		if rule, err = c.Rule.ConditionsJSON(); err != nil {
			return fmt.Errorf("save campaign: %w", err)
		}
		if intent, err = c.Intent.JSON(); err != nil {
			return fmt.Errorf("save campaign: %w", err)
		}
	}
	dialog, err := json.Marshal(c.Dialog)
	if err != nil {
		return fmt.Errorf("save campaign: %w", err)
	}
	channels := c.Channels
	if channels == nil {
		channels = []string{}
	}
	_, err = c.tx.Exec(ctx, `
		UPDATE campaigns
		SET status = $2, version = $3, audience_scope = $4, rule = $5, rule_version = $6, intent = $7,
		    channels = $8, dialog = $9, current_analysis_id = nullif($10, '')::uuid
		WHERE id = $1`,
		c.ID, c.Status, c.Version, scope, rule, c.RuleVersion, intent, channels, dialog, c.AnalysisID)
	if err != nil {
		return fmt.Errorf("save campaign: %w", err)
	}
	return nil
}

// enterReview takes over what the questions led to, and starts writing for every
// channel that somebody can receive.
func (s *Service) enterReview(ctx context.Context, c *locked, r *Resolution) error {
	c.Status = InReview
	c.Intent, c.Channels = r.Intent, r.Channels
	c.Dialog.Result = &Result{OfferPercent: r.Intent.OfferPercent, Evidence: r.Evidence, Assumptions: r.Assumptions}
	if err := c.setRule(ctx, r.Rule); err != nil {
		return err
	}
	for _, channel := range c.Channels {
		if c.audience.eligible(channel) == 0 {
			continue
		}
		if err := s.beginText(ctx, c, c.text(channel), false); err != nil {
			return err
		}
	}
	return nil
}

// setRule changes the rule and creates its snapshot. The campaign must be complete,
// because it is saved.
func (c *locked) setRule(ctx context.Context, rule segment.Rule) error {
	c.Rule = rule
	c.RuleVersion++
	if err := c.save(ctx); err != nil {
		return err
	}
	return c.snapshot(ctx)
}

// snapshot stores the audience of the current rule.
//
// The reference time is taken after the lock and in a statement of its own. A
// snapshot that waited for a newer rule therefore has that rule and a later time,
// and can never replace a newer one.
func (c *locked) snapshot(ctx context.Context) error {
	reference, err := c.now(ctx)
	if err != nil {
		return fmt.Errorf("create snapshot: %w", err)
	}
	s, err := storeSnapshot(ctx, c.tx, c.ID, c.Rule, c.RuleVersion, reference)
	c.SnapshotID, c.audience = s.ID, s.Audience
	return err
}
