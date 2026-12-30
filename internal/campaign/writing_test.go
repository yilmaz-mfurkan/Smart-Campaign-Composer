package campaign

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const (
	goodSMS  = `{"body":"Merhaba {{first_name}}, %20 indirim"}`
	wrongSMS = `{"body":"Merhaba, %50 indirim"}`
)

func (s *serviceTest) text(channel string) Text {
	s.t.Helper()
	for _, t := range s.load().Texts {
		if t.Channel == channel {
			return t
		}
	}
	s.t.Fatalf("the campaign has no text for %s", channel)
	return Text{}
}

// waitText returns the text once nothing is being written any more.
func (s *serviceTest) waitText(channel, status string) Text {
	s.t.Helper()
	var t Text
	testdb.WaitFor(s.t, "the text", func() bool {
		t = s.text(channel)
		return t.Status != Generating
	})
	if t.Status != status {
		s.t.Fatalf("%s: got status %q (%+v), want %q", channel, t.Status, t.Failure, status)
	}
	return t
}

func (s *serviceTest) waitForTexts(n int) {
	s.t.Helper()
	testdb.WaitFor(s.t, "the LLM to write", func() bool { return len(s.llm.written()) >= n })
}

func (t Text) body() string {
	if t.Message == nil {
		return "<none>"
	}
	return t.Message.Body
}

func (t Text) code() string {
	if t.Failure == nil {
		return ""
	}
	return t.Failure.Code
}

// newReview is a campaign for Ankara with 20% that has just entered the review. Its
// SMS is written with the given replies.
func newReview(t *testing.T, texts ...textStep) *serviceTest {
	t.Helper()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.llm.texts = texts
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	return s
}

func (s *serviceTest) mustGenerate(version int, channel string, shorten bool) {
	s.t.Helper()
	if err := s.Generate(context.Background(), s.id, version, channel, shorten); err != nil {
		s.t.Fatal(err)
	}
}

// waits answers when the test says so, but ends with its context like a real client.
func waits(result textStep) (textStep, chan<- struct{}) {
	finish := make(chan struct{})
	return func(ctx context.Context, onChunk func(string)) (string, error) {
		select {
		case <-finish:
			return result(ctx, onChunk)
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}, finish
}

// late is a call that ignores its context.
func late(result textStep) (textStep, chan<- struct{}) {
	finish := make(chan struct{})
	return func(ctx context.Context, onChunk func(string)) (string, error) {
		<-finish
		return result(ctx, onChunk)
	}, finish
}

func breaks(piece string) textStep {
	return func(_ context.Context, onChunk func(string)) (string, error) {
		if piece != "" {
			onChunk(piece)
		}
		return "", errors.New("Merhaba is a part of the text")
	}
}

func TestReviewStartsWriting(t *testing.T) {
	t.Parallel()
	s := newReview(t, writes(goodSMS))
	got := s.waitText("sms", Ready)
	c := s.load()
	if got.body() != "Merhaba {{first_name}}, %20 indirim" || got.Failure != nil || got.Basis.stale(Basis{c.Rule, c.Intent}) {
		t.Errorf("got %+v", got)
	}
	// A result in the background is no change a person requested.
	if c.Version != 1 {
		t.Errorf("got version %d, want 1", c.Version)
	}
	// Email was not selected, so nobody pays for it.
	if e := s.text("email"); e.Status != Empty || len(s.llm.written()) != 1 {
		t.Errorf("email: got %+v, %d calls", e, len(s.llm.written()))
	}
	in := s.llm.written()[0]
	// Odd customers agreed to SMS: First1 Last1 in Ankara is as long as the others.
	if in.Channel != "sms" || !in.Rule.Equal(c.Rule) || in.Intent != c.Intent || in.Longest != (llm.LongestValues{FirstName: 6, LastName: 5, City: 6}) {
		t.Errorf("the LLM got %+v", in)
	}
	var kind, status string
	var tokens int
	s.scan(`SELECT kind, status, output_tokens FROM llm_generations WHERE kind <> 'analysis'`, nil, &kind, &status, &tokens)
	if kind != "sms" || status != "succeeded" || tokens != 10 {
		t.Errorf("recorded %s %s %d", kind, status, tokens)
	}
}

// Only the values of people who can get the message count, also with letters that
// have more than one byte.
func TestLongestValues(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.exec(`UPDATE customers SET first_name = 'Gülşen Ayşegül' WHERE id = 1`)
	s.exec(`UPDATE customers SET first_name = 'Nobody writes an SMS to this name' WHERE id = 2`)
	s.exec(`UPDATE customers SET first_name = 'This name is not in Ankara' WHERE id = 7`)
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.waitText("sms", Ready)
	if got := s.llm.written()[0].Longest; got != (llm.LongestValues{FirstName: 14, LastName: 5, City: 6}) {
		t.Errorf("got %+v", got)
	}
}

func TestNoWritingWithoutRecipients(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(`[{"type":"city","in":["Van"]}]`, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.Close()
	if got := s.text("sms"); got.Status != Empty || len(s.llm.written()) != 0 {
		t.Errorf("got %+v after %d calls", got, len(s.llm.written()))
	}
}

func TestNoWritingAfterManualEntry(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, fails(errors.New("outage")))
	s.mustCreate(ankaraBrief)
	s.wait(AnalysisFailed)
	s.mustEdit(1, Edit{Rule: []byte(segmentOf(inAnkaraRule)), Intent: []byte(manualIntent)})
	s.Close()
	if n := len(s.llm.written()); n != 0 {
		t.Errorf("%d calls that nobody asked for", n)
	}
}

func TestCorrectionOfText(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		texts   []textStep
		calls   int
		problem string // what the corrective call is told
		status  string
		body    string
		code    string
	}{
		"corrected":           {[]textStep{writes(wrongSMS), writes(goodSMS)}, 2, "offer_mismatch", Ready, "Merhaba {{first_name}}, %20 indirim", ""},
		"wrong twice":         {[]textStep{writes(wrongSMS), writes(wrongSMS), writes(goodSMS)}, 2, "offer_mismatch", Failed, "<none>", "invalid_output"},
		"a link twice":        {[]textStep{writes(`{"body":"%20 indirim: kotu.example.com"}`), writes(`{"body":"%20 indirim: kotu.example.com"}`)}, 2, "link", Failed, "<none>", "invalid_output"},
		"a phone number":      {[]textStep{writes(`{"body":"%20 indirim, ara: 0532 123 45 67"}`), writes(goodSMS)}, 2, "phone_number", Ready, "Merhaba {{first_name}}, %20 indirim", ""},
		"not JSON":            {[]textStep{writes(`Merhaba`), writes(goodSMS)}, 2, "invalid_json", Ready, "Merhaba {{first_name}}, %20 indirim", ""},
		"no text twice":       {[]textStep{writes(`{"body":" "}`), writes(`{"body":" "}`)}, 2, "content_missing", Failed, "<none>", "invalid_output"},
		"null character":      {[]textStep{writes(`{"body":"%20 indirim\u0000"}`), writes(`{"body":"%20 indirim\u0000"}`)}, 2, "control_character", Failed, "<none>", "invalid_output"},
		"offer left out":      {[]textStep{writes(`{"body":"Merhaba"}`), writes(goodSMS)}, 2, "offer_missing", Ready, "Merhaba {{first_name}}, %20 indirim", ""},
		"offer missing twice": {[]textStep{writes(`{"body":"Merhaba"}`), writes(`{"body":"Selam"}`)}, 2, "offer_missing", Ready, "Selam", ""},
		// The first text was usable, so it is better than nothing.
		"offer missing, outage": {[]textStep{writes(`{"body":"Merhaba"}`), breaks("")}, 2, "offer_missing", Ready, "Merhaba", ""},
		"offer missing, wrong":  {[]textStep{writes(`{"body":"Merhaba"}`), writes(wrongSMS)}, 2, "offer_missing", Ready, "Merhaba", ""},
		"unknown variable":      {[]textStep{writes(`{"body":"{{name}}, %20 indirim"}`), writes(`{"body":"{{name}}, %20 indirim"}`)}, 2, "unknown_variable", Ready, "{{name}}, %20 indirim", ""},
		// The marketer sees it as a blocker. The same limit would be missed again.
		"too long": {[]textStep{writes(`{"body":"%20 indirim ` + strings.Repeat("ş", 200) + `"}`)}, 1, "", Ready, "%20 indirim " + strings.Repeat("ş", 200), ""},
		// Every outage costs one call, not two.
		"outage":       {[]textStep{breaks("")}, 1, "", Failed, "<none>", "llm_error"},
		"broken off":   {[]textStep{breaks(`{"body":"Mer`)}, 1, "", Incomplete, "<none>", "llm_error"},
		"wrong, broke": {[]textStep{writes(wrongSMS), breaks("")}, 2, "offer_mismatch", Failed, "<none>", "llm_error"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newReview(t, tt.texts...)
			got := s.waitText("sms", tt.status)
			s.Close()
			calls := s.llm.written()
			if got.body() != tt.body || got.code() != tt.code || len(calls) != tt.calls {
				t.Fatalf("got %q, failure %+v, %d calls", got.body(), got.Failure, len(calls))
			}
			if tt.calls == 2 {
				in := calls[1]
				if len(in.Problems) == 0 || in.Problems[0].Code != tt.problem || in.Longest != calls[0].Longest || in.Intent != calls[0].Intent {
					t.Errorf("the corrective call got %+v", in)
				}
				if n := s.count(`SELECT count(DISTINCT id) FROM llm_generations WHERE kind = 'sms'`); n != 2 {
					t.Errorf("%d generations", n)
				}
			}
			if strings.Contains(s.logs.String(), "Merhaba") || strings.Contains(s.logs.String(), "indirim") {
				t.Errorf("the logs contain a text:\n%s", s.logs.String())
			}
			if n := s.count(`SELECT count(*) FROM campaign_contents WHERE last_error::text LIKE '%Merhaba is%'`); n != 0 {
				t.Error("the text of an error was stored")
			}
		})
	}
}

// A failure never costs the marketer the text that is already there.
func TestFailureKeepsTheEarlierText(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		texts []textStep
		code  string
	}{
		"outage":      {[]textStep{breaks(`{"bo`)}, "llm_error"},
		"wrong twice": {[]textStep{writes(wrongSMS), writes(wrongSMS)}, "invalid_output"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newReview(t, append([]textStep{writes(goodSMS)}, tt.texts...)...)
			s.waitText("sms", Ready)
			c := s.mustEdit(1, Edit{Intent: []byte(strings.Replace(manualIntent, `{"type":"none"}`, `{"type":"percent","value":20}`, 1))})
			s.mustGenerate(2, "sms", false)
			got := s.waitText("sms", Ready)
			if got.body() != "Merhaba {{first_name}}, %20 indirim" || got.code() != tt.code {
				t.Errorf("got %q, failure %+v", got.body(), got.Failure)
			}
			// It was not written for the new intent, so it must not look current.
			if !got.Basis.stale(Basis{c.Rule, c.Intent}) {
				t.Error("the earlier text got the basis of the failed generation")
			}
		})
	}
}

// The rule changes while the text is written for the old one.
func TestTextKeepsTheBasisOfItsStart(t *testing.T) {
	t.Parallel()
	text, finish := waits(writes(goodSMS))
	s := newReview(t, text)
	s.waitForTexts(1)
	before := s.load()
	after := s.mustEdit(1, Edit{Rule: []byte(everyone)})
	close(finish)
	got := s.waitText("sms", Ready)
	if got.Basis.stale(Basis{before.Rule, before.Intent}) || !got.Basis.stale(Basis{after.Rule, after.Intent}) {
		t.Errorf("got basis %+v", got.Basis)
	}
	if changed := got.Basis.changes(Basis{after.Rule, after.Intent}); !slices.Equal(changed, []string{"audience"}) {
		t.Errorf("got changes %q", changed)
	}
	// Undoing the change makes it current again.
	back, err := before.Rule.JSON()
	if err != nil {
		t.Fatal(err)
	}
	c := s.mustEdit(2, Edit{Rule: back})
	if s.text("sms").Basis.stale(Basis{c.Rule, c.Intent}) {
		t.Error("the text is still stale after the undo")
	}
}

func TestGenerate(t *testing.T) {
	t.Parallel()
	s := newReview(t, writes(goodSMS), writes(`{"body":"Selam, %20 indirim"}`))
	first := s.waitText("sms", Ready)
	ctx := context.Background()
	for _, tt := range []struct {
		what     string
		version  int
		channel  string
		shorten  bool
		want     error
		wantCode string
	}{
		{"another version", 7, "sms", false, ErrVersionConflict, ""},
		{"a channel that is not selected", 1, "email", false, ErrNotSelected, ""},
		{"an unknown channel", 1, "push", false, ErrNotFound, ""},
	} {
		s.unchanged(tt.what, func() {
			if err := s.Generate(ctx, s.id, tt.version, tt.channel, tt.shorten); !errors.Is(err, tt.want) {
				t.Errorf("%s: got %v, want %v", tt.what, err, tt.want)
			}
		})
	}
	s.mustGenerate(1, "sms", false)
	if got := s.waitText("sms", Ready); got.body() != "Selam, %20 indirim" || got.body() == first.body() || s.load().Version != 2 {
		t.Errorf("got %+v, version %d", got, s.load().Version)
	}
	if in := s.llm.written()[1]; in.Problems != nil || in.Current != (content.Message{}) {
		t.Errorf("a new text started from the old one: %+v", in)
	}
	for status, want := range map[string]error{NeedsInput: ErrWrongStatus, Analyzing: ErrWrongStatus, Sending: ErrApproved, Completed: ErrApproved} {
		s.exec(`UPDATE campaigns SET status = $2 WHERE id = $1`, s.id, status)
		for what, err := range map[string]error{"generate": s.Generate(ctx, s.id, 2, "sms", false), "keep": s.Keep(ctx, s.id, 2, "sms")} {
			if !errors.Is(err, want) {
				t.Errorf("%s in %s: got %v", what, status, err)
			}
		}
	}
}

func TestShorten(t *testing.T) {
	t.Parallel()
	long := `{"body":"{{first_name}} %20 indirim ` + strings.Repeat("ş", 160) + `"}`
	s := newReview(t, writes(long), writes(wrongSMS), writes(goodSMS))
	before := s.waitText("sms", Ready)
	s.mustGenerate(1, "sms", true)
	s.waitText("sms", Ready)
	calls := s.llm.written()
	if len(calls) != 3 {
		t.Fatalf("%d calls", len(calls))
	}
	in := calls[1]
	if in.Current != *before.Message || len(in.Problems) != 1 || in.Problems[0].Code != "content_too_long" ||
		in.Problems[0].Field != "sms.body" || in.Problems[0].Meta["longest"] != 179 || in.Problems[0].Meta["limit"] != 160 {
		t.Errorf("the LLM got %+v", in)
	}
	// The correction must not forget why the text is written again.
	if in := calls[2]; len(in.Problems) != 2 || in.Problems[1].Code != "content_too_long" {
		t.Errorf("the corrective call got %+v", in.Problems)
	}

	s.mustEdit(2, Edit{Channels: []string{"sms", "email"}})
	var invalid InvalidInput
	if err := s.Generate(context.Background(), s.id, 3, "email", true); !errors.As(err, &invalid) {
		t.Errorf("shorten without a text: got %v", err)
	}
}

// Switching a channel off ends the call that would be paid for nothing.
func TestSwitchingOffEndsWriting(t *testing.T) {
	t.Parallel()
	never, _ := waits(writes(goodSMS))
	s := newReview(t, never)
	s.waitForTexts(1)
	s.mustEdit(1, Edit{Channels: []string{}})
	if got := s.text("sms"); got.Status != Empty || got.Failure != nil {
		t.Errorf("without an earlier text: got %+v", got)
	}
	testdb.WaitFor(t, "the call to end", func() bool { return strings.Contains(s.logs.String(), "text discarded") })

	// Switching it on again is no request for a paid call.
	s.mustEdit(2, Edit{Channels: []string{"sms"}})
	if n := len(s.llm.written()); n != 1 || s.text("sms").Status != Empty {
		t.Errorf("%d calls, text %+v", n, s.text("sms"))
	}
	s.mustGenerate(3, "sms", false)
	kept := s.waitText("sms", Ready).body()

	s.llm.mu.Lock()
	s.llm.texts = append(s.llm.texts, nil, never)
	s.llm.texts[1] = writes(goodSMS)
	s.llm.mu.Unlock()
	s.mustGenerate(4, "sms", false)
	s.waitForTexts(3)
	s.mustEdit(5, Edit{Channels: []string{"email"}})
	if got := s.text("sms"); got.Status != Ready || got.Failure != nil || got.body() != kept {
		t.Errorf("with an earlier text: got %+v", got)
	}
}

func TestLateTextIsDiscarded(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		meanwhile func(s *serviceTest)
		status    string
		body      string
	}{
		"after the time limit": {func(*serviceTest) {}, Incomplete, "<none>"},
		"a person wrote a text": {func(s *serviceTest) {
			s.mustEdit(1, Edit{Channel: "sms", Message: []byte(`{"body":"Kendi metnim"}`)})
		}, Ready, "Kendi metnim"},
		"a newer text": {func(s *serviceTest) {
			s.mustGenerate(1, "sms", false)
			s.waitText("sms", Ready)
		}, Ready, "Merhaba %20 indirim"},
		"the campaign was approved": {func(s *serviceTest) {
			s.exec(`UPDATE campaigns SET status = 'sending' WHERE id = $1`, s.id)
			s.exec(`UPDATE campaign_contents SET status = 'generating', current_generation_id = (
				SELECT id FROM llm_generations WHERE kind = 'sms') WHERE channel = 'sms'`)
		}, Generating, "<none>"},
	} {
		// Neither a correction nor a failure of the old call may touch the new state.
		for kind, result := range map[string]textStep{"valid": writes(goodSMS), "wrong": writes(wrongSMS), "error": breaks("")} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				first, finish := late(result)
				s := newReview(t, first)
				s.waitForTexts(1)
				if err := s.failStuck(context.Background(), 0, "timeout"); err != nil {
					t.Fatal(err)
				}
				if got := s.text("sms"); got.Status != Incomplete || got.code() != "timeout" {
					t.Fatalf("after the time limit: got %+v", got)
				}
				tt.meanwhile(s)
				calls := len(s.llm.written())
				close(finish)
				testdb.WaitFor(t, "the late text to be discarded", func() bool { return strings.Contains(s.logs.String(), "text discarded") })
				if got := s.text("sms"); got.Status != tt.status || got.body() != tt.body {
					t.Errorf("got %+v with text %q", got, got.body())
				}
				if n := len(s.llm.written()); n != calls {
					t.Errorf("the late text started %d calls", n-calls)
				}
			})
		}
	}
}

// Two clicks: only the newer generation may decide, whichever ends last.
func TestNewerTextWins(t *testing.T) {
	t.Parallel()
	first, finish := late(writes(goodSMS))
	s := newReview(t, first, writes(`{"body":"Yeni metin, %20 indirim"}`))
	s.waitForTexts(1)
	s.mustGenerate(1, "sms", false)
	s.waitText("sms", Ready)
	close(finish)
	testdb.WaitFor(t, "the old text to be discarded", func() bool { return strings.Contains(s.logs.String(), "text discarded") })
	if got := s.text("sms"); got.body() != "Yeni metin, %20 indirim" {
		t.Errorf("got %q", got.body())
	}
}

// The old text ends first, while the newer one is still being written.
func TestOldTextDoesNotReplaceARunningOne(t *testing.T) {
	t.Parallel()
	for kind, result := range map[string]textStep{"valid": writes(goodSMS), "wrong": writes(wrongSMS), "error": breaks("")} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			first, finishFirst := late(result)
			second, finishSecond := late(writes(`{"body":"Yeni metin, %20 indirim"}`))
			s := newReview(t, first, second)
			s.waitForTexts(1)
			s.mustGenerate(1, "sms", false)
			s.waitForTexts(2)
			close(finishFirst)
			testdb.WaitFor(t, "the end of the old call", func() bool {
				return strings.Contains(s.logs.String(), "text discarded") || s.text("sms").Status != Generating || len(s.llm.written()) > 2
			})
			if got := s.text("sms"); got.Status != Generating || got.Message != nil {
				t.Errorf("the old text ended the new one: got %+v", got)
			}
			close(finishSecond)
			if got := s.waitText("sms", Ready); got.body() != "Yeni metin, %20 indirim" {
				t.Errorf("got %q", got.body())
			}
		})
	}
}

func TestTimeLimitOfAText(t *testing.T) {
	t.Parallel()
	s := newReview(t, writes(goodSMS))
	s.waitText("sms", Ready)
	s.limit = 10 * time.Millisecond
	never, _ := waits(writes(goodSMS))
	s.llm.mu.Lock()
	s.llm.texts = append(s.llm.texts, never)
	s.llm.mu.Unlock()
	s.mustGenerate(1, "sms", false)
	if got := s.waitText("sms", Ready); got.code() != "timeout" {
		t.Errorf("got %+v", got)
	}
}

func TestCloseEndsWriting(t *testing.T) {
	t.Parallel()
	never, _ := waits(writes(goodSMS))
	s := newReview(t, never)
	s.waitForTexts(1)
	s.Close()
	if got := s.text("sms"); got.Status != Incomplete || got.code() != "interrupted" {
		t.Errorf("got %+v", got)
	}
}

func TestRestartWhileWriting(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	s.mustEdit(1, Edit{Channels: []string{"sms", "email"}})
	s.exec(`INSERT INTO llm_generations (campaign_id, kind, provider, model, status, started_at)
		SELECT $1, unnest(ARRAY['sms', 'email']), 'claude', 'left behind', 'running', now() - interval '1 hour'`, s.id)
	s.exec(`INSERT INTO campaign_contents (campaign_id, channel) VALUES ($1, 'email') ON CONFLICT DO NOTHING`, s.id)
	s.exec(`UPDATE campaign_contents t SET status = 'generating', current_generation_id = g.id
		FROM llm_generations g WHERE g.model = 'left behind' AND g.kind = t.channel`)
	calls := len(s.llm.written())
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.text("sms"); got.Status != Ready || got.code() != "interrupted" || got.body() == "<none>" {
		t.Errorf("with an earlier text: got %+v", got)
	}
	if got := s.text("email"); got.Status != Incomplete || got.code() != "interrupted" {
		t.Errorf("without one: got %+v", got)
	}
	if n := s.count(`SELECT count(*) FROM llm_generations WHERE status = 'running'`); n != 0 || len(s.llm.written()) != calls {
		t.Errorf("%d generations still run, %d new calls", n, len(s.llm.written())-calls)
	}
}

func TestEditText(t *testing.T) {
	t.Parallel()
	never, _ := waits(writes(goodSMS))
	s := newReview(t, writes(goodSMS), never)
	s.waitText("sms", Ready)
	ctx := context.Background()

	c := s.mustEdit(1, Edit{Channel: "sms", Message: []byte(`{"body":"  {{name}} %50 "}`)})
	// Exactly what was typed. Its problems are blockers and warnings.
	if got := s.text("sms"); got.body() != "  {{name}} %50 " || got.Status != Ready || c.Version != 2 {
		t.Errorf("got %+v", got)
	}
	for what, e := range map[string]Edit{
		"no channel":            {Message: []byte(`{"body":"a"}`)},
		"no text":               {Channel: "sms"},
		"unknown channel":       {Channel: "push", Message: []byte(`{"body":"a"}`)},
		"subject in an sms":     {Channel: "sms", Message: []byte(`{"subject":"a","body":"a"}`)},
		"email without subject": {Channel: "email", Message: []byte(`{"body":"a"}`)},
		"null character":        {Channel: "sms", Message: []byte(`{"body":"a\u0000"}`)},
		"another part invalid":  {Channel: "sms", Message: []byte(`{"body":"a"}`), Channels: []string{"push"}},
	} {
		s.unchanged(what, func() {
			var invalid InvalidInput
			if err := s.Edit(ctx, s.id, 2, e); !errors.As(err, &invalid) {
				t.Errorf("%s: got %v", what, err)
			}
			if got := s.text("sms"); got.body() != "  {{name}} %50 " {
				t.Errorf("%s: got %q", what, got.body())
			}
		})
	}

	// An edited text alone does not follow a change of the audience.
	c = s.mustEdit(2, Edit{Rule: []byte(everyone)})
	s.mustEdit(3, Edit{Channel: "sms", Message: []byte(`{"body":"Merhaba %20"}`)})
	if !s.text("sms").Basis.stale(Basis{c.Rule, c.Intent}) {
		t.Error("an edit made a stale text current")
	}
	if err := s.Keep(ctx, s.id, 3, "sms"); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("keep with an old version: got %v", err)
	}
	if err := s.Keep(ctx, s.id, 4, "sms"); err != nil {
		t.Fatal(err)
	}
	if got := s.text("sms"); got.Basis.stale(Basis{c.Rule, c.Intent}) || got.body() != "Merhaba %20" || s.load().Version != 5 {
		t.Errorf("keep: got %+v", got)
	}
	// The first text of a channel is for what is on the screen.
	s.mustEdit(5, Edit{Channel: "email", Message: []byte(`{"subject":"Selam","body":"Merhaba %20"}`)})
	if got := s.text("email"); got.Basis.stale(Basis{c.Rule, c.Intent}) || got.Message.Subject != "Selam" {
		t.Errorf("a first text: got %+v", got)
	}

	s.mustGenerate(6, "sms", false)
	s.unchanged("a change of a text that is being written", func() {
		for what, err := range map[string]error{
			"edit": s.Edit(ctx, s.id, 7, Edit{Channel: "sms", Message: []byte(`{"body":"a"}`)}),
			"keep": s.Keep(ctx, s.id, 7, "sms"),
		} {
			if !errors.Is(err, ErrGenerating) {
				t.Errorf("%s: got %v", what, err)
			}
		}
	})
	// The other channel is not affected.
	s.mustEdit(7, Edit{Channel: "email", Message: []byte(`{"subject":"Selam","body":"%20"}`)})
}

func TestNothingToKeep(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	var invalid InvalidInput
	if err := s.Keep(context.Background(), s.id, 1, "email"); !errors.As(err, &invalid) {
		t.Errorf("got %v", err)
	}
	if err := s.Keep(context.Background(), s.id, 1, "push"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: got %v", err)
	}
}

// Writing takes many seconds, like an analysis.
func TestNoConnectionWhileWriting(t *testing.T) {
	t.Parallel()
	var db *pgxpool.Pool
	acquired := make(chan int32, 1)
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	db = s.testCampaign.db
	s.llm.texts = []textStep{func(ctx context.Context, onChunk func(string)) (string, error) {
		for deadline := time.Now().Add(5 * time.Second); db.Stat().AcquiredConns() > 0 && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		acquired <- db.Stat().AcquiredConns()
		return goodSMS, nil
	}}
	s.mustCreate(ankaraBrief)
	s.waitForTexts(1)
	if n := <-acquired; n != 0 {
		t.Errorf("%d connections are in use during the call", n)
	}
	s.waitText("sms", Ready)
}

func TestChanges(t *testing.T) {
	old := Basis{ankara(t), content.Intent{OfferPercent: 20, Tone: "friendly", Language: "tr", MessageGoal: "a"}}
	if got := old.changes(old); got != nil {
		t.Errorf("without a change: got %q", got)
	}
	now := Basis{rule(t, segment.AllCustomers, ``), content.Intent{OfferPercent: 10, Tone: "formal", Language: "en", MessageGoal: "b"}}
	if got := old.changes(now); !slices.Equal(got, []string{"audience", "offer", "tone", "language", "message_goal"}) {
		t.Errorf("got %q", got)
	}
}
