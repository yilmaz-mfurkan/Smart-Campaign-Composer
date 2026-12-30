package campaign

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strings"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Edit is a change by the marketer. What is nil stays as it is.
type Edit struct {
	Rule     jsontext.Value // a complete rule with its scope
	Intent   jsontext.Value
	Channels []string // empty: none

	// The new text of one channel.
	Channel string
	Message jsontext.Value
}

var allChannels = []string{content.SMS, content.Email}

// Edit changes a campaign in review. An undo is an edit with the earlier values.
// After a failed analysis, the marketer can enter the rule and the intent instead.
func (s *Service) Edit(ctx context.Context, campaignID string, version int, e Edit) error {
	return s.change(ctx, campaignID, func(c *locked) error {
		if err := c.check(version, InReview, AnalysisFailed); err != nil {
			return err
		}
		rule, err := c.apply(e)
		if err != nil {
			return err
		}
		c.Status = InReview
		c.Version++
		if !rule.Equal(c.Rule) {
			err = c.setRule(ctx, rule)
		} else {
			err = c.save(ctx)
		}
		if err != nil {
			return err
		}
		return c.applyText(ctx, e)
	})
}

// apply checks the whole edit and returns the rule, which can be the current one.
func (c *locked) apply(e Edit) (rule segment.Rule, err error) {
	var invalid InvalidInput
	var problems []content.Problem
	rule = c.Rule
	// After a failed analysis, there is nothing that could stay as it is.
	if e.Rule != nil || c.Status == AnalysisFailed {
		if rule, problems, err = parseRule(e.Rule); err != nil {
			return rule, err
		}
		invalid = append(invalid, problems...)
	}
	if e.Intent != nil || c.Status == AnalysisFailed {
		if c.Intent, problems, err = parseIntent(e.Intent); err != nil {
			return rule, err
		}
		invalid = append(invalid, problems...)
	}

	channels := e.Channels
	if channels == nil && c.Status == AnalysisFailed {
		channels = allChannels
	}
	if channels != nil {
		c.Channels, problems = parseChannels(channels)
		invalid = append(invalid, problems...)
	}
	invalid = append(invalid, checkText(e)...)
	if len(invalid) > 0 {
		return rule, invalid
	}
	return rule, nil
}

// parseRule reads a complete rule with its scope from the marketer. It can be a rule
// for all customers, so it is never for the LLM.
func parseRule(data []byte) (segment.Rule, []content.Problem, error) {
	if data == nil {
		return segment.Rule{}, []content.Problem{{Code: "missing_value", Field: "rule"}}, nil
	}
	rule, err := segment.ParseJSON(data)
	var invalid segment.InvalidRule
	if errors.As(err, &invalid) {
		var problems []content.Problem
		for _, p := range invalid {
			problems = append(problems, content.Problem(p))
		}
		return segment.Rule{}, problems, nil
	}
	return rule, nil, err
}

func parseIntent(data []byte) (content.Intent, []content.Problem, error) {
	if data == nil {
		return content.Intent{}, []content.Problem{{Code: "missing_value", Field: "intent"}}, nil
	}
	intent, _, err := content.ParseIntent(data)
	var invalid content.InvalidIntent
	if errors.As(err, &invalid) {
		return content.Intent{}, invalid, nil
	}
	return intent, nil, err
}

// parseChannels checks a selection and returns it, always in the same order.
func parseChannels(list []string) (channels []string, invalid []content.Problem) {
	for i, channel := range list {
		if !slices.Contains(allChannels, channel) {
			invalid = append(invalid, content.Problem{Code: "unknown_value", Field: "channels"})
		} else if slices.Contains(list[:i], channel) {
			invalid = append(invalid, content.Problem{Code: "duplicate_value", Field: "channels"})
		}
	}
	return slices.DeleteFunc(slices.Clone(allChannels), func(channel string) bool { return !slices.Contains(list, channel) }), invalid
}

// applyText ends the generation of a channel that was switched off, and stores the
// text of the edit. Only here, the rule and the intent are the new ones.
func (c *locked) applyText(ctx context.Context, e Edit) error {
	for i := range c.Texts {
		t := &c.Texts[i]
		if t.Status == Generating && !slices.Contains(c.Channels, t.Channel) {
			c.stopText(t)
			if err := c.saveText(ctx, t); err != nil {
				return err
			}
		}
	}
	if e.Channel == "" {
		return nil
	}
	t := c.text(e.Channel)
	if t.Status == Generating {
		return ErrGenerating
	}
	m, _ := content.ParseMessage(e.Channel, e.Message) // apply has checked it
	if !t.exists() {
		// An edit alone does not make a stale text current. A first text has nothing
		// it could be stale against.
		t.Basis = Basis{c.Rule, c.Intent}
	}
	t.Status, t.Message, t.Failure = Ready, &m, nil
	return c.saveText(ctx, t)
}

// checkText checks only what cannot be stored. Everything else is a blocker that the
// marketer sees in the review.
func checkText(e Edit) (invalid []content.Problem) {
	if e.Channel == "" && e.Message == nil {
		return nil
	}
	if !slices.Contains(allChannels, e.Channel) {
		return []content.Problem{{Code: "unknown_value", Field: "channel"}}
	}
	m, invalid := content.ParseMessage(e.Channel, e.Message)
	for i := range invalid {
		invalid[i].Field = e.Channel + "." + invalid[i].Field
	}
	// Postgres cannot store it.
	if strings.ContainsRune(m.Subject+m.Body, 0) {
		invalid = append(invalid, content.Problem{Code: "control_character", Field: e.Channel})
	}
	return invalid
}

// Refresh creates a new snapshot of the same rule, because customers change.
func (s *Service) Refresh(ctx context.Context, campaignID string, version int) error {
	return s.change(ctx, campaignID, func(c *locked) error {
		if err := c.check(version, InReview); err != nil {
			return err
		}
		c.Version++
		if err := c.save(ctx); err != nil {
			return err
		}
		return c.snapshot(ctx)
	})
}
