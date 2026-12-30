package campaign

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// validState can be approved without any warning.
func validState(t *testing.T) State {
	b := basis(t, basisRule, basisIntent)
	return State{
		Basis:       b,
		RuleVersion: 7,
		Snapshot: Snapshot{ID: 1, RuleVersion: 7, ReferenceTime: reference,
			Audience: Audience{Customers: 100, Matched: 40, SMS: 30, Email: 20}},
		Channels: []ChannelContent{
			{Channel: content.SMS, Message: content.Message{Body: "Merhaba {{first_name}}, %30 indirim"}, Basis: b},
			{Channel: content.Email, Message: content.Message{Subject: "Merhaba", Body: "%30 indirim"}, Basis: b},
		},
	}
}

func blockers(r Review) (list []string) {
	for _, b := range r.Blockers {
		list = append(list, b.Code+" "+b.Field)
	}
	return list
}

func warnings(r Review) (list []string) {
	for _, w := range r.Warnings {
		text := w.Code + " " + w.Field
		if w.RequiresAcknowledgement {
			text += " (acknowledge)"
		}
		list = append(list, text)
	}
	return list
}

func TestEvaluate(t *testing.T) {
	const large = "large_audience audience (acknowledge)"
	sms, email := 0, 1
	otherRule := `[{"type":"city","in":["Van"]}]`
	tests := []struct {
		name         string
		change       func(s *State)
		wantBlockers []string
		wantWarnings []string
	}{
		{"valid", func(s *State) {}, nil, nil},

		// Audience.
		{"nobody matches", func(s *State) { s.Snapshot.Audience = Audience{Customers: 100} },
			[]string{"empty_audience audience"}, nil},
		{"nobody matches, and everything else is wrong", func(s *State) {
			s.Snapshot.Audience = Audience{Customers: 100}
			s.Snapshot.ReferenceTime = reference.Add(-time.Hour)
			s.Basis = basis(t, otherRule, basisIntent)
			s.Channels[sms].Message.Body = "{x} %40"
			s.Channels[email].Generating = true
		}, []string{"empty_audience audience"}, nil},
		{"nobody matches and no channel", func(s *State) {
			s.Snapshot.Audience = Audience{Customers: 100}
			s.Channels = nil
		}, []string{"empty_audience audience"}, nil},
		{"nobody agreed", func(s *State) {
			s.Snapshot.SMS, s.Snapshot.Email = 0, 0
			s.Channels[sms].Message.Body = "{x} %40"
		}, []string{"no_eligible_recipients audience"}, nil},
		{"nobody agreed to the only selected channel", func(s *State) {
			s.Snapshot.SMS = 0
			s.Channels = s.Channels[:1]
		}, []string{"no_eligible_recipients audience"}, nil},
		{"no channel", func(s *State) { s.Channels = nil }, []string{"no_channel_selected channels"}, nil},
		{"expired", func(s *State) { s.Snapshot.ReferenceTime = reference.Add(-15 * time.Minute) },
			[]string{"snapshot_expired audience"}, nil},

		// One empty channel does not stop the other, whatever is wrong with it.
		{"sms is empty and has errors", func(s *State) {
			s.Snapshot.SMS = 0
			s.Channels[sms].Message.Body = "{x} %40"
			s.Channels[sms].Basis = Basis{}
		}, nil, []string{"channel_without_recipients sms"}},
		{"email is empty and is generated", func(s *State) {
			s.Snapshot.Email = 0
			s.Channels[email].Generating = true
		}, nil, []string{"channel_without_recipients email"}},
		{"email is empty, sms has errors", func(s *State) {
			s.Snapshot.Email = 0
			s.Channels[sms].Message.Body = ""
		}, []string{"content_missing sms.body"}, []string{"channel_without_recipients email"}},

		// Large audience, before consent.
		{"exactly half", func(s *State) { s.Snapshot.Matched = 50 }, nil, nil},
		{"more than half", func(s *State) { s.Snapshot.Matched = 51 }, nil, []string{large}},
		{"half of an odd number", func(s *State) { s.Snapshot.Customers, s.Snapshot.Matched = 81, 40 }, nil, nil},
		{"more than half of an odd number", func(s *State) { s.Snapshot.Customers, s.Snapshot.Matched = 79, 40 }, nil, []string{large}},
		{"everybody matches, few agreed", func(s *State) { s.Snapshot.Matched, s.Snapshot.SMS, s.Snapshot.Email = 100, 1, 1 },
			nil, []string{large}},

		// Content.
		{"missing", func(s *State) { s.Channels[email].Message = content.Message{} },
			[]string{"content_missing email.subject", "content_missing email.body"}, nil},
		{"unknown variable", func(s *State) { s.Channels[sms].Message.Body = "{first_name} %30" },
			[]string{"unknown_variable sms.body"}, nil},
		{"rule changed", func(s *State) { s.Basis = basis(t, otherRule, basisIntent) },
			[]string{"content_stale sms", "content_stale email"}, nil},
		{"one text was regenerated", func(s *State) {
			s.Basis = basis(t, otherRule, basisIntent)
			s.Channels[sms].Basis = s.Basis
		}, []string{"content_stale email"}, nil},
		{"still generating", func(s *State) {
			s.Channels[sms].Generating = true
			s.Channels[sms].Message.Body = "{x} %40"
			s.Channels[sms].Basis = Basis{}
		}, []string{"generation_in_progress sms"}, nil},
		{"other percentage", func(s *State) { s.Channels[sms].Message.Body = "%100 pamuk, %30 indirim" },
			nil, []string{"offer_mismatch sms.body"}},
		{"offer left out", func(s *State) { s.Channels[sms].Message.Body = "Merhaba" },
			nil, []string{"offer_missing sms.body"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := validState(t)
			tt.change(&s)
			r := evaluate(s, nil, reference)
			if got := blockers(r); !slices.Equal(got, tt.wantBlockers) {
				t.Errorf("blockers: got %q, want %q", got, tt.wantBlockers)
			}
			if got := warnings(r); !slices.Equal(got, tt.wantWarnings) {
				t.Errorf("warnings: got %q, want %q", got, tt.wantWarnings)
			}
		})
	}
}

func TestTooLongBlocksApproval(t *testing.T) {
	r := evaluate(validState(t), []Length{
		{Field: "sms.body", Limit: 160, Longest: 172, TooLong: 3},
		{Field: "email.subject", Limit: 80, Longest: 80},
	}, reference)
	if got := blockers(r); !slices.Equal(got, []string{"content_too_long sms.body"}) {
		t.Fatalf("got %q", got)
	}
	meta := r.Blockers[0].Meta
	if meta["limit"] != 160 || meta["longest"] != 172 || meta["over_by"] != 12 || meta["affected_recipients"] != 3 {
		t.Errorf("got meta %v", meta)
	}
}

// check creates a snapshot of everybody and checks both texts with it.
func (c *testCampaign) check(sms, subject string) Review {
	c.t.Helper()
	return c.checkSnapshot(c.mustCreate(rule(c.t, segment.AllCustomers, "")), reference, sms, subject)
}

func (c *testCampaign) checkSnapshot(s Snapshot, now time.Time, sms, subject string) Review {
	c.t.Helper()
	b := basis(c.t, basisRule, `{"offer":{"type":"none"},"tone":"formal","language":"tr","message_goal":"x"}`)
	b.Rule = rule(c.t, segment.AllCustomers, "")
	r, err := CheckCampaign(context.Background(), c.db, State{
		Basis: b, RuleVersion: 7, Snapshot: s,
		Channels: []ChannelContent{
			{Channel: content.SMS, Message: content.Message{Body: sms}, Basis: b},
			{Channel: content.Email, Message: content.Message{Subject: subject, Body: "Merhaba"}, Basis: b},
		},
	}, now)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func (c *testCampaign) wantLengths(r Review, want ...Length) {
	c.t.Helper()
	if !slices.Equal(r.Lengths, want) {
		c.t.Errorf("got lengths %+v, want %+v", r.Lengths, want)
	}
}

// In the test data, odd customers agreed to SMS and 1 to 3 to email.
func TestLengthsAreMeasuredPerChannel(t *testing.T) {
	c := newTestCampaign(t)
	c.exec(`UPDATE customers SET first_name = 'Can', last_name = 'Demir'`)
	c.exec(`UPDATE customers SET first_name = 'Selahaddin' WHERE id = 5`)                      // only SMS
	c.exec(`UPDATE customers SET first_name = 'S' || U&'\0327' || 'eyma Nur' WHERE id = 2`)    // only email, 9 letters
	c.exec(`UPDATE customers SET first_name = 'Abdurrahman Muhammed Selahaddin' WHERE id = 4`) // agreed to nothing
	body := Length{Field: "email.body", Limit: 3000, Longest: 7}

	// The longest is returned even if everything fits.
	r := c.check("{{first_name}}", "{{first_name}}")
	c.wantLengths(r, Length{Field: "sms.body", Limit: 160, Longest: 10}, Length{Field: "email.subject", Limit: 80, Longest: 9}, body)
	if len(r.Blockers) > 0 {
		t.Errorf("got blockers %q", blockers(r))
	}

	// Exactly the limit is allowed.
	r = c.check(strings.Repeat("ş", 150)+"{{first_name}}", strings.Repeat("ğ", 71)+"{{first_name}}")
	c.wantLengths(r, Length{Field: "sms.body", Limit: 160, Longest: 160}, Length{Field: "email.subject", Limit: 80, Longest: 80}, body)
	if len(r.Blockers) > 0 {
		t.Errorf("got blockers %q", blockers(r))
	}

	// One recipient over the limit blocks the approval.
	r = c.check(strings.Repeat("ş", 151)+"{{first_name}}", strings.Repeat("ğ", 78)+"{{first_name}}")
	c.wantLengths(r, Length{Field: "sms.body", Limit: 160, Longest: 161, TooLong: 1}, Length{Field: "email.subject", Limit: 80, Longest: 87, TooLong: 3}, body)
	if got := blockers(r); !slices.Equal(got, []string{"content_too_long sms.body", "content_too_long email.subject"}) {
		t.Errorf("got blockers %q", got)
	}
}

func TestNoLengthWithoutRecipientsOrText(t *testing.T) {
	c := newTestCampaign(t)
	c.exec(`UPDATE customers SET email_consent = false, first_name = 'Can'`)
	c.wantLengths(c.check("{{first_name}}", "a"), Length{Field: "sms.body", Limit: 160, Longest: 3})
	c.wantLengths(c.check(" ", "a"))
	c.exec(`UPDATE customers SET sms_consent = false`)
	c.wantLengths(c.check("{{first_name}}", "a"))
}

// The provider refuses an empty text, and a customer should not get one either.
func TestTextThatIsEmptyForARecipientBlocksApproval(t *testing.T) {
	c := newTestCampaign(t)
	c.exec(`UPDATE customers SET last_name = 'Ak'`)
	c.exec(`UPDATE customers SET last_name = '' WHERE id IN (1, 2)`) // both agreed to email, only 1 to SMS
	c.exec(`UPDATE customers SET last_name = ' ' WHERE id = 4`)      // agreed to nothing
	r := c.check("{{last_name}}", " {{last_name}} ")
	if got := blockers(r); !slices.Equal(got, []string{"content_empty sms.body", "content_empty email.subject"}) {
		t.Fatalf("got blockers %q", got)
	}
	if sms, subject := r.Blockers[0].Meta["affected_recipients"], r.Blockers[1].Meta["affected_recipients"]; sms != 1 || subject != 2 {
		t.Errorf("got %v and %v affected recipients, want 1 and 2", sms, subject)
	}
	if r := c.check("Merhaba {{last_name}}", "Merhaba"); len(r.Blockers) > 0 {
		t.Errorf("got blockers %q for a text that is never empty", blockers(r))
	}
}

// The messages get the values of the snapshot. Checking the current ones would
// check other texts than the ones that are sent.
func TestLengthsComeFromTheSnapshot(t *testing.T) {
	c := newTestCampaign(t)
	c.exec(`UPDATE customers SET first_name = 'Can'`)
	s := c.mustCreate(rule(t, segment.AllCustomers, ""))
	want := []Length{{Field: "sms.body", Limit: 160, Longest: 3}, {Field: "email.subject", Limit: 80, Longest: 3},
		{Field: "email.body", Limit: 3000, Longest: 7}}

	c.exec(`UPDATE customers SET first_name = 'Abdurrahman'`)
	c.wantLengths(c.checkSnapshot(s, reference, "{{first_name}}", "{{first_name}}"), want...)
	c.exec(`UPDATE customers SET sms_consent = false, email_consent = false`)
	c.wantLengths(c.checkSnapshot(s, reference, "{{first_name}}", "{{first_name}}"), want...)
}

// A refreshed audience can have longer names, but the text still fits the rule.
func TestRefreshMeasuresAgainAndKeepsContentCurrent(t *testing.T) {
	c := newTestCampaign(t)
	text := strings.Repeat("a", 150) + "{{first_name}}"
	if r := c.check(text, "a"); len(r.Blockers) > 0 {
		t.Fatalf("got blockers %q", blockers(r))
	}
	c.exec(`UPDATE customers SET first_name = 'Abdurrahman' WHERE id = 1`)
	if got := blockers(c.check(text, "a")); !slices.Equal(got, []string{"content_too_long sms.body"}) {
		t.Errorf("got blockers %q, want only the length", got)
	}
}

// Every other test checks a snapshot at the moment it describes, so it would not
// notice if the current time was ignored.
func TestOldSnapshotBlocksApproval(t *testing.T) {
	c := newTestCampaign(t)
	s := c.mustCreate(rule(t, segment.AllCustomers, ""))
	if r := c.checkSnapshot(s, reference.Add(15*time.Minute-time.Second), "a", "a"); len(r.Blockers) > 0 {
		t.Errorf("before 15 minutes: got blockers %q", blockers(r))
	}
	if got := blockers(c.checkSnapshot(s, reference.Add(15*time.Minute), "a", "a")); !slices.Equal(got, []string{"snapshot_expired audience"}) {
		t.Errorf("after 15 minutes: got blockers %q", got)
	}
}

// The members were stored for another rule, so the marketer would approve people
// the rule on the screen does not select. This would be a bug in our code.
func TestSnapshotOfAnotherRuleIsAnError(t *testing.T) {
	c := newTestCampaign(t)
	s := validState(t)
	s.Snapshot = c.mustCreate(ankara(t))
	s.RuleVersion++
	if r, err := CheckCampaign(context.Background(), c.db, s, reference); err == nil {
		t.Errorf("got %+v, want an error", r)
	}
	if r, err := CheckCampaign(context.Background(), c.db, State{}, reference); err == nil {
		t.Errorf("no snapshot: got %+v, want an error", r)
	}
	s.RuleVersion--
	s.Channels[0].Channel = "fax"
	if r, err := CheckCampaign(context.Background(), c.db, s, reference); err == nil {
		t.Errorf("unknown channel: got %+v, want an error", r)
	}
}
