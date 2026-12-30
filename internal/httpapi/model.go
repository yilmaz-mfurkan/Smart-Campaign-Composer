package httpapi

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// These types are the responses of api/openapi.yaml. An empty list is [] and never
// null, which encoding/json/v2 does by default.

// timestamp has a fixed length in UTC, so the browser can compare two of them as text.
// Its own Date type would lose the microseconds.
type timestamp time.Time

func (t timestamp) MarshalText() ([]byte, error) {
	return time.Time(t).UTC().AppendFormat(nil, "2006-01-02T15:04:05.000000Z"), nil
}

type problemJSON struct {
	Code  string         `json:"code"`
	Field string         `json:"field,omitzero"`
	Meta  map[string]any `json:"meta,omitzero"`
}

type errorJSON struct {
	problemJSON
	Problems []problemJSON `json:"problems,omitempty"`
	Campaign *campaignJSON `json:"campaign,omitzero"`
}

type configJSON struct {
	LLM       string        `json:"llm"`
	DemoTools bool          `json:"demo_tools"`
	Examples  []exampleJSON `json:"examples"`
}

type exampleJSON struct {
	Title string `json:"title"`
	Brief string `json:"brief"`
}

type listItemJSON struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	CreatedAt    timestamp `json:"created_at"`
	UnknownCount int       `json:"unknown_count"`
}

type campaignJSON struct {
	ID            string                  `json:"id"`
	Version       int                     `json:"version"`
	ReadAt        timestamp               `json:"read_at"`
	Status        string                  `json:"status"`
	Title         string                  `json:"title"`
	Brief         string                  `json:"brief"`
	CreatedAt     timestamp               `json:"created_at"`
	ApprovedAt    *timestamp              `json:"approved_at"`
	Error         *problemJSON            `json:"error"`
	Clarification *campaign.Clarification `json:"clarification"`
	History       []campaign.Round        `json:"history"`
	Rule          jsontext.Value          `json:"rule"` // a nil value is null
	Intent        jsontext.Value          `json:"intent"`
	OfferEvidence *campaign.Evidence      `json:"offer_evidence"`
	Assumptions   []segment.Assumption    `json:"assumptions"`
	Unsupported   []string                `json:"unsupported"`
	Snapshot      *snapshotJSON           `json:"snapshot"`
	Channels      []channelJSON           `json:"channels"`
	Blockers      []problemJSON           `json:"blockers"`
	Warnings      []warningJSON           `json:"warnings"`
	Lengths       []lengthJSON            `json:"lengths"`
	Delivery      []deliveryJSON          `json:"delivery"`
}

type snapshotJSON struct {
	ID        int64       `json:"id"`
	Matched   int         `json:"matched"`
	Customers int         `json:"customers"`
	SMS       int         `json:"sms"`
	Email     int         `json:"email"`
	CountedAt timestamp   `json:"counted_at"`
	ExpiresAt timestamp   `json:"expires_at"`
	Change    *changeJSON `json:"change"`
}

type changeJSON struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type channelJSON struct {
	Channel    string         `json:"channel"`
	Selected   bool           `json:"selected"`
	Status     string         `json:"status"`
	Recipients int            `json:"recipients"`
	Message    jsontext.Value `json:"message"`
	Error      *problemJSON   `json:"error"`
	Stale      *staleJSON     `json:"stale"`
	Previews   []previewJSON  `json:"previews"`
	Draft      *struct{}      `json:"draft"` // the live text is not built yet
}

type staleJSON struct {
	Changed []string       `json:"changed"`
	Rule    jsontext.Value `json:"rule"`
	Intent  jsontext.Value `json:"intent"`
}

type previewJSON struct {
	Customer customerJSON   `json:"customer"`
	Message  jsontext.Value `json:"message"`
}

type customerJSON struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	City      string `json:"city"`
}

type warningJSON struct {
	problemJSON
	RequiresAcknowledgement bool `json:"requires_acknowledgement"`
}

type lengthJSON struct {
	Field   string `json:"field"`
	Limit   int    `json:"limit"`
	Longest int    `json:"longest"`
	TooLong int    `json:"too_long"`
	Empty   int    `json:"empty"`
}

type deliveryJSON struct {
	Channel     string     `json:"channel"`
	Counts      countsJSON `json:"counts"`
	PausedUntil *timestamp `json:"paused_until"`
}

type countsJSON struct {
	Pending int `json:"pending"`
	Sending int `json:"sending"`
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	Unknown int `json:"unknown"`
}

type deliveryEventJSON struct {
	Version  int            `json:"version"`
	ReadAt   timestamp      `json:"read_at"`
	Delivery []deliveryJSON `json:"delivery"`
}

func problems(list []content.Problem) (out []problemJSON) {
	for _, p := range list {
		out = append(out, problemJSON(p))
	}
	return out
}

func toCampaign(v campaign.View) (*campaignJSON, error) {
	notes := v.Notes()
	c := &campaignJSON{
		ID: v.ID, Version: v.Version, ReadAt: timestamp(v.ReadAt), Status: v.Status, Title: v.Title, Brief: v.Brief,
		CreatedAt: timestamp(v.CreatedAt), ApprovedAt: (*timestamp)(v.ApprovedAt),
		Clarification: v.Dialog.Current, History: v.Dialog.History,
		OfferEvidence: notes.Evidence, Assumptions: notes.Assumptions, Unsupported: notes.Ignored,
		Blockers: problems(v.Review.Blockers), Delivery: toDelivery(v.Delivery),
	}
	if v.Status == campaign.AnalysisFailed {
		c.Error = &problemJSON{Code: v.Failure}
	}
	for _, w := range v.Review.Warnings {
		c.Warnings = append(c.Warnings, warningJSON{problemJSON(w.Problem), w.RequiresAcknowledgement})
	}
	for _, l := range v.Review.Lengths {
		c.Lengths = append(c.Lengths, lengthJSON(l))
	}
	current := campaign.Basis{Rule: v.Rule, Intent: v.Intent}
	if v.Rule.Scope() != "" {
		var err error
		if c.Rule, c.Intent, err = basisJSON(current); err != nil {
			return nil, err
		}
	}
	if s := v.Snapshot; s != nil {
		c.Snapshot = &snapshotJSON{ID: s.ID, Matched: s.Matched, Customers: s.Customers, SMS: s.SMS, Email: s.Email,
			CountedAt: timestamp(s.ReferenceTime), ExpiresAt: timestamp(s.Expires())}
		if v.Change != nil {
			c.Snapshot.Change = &changeJSON{v.Change.Added, v.Change.Removed}
		}
	}
	for _, t := range v.Texts {
		channel, err := toChannel(t, current)
		if err != nil {
			return nil, err
		}
		channel.Selected = slices.Contains(v.Channels, t.Channel)
		if v.Snapshot != nil {
			channel.Recipients = v.Snapshot.Eligible(t.Channel)
		}
		c.Channels = append(c.Channels, channel)
	}
	return c, nil
}

func toChannel(t campaign.Text, current campaign.Basis) (c channelJSON, err error) {
	c = channelJSON{Channel: t.Channel, Status: t.Status}
	if t.Failure != nil {
		c.Error = &problemJSON{Code: t.Failure.Code}
		if t.Failure.Problems != nil {
			c.Error.Meta = map[string]any{"problems": problems(t.Failure.Problems)}
		}
	}
	if t.Message == nil {
		return c, nil
	}
	if c.Message, err = t.Message.JSON(t.Channel); err != nil {
		return c, fmt.Errorf("write text: %w", err)
	}
	for _, p := range content.Previews(t.Channel, *t.Message, current.Rule.Cities()) {
		message, err := p.Message.JSON(t.Channel)
		if err != nil {
			return c, fmt.Errorf("write preview: %w", err)
		}
		c.Previews = append(c.Previews, previewJSON{customerJSON(p.Customer), message})
	}
	if changed := t.Changes(current); changed != nil {
		c.Stale = &staleJSON{Changed: changed}
		if c.Stale.Rule, c.Stale.Intent, err = basisJSON(t.Basis); err != nil {
			return c, err
		}
	}
	return c, nil
}

func basisJSON(b campaign.Basis) (rule, intent jsontext.Value, err error) {
	if rule, err = b.Rule.JSON(); err != nil {
		return nil, nil, fmt.Errorf("write rule: %w", err)
	}
	if intent, err = b.Intent.JSON(); err != nil {
		return nil, nil, fmt.Errorf("write intent: %w", err)
	}
	return rule, intent, nil
}

func toDelivery(list []campaign.ChannelDelivery) (out []deliveryJSON) {
	for _, d := range list {
		channel := deliveryJSON{Channel: d.Channel, Counts: countsJSON{d.Pending, d.Sending, d.Sent, d.Failed, d.Skipped, d.Unknown}}
		if !d.PausedUntil.IsZero() {
			channel.PausedUntil = (*timestamp)(&d.PausedUntil)
		}
		out = append(out, channel)
	}
	return out
}
