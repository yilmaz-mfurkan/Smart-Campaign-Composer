package campaign

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Edit is a change by the marketer. What is nil stays as it is.
type Edit struct {
	Rule     jsontext.Value // a complete rule with its scope
	Intent   jsontext.Value
	Channels []string // empty: none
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
		if rule.Equal(c.Rule) {
			return c.save(ctx)
		}
		return c.setRule(ctx, rule)
	})
}

// apply checks the whole edit and returns the rule, which can be the current one.
func (c *locked) apply(e Edit) (rule segment.Rule, err error) {
	var invalid InvalidInput
	missing := func(field string) { invalid = append(invalid, content.Problem{Code: "missing_value", Field: field}) }

	rule = c.Rule
	if e.Rule != nil {
		rule, err = segment.ParseJSON(e.Rule)
		var problems segment.InvalidRule
		if errors.As(err, &problems) {
			for _, p := range problems {
				invalid = append(invalid, content.Problem(p))
			}
		} else if err != nil {
			return rule, fmt.Errorf("edit: %w", err)
		}
	} else if c.Status == AnalysisFailed {
		missing("rule")
	}

	if e.Intent != nil {
		intent, _, err := content.ParseIntent(e.Intent)
		var problems content.InvalidIntent
		if errors.As(err, &problems) {
			invalid = append(invalid, problems...)
		} else if err != nil {
			return rule, fmt.Errorf("edit: %w", err)
		}
		c.Intent = intent
	} else if c.Status == AnalysisFailed {
		missing("intent")
	}

	channels := e.Channels
	if channels == nil && c.Status == AnalysisFailed {
		channels = allChannels
	}
	if channels != nil {
		for i, channel := range channels {
			if !slices.Contains(allChannels, channel) {
				invalid = append(invalid, content.Problem{Code: "unknown_value", Field: "channels"})
			} else if slices.Contains(channels[:i], channel) {
				invalid = append(invalid, content.Problem{Code: "duplicate_value", Field: "channels"})
			}
		}
		// Always in the same order.
		c.Channels = slices.DeleteFunc(slices.Clone(allChannels), func(channel string) bool { return !slices.Contains(channels, channel) })
	}
	if len(invalid) > 0 {
		return rule, invalid
	}
	return rule, nil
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
