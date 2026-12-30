package campaign

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const twoChannels = `{"offer":{"type":"percent","value":20},"tone":"formal","language":"tr","message_goal":"Duyuru"}`

// newApproval is a campaign for Ankara that can be approved, and the request for it.
// 1, 3 and 5 get an SMS. 1, 2 and 3 get an email. With 10 more customers in Bursa,
// the audience is not a large one.
func newApproval(t *testing.T) (*serviceTest, Approval) {
	t.Helper()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.exec(insertCustomers, 11, 20, time.Now().Add(-24*time.Hour))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.waitText("sms", Ready)
	s.mustEdit(1, Edit{Channels: []string{"sms", "email"}, Channel: "sms", Message: []byte(`{"body":"Merhaba {{first_name}}, %20"}`)})
	s.mustEdit(2, Edit{Channel: "email", Message: []byte(`{"subject":"{{city}}","body":"<b>{{first_name}}</b>\n%20"}`)})
	return s, s.approval()
}

// approval is what the UI sends for the current state.
func (s *serviceTest) approval() Approval {
	s.t.Helper()
	c := s.load()
	rule, err := c.Rule.JSON()
	if err != nil {
		s.t.Fatal(err)
	}
	intent, err := c.Intent.JSON()
	if err != nil {
		s.t.Fatal(err)
	}
	a := Approval{Version: c.Version, SnapshotID: c.SnapshotID, Rule: rule, Intent: intent, Channels: c.Channels, Messages: map[string]jsontext.Value{}}
	for _, channel := range c.Channels {
		if text := s.text(channel); text.Message != nil {
			if a.Messages[channel], err = text.Message.JSON(channel); err != nil {
				s.t.Fatal(err)
			}
		}
	}
	return a
}

func (s *serviceTest) approve(a Approval) error { return s.Approve(context.Background(), s.id, a) }

func (s *serviceTest) wantNoMessages() {
	s.t.Helper()
	if n := s.count(`SELECT count(*) FROM messages`); n != 0 {
		s.t.Errorf("%d messages were created", n)
	}
}

func TestApprove(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	// Moved since the snapshot. The message goes to the current number.
	s.exec(`UPDATE customers SET phone = '+905550000003', first_name = 'Renamed' WHERE id = 3`)
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	c := s.load()
	if c.Status != Sending || c.Version != a.Version+1 {
		t.Errorf("got status %s, version %d", c.Status, c.Version)
	}
	if n := s.count(`SELECT count(*) FROM campaigns WHERE approved_at IS NOT NULL AND approved_payload IS NOT NULL`); n != 1 {
		t.Error("the approval was not recorded")
	}
	type message struct{ recipient, subject, body, status string }
	got := map[string]message{}
	rows, err := s.testCampaign.db.Query(context.Background(),
		`SELECT channel || customer_id, recipient, coalesce(subject, ''), body, status FROM messages`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var key string
		var m message
		if err := rows.Scan(&key, &m.recipient, &m.subject, &m.body, &m.status); err != nil {
			t.Fatal(err)
		}
		got[key] = m
	}
	if len(got) != 6 {
		t.Fatalf("got %d messages: %+v", len(got), got)
	}
	for key, want := range map[string]message{
		"sms1": {"+905000000001", "", "Merhaba First1, %20", "pending"},
		"sms5": {"+905000000005", "", "Merhaba First5, %20", "pending"},
		// The name is the one whose length was checked.
		"sms3": {"+905550000003", "", "Merhaba First3, %20", "pending"},
	} {
		if got[key] != want {
			t.Errorf("%s: got %+v, want %+v", key, got[key], want)
		}
	}
	for _, key := range []string{"email1", "email2", "email3"} {
		m := got[key]
		if m.subject != "Ankara" || !strings.Contains(m.body, "&lt;b&gt;First"+key[5:]+"&lt;/b&gt;<br>\n%20") || m.recipient != key[5:]+"@example.com" || m.status != "pending" {
			t.Errorf("%s: got %+v", key, m)
		}
	}
	// Nothing can change any more.
	if err := s.Edit(context.Background(), s.id, c.Version, Edit{Rule: []byte(everyone)}); !errors.Is(err, ErrApproved) {
		t.Errorf("edit: got %v", err)
	}
}

// The answer to an approval can get lost, and the client sends it again.
func TestApproveTwice(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{Sending, Completed} {
		s.exec(`UPDATE campaigns SET status = $2 WHERE id = $1`, s.id, status)
		// Other spelling, same content.
		same := a
		same.Rule = []byte(` {"conditions": [{"in": ["ANKARA"], "type": "city"}], "scope": "SEGMENT"}`)
		same.Channels = []string{"email", "sms"}
		s.unchanged("the same approval", func() {
			if err := s.approve(same); err != nil {
				t.Errorf("%s: got %v", status, err)
			}
		})
		for what, change := range changedApprovals {
			other := s.changed(a, change)
			s.unchanged(what, func() {
				if err := s.approve(other); !errors.Is(err, ErrAlreadyApproved) {
					t.Errorf("%s, %s: got %v", status, what, err)
				}
			})
		}
	}
	if n := s.count(`SELECT count(*) FROM messages`); n != 6 {
		t.Errorf("%d messages, want 6", n)
	}
}

// changed returns a copy, because the request contains a map.
func (s *serviceTest) changed(a Approval, change func(*Approval)) Approval {
	messages := map[string]jsontext.Value{}
	for channel, m := range a.Messages {
		messages[channel] = m
	}
	a.Messages = messages
	change(&a)
	return a
}

var changedApprovals = map[string]func(*Approval){
	"version":        func(a *Approval) { a.Version-- },
	"snapshot_id":    func(a *Approval) { a.SnapshotID++ },
	"rule":           func(a *Approval) { a.Rule = []byte(everyone) },
	"intent":         func(a *Approval) { a.Intent = []byte(manualIntent) },
	"channels":       func(a *Approval) { a.Channels = []string{"sms"} },
	"messages.sms":   func(a *Approval) { a.Messages["sms"] = []byte(`{"body":"Merhaba {{first_name}}, %20 "}`) },
	"messages.email": func(a *Approval) { delete(a.Messages, "email") },
	"messages.email again": func(a *Approval) {
		a.Messages["email"] = []byte(`{"subject":"{{city}}!","body":"<b>{{first_name}}</b>\n%20"}`)
	},
}

// Whatever was on the screen must be what is stored, also with the right version.
func TestApprovalComparesEverything(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	for what, change := range changedApprovals {
		request := s.changed(a, change)
		s.unchanged(what, func() {
			err := s.approve(request)
			var mismatch Mismatch
			field, _, _ := strings.Cut(what, " ")
			if what == "version" {
				if !errors.Is(err, ErrVersionConflict) {
					t.Errorf("version: got %v", err)
				}
			} else if !errors.As(err, &mismatch) || mismatch.Field != field {
				t.Errorf("%s: got %v", what, err)
			}
		})
	}
	for what, change := range map[string]func(*Approval){
		"no rule":         func(a *Approval) { a.Rule = nil },
		"an empty rule":   func(a *Approval) { a.Rule = []byte(segmentOf(`[]`)) },
		"no intent":       func(a *Approval) { a.Intent = nil },
		"unknown channel": func(a *Approval) { a.Channels = []string{"push"} },
		"unknown message": func(a *Approval) { a.Messages["push"] = []byte(`{"body":"a"}`) },
		"invalid message": func(a *Approval) { a.Messages["sms"] = []byte(`{"subject":"a","body":"b"}`) },
	} {
		request := s.changed(a, change)
		s.unchanged(what, func() {
			var invalid InvalidInput
			if err := s.approve(request); !errors.As(err, &invalid) {
				t.Errorf("%s: got %v", what, err)
			}
		})
	}
	s.wantNoMessages()
	if err := s.approve(a); err != nil {
		t.Errorf("the right request: got %v", err)
	}
}

func TestApprovalOfAnotherCampaignState(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	for _, status := range []string{Analyzing, NeedsInput, AnalysisFailed} {
		s.exec(`UPDATE campaigns SET status = $2 WHERE id = $1`, s.id, status)
		if err := s.approve(a); !errors.Is(err, ErrWrongStatus) {
			t.Errorf("%s: got %v", status, err)
		}
	}
	if err := s.Approve(context.Background(), "00000000-0000-0000-0000-000000000000", a); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown campaign: got %v", err)
	}
	s.wantNoMessages()
}

// The blockers are computed again. The screen can be minutes old.
func TestApprovalIsBlocked(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change func(s *serviceTest)
		want   string // a blocker, or "expired"
	}{
		"snapshot expired": {func(s *serviceTest) {
			s.exec(`UPDATE audience_snapshots SET reference_time = reference_time - interval '15 minutes'`)
		}, "expired"},
		"stale": {func(s *serviceTest) { s.mustEdit(3, Edit{Intent: []byte(twoChannels)}) }, "content_stale"},
		"too long": {func(s *serviceTest) {
			s.mustEdit(3, Edit{Channel: "sms", Message: []byte(`{"body":"%20 ` + strings.Repeat("ş", 160) + `"}`)})
		}, "content_too_long"},
		"unknown variable": {func(s *serviceTest) {
			s.mustEdit(3, Edit{Channel: "sms", Message: []byte(`{"body":"{{name}} %20"}`)})
		}, "unknown_variable"},
		"no channel": {func(s *serviceTest) { s.mustEdit(3, Edit{Channels: []string{}}) }, "no_channel_selected"},
		"nobody":     {func(s *serviceTest) { s.mustEdit(3, Edit{Rule: []byte(segmentOf(`[{"type":"city","in":["Van"]}]`))}) }, "empty_audience"},
		"no text": {func(s *serviceTest) {
			s.exec(`DELETE FROM campaign_contents WHERE channel = 'email'`)
		}, "content_missing"},
		"writing": {func(s *serviceTest) {
			never, _ := waits(writes(goodSMS))
			s.llm.mu.Lock()
			s.llm.texts = []textStep{nil, never}
			s.llm.mu.Unlock()
			s.mustGenerate(3, "sms", false)
			s.waitForTexts(2)
		}, "generation_in_progress"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _ := newApproval(t)
			tt.change(s)
			request := s.approval()
			s.unchanged(name, func() {
				err := s.approve(request)
				var blocked Blocked
				if tt.want == "expired" {
					if !errors.Is(err, ErrSnapshotExpired) {
						t.Errorf("got %v", err)
					}
				} else if !errors.As(err, &blocked) || blocked[0].Code != tt.want {
					t.Errorf("got %v %+v, want %s", err, blocked, tt.want)
				}
			})
			s.wantNoMessages()
		})
	}
}

func TestLargeAudienceMustBeAcknowledged(t *testing.T) {
	t.Parallel()
	s, _ := newApproval(t)
	s.mustEdit(3, Edit{Rule: []byte(everyone)})
	for _, channel := range []string{"sms", "email"} {
		if err := s.Keep(context.Background(), s.id, s.load().Version, channel); err != nil {
			t.Fatal(err)
		}
	}
	a := s.approval()
	for _, acknowledged := range [][]string{nil, {"offer_missing"}, {"large_audience", "offer_missing"}, {"large_audience", "large_audience"}} {
		a.Acknowledged = acknowledged
		var missing Unacknowledged
		if err := s.approve(a); !errors.As(err, &missing) || len(missing.Required) != 1 || missing.Required[0] != "large_audience" {
			t.Errorf("%q: got %v", acknowledged, err)
		}
	}
	s.wantNoMessages()
	a.Acknowledged = []string{"large_audience"}
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	if n := s.count(`SELECT count(*) FROM messages`); n != 10+3 {
		t.Errorf("%d messages, want 13", n)
	}
	a.Acknowledged = nil
	if err := s.approve(a); !errors.Is(err, ErrAlreadyApproved) {
		t.Errorf("again without the acknowledgement: got %v", err)
	}
}

// A warning that needs no acceptance must not be sent as accepted.
func TestNothingToAcknowledge(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	a.Acknowledged = []string{"large_audience"}
	var wrong Unacknowledged
	if err := s.approve(a); !errors.As(err, &wrong) || len(wrong.Required) != 0 {
		t.Errorf("got %v", err)
	}
	s.wantNoMessages()
}

// The other channel can be sent, and nobody gets the empty one.
func TestChannelWithoutRecipients(t *testing.T) {
	t.Parallel()
	s, _ := newApproval(t)
	s.exec(`UPDATE customers SET city = 'Van' WHERE id IN (7, 8, 9)`)
	s.mustEdit(3, Edit{Rule: []byte(segmentOf(`[{"type":"city","in":["Van"]}]`))}) // 7 and 9 agreed to SMS, nobody to email
	if err := s.Keep(context.Background(), s.id, 4, "sms"); err != nil {
		t.Fatal(err)
	}
	never, _ := waits(writes(goodSMS))
	s.llm.mu.Lock()
	s.llm.texts = []textStep{nil, never}
	s.llm.mu.Unlock()
	s.mustGenerate(5, "email", false)
	s.waitForTexts(2)
	if err := s.approve(s.approval()); err != nil {
		t.Fatal(err)
	}
	if n := s.count(`SELECT count(*) FROM messages WHERE channel = 'sms' AND customer_id IN (7, 9)`); n != 2 || s.count(`SELECT count(*) FROM messages`) != 2 {
		t.Errorf("%d messages for SMS", n)
	}
	// The approval ends everything.
	if got := s.text("email"); got.Status != Ready || got.Failure != nil {
		t.Errorf("got %+v", got)
	}
	testdb.WaitFor(t, "the call to end", func() bool { return strings.Contains(s.logs.String(), "text discarded") })
}

// Two tabs, or a double click.
func TestApprovalsAtTheSameTime(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	var accepted atomic.Int32
	testdb.Overlap(t, s.testCampaign.db, `SELECT FROM campaigns FOR UPDATE`, 4, func(int) {
		if err := s.approve(a); err != nil {
			t.Error(err)
		} else {
			accepted.Add(1)
		}
	})
	if n := s.count(`SELECT count(*) FROM messages`); n != 6 || accepted.Load() != 4 {
		t.Errorf("%d messages, %d accepted", n, accepted.Load())
	}
}

// Whoever comes second has seen something else.
func TestApprovalAndEditAtTheSameTime(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	var refused atomic.Int32
	testdb.Overlap(t, s.testCampaign.db, `SELECT FROM campaigns FOR UPDATE`, 2, func(i int) {
		var err error
		if i == 0 {
			err = s.approve(a)
		} else {
			err = s.Edit(context.Background(), s.id, a.Version, Edit{Channel: "sms", Message: []byte(`{"body":"Yeni %20"}`)})
		}
		if errors.Is(err, ErrVersionConflict) || errors.Is(err, ErrApproved) {
			refused.Add(1)
		} else if err != nil {
			t.Error(err)
		}
	})
	approved := s.load().Status == Sending
	if n := s.count(`SELECT count(*) FROM messages`); refused.Load() != 1 || approved && n != 6 || !approved && n != 0 {
		t.Errorf("%d refused, approved: %v, %d messages", refused.Load(), approved, n)
	}
}

// Either everything is there or nothing.
func TestFailedApprovalLeavesNothing(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	s.exec(`ALTER TABLE messages ADD CONSTRAINT broken CHECK (customer_id <> 3 OR channel <> 'email')`)
	s.unchanged("a failed approval", func() {
		if err := s.approve(a); err == nil {
			t.Error("the approval succeeded")
		} else if strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), "First3") {
			t.Errorf("the error contains customer data: %v", err)
		}
	})
	s.wantNoMessages()
	s.exec(`ALTER TABLE messages DROP CONSTRAINT broken`)
	if err := s.approve(a); err != nil {
		t.Error(err)
	}
}
