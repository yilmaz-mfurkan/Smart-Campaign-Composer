package campaign

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// script is an LLM that gives prepared replies, one per call.
type script struct {
	llm.LLM
	mu     sync.Mutex
	steps  []step
	inputs []llm.AnalysisInput

	texts  []textStep
	writes []llm.WriteInput
}

// textStep is the reply to one content call.
type textStep func(ctx context.Context, onChunk func(string)) (string, error)

func writes(output string) textStep {
	return func(_ context.Context, onChunk func(string)) (string, error) {
		onChunk(output)
		return output, nil
	}
}

// Write gives the prepared texts, one per call, and then a text without problems.
func (s *script) Write(ctx context.Context, in llm.WriteInput, onChunk func(string)) (llm.Reply, error) {
	s.mu.Lock()
	i := len(s.writes)
	s.writes = append(s.writes, in)
	s.mu.Unlock()
	offer := ""
	if in.Intent.OfferPercent > 0 {
		offer = fmt.Sprintf(" %%%d indirim", in.Intent.OfferPercent)
	}
	next := writes(`{"body":"Merhaba` + offer + `"}`)
	if in.Channel == "email" {
		next = writes(`{"subject":"Selam","body":"Merhaba` + offer + `"}`)
	}
	if i < len(s.texts) {
		next = s.texts[i]
	}
	output, err := next(ctx, onChunk)
	return llm.Reply{JSON: []byte(output), Model: "scripted-1", InputTokens: 50, OutputTokens: 10}, err
}

func (s *script) written() []llm.WriteInput {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.writes)
}

type step func(ctx context.Context) (string, error)

func says(output string) step { return func(context.Context) (string, error) { return output, nil } }

func fails(err error) step { return func(context.Context) (string, error) { return "", err } }

// hangs waits like an HTTP client, until the context ends.
func hangs(ctx context.Context) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func (s *script) Analyze(ctx context.Context, in llm.AnalysisInput) (llm.Reply, error) {
	s.mu.Lock()
	i := len(s.inputs)
	s.inputs = append(s.inputs, in)
	s.mu.Unlock()
	if i >= len(s.steps) {
		return llm.Reply{}, errors.New("call without a prepared reply")
	}
	output, err := s.steps[i](ctx)
	return llm.Reply{JSON: []byte(output), Model: "scripted-1", InputTokens: 100, OutputTokens: 20}, err
}

func (s *script) calls() []llm.AnalysisInput {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.inputs)
}

// serviceTest is a service with the customers of testCampaign, who signed up
// yesterday.
type serviceTest struct {
	*testCampaign
	*Service
	llm  *script
	logs *logBuffer
}

// logBuffer can be read while analyses are running.
type logBuffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}

func (b *logBuffer) String() string {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.String()
}

func newServiceTest(t *testing.T, steps ...step) *serviceTest {
	t.Helper()
	c := &testCampaign{t: t, db: testdb.New(t)}
	c.exec(insertCustomers, 1, 10, time.Now().Add(-24*time.Hour))
	s := &serviceTest{testCampaign: c, llm: &script{steps: steps}, logs: &logBuffer{}}
	s.Service = NewService(c.db, Model{LLM: s.llm, Provider: "claude", Name: "scripted"}, slog.New(slog.NewJSONHandler(s.logs, nil)))
	t.Cleanup(s.Close)
	return s
}

const ankaraBrief = "Ankara'daki müşterilere %20 indirimi duyuralım"

const (
	inAnkaraRule = `[{"type":"city","in":["Ankara"]}]`
	twenty       = `{"type":"percent","value":20,"evidence":"%20 indirimi"}`
	invented     = `{"type":"percent","value":90,"evidence":"Ankara"}`
)

func (s *serviceTest) mustCreate(brief string) {
	s.t.Helper()
	id, err := s.Create(context.Background(), brief)
	if err != nil {
		s.t.Fatal(err)
	}
	s.id = id
}

func (s *serviceTest) load() Campaign {
	s.t.Helper()
	c, err := Load(context.Background(), s.testCampaign.db, s.id)
	if err != nil {
		s.t.Fatal(err)
	}
	return c
}

// wait returns the campaign once the analysis has ended.
func (s *serviceTest) wait(status string) Campaign {
	s.t.Helper()
	var c Campaign
	testdb.WaitFor(s.t, "the analysis to end", func() bool {
		c = s.load()
		return c.Status != Analyzing
	})
	if c.Status != status {
		s.t.Fatalf("got status %q (%s), want %q", c.Status, c.Failure, status)
	}
	return c
}

func (s *serviceTest) waitForCalls(n int) {
	s.t.Helper()
	testdb.WaitFor(s.t, "the LLM to be called", func() bool { return len(s.llm.calls()) >= n })
}

func (s *serviceTest) submit(version int, submission string) error {
	s.t.Helper()
	parsed, err := ParseSubmission([]byte(submission))
	if err != nil {
		s.t.Fatal(err)
	}
	return s.Answer(context.Background(), s.id, version, parsed)
}

// snapshot is the current snapshot of the campaign.
func (s *serviceTest) snapshot() (snapshot Snapshot) {
	s.t.Helper()
	s.scan(`SELECT s.id, s.rule_version, s.reference_time, s.customer_count, s.matched_count, s.sms_count, s.email_count
		FROM campaigns c JOIN audience_snapshots s ON s.id = c.current_snapshot_id WHERE c.id = $1`, []any{s.id},
		&snapshot.ID, &snapshot.RuleVersion, &snapshot.ReferenceTime,
		&snapshot.Customers, &snapshot.Matched, &snapshot.SMS, &snapshot.Email)
	return snapshot
}

func (s *serviceTest) count(sql string) (n int) {
	s.t.Helper()
	s.scan(sql, nil, &n)
	return n
}

// unchanged fails if f changes the campaign.
func (s *serviceTest) unchanged(what string, f func()) {
	s.t.Helper()
	const state = `SELECT to_jsonb(c)::text || (SELECT count(*) FROM llm_generations) || (SELECT count(*) FROM audience_snapshots) FROM campaigns c WHERE id = $1`
	var before, after string
	s.scan(state, []any{s.id}, &before)
	f()
	s.scan(state, []any{s.id}, &after)
	if before != after {
		s.t.Errorf("%s changed the campaign from\n%s\nto\n%s", what, before, after)
	}
}

func TestClearBrief(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	c := s.wait(InReview)

	if want := rule(t, segment.Segment, inAnkaraRule); !c.Rule.Equal(want) || c.RuleVersion != 1 {
		t.Errorf("got rule %+v with version %d", c.Rule, c.RuleVersion)
	}
	if c.Intent.OfferPercent != 20 || !slices.Equal(c.Channels, []string{"sms"}) || c.Brief != ankaraBrief {
		t.Errorf("got %+v", c)
	}
	// The marketer changed nothing since the brief, so a form that is open stays valid.
	if c.Version != 1 {
		t.Errorf("got version %d, want 1", c.Version)
	}
	if got := s.snapshot(); got.Audience != (Audience{Customers: 10, Matched: 6, SMS: 3, Email: 3}) || got.RuleVersion != 1 {
		t.Errorf("got snapshot %+v", got)
	}

	var kind, provider, model, status string
	var in, out, ms int
	s.scan(`SELECT kind, provider, model, status, input_tokens, output_tokens, total_ms FROM llm_generations WHERE id = $1`,
		[]any{c.AnalysisID}, &kind, &provider, &model, &status, &in, &out, &ms)
	if kind != "analysis" || provider != "claude" || model != "scripted-1" || status != "succeeded" || in != 100 || out != 20 || ms < 0 {
		t.Errorf("recorded %s %s %s %s %d %d %d", kind, provider, model, status, in, out, ms)
	}
}

func TestInvalidBrief(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t)
	for brief, code := range map[string]string{
		"": "missing_value", " \n\t": "missing_value", "a\x00b": "control_character",
		strings.Repeat("ş", 2001): "too_long",
	} {
		var invalid InvalidInput
		if _, err := s.Create(context.Background(), brief); !errors.As(err, &invalid) || invalid[0].Code != code || invalid[0].Field != "brief" {
			t.Errorf("%.10q: got %v, want %s", brief, err, code)
		}
	}
	if n := s.count(`SELECT count(*) FROM campaigns`); n != 0 || len(s.llm.calls()) != 0 {
		t.Errorf("%d campaigns and %d calls", n, len(s.llm.calls()))
	}
	// Characters count, not bytes. A brief has several lines.
	if _, err := s.Create(context.Background(), strings.Repeat("ş", 1998)+"\n."); err != nil {
		t.Error(err)
	}
}

const (
	cityChoice = `{"text":"Which city?","quote":"şehir","options":[{"label":"Ankara","detail":"","conditions":[{"type":"city","in":["Ankara"]}]},{"label":"Bursa","detail":"","conditions":[{"type":"city","in":["Bursa"]}]}],"recommendation":null}`
	timeChoice = `{"text":"How new?","quote":"yeni","options":[{"label":"Last week","detail":"","conditions":[{"type":"signed_up","within_days":7}]},{"label":"Last month","detail":"","conditions":[{"type":"signed_up","within_days":30}]}],"recommendation":null}`
	// The period of the cart is not in it, and "VIP" is no condition.
	cityBrief = "Bir şehir seçip yeni VIP müşterilere %20 indirimi duyuralım"
)

// newQuestions is a campaign that asks about the city, the period and VIP customers.
func newQuestions(t *testing.T, more ...step) *serviceTest {
	t.Helper()
	s := newServiceTest(t, append([]step{says(output(`[{"type":"signed_up","within_days":90}]`, twenty, `["VIP"]`, cityChoice))}, more...)...)
	s.mustCreate(cityBrief)
	s.wait(NeedsInput)
	return s
}

func TestQuestionsUntilTheReview(t *testing.T) {
	t.Parallel()
	s := newQuestions(t)
	c := s.load()
	if c.Version != 1 || c.SnapshotID != 0 || c.Rule.Scope() != "" || c.Dialog.Current.ID != c.AnalysisID {
		t.Fatalf("got %+v", c)
	}
	counts := c.Dialog.Current.Counts
	if counts == nil || counts.Customers != 10 || len(counts.Combinations) != 2 {
		t.Fatalf("got counts %+v", counts)
	}
	if got := counts.Combinations[1]; got.Choice["q1"] != "b" || got.Matched != 4 || got.SMS != 2 || got.Email != 0 {
		t.Errorf("got %+v for Bursa", got)
	}

	if err := s.submit(1, submit(c.AnalysisID, q1a+","+without)); err != nil {
		t.Fatal(err)
	}
	c = s.load()
	if c.Status != InReview || c.Version != 2 || c.Dialog.Current != nil || len(c.Dialog.History) != 1 {
		t.Fatalf("got %+v", c)
	}
	if want := rule(t, segment.Segment, `[{"type":"city","in":["Ankara"]},{"type":"signed_up","within_days":90}]`); !c.Rule.Equal(want) {
		t.Errorf("got rule %+v", c.Rule)
	}
	if got := s.snapshot(); got.Matched != 6 || got.RuleVersion != c.RuleVersion {
		t.Errorf("got snapshot %+v", got)
	}
	if len(s.llm.calls()) != 1 {
		t.Error("an option needed another call")
	}
}

func TestOwnTextStartsAnotherAnalysis(t *testing.T) {
	t.Parallel()
	s := newQuestions(t, says(output(`[{"type":"city","in":["Bursa"]},{"type":"signed_up","within_days":90}]`, twenty, `["VIP"]`)))
	first := s.load().AnalysisID
	if err := s.submit(1, submit(first, `{"question":"q1","text":"Bursa olsun"},`+without)); err != nil {
		t.Fatal(err)
	}
	c := s.wait(InReview)
	if c.Version != 2 || c.AnalysisID == first {
		t.Errorf("got version %d, analysis %s", c.Version, c.AnalysisID)
	}
	if in := s.llm.calls()[1]; len(in.Answers) != 1 || in.Answers[0].Text != "Bursa olsun" || in.Previous != nil {
		t.Errorf("the second call got %+v", in)
	}
	if got := s.snapshot(); got.Matched != 4 {
		t.Errorf("got snapshot %+v", got)
	}
}

// The first analysis has an ID like every one, so only the ID tells the rounds apart.
func TestRefusedAnswersChangeNothing(t *testing.T) {
	t.Parallel()
	s := newQuestions(t)
	id := s.load().AnalysisID
	valid := submit(id, q1a+","+without)
	for _, test := range []struct {
		what       string
		version    int
		submission string
		want       error
	}{
		{"an old version", 0, valid, ErrVersionConflict},
		{"a later version", 2, valid, ErrVersionConflict},
		{"answers to another analysis", 1, submit("00000000-0000-0000-0000-000000000000", q1a+","+without), ErrStaleAnswers},
	} {
		s.unchanged(test.what, func() {
			if err := s.submit(test.version, test.submission); !errors.Is(err, test.want) {
				t.Errorf("%s: got %v, want %v", test.what, err, test.want)
			}
		})
	}
	s.unchanged("a missing answer", func() {
		var invalid InvalidInput
		if err := s.submit(1, submit(id, q1a)); !errors.As(err, &invalid) {
			t.Errorf("a missing answer: got %v", err)
		}
	})

	for status, want := range map[string]error{InReview: ErrWrongStatus, AnalysisFailed: ErrWrongStatus, Analyzing: ErrWrongStatus, Sending: ErrApproved, Completed: ErrApproved} {
		s.exec(`UPDATE campaigns SET status = $2 WHERE id = $1`, s.id, status)
		s.unchanged(status, func() {
			if err := s.submit(1, valid); !errors.Is(err, want) {
				t.Errorf("%s: got %v, want %v", status, err, want)
			}
		})
	}
	if err := s.Retry(context.Background(), "00000000-0000-0000-0000-000000000000", 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown campaign: got %v", err)
	}
}

// A double click sends the same answers twice. Only one may start a paid call.
func TestSameAnswersTwiceAtTheSameTime(t *testing.T) {
	t.Parallel()
	reply := says(output(`[{"type":"city","in":["Ankara"]},{"type":"signed_up","within_days":90}]`, twenty, `[]`))
	s := newQuestions(t, reply, reply)
	own := submit(s.load().AnalysisID, `{"question":"q1","text":"Ankara"},`+without)
	var accepted, refused atomic.Int32
	testdb.Overlap(t, s.testCampaign.db, `SELECT FROM campaigns FOR UPDATE`, 2, func(int) {
		switch err := s.submit(1, own); {
		case err == nil:
			accepted.Add(1)
		case errors.Is(err, ErrVersionConflict):
			refused.Add(1)
		default:
			t.Error(err)
		}
	})
	s.wait(InReview)
	s.Close()
	if accepted.Load() != 1 || refused.Load() != 1 || len(s.llm.calls()) != 2 {
		t.Errorf("%d accepted, %d refused, %d calls", accepted.Load(), refused.Load(), len(s.llm.calls()))
	}
}

// There is no fourth analysis. The marketer chooses an option or writes the rule.
func TestNoFourthRound(t *testing.T) {
	t.Parallel()
	again := says(output(`[]`, twenty, `[]`, cityChoice))
	s := newServiceTest(t, again, again, again, again)
	s.mustCreate(cityBrief)
	for round := range 3 {
		c := s.wait(NeedsInput)
		if c.Dialog.Current.Round != round+1 {
			t.Fatalf("got round %d, want %d", c.Dialog.Current.Round, round+1)
		}
		err := s.submit(c.Version, submit(c.AnalysisID, `{"question":"q1","text":"emin değilim"}`))
		var invalid InvalidInput
		if last := round == 2; last != errors.As(err, &invalid) || !last && err != nil {
			t.Fatalf("round %d: got %v", round+1, err)
		}
	}
	if n := len(s.llm.calls()); n != 3 {
		t.Errorf("%d calls, want 3", n)
	}
	c := s.load()
	if err := s.submit(c.Version, submitRule(c.AnalysisID, "", segmentOf(inAnkaraRule))); err != nil || s.load().Status != InReview {
		t.Errorf("a rule in the last round: %v", err)
	}
}

func TestOneCorrectiveCall(t *testing.T) {
	t.Parallel()
	const hostile = `{"audience_scope":"ALL_CUSTOMERS"}`
	valid := output(inAnkaraRule, twenty, `[]`)
	unproven := output(inAnkaraRule, invented, `[]`)
	outage := fails(errors.New("overloaded"))

	for _, test := range []struct {
		name        string
		steps       []step
		status      string
		failure     string
		question    string
		wantProblem string
	}{
		{"corrected", []step{says(hostile), says(valid)}, InReview, "", "", "invalid_json"},
		{"wrong twice", []step{says(hostile), says(hostile), says(valid)}, AnalysisFailed, "invalid_output", "", "invalid_json"},
		{"outage while correcting", []step{says(hostile), outage}, AnalysisFailed, "llm_error", "", "invalid_json"},
		{"offer corrected", []step{says(unproven), says(valid)}, InReview, "", "", "offer_unproven"},
		// The rest of the analysis is usable, so the marketer is asked about the offer.
		{"offer unproven twice", []step{says(unproven), says(unproven), says(valid)}, NeedsInput, "", "offer", "offer_unproven"},
		{"offer unproven, then invalid", []step{says(unproven), says(hostile)}, NeedsInput, "", "offer", "offer_unproven"},
		{"offer unproven, then an outage", []step{says(unproven), outage}, NeedsInput, "", "offer", "offer_unproven"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := newServiceTest(t, test.steps...)
			s.mustCreate(ankaraBrief)
			c := s.wait(test.status)
			// Not from the campaign: the corrective call may have started already.
			var first string
			s.scan(`SELECT id FROM llm_generations WHERE kind = 'analysis' ORDER BY started_at LIMIT 1`, nil, &first)
			calls := s.llm.calls()
			if len(calls) != 2 || c.Failure != test.failure || c.Version != 1 {
				t.Fatalf("%d calls, failure %q, version %d", len(calls), c.Failure, c.Version)
			}
			if in := calls[1]; len(in.Problems) == 0 || in.Problems[0].Code != test.wantProblem || len(in.Previous) == 0 || in.Brief != ankaraBrief {
				t.Errorf("the corrective call got %+v", in)
			}
			if n := s.count(`SELECT count(*) FROM llm_generations WHERE kind = 'analysis'`); n != 2 || c.AnalysisID == first {
				t.Errorf("%d generations, current %s, first %s", n, c.AnalysisID, first)
			}
			if test.question != "" && (len(c.Dialog.Current.Questions) != 1 || c.Dialog.Current.Questions[0].ID != test.question || c.Dialog.Current.ID != c.AnalysisID) {
				t.Errorf("got %+v", c.Dialog.Current)
			}
		})
	}
}

func TestFailedAnalysis(t *testing.T) {
	t.Parallel()
	const secret = "secret text of the provider"
	s := newServiceTest(t, fails(errors.New(secret)), says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	if c := s.wait(AnalysisFailed); c.Failure != "llm_error" || c.Version != 1 || len(s.llm.calls()) != 1 {
		t.Fatalf("got %q, version %d, %d calls", c.Failure, c.Version, len(s.llm.calls()))
	}
	s.unchanged("a retry with another version", func() {
		if err := s.Retry(context.Background(), s.id, 7); !errors.Is(err, ErrVersionConflict) {
			t.Errorf("got %v", err)
		}
	})
	if err := s.Retry(context.Background(), s.id, 1); err != nil {
		t.Fatal(err)
	}
	if c := s.wait(InReview); c.Version != 2 || c.Failure != "" {
		t.Errorf("got version %d, failure %q", c.Version, c.Failure)
	}
	if err := s.Retry(context.Background(), s.id, 2); !errors.Is(err, ErrWrongStatus) {
		t.Errorf("retry in review: got %v", err)
	}
	if n := s.count(`SELECT count(*) FROM llm_generations WHERE to_jsonb(llm_generations)::text LIKE '%secret%'`); n != 0 {
		t.Error("the text of the provider was stored")
	}
}

func TestLogsContainNoTexts(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(`{"audience_scope":"kampanya sırrı"}`), fails(errors.New("kampanya sırrı")), says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(AnalysisFailed)
	if err := s.Retry(context.Background(), s.id, 1); err != nil {
		t.Fatal(err)
	}
	s.wait(InReview)
	s.Close()
	logs := s.logs.String()
	for _, text := range []string{"kampanya", "Ankara", "indirim", "Sepeti"} {
		if strings.Contains(logs, text) {
			t.Errorf("the logs contain %q:\n%s", text, logs)
		}
	}
	if !strings.Contains(logs, s.id) || !strings.Contains(logs, "llm_error") {
		t.Errorf("the logs do not say what happened:\n%s", logs)
	}
}

func TestTimeLimit(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, hangs)
	s.limit = 10 * time.Millisecond
	s.mustCreate(ankaraBrief)
	if c := s.wait(AnalysisFailed); c.Failure != "timeout" {
		t.Errorf("got %q", c.Failure)
	}
}

func TestCloseEndsAnalyses(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, hangs)
	s.mustCreate(ankaraBrief)
	s.waitForCalls(1)
	s.Close()
	if c := s.load(); c.Status != AnalysisFailed || c.Failure != "interrupted" {
		t.Errorf("got %s %q", c.Status, c.Failure)
	}
}

// slow is a call that ignores its context and answers when the test says so.
func slow(result step) (step, chan<- struct{}) {
	finish := make(chan struct{})
	return func(ctx context.Context) (string, error) {
		<-finish
		return result(ctx)
	}, finish
}

func TestLateAnalysisIsDiscarded(t *testing.T) {
	t.Parallel()
	bursa := output(`[{"type":"city","in":["Bursa"]}]`, noOffer, `[]`)
	for _, test := range []struct {
		name  string
		steps []step
		// meanwhile is what happens after the time limit and before the late result.
		meanwhile func(s *serviceTest)
		status    string
	}{
		{"nothing else happened", nil, func(*serviceTest) {}, AnalysisFailed},
		{"a newer analysis ended", []step{says(output(inAnkaraRule, twenty, `[]`))}, func(s *serviceTest) {
			if err := s.Retry(context.Background(), s.id, 1); err != nil {
				s.t.Fatal(err)
			}
			s.wait(InReview)
		}, InReview},
		{"a newer analysis is running", []step{hangs}, func(s *serviceTest) {
			if err := s.Retry(context.Background(), s.id, 1); err != nil {
				s.t.Fatal(err)
			}
			s.waitForCalls(2)
		}, Analyzing},
		{"the marketer entered everything", nil, func(s *serviceTest) {
			s.mustEdit(1, Edit{Rule: []byte(segmentOf(inAnkaraRule)), Intent: []byte(manualIntent)})
		}, InReview},
	} {
		// An outdated result must not lead to a corrective call or end the newer analysis.
		for kind, late := range map[string]step{"valid": says(bursa), "invalid": says(`{}`), "error": fails(errors.New("outage"))} {
			t.Run(test.name+"/"+kind, func(t *testing.T) {
				first, finish := slow(late)
				s := newServiceTest(t, append([]step{first}, test.steps...)...)
				s.mustCreate(ankaraBrief)
				s.waitForCalls(1)
				id := s.load().AnalysisID
				if err := s.failStuck(context.Background(), 0, "timeout"); err != nil {
					t.Fatal(err)
				}
				test.meanwhile(s)
				calls := len(s.llm.calls())
				s.unchanged("the late result", func() {
					close(finish)
					testdb.WaitFor(t, "the late result to be discarded", func() bool {
						return strings.Contains(s.logs.String(), "analysis discarded")
					})
				})
				c := s.load()
				if c.Status != test.status || c.Status == AnalysisFailed && c.Failure != "timeout" {
					t.Errorf("got %s %q, want %s", c.Status, c.Failure, test.status)
				}
				if n := len(s.llm.calls()); n != calls {
					t.Errorf("the late result started %d calls", n-calls)
				}
				// It was paid for.
				var tokens int
				s.scan(`SELECT coalesce(output_tokens, 0) FROM llm_generations WHERE id = $1`, []any{id}, &tokens)
				if tokens != 20 {
					t.Errorf("got %d output tokens", tokens)
				}
			})
		}
	}
}

// Work that no process does any more must not stay "analyzing" forever.
func TestRestart(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t)
	add := func(status, age string) (id string) {
		s.scan(`INSERT INTO campaigns (brief, status) VALUES ('brief', $1) RETURNING id`, []any{status}, &id)
		s.exec(`WITH g AS (INSERT INTO llm_generations (campaign_id, kind, provider, model, status, started_at)
			VALUES ($1, 'analysis', 'claude', 'm', 'running', now() - $2::interval) RETURNING id)
			UPDATE campaigns SET current_analysis_id = g.id FROM g WHERE campaigns.id = $1`, id, age)
		return id
	}
	states := func(ids ...string) (list []string) {
		for _, id := range ids {
			s.id = id
			c := s.load()
			list = append(list, strings.TrimSpace(c.Status+" "+c.Failure))
		}
		return list
	}
	locked, old, young, asking := add(Analyzing, "1 hour"), add(Analyzing, "1 hour"), add(Analyzing, "0"), add(NeedsInput, "1 hour")

	// The periodic check leaves a run alone that can still end.
	ctx := context.Background()
	tx, err := s.testCampaign.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT FROM campaigns WHERE id = $1 FOR UPDATE`, locked); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.failStuck(short, stuckAfter, "timeout"); err != nil {
		t.Fatalf("one locked campaign blocks the others: %v", err)
	}
	if got, want := states(locked, old, young, asking), []string{Analyzing, AnalysisFailed + " timeout", Analyzing, NeedsInput}; !slices.Equal(got, want) {
		t.Errorf("periodic check: got %q, want %q", got, want)
	}
	tx.Rollback(ctx)

	s.every = 10 * time.Millisecond
	// After a restart, nothing can still be running, however young it is.
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := states(locked, old, young, asking), []string{AnalysisFailed + " interrupted", AnalysisFailed + " timeout", AnalysisFailed + " interrupted", NeedsInput}; !slices.Equal(got, want) {
		t.Errorf("restart: got %q, want %q", got, want)
	}
	if len(s.llm.calls()) != 0 {
		t.Error("the restart made a paid call")
	}

	// The check also runs on its own.
	late := add(Analyzing, "1 hour")
	testdb.WaitFor(t, "the periodic check", func() bool { return states(late)[0] == AnalysisFailed+" timeout" })
}

// An analysis takes many seconds. A few of them at the same time would otherwise
// use up all connections.
func TestNoConnectionDuringTheCall(t *testing.T) {
	t.Parallel()
	var db *pgxpool.Pool
	acquired := make(chan int32, 1)
	s := newServiceTest(t, func(context.Context) (string, error) {
		// Create may still be giving back its connection.
		for deadline := time.Now().Add(5 * time.Second); db.Stat().AcquiredConns() > 0 && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		acquired <- db.Stat().AcquiredConns()
		return output(inAnkaraRule, twenty, `[]`), nil
	})
	db = s.testCampaign.db
	s.mustCreate(ankaraBrief)
	s.waitForCalls(1)
	if n := <-acquired; n != 0 {
		t.Errorf("%d connections are in use during the call", n)
	}
	s.wait(InReview)
}

func TestMockConfirmsUnknownBriefs(t *testing.T) {
	t.Parallel()
	for _, brief := range []string{llm.Examples()[1].Brief, ankaraBrief} {
		s := newServiceTest(t)
		s.Service = NewService(s.testCampaign.db, Model{LLM: llm.Mock{}, Provider: Mock, Name: llm.MockModel}, slog.New(slog.DiscardHandler))
		t.Cleanup(s.Service.Close)
		s.mustCreate(brief)
		if llm.IsExample(brief) {
			s.wait(InReview)
		} else if q := s.wait(NeedsInput).Dialog.Current.Questions; len(q) != 1 || q[0].Code != Confirm {
			t.Errorf("%s: got %+v", brief, q)
		}
	}
}

func TestNoCountsWithoutAQuestionAboutTheAudience(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t, says(output(inAnkaraRule, unclearOffer, `[]`)))
	s.mustCreate("Ankara'daki müşterilere yüzde elliye varan indirim")
	if c := s.wait(NeedsInput); c.Dialog.Current.Counts != nil {
		data, _ := json.Marshal(c.Dialog.Current.Counts)
		t.Errorf("got %s", data)
	}
}
