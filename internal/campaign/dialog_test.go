package campaign

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const (
	testBrief = "İstanbul'da sepete ürün ekleyip almayan ve çok harcayan kadın müşterilere yüzde elliye varan indirimi duyuralım."

	istanbul      = `[{"type":"city","in":["İstanbul"]}]`
	cartQuestion  = `{"text":"Which customers did not buy?","quote":"ekleyip almayan","options":[{"label":"No purchase after adding to cart","detail":"","conditions":[{"type":"abandoned_cart","within_days":30}]},{"label":"No purchase at all","detail":"","conditions":[{"type":"added_to_cart","within_days":30},{"type":"not_purchased","within_days":30}]}],"recommendation":{"reason":"It is about the cart.","quote":"sepete ürün ekleyip almayan"}}`
	spentQuestion = `{"text":"What does spending a lot mean?","quote":"çok harcayan","options":[{"label":"At least 1,000 TL","detail":"","conditions":[{"type":"total_spent","min":1000}]},{"label":"At least 3,000 TL","detail":"","conditions":[{"type":"total_spent","min":3000}]}],"recommendation":null}`
	unclearOffer  = `{"type":"unclear","evidence":"yüzde elliye varan"}`
	noOffer       = `{"type":"none"}`
	women         = `["kadın müşterilere"]`
)

// output is an analysis as the LLM writes it.
func output(conditions, offer, unsupported string, questions ...string) string {
	return `{"conditions":` + conditions + `,"channels":["sms"],"intent":{"offer":` + offer +
		`,"tone":"friendly","language":"tr","message_goal":"Sepeti hatırlat"},"unsupported":` + unsupported +
		`,"questions":[` + strings.Join(questions, ",") + `]}`
}

// conversation is a dialog that is stored in Postgres and loaded after every step.
// This is not the same as writing and reading JSON in Go: jsonb changes the order
// of the fields and the spaces.
type conversation struct {
	*testing.T
	brief string
	Dialog
	db         *pgxpool.Pool
	campaignID string
}

func (c *conversation) reload() {
	c.Helper()
	data, err := json.Marshal(c.Dialog)
	if err != nil {
		c.Fatal(err)
	}
	ctx := context.Background()
	if c.db == nil {
		c.db = dialogDB(c.T)
		if err := c.db.QueryRow(ctx, `INSERT INTO campaigns (brief, status) VALUES ($1, 'needs_input') RETURNING id`, c.brief).Scan(&c.campaignID); err != nil {
			c.Fatal(err)
		}
	}
	if err := c.db.QueryRow(ctx, `UPDATE campaigns SET dialog = $2 WHERE id = $1 RETURNING dialog::text`, c.campaignID, string(data)).Scan(&data); err != nil {
		c.Fatal(err)
	}
	c.Dialog = Dialog{}
	if err := json.Unmarshal(data, &c.Dialog, json.RejectUnknownMembers(true)); err != nil {
		c.Fatal(err)
	}
}

// dialogDB returns one database for all conversations of a test.
func dialogDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dialogDBs.Lock()
	defer dialogDBs.Unlock()
	if dialogDBs.pools[t] == nil {
		dialogDBs.pools[t] = testdb.New(t)
	}
	return dialogDBs.pools[t]
}

var dialogDBs = struct {
	sync.Mutex
	pools map[*testing.T]*pgxpool.Pool
}{pools: map[*testing.T]*pgxpool.Pool{}}

func (c *conversation) receive(id, output string, confirm bool) *Resolution {
	c.Helper()
	a, err := llm.ParseAnalysis([]byte(output), c.AnalysisInput(c.brief))
	if err != nil {
		c.Fatal(err)
	}
	r, err := c.Receive(c.brief, id, a, confirm)
	if err != nil {
		c.Fatal(err)
	}
	c.reload()
	return r
}

func (c *conversation) try(submission string) (*Resolution, error) {
	c.Helper()
	s, err := ParseSubmission([]byte(submission))
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(c.Dialog)
	r, err := c.Answer(c.brief, s, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	if after, _ := json.Marshal(c.Dialog); err != nil && string(before) != string(after) {
		c.Errorf("%s: rejected with %v, but the dialog changed", submission, err)
	}
	c.reload()
	return r, err
}

func (c *conversation) answer(submission string) *Resolution {
	c.Helper()
	r, err := c.try(submission)
	if err != nil {
		c.Fatalf("%s: %v", submission, err)
	}
	return r
}

func (c *conversation) wantQuestions(want ...string) {
	c.Helper()
	var got []string
	if c.Current != nil {
		for _, q := range c.Current.Questions {
			got = append(got, q.ID)
		}
	}
	if !slices.Equal(got, want) {
		c.Fatalf("got questions %q, want %q", got, want)
	}
}

func (c *conversation) wantRule(r *Resolution, scope, conditions string) {
	c.Helper()
	if r == nil {
		c.Fatal("there is no resolution")
	}
	if want := rule(c.T, scope, conditions); !r.Rule.Equal(want) {
		got, _ := r.Rule.JSON()
		c.Errorf("got rule %s, want %s %s", got, scope, conditions)
	}
}

func submit(id, answers string) string {
	return `{"clarification_id":"` + id + `","answers":[` + answers + `]}`
}

// segmentOf is a rule as the editor sends it.
func segmentOf(conditions string) string {
	return `{"scope":"SEGMENT","conditions":` + conditions + `}`
}

const everyone = `{"scope":"ALL_CUSTOMERS","conditions":[]}`

func submitRule(id, answers, rule string) string {
	return `{"clarification_id":"` + id + `","answers":[` + answers + `],"rule":` + rule + `}`
}

const (
	q1a       = `{"question":"q1","option":"a"}`
	q1b       = `{"question":"q1","option":"b"}`
	q2a       = `{"question":"q2","option":"a"}`
	q2text    = `{"question":"q2","text":"En az 2.000 TL"}`
	offerNone = `{"question":"offer","option":"none"}`
	without   = `{"question":"unsupported","option":"continue"}`
)

func newConversation(t *testing.T) *conversation {
	c := &conversation{T: t, brief: testBrief}
	if r := c.receive("round-1", output(istanbul, unclearOffer, women, cartQuestion, spentQuestion), false); r != nil {
		t.Fatalf("resolved without an answer: %+v", r)
	}
	c.wantQuestions("q1", "q2", "offer", "unsupported")
	return c
}

func TestQuestions(t *testing.T) {
	c := newConversation(t)
	q1, q2, offer, unsupported := c.Current.Questions[0], c.Current.Questions[1], c.Current.Questions[2], c.Current.Questions[3]

	if q1.Recommended == nil || q1.Recommended.Option != "a" || q1.Recommended.Reason != "It is about the cart." {
		t.Errorf("q1: got recommendation %+v", q1.Recommended)
	}
	// Without a recommendation, nothing is preselected.
	for _, q := range []Question{q2, offer, unsupported} {
		if q.Recommended != nil {
			t.Errorf("%s: got recommendation %+v", q.ID, q.Recommended)
		}
	}
	if offer.Code != OfferUnclear || offer.Quote != "yüzde elliye varan" || len(offer.Options) != 2 ||
		offer.Options[0].ID != "flat_50" || offer.Options[0].Percent != 50 || offer.Options[1].ID != "none" {
		t.Errorf("offer: got %+v", offer)
	}
	if !slices.Equal(unsupported.Criteria, []string{"kadın müşterilere"}) {
		t.Errorf("unsupported: got %+v", unsupported)
	}
	// The brief has no period, so the marketer must see where 30 days come from.
	if got := fmt.Sprint(q1.Options[0].Assumptions); got != "[{abandoned_cart within_days 30}]" {
		t.Errorf("q1: got assumptions %s", got)
	}
	if c.Current.ID != "round-1" || c.Current.Round != 1 {
		t.Errorf("got ID %q and round %d", c.Current.ID, c.Current.Round)
	}
}

func TestAnswersGiveARule(t *testing.T) {
	c := newConversation(t)
	r := c.answer(submit("round-1", q1b+","+q2a+","+offerNone+","+without))
	c.wantRule(r, segment.Segment, `[{"type":"city","in":["İstanbul"]},{"type":"added_to_cart","within_days":30},{"type":"not_purchased","within_days":30},{"type":"total_spent","min":1000}]`)
	if r.Intent.OfferPercent != 0 || r.Evidence != nil || r.Intent.MessageGoal != "Sepeti hatırlat" || !slices.Equal(r.Channels, []string{"sms"}) {
		t.Errorf("got %+v", r)
	}
	// 1,000 TL was on the label the marketer chose. 30 days were not.
	if got := fmt.Sprint(r.Assumptions); got != "[{added_to_cart within_days 30} {not_purchased within_days 30}]" {
		t.Errorf("got assumptions %s", got)
	}
	if c.Current != nil || len(c.History) != 1 {
		t.Errorf("after the answer: current %+v, %d rounds", c.Current, len(c.History))
	}
}

func TestOfferAnswers(t *testing.T) {
	for answer, want := range map[string]int{
		offerNone: 0,
		`{"question":"offer","option":"flat_50"}`: 50,
	} {
		c := newConversation(t)
		r := c.answer(submit("round-1", q1a+","+q2a+","+answer+","+without))
		// "yüzde elliye varan" does not prove a flat 50, so it is not shown as evidence.
		if r == nil || r.Intent.OfferPercent != want || r.Evidence != nil {
			t.Errorf("%s: got %+v", answer, r)
		}
	}

	// A clear offer needs no question and keeps its evidence.
	c := &conversation{T: t, brief: "İstanbul'a %30 indirim"}
	r := c.receive("x", output(istanbul, `{"type":"percent","value":30,"evidence":"%30 indirim"}`, `[]`), false)
	if r == nil || r.Intent.OfferPercent != 30 || r.Evidence == nil || *r.Evidence != (Evidence{Quote: "%30 indirim", Source: "brief"}) {
		t.Errorf("clear offer: got %+v", r)
	}

	// The number of the LLM is not proven, so it must not be offered.
	c = &conversation{T: t, brief: "İstanbul'a indirim"}
	c.receive("x", output(istanbul, `{"type":"percent","value":70,"evidence":"%70"}`, `[]`), false)
	c.wantQuestions("offer")
	if q := c.Current.Questions[0]; q.Quote != "" || len(q.Options) != 1 || q.Options[0].ID != "none" {
		t.Errorf("unproven offer: got %+v", q)
	}
}

func TestInvalidAnswers(t *testing.T) {
	rest := "," + q2a + "," + offerNone + "," + without
	for name, tt := range map[string]struct{ data, want string }{
		"not JSON":              {`x`, "invalid_json in answers"},
		"unknown field":         {`{"clarification_id":"round-1","answers":[],"scope":"ALL_CUSTOMERS"}`, "invalid_json in answers"},
		"nothing":               {submit("round-1", ``), "missing_value in q1, missing_value in q2, missing_value in offer, missing_value in unsupported"},
		"one is missing":        {submit("round-1", q1a+","+q2a+","+without), "missing_value in offer"},
		"unknown question":      {submit("round-1", q1a+rest+`,{"question":"q9","option":"a"}`), "unknown_value in question"},
		"unknown option":        {submit("round-1", `{"question":"q1","option":"z"}`+rest), "unknown_value in q1"},
		"option of the backend": {submit("round-1", `{"question":"q1","option":"all"}`+rest), "unknown_value in q1"},
		"twice":                 {submit("round-1", q1a+","+q1b+rest), "duplicate_answer in q1"},
		"empty answer":          {submit("round-1", `{"question":"q1"}`+rest), "missing_value in q1"},
		"option and text":       {submit("round-1", `{"question":"q1","option":"a","text":"x"}`+rest), "not_allowed in q1"},
		"own percentage":        {submit("round-1", q1a+","+q2a+`,{"question":"offer","percent":20},`+without), "invalid_json in answers"},
		"blank text":            {submit("round-1", `{"question":"q1","text":" "}`+rest), "missing_value in q1"},
		"text too long":         {submit("round-1", `{"question":"q1","text":"`+strings.Repeat("ş", 501)+`"}`+rest), "too_long in q1"},
		"control character":     {submit("round-1", `{"question":"q1","text":"a\u0000"}`+rest), "control_character in q1"},
	} {
		c := newConversation(t)
		r, err := c.try(tt.data)
		var invalid InvalidAnswers
		if !errors.As(err, &invalid) || err.Error() != "invalid answers: "+tt.want || r != nil {
			t.Errorf("%s:\ngot  %v, %+v\nwant invalid answers: %s", name, err, r, tt.want)
		}
	}
}

// The marketer can write the complete rule. It replaces the questions about the
// audience, and nothing else.
func TestManualRule(t *testing.T) {
	const ankara = `[{"type":"city","in":["Ankara"]}]`
	c := newConversation(t)
	r := c.answer(submitRule("round-1", offerNone+","+without, segmentOf(ankara)))
	c.wantRule(r, segment.Segment, ankara)
	if len(r.Assumptions) != 0 {
		t.Errorf("a rule of the marketer has assumptions: %+v", r.Assumptions)
	}

	// Every customer is possible, but only if the marketer says so.
	c = newConversation(t)
	c.wantRule(c.answer(submitRule("round-1", offerNone+","+without, everyone)), segment.AllCustomers, `[]`)

	rest := offerNone + "," + without
	for name, tt := range map[string]struct{ answers, rule, want string }{
		"offer is still open":       {without, segmentOf(ankara), "missing_value in offer"},
		"criteria are still open":   {offerNone, segmentOf(ankara), "missing_value in unsupported"},
		"everyone, offer is open":   {without, everyone, "missing_value in offer"},
		"with an answer to q1":      {q1a + "," + rest, segmentOf(ankara), "not_allowed in q1"},
		"empty rule":                {rest, segmentOf(`[]`), "empty_rule in conditions"},
		"empty rule, nothing else":  {``, segmentOf(`[]`), "missing_value in offer, missing_value in unsupported, empty_rule in conditions"},
		"no scope":                  {rest, `{"conditions":[]}`, "invalid_scope in audience_scope"},
		"no scope, with conditions": {rest, `{"conditions":` + ankara + `}`, "invalid_scope in audience_scope"},
		"everyone with conditions":  {rest, `{"scope":"ALL_CUSTOMERS","conditions":` + ankara + `}`, "not_allowed in conditions"},
		"only conditions":           {rest, ankara, "invalid_json in rule"},
		"null":                      {rest, `null`, "invalid_scope in audience_scope"},
		"nothing in it":             {rest, `{}`, "invalid_scope in audience_scope"},
		"invalid condition":         {rest, segmentOf(`[{"type":"city","in":["Paris"]}]`), "unknown_city in conditions[0].in[0]"},
	} {
		c := newConversation(t)
		if r, err := c.try(submitRule("round-1", tt.answers, tt.rule)); err == nil || err.Error() != "invalid answers: "+tt.want {
			t.Errorf("%s:\ngot  %v, %+v\nwant invalid answers: %s", name, err, r, tt.want)
		}
	}
}

// The marketer saw the conditions and replaced them with everyone. Unlike the
// answer to "there are no conditions", this must survive another analysis.
func TestManualRuleForEveryoneStays(t *testing.T) {
	c := newConversation(t)
	c.answer(submitRule("round-1", `{"question":"offer","text":"%20 olsun"},`+without, everyone))
	r := c.receive("round-2", output(istanbul, `{"type":"percent","value":20,"evidence":"%20"}`, women), false)
	c.wantRule(r, segment.AllCustomers, `[]`)
}

func TestOnlyTheMarketerSelectsAllCustomers(t *testing.T) {
	start := func() *conversation {
		c := &conversation{T: t, brief: "Kadın müşterilere duyuralım"}
		if r := c.receive("x", output(`[]`, noOffer, `["Kadın müşterilere"]`), true); r != nil {
			t.Fatalf("resolved without an answer: %+v", r)
		}
		c.wantQuestions("audience", "unsupported")
		if q := c.Current.Questions[0]; q.Code != NoConditions || q.Recommended != nil || !slices.Equal(q.Criteria, []string{"Kadın müşterilere"}) {
			t.Fatalf("got %+v", q)
		}
		return c
	}
	const all = `{"question":"audience","option":"all"}`
	c := start()
	c.wantRule(c.answer(submit("x", all+","+without)), segment.AllCustomers, `[]`)

	for name, submission := range map[string]string{
		"without the unsupported criteria": submit("x", all),
		"no answer":                        submit("x", without),
		"empty rule":                       submitRule("x", without, segmentOf(`[]`)),
		"both":                             submitRule("x", all+","+without, everyone),
	} {
		c := start()
		if r, err := c.try(submission); err == nil || r != nil {
			t.Errorf("%s: got %+v, error %v", name, r, err)
		}
	}
}

func TestAnswersOfAnEarlierRoundAreRejected(t *testing.T) {
	c := newConversation(t)
	old := submit("round-1", q1a+","+q2a+","+offerNone+","+without)
	if r := c.answer(submit("round-1", q1a+","+q2text+","+offerNone+","+without)); r != nil {
		t.Fatalf("an own text needs another analysis, got %+v", r)
	}
	stale := func(when, submission string) {
		t.Helper()
		if r, err := c.try(submission); !errors.Is(err, ErrStaleAnswers) || r != nil {
			t.Errorf("%s: got %+v, error %v", when, r, err)
		}
	}
	stale("while the next analysis runs", old)

	// The next round has a question with the same ID and the same options.
	c.receive("round-2", output(istanbul, unclearOffer, women, cartQuestion), false)
	c.wantQuestions("q1")
	if c.Current.Round != 2 {
		t.Errorf("got round %d, want 2", c.Current.Round)
	}
	stale("in the next round", submit("round-1", q1b))
	stale("without an ID", submit("", q1b))

	// A repeated analysis has the same round number, but asks something else.
	c.receive("round-2-again", output(istanbul, unclearOffer, women, spentQuestion), false)
	if c.Current.Round != 2 {
		t.Errorf("got round %d after repeating the analysis, want 2", c.Current.Round)
	}
	stale("after a repeated analysis", submit("round-2", q1b))

	if r := c.answer(submit("round-2-again", q1b)); r == nil {
		t.Error("the current answers were not accepted")
	}
	stale("after the end", submit("round-2-again", q1b))
}

func TestDecisionsSurviveAnotherAnalysis(t *testing.T) {
	// The offer and the unsupported criteria were settled together with an own text.
	c := newConversation(t)
	c.answer(submit("round-1", q1a+","+q2text+`,{"question":"offer","option":"flat_50"},`+without))
	r := c.receive("round-2", output(`[{"type":"city","in":["İstanbul"]},{"type":"total_spent","min":2000}]`, unclearOffer, women), false)
	// The cart was selected in the first round, so it stays although it is missing.
	c.wantRule(r, segment.Segment, `[{"type":"abandoned_cart","within_days":30},{"type":"city","in":["İstanbul"]},{"type":"total_spent","min":2000}]`)
	if r.Intent.OfferPercent != 50 || fmt.Sprint(r.Assumptions) != "[{abandoned_cart within_days 30}]" {
		t.Errorf("got %+v", r)
	}

	// So was the rule.
	c = newConversation(t)
	c.answer(submitRule("round-1", `{"question":"offer","text":"yüzde on olsun"},`+without, segmentOf(`[{"type":"city","in":["Ankara"]}]`)))
	c.receive("round-2", output(istanbul, unclearOffer, women, cartQuestion), true)
	c.wantQuestions("offer")
	c.wantRule(c.answer(submit("round-2", offerNone)), segment.Segment, `[{"type":"city","in":["Ankara"]}]`)

	// New criteria are asked about.
	c = newConversation(t)
	c.answer(submit("round-1", q1a+","+q2text+","+offerNone+","+without))
	c.receive("round-2", output(istanbul, noOffer, `["kadın müşterilere","25 yaş üstü"]`), false)
	c.wantQuestions("unsupported")
	if got := c.Current.Questions[0].Criteria; !slices.Equal(got, []string{"25 yaş üstü"}) {
		t.Errorf("got criteria %q", got)
	}
}

// "All customers" was the answer to "there are no conditions". If a later analysis
// finds some, neither may win silently.
func TestAllCustomersAgainstNewConditions(t *testing.T) {
	const ankara = `[{"type":"city","in":["Ankara"]}]`
	offer := `{"type":"percent","value":20,"evidence":"%20"}`
	start := func() *conversation {
		c := &conversation{T: t, brief: "Yüzde elliye varan indirim"}
		c.receive("round-1", output(`[]`, unclearOffer, `[]`), false)
		c.answer(submit("round-1", `{"question":"audience","option":"all"},{"question":"offer","text":"%20, sadece Ankara"}`))
		return c
	}
	for option, want := range map[string][2]string{"all": {segment.AllCustomers, `[]`}, "new": {segment.Segment, ankara}} {
		c := start()
		c.receive("round-2", output(ankara, offer, `[]`), false)
		c.wantQuestions("changed")
		c.wantRule(c.answer(submit("round-2", `{"question":"changed","option":"`+option+`"}`)), want[0], want[1])
	}

	// Questions about the audience ask for a new decision anyway.
	c := start()
	c.receive("round-2", output(ankara, offer, `[]`, spentQuestion), false)
	c.wantQuestions("q1")
	c.wantRule(c.answer(submit("round-2", q1a)), segment.Segment, `[{"type":"city","in":["Ankara"]},{"type":"total_spent","min":1000}]`)

	c = &conversation{T: t, brief: "Yüzde elliye varan indirim"}
	c.receive("round-1", output(`[]`, unclearOffer, `[]`), false)
	c.answer(submit("round-1", `{"question":"audience","option":"all"},{"question":"offer","text":"%20 olsun"}`))
	r := c.receive("round-2", output(`[]`, offer, `[]`), false)
	c.wantRule(r, segment.AllCustomers, `[]`)
	if r.Evidence == nil || r.Evidence.Source != "answer" {
		t.Errorf("got evidence %+v", r.Evidence)
	}
}

func TestLastRoundTakesNoOwnText(t *testing.T) {
	c := newConversation(t)
	c.answer(submit("round-1", q1a+","+q2text+","+offerNone+","+without))
	text := `{"question":"q1","text":"Son bir ayda"}`
	c.receive("round-2", output(istanbul, noOffer, `[]`, cartQuestion), false)
	c.answer(submit("round-2", text))
	c.receive("round-3", output(istanbul, noOffer, `[]`, cartQuestion), false)
	if _, err := c.try(submit("round-3", text)); err == nil || err.Error() != "invalid answers: last_round in q1" {
		t.Errorf("fourth analysis: got error %v", err)
	}
	if r := c.answer(submitRule("round-3", ``, segmentOf(istanbul))); r == nil {
		t.Error("the marketer must still be able to write the rule")
	}
}

// Later rounds, rules and offers must not change what was asked and answered.
func TestHistoryIsKept(t *testing.T) {
	c := newConversation(t)
	asked := *c.Current
	c.answer(submit("round-1", q1a+","+q2text+","+offerNone+","+without))
	first := c.History[0]
	if !reflect.DeepEqual(first.Clarification, asked) || first.Submission.Answers[1].Text != "En az 2.000 TL" || first.AnsweredAt.IsZero() {
		t.Errorf("got first round %+v", first)
	}
	c.receive("round-2", output(istanbul, noOffer, `[]`, cartQuestion), false)
	c.answer(submitRule("round-2", ``, segmentOf(`[{"type":"city","in":["Ankara"]}]`)))
	if len(c.History) != 2 || !reflect.DeepEqual(c.History[0], first) {
		t.Errorf("the first round changed: %+v", c.History)
	}
}

func TestNextAnalysisInput(t *testing.T) {
	c := newConversation(t)
	c.answer(submit("round-1", q1a+","+q2text+`,{"question":"offer","text":"herkese %20"},`+without))
	in := c.AnalysisInput(c.brief)
	want := []llm.Answer{
		{Question: "Which customers did not buy?", Text: "No purchase after adding to cart"},
		{Question: "What does spending a lot mean?", Text: "En az 2.000 TL", Typed: true},
		{Question: "What is the offer?", Text: "herkese %20", Typed: true},
	}
	if in.Brief != testBrief || !slices.Equal(in.Answers, want) {
		t.Errorf("got %+v, want answers %+v", in, want)
	}
}

func TestMockAsksForConfirmation(t *testing.T) {
	understood := output(istanbul, noOffer, `[]`)
	c := &conversation{T: t, brief: "İstanbul'daki 25 yaş üstü kadınlara"}
	c.receive("x", understood, true)
	c.wantQuestions("confirm")
	if q := c.Current.Questions[0]; q.Code != Confirm || q.Recommended != nil {
		t.Errorf("got %+v", q)
	}
	c.wantRule(c.answer(submit("x", `{"question":"confirm","option":"yes"}`)), segment.Segment, istanbul)

	// Also next to a question, because that one does not cover what was missed.
	c = &conversation{T: t, brief: testBrief}
	c.receive("x", output(istanbul, noOffer, `[]`, cartQuestion), true)
	c.wantQuestions("q1", "confirm")

	c = &conversation{T: t, brief: "İstanbul"}
	if r := c.receive("x", understood, false); r == nil {
		t.Error("an example must continue directly")
	}
}

func TestCombinations(t *testing.T) {
	c := newConversation(t)
	combinations, err := c.Current.Combinations()
	if err != nil || len(combinations) != 4 {
		t.Fatalf("got %d combinations, error %v", len(combinations), err)
	}
	// Each one must be the rule that the same answers lead to.
	for _, combination := range combinations {
		answers := offerNone + "," + without
		for _, q := range []string{"q1", "q2"} {
			answers += `,{"question":"` + q + `","option":"` + combination.Choice[q] + `"}`
		}
		if r := newConversation(t).answer(submit("round-1", answers)); r == nil || !r.Rule.Equal(combination.Rule) {
			t.Errorf("%v: got %+v, want %+v", combination.Choice, r, combination.Rule)
		}
	}

	everyone := &conversation{T: t, brief: "Duyuralım"}
	everyone.receive("x", output(`[]`, noOffer, `[]`), false)
	combinations, err = everyone.Current.Combinations()
	if err != nil || len(combinations) != 1 || combinations[0].Choice["audience"] != "all" || !combinations[0].Rule.Equal(rule(t, segment.AllCustomers, `[]`)) {
		t.Errorf("no conditions: got %+v, error %v", combinations, err)
	}

	confirm := &conversation{T: t, brief: "İstanbul"}
	confirm.receive("x", output(istanbul, noOffer, `[]`), true)
	combinations, err = confirm.Current.Combinations()
	if err != nil || len(combinations) != 1 || !combinations[0].Rule.Equal(rule(t, segment.Segment, istanbul)) {
		t.Errorf("confirmation: got %+v, error %v", combinations, err)
	}
}

// The case brief from the first analysis to the rule, with the mock.
func TestCartExample(t *testing.T) {
	examples := llm.Examples()
	brief := examples[len(examples)-1].Brief
	start := func() *conversation {
		reply, err := llm.Mock{}.Analyze(t.Context(), llm.AnalysisInput{Brief: brief})
		if err != nil {
			t.Fatal(err)
		}
		c := &conversation{T: t, brief: brief}
		c.receive("x", string(reply.JSON), !llm.IsExample(brief))
		c.wantQuestions("q1")
		return c
	}
	c := start()
	q := c.Current.Questions[0]
	if q.Recommended == nil || q.Recommended.Option != "a" {
		t.Errorf("got recommendation %+v", q.Recommended)
	}
	// The brief contains the 30 days, so nothing is assumed.
	if len(q.Options[0].Assumptions)+len(q.Options[1].Assumptions)+len(c.Current.Assumptions) != 0 {
		t.Errorf("got assumptions %+v", q.Options)
	}
	r := c.answer(submit("x", q1a))
	c.wantRule(r, segment.Segment, conditions(inIstanbul, cart30))
	if r.Intent.OfferPercent != 30 {
		t.Errorf("got %+v", r.Intent)
	}
	c = start()
	c.wantRule(c.answer(submit("x", q1b)), segment.Segment,
		conditions(inIstanbul, `{"type":"added_to_cart","within_days":30}`, `{"type":"not_purchased","within_days":30}`))
}

// The marketer confirms the certain conditions as well. A value they never wrote
// must be visible before that, and not only for options and at the end.
func TestAssumptionsOfTheCertainConditions(t *testing.T) {
	for brief, want := range map[string]string{
		"Sepetinde ürün bırakan müşterilere hatırlatalım":              "[{abandoned_cart within_days 30}]",
		"Son 30 günde sepetinde ürün bırakan müşterilere hatırlatalım": "[]",
	} {
		in := llm.AnalysisInput{Brief: brief}
		reply, err := llm.Mock{}.Analyze(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		c := &conversation{T: t, brief: brief}
		c.receive("x", string(reply.JSON), true)
		c.wantQuestions("confirm")
		if got := fmt.Sprint(c.Current.Assumptions); got != want {
			t.Errorf("%s: got %s, want %s", brief, got, want)
		}
	}
}

// A condition that is kept or in conflict has the same right to be explained. The
// marketer typed 90 days in the second round, but never 30.
func TestAssumptionsInALaterRound(t *testing.T) {
	c := newConversation(t)
	c.answer(submit("round-1", q1a+`,{"question":"q2","text":"Son 90 günde en az 2.000 TL"},`+offerNone+","+without))
	c.receive("round-2", output(`[{"type":"city","in":["İstanbul"]},{"type":"abandoned_cart","within_days":90}]`, noOffer, women, spentQuestion), false)
	c.wantQuestions("changed", "q1")
	q := c.Current.Questions[0]
	if got := fmt.Sprint(q.option("earlier").Assumptions, q.option("new").Assumptions, c.Current.Assumptions); got != "[{abandoned_cart within_days 30}] [] []" {
		t.Errorf("got %s", got)
	}
	c.receive("round-2-again", output(istanbul, noOffer, women, spentQuestion), false)
	if got := fmt.Sprint(c.Current.Assumptions); got != "[{abandoned_cart within_days 30}]" {
		t.Errorf("kept selection: got %s", got)
	}
}
