package campaign

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

// Why an approval is refused, in addition to the errors of every change.
var (
	ErrAlreadyApproved = errors.New("the campaign was approved with another request")
	ErrSnapshotExpired = errors.New("the audience was counted too long ago")
)

// Mismatch means that something on the screen is not what is stored.
type Mismatch struct{ Field string }

func (e Mismatch) Error() string { return "the request differs from the campaign in " + e.Field }

// Blocked means that the campaign cannot be approved as it is.
type Blocked []content.Problem

func (e Blocked) Error() string { return "the campaign has blockers" }

// Unacknowledged means that the accepted warnings are not exactly the required ones.
type Unacknowledged struct{ Required []string }

func (e Unacknowledged) Error() string { return "the warnings were not acknowledged" }

// Approval is everything the marketer had on the screen.
type Approval struct {
	Version      int                       `json:"version"`
	SnapshotID   int64                     `json:"snapshot_id"`
	Acknowledged []string                  `json:"acknowledged"`
	Rule         jsontext.Value            `json:"rule"`
	Intent       jsontext.Value            `json:"intent"`
	Channels     []string                  `json:"channels"`
	Messages     map[string]jsontext.Value `json:"messages"`
}

// approval is a request in a form that can be compared.
type approval struct {
	version      int
	snapshotID   int64
	acknowledged []string // sorted
	basis        Basis
	channels     []string
	messages     map[string]content.Message
}

func (a Approval) parse() (p approval, err error) {
	p = approval{version: a.Version, snapshotID: a.SnapshotID, acknowledged: slices.Sorted(slices.Values(a.Acknowledged)), messages: map[string]content.Message{}}
	var invalid InvalidInput
	var problems []content.Problem
	if p.basis.Rule, problems, err = parseRule(a.Rule); err != nil {
		return p, err
	}
	invalid = append(invalid, problems...)
	if p.basis.Intent, problems, err = parseIntent(a.Intent); err != nil {
		return p, err
	}
	invalid = append(invalid, problems...)
	p.channels, problems = parseChannels(a.Channels)
	invalid = append(invalid, problems...)
	for channel, data := range a.Messages {
		if invalid = append(invalid, checkText(Edit{Channel: channel, Message: data})...); len(invalid) == 0 {
			p.messages[channel], _ = content.ParseMessage(channel, data)
		}
	}
	if len(invalid) > 0 {
		return p, invalid
	}
	return p, nil
}

// differs returns the first field in which two approvals differ, or "". The
// acknowledged warnings are not part of it.
func (a approval) differs(b approval) string {
	switch {
	case a.version != b.version:
		return "version"
	case a.snapshotID != b.snapshotID:
		return "snapshot_id"
	case !a.basis.Rule.Equal(b.basis.Rule):
		return "rule"
	case a.basis.Intent != b.basis.Intent:
		return "intent"
	case !slices.Equal(a.channels, b.channels):
		return "channels"
	}
	for _, channel := range allChannels {
		one, inOne := a.messages[channel]
		other, inOther := b.messages[channel]
		if inOne != inOther || one != other {
			return "messages." + channel
		}
	}
	return ""
}

// onScreen is the approval that fits what is stored.
func (c *Campaign) onScreen() approval {
	p := approval{version: c.Version, snapshotID: c.SnapshotID, basis: Basis{c.Rule, c.Intent}, channels: c.Channels, messages: map[string]content.Message{}}
	for _, channel := range c.Channels {
		if t := c.text(channel); t.Message != nil {
			p.messages[channel] = *t.Message
		}
	}
	return p
}

// state is what decides whether the campaign can be approved.
func (c *Campaign) state(s Snapshot) State {
	state := State{Basis: Basis{c.Rule, c.Intent}, RuleVersion: c.RuleVersion, Snapshot: s}
	for _, channel := range c.Channels {
		t := c.text(channel)
		text := ChannelContent{Channel: channel, Generating: t.Status == Generating, Basis: t.Basis}
		if t.Message != nil {
			text.Message = *t.Message
		}
		state.Channels = append(state.Channels, text)
	}
	return state
}

// Approve creates all messages of a campaign. It is the only place that does, and
// one transaction approves the campaign and creates them: a crash leaves either no
// messages or all of them.
//
// The same request again changes nothing and is no error, because the answer to the
// first one can get lost.
func (s *Service) Approve(ctx context.Context, campaignID string, a Approval) error {
	request, err := a.parse()
	if err != nil {
		return err
	}
	return s.change(ctx, campaignID, func(c *locked) error {
		if c.Status == Sending || c.Status == Completed {
			return c.compareWithApproved(ctx, request)
		}
		if err := c.check(request.version, InReview); err != nil {
			return err
		}
		if field := request.differs(c.onScreen()); field != "" {
			return Mismatch{field}
		}
		snapshot, err := readSnapshot(ctx, c.tx, c.SnapshotID)
		if err != nil {
			return err
		}
		now, err := c.now(ctx) // after the lock
		if err != nil {
			return fmt.Errorf("approve: %w", err)
		}
		if err := request.allowed(ctx, c, snapshot, now); err != nil {
			return err
		}
		if err := c.createMessages(ctx, snapshot); err != nil {
			return err
		}
		// Only a channel without recipients can still be generating.
		for i := range c.Texts {
			if t := &c.Texts[i]; t.Status == Generating {
				c.stopText(t)
				if err := c.saveText(ctx, t); err != nil {
					return err
				}
			}
		}
		payload, err := json.Marshal(a)
		if err != nil {
			return fmt.Errorf("approve: %w", err)
		}
		_, err = c.tx.Exec(ctx, `UPDATE campaigns SET approved_at = $2, approved_payload = $3 WHERE id = $1`, c.ID, now, payload)
		if err != nil {
			return fmt.Errorf("approve: %w", err)
		}
		c.Status = Sending
		c.Version++
		return c.save(ctx)
	})
}

// compareWithApproved is nil if the request is the one that was approved.
func (c *locked) compareWithApproved(ctx context.Context, request approval) error {
	var payload []byte
	if err := c.tx.QueryRow(ctx, `SELECT approved_payload FROM campaigns WHERE id = $1`, c.ID).Scan(&payload); err != nil {
		return fmt.Errorf("read approval: %w", err)
	}
	if payload == nil {
		return ErrAlreadyApproved // created without this function, as in tests
	}
	var stored Approval
	if err := json.Unmarshal(payload, &stored); err != nil {
		return fmt.Errorf("read approval: %w", err)
	}
	approved, err := stored.parse()
	if err != nil {
		return fmt.Errorf("read approval: %w", err)
	}
	if request.differs(approved) != "" || !slices.Equal(request.acknowledged, approved.acknowledged) {
		return ErrAlreadyApproved
	}
	return nil
}

// allowed computes the blockers and warnings again.
func (a approval) allowed(ctx context.Context, c *locked, s Snapshot, now time.Time) error {
	review, err := CheckCampaign(ctx, c.tx, c.state(s), now)
	if err != nil {
		return err
	}
	if s.Expired(now) {
		return ErrSnapshotExpired
	}
	if len(review.Blockers) > 0 {
		return Blocked(review.Blockers)
	}
	required := []string{}
	for _, w := range review.Warnings {
		if w.RequiresAcknowledgement {
			required = append(required, w.Code)
		}
	}
	slices.Sort(required)
	if !slices.Equal(a.acknowledged, required) {
		return Unacknowledged{required}
	}
	return nil
}

// createMessages stores the final text for everybody in the snapshot who agreed to
// a selected channel. The names are those of the snapshot, whose lengths were
// checked. The address is the current one, and the worker does not send to it if it
// or the consent changes later.
func (c *locked) createMessages(ctx context.Context, s Snapshot) error {
	for _, channel := range c.Channels {
		var recipients []recipient
		err := eachRecipient(ctx, c.tx, s.ID, channel, func(r recipient) error {
			recipients = append(recipients, r)
			return nil
		})
		if err != nil {
			return err
		}
		if len(recipients) == 0 {
			continue
		}
		message := *c.text(channel).Message // without one, the approval is blocked
		n, err := c.tx.CopyFrom(ctx, pgx.Identifier{"messages"},
			[]string{"campaign_id", "customer_id", "channel", "recipient", "subject", "body"},
			pgx.CopyFromSlice(len(recipients), func(i int) ([]any, error) {
				r := recipients[i]
				final := content.Render(channel, message, r.Customer)
				var subject *string
				if channel == content.Email {
					subject = &final.Subject
				}
				return []any{c.ID, r.ID, channel, r.Address, subject, final.Body}, nil
			}))
		if err != nil {
			return fmt.Errorf("create messages: %w", err)
		}
		// The marketer approved this number.
		if int(n) != s.Eligible(channel) {
			return errors.New("create messages: the number of recipients is not the approved one")
		}
	}
	return nil
}
