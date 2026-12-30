package campaign

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

// ChannelContent is the text of one channel.
type ChannelContent struct {
	Channel    string
	Generating bool // an LLM call for this channel is running
	Message    content.Message
	Basis      Basis
}

// State is everything that decides whether a campaign can be approved.
type State struct {
	Basis       Basis // the current rule and intent
	RuleVersion int
	Snapshot    Snapshot
	Channels    []ChannelContent // only the selected channels
}

// Review is what the marketer has to know before the approval.
type Review struct {
	Blockers []content.Problem // the approval is refused while there are any
	Warnings []Warning
	Lengths  []Length
}

// Warning does not block the approval. Some must be accepted explicitly, and that
// only counts for the snapshot that was on the screen.
type Warning struct {
	content.Problem
	RequiresAcknowledgement bool
}

// Length is the length of a text after personalization.
type Length struct {
	Field   string
	Limit   int
	Longest int
	TooLong int // number of recipients whose text is over the limit
	Empty   int // number of recipients whose text has only spaces, or nothing
}

// CheckCampaign decides whether a campaign can be approved. The page of the
// marketer and the approval itself use it, so they cannot disagree.
func CheckCampaign(ctx context.Context, db queryer, s State, now time.Time) (Review, error) {
	// Neither can happen to a marketer. They would be bugs, and the approval would
	// be for other people than the rule on the screen selects.
	if s.Snapshot.ID == 0 || s.Snapshot.RuleVersion != s.RuleVersion {
		return Review{}, errors.New("check campaign: the snapshot does not belong to the current rule")
	}
	for _, c := range s.Channels {
		if c.Channel != content.SMS && c.Channel != content.Email {
			return Review{}, errors.New("check campaign: unknown channel")
		}
	}
	lengths, err := measure(ctx, db, s)
	if err != nil {
		return Review{}, fmt.Errorf("check campaign: %w", err)
	}
	return evaluate(s, lengths, now), nil
}

// eligible returns how many customers would get a message in a channel.
func (a Audience) eligible(channel string) int {
	if channel == content.SMS {
		return a.SMS
	}
	return a.Email
}

// measure returns the longest personalized length of every text that will be
// sent. It reads the values from the snapshot, like the approval, and only of
// customers who agreed to the channel: a long name nobody writes to is no problem.
func measure(ctx context.Context, db queryer, s State) (lengths []Length, err error) {
	type text struct {
		channel, text string
	}
	var texts []text
	for _, c := range s.Channels {
		if c.Generating || s.Snapshot.eligible(c.Channel) == 0 {
			continue
		}
		for _, f := range content.Fields(c.Channel, c.Message) {
			if strings.TrimSpace(f.Text) != "" {
				texts = append(texts, text{c.Channel, f.Text})
				lengths = append(lengths, Length{Field: f.Name, Limit: f.Limit})
			}
		}
	}
	if len(texts) == 0 {
		return nil, nil
	}

	rows, err := db.Query(ctx, `
		SELECT first_name, last_name, city, sms_consent, email_consent
		FROM snapshot_members
		WHERE snapshot_id = $1 AND (sms_consent OR email_consent)`, s.Snapshot.ID)
	if err != nil {
		return nil, fmt.Errorf("measure lengths: %w", err)
	}
	var customer content.Customer
	var agreedSMS, agreedEmail bool
	_, err = pgx.ForEachRow(rows, []any{&customer.FirstName, &customer.LastName, &customer.City, &agreedSMS, &agreedEmail}, func() error {
		for i, t := range texts {
			if t.channel == content.SMS && !agreedSMS || t.channel == content.Email && !agreedEmail {
				continue
			}
			personalized := content.Personalize(t.text, customer)
			if strings.TrimSpace(personalized) == "" {
				lengths[i].Empty++
			}
			n := content.Length(personalized)
			lengths[i].Longest = max(lengths[i].Longest, n)
			if n > lengths[i].Limit {
				lengths[i].TooLong++
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("measure lengths: %w", err)
	}
	return lengths, nil
}

// evaluate applies the rules to a state whose texts were already measured.
func evaluate(s State, lengths []Length, now time.Time) Review {
	r := Review{Lengths: lengths}
	block := func(code, field string, meta map[string]any) {
		r.Blockers = append(r.Blockers, content.Problem{Code: code, Field: field, Meta: meta})
	}

	// Without an audience nothing else matters yet. The other problems are shown
	// once the rule matches somebody.
	if s.Snapshot.Matched == 0 {
		block("empty_audience", "audience", nil)
		return r
	}
	if s.Snapshot.Expired(now) {
		block("snapshot_expired", "audience", nil)
	}
	// In whole numbers, so exactly half is exact. Consent does not matter here: the
	// question is whether the rule is wider than intended.
	if s.Snapshot.Matched*2 > s.Snapshot.Customers {
		r.Warnings = append(r.Warnings, Warning{
			Problem: content.Problem{Code: "large_audience", Field: "audience", Meta: map[string]any{
				"share": float64(s.Snapshot.Matched) / float64(s.Snapshot.Customers), "threshold": 0.5}},
			RequiresAcknowledgement: true,
		})
	}

	var active, empty []ChannelContent
	for _, c := range s.Channels {
		if s.Snapshot.eligible(c.Channel) > 0 {
			active = append(active, c)
		} else {
			empty = append(empty, c)
		}
	}
	switch {
	case len(s.Channels) == 0:
		block("no_channel_selected", "channels", nil)
	case len(active) == 0:
		block("no_eligible_recipients", "audience", nil)
	default:
		// The others can still be sent. Nobody gets the text of an empty channel, so
		// it is not checked.
		for _, c := range empty {
			r.Warnings = append(r.Warnings, Warning{Problem: content.Problem{Code: "channel_without_recipients", Field: c.Channel}})
		}
	}

	for _, c := range active {
		if c.Generating {
			// The text is about to be replaced, so its problems say nothing.
			block("generation_in_progress", c.Channel, nil)
			continue
		}
		r.Blockers = append(r.Blockers, content.CheckText(c.Channel, c.Message)...)
		if !hasText(c) {
			continue // already reported as missing
		}
		if c.Basis.stale(s.Basis) {
			block("content_stale", c.Channel, nil)
		}
		for _, p := range content.CheckOffer(c.Channel, c.Message, s.Basis.Intent.OfferPercent) {
			r.Warnings = append(r.Warnings, Warning{Problem: p})
		}
	}
	for _, l := range lengths {
		if l.Empty > 0 { // "{{last_name}}" for a customer without one
			block("content_empty", l.Field, map[string]any{"affected_recipients": l.Empty})
		}
		if l.TooLong > 0 {
			block("content_too_long", l.Field, map[string]any{
				"limit": l.Limit, "longest": l.Longest, "over_by": l.Longest - l.Limit, "affected_recipients": l.TooLong})
		}
	}
	return r
}

func hasText(c ChannelContent) bool {
	for _, f := range content.Fields(c.Channel, c.Message) {
		if strings.TrimSpace(f.Text) != "" {
			return true
		}
	}
	return false
}
