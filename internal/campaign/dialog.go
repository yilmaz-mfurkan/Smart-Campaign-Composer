package campaign

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Dialog is everything that was asked and answered about a brief. It is stored
// apart from the rule and the intent, so editing those never changes it.
type Dialog struct {
	Current   *Clarification `json:"current,omitzero"` // waits for an answer
	History   []Round        `json:"history,omitzero"` // only ever grows
	Decisions Decisions      `json:"decisions,omitzero"`
	Result    *Result        `json:"result,omitzero"`
}

// Result is what the review needs to know about where the values came from. Later edits do not touch it, so the review
// can still say which values nobody wrote, also after an undo.
type Result struct {
	OfferPercent int                  `json:"offer_percent"`
	Evidence     *Evidence            `json:"evidence"` // null: the offer was a decision, or there is none
	Assumptions  []segment.Assumption `json:"assumptions"`
}

// Round is one set of questions with its answers, exactly as they were.
type Round struct {
	Clarification Clarification `json:"clarification"`
	Submission    Submission    `json:"submission"`
	AnsweredAt    time.Time     `json:"answered_at"`
}

// Decisions are answers of the marketer that a later analysis cannot change.
type Decisions struct {
	Rule jsontext.Value `json:"rule,omitzero"` // from the editor, as Rule.JSON writes it
	// EveryCustomer is an explicit answer. If a later analysis finds conditions, the
	// marketer decides again.
	EveryCustomer bool      `json:"every_customer,omitzero"`
	Settled       []Settled `json:"settled,omitzero"`
	// Removed are the types of conditions the marketer decided against: the option
	// that was not chosen, or a condition dropped in a conflict. They only come back
	// with another decision.
	Removed      []string `json:"removed,omitzero"`
	OfferPercent *int     `json:"offer_percent,omitzero"` // 0: no offer
	Unsupported  []string `json:"unsupported,omitzero"`   // continue without these
}

// Clarification is what was understood of a brief and what is still open.
type Clarification struct {
	// ID is the ID of the analysis. A round number would not be enough, because an
	// analysis that is repeated has the same one.
	ID    string `json:"id"`
	Round int    `json:"round"`
	// OwnTextAllowed is false in the last round. An own text needs another analysis.
	OwnTextAllowed bool           `json:"own_text_allowed"`
	Conditions     jsontext.Value `json:"conditions"`
	// Assumptions are the values in Conditions that the marketer never wrote. Those
	// of an option are with the option.
	Assumptions []segment.Assumption `json:"assumptions"`
	Channels    []string             `json:"channels"`
	Intent      jsontext.Value       `json:"intent"`
	Offer       llm.Offer            `json:"offer"`
	Questions   []Question           `json:"questions"`
	Counts      *Counts              `json:"counts"` // null without a question about the audience
}

// Question is a question to the marketer. Those of the LLM have a text, and those
// of the backend a code. All IDs come from the backend.
type Question struct {
	ID          string       `json:"id"`
	Kind        string       `json:"kind"`
	Code        string       `json:"code,omitzero"`
	Text        string       `json:"text,omitzero"`
	Quote       string       `json:"quote,omitzero"`
	Criteria    []string     `json:"criteria,omitzero"`
	Options     []Option     `json:"options"`
	Recommended *Recommended `json:"recommended"` // null: nothing is preselected
}

// Option is one possible answer.
type Option struct {
	ID          string               `json:"id"`
	Code        string               `json:"code,omitzero"`
	Label       string               `json:"label,omitzero"`
	Detail      string               `json:"detail,omitzero"`
	Percent     int                  `json:"percent,omitzero"`
	Conditions  jsontext.Value       `json:"conditions,omitzero"`
	Assumptions []segment.Assumption `json:"assumptions,omitzero"`
}

// Recommended is the option that is preselected, and why.
type Recommended struct {
	Option string `json:"option"`
	Reason string `json:"reason"`
	Quote  string `json:"quote"`
}

// Kinds of a question.
const (
	AboutAudience    = "audience"
	AboutOffer       = "offer"
	AboutUnsupported = "unsupported"
)

// Codes of the questions and options of the backend.
const (
	NoConditions = "no_conditions"
	// ConditionsChanged asks whether the earlier or the new conditions count.
	ConditionsChanged = "conditions_changed"
	KeepEarlier       = "keep_earlier"
	UseNew            = "use_new"
	Confirm           = "confirm_understanding"
	OfferUnclear      = "offer_unclear"
	NotSupported      = "criteria_not_supported"
	EveryCustomer     = "all_customers"
	Confirmed         = "confirmed"
	FlatDiscount      = "flat_discount"
	NoOffer           = "no_offer_in_text"
	ContinueWith      = "continue_without"
)

// Submission is what the marketer sends for one clarification.
type Submission struct {
	ClarificationID string   `json:"clarification_id"`
	Answers         []Answer `json:"answers"`
	// Rule is a complete rule from the editor, with its scope. It replaces the
	// answers to the questions about the audience, and only those.
	Rule jsontext.Value `json:"rule,omitzero"`
}

// Answer is an option or an own text.
type Answer struct {
	Question string `json:"question"`
	Option   string `json:"option,omitzero"`
	Text     string `json:"text,omitzero"`
}

// Resolution is the result of a dialog without open questions.
type Resolution struct {
	Rule        segment.Rule
	Assumptions []segment.Assumption
	Intent      content.Intent
	Channels    []string
	Evidence    *Evidence // nil if a person decided about the offer
}

// Evidence is where the marketer wrote the offer.
type Evidence struct {
	Quote  string `json:"quote"`
	Source string `json:"source"`
}

// ErrStaleAnswers means that the answers are not for the current questions.
var ErrStaleAnswers = errors.New("the answers are for other questions")

// InvalidInput lists everything that is wrong with what a marketer sent.
type InvalidInput []content.Problem

// Error contains no values, because it may be logged.
func (e InvalidInput) Error() string {
	var problems []string
	for _, p := range e {
		problems = append(problems, p.Code+" in "+p.Field)
	}
	return "invalid input: " + strings.Join(problems, ", ")
}

// maxRounds is how often a brief is analyzed. In the last round, the marketer can
// choose an option or write the rule, but an own text would need a fourth one.
const (
	maxRounds  = 3
	maxOwnText = 500
)

// ParseSubmission reads the answers of the marketer.
func ParseSubmission(data []byte) (s Submission, err error) {
	if err := json.Unmarshal(data, &s, json.RejectUnknownMembers(true)); err != nil {
		return Submission{}, InvalidInput{{Code: "invalid_json", Field: "answers"}}
	}
	return s, nil
}

// Receive takes the result of an analysis. It returns the resolution, or nil if
// there are questions, which are then in Current.
//
// confirm asks whether everything was understood. The mock needs this for every
// brief that is not an example.
func (d *Dialog) Receive(brief, analysisID string, a llm.Analysis, confirm bool) (*Resolution, error) {
	intent, err := a.Intent.JSON()
	if err != nil {
		return nil, fmt.Errorf("receive analysis: %w", err)
	}
	var changed *Question
	if d.Decisions.Rule == nil {
		if a, changed, err = d.Decisions.protect(a); err != nil {
			return nil, fmt.Errorf("receive analysis: %w", err)
		}
	}
	c := Clarification{
		ID: analysisID, Round: len(d.History) + 1, OwnTextAllowed: len(d.History)+1 < maxRounds,
		Conditions: a.Conditions, Channels: a.Channels, Intent: intent, Offer: a.Offer,
	}
	everyone := d.Decisions.EveryCustomer && changed == nil && len(a.Questions) == 0
	if d.Decisions.Rule == nil && !everyone {
		texts := append([]string{brief}, d.words()...)
		c.Assumptions = assumptions(a.Conditions, texts)
		c.Questions = audienceQuestions(a, changed, confirm, texts)
	}
	if d.Decisions.OfferPercent == nil && (a.Offer.Status == llm.OfferUnclear || a.Offer.Status == llm.OfferUnproven) {
		c.Questions = append(c.Questions, offerQuestion(a.Offer))
	}
	if open := d.undecided(a.Unsupported); len(open) > 0 {
		c.Questions = append(c.Questions, Question{
			ID: "unsupported", Kind: AboutUnsupported, Code: NotSupported, Criteria: open,
			Options: []Option{{ID: "continue", Code: ContinueWith}},
		})
	}
	if len(c.Questions) > 0 {
		d.Current = &c
		return nil, nil
	}
	d.Current = nil
	return d.resolve(brief, c, nil)
}

// assumptions returns the values in validated conditions that are not in the texts.
// An empty list is no valid rule, and it has no assumptions either.
func assumptions(conditions jsontext.Value, texts []string) []segment.Assumption {
	rule, err := segment.ParseSegment(conditions)
	if err != nil {
		return nil
	}
	return rule.Assumptions(texts...)
}

// isEmptyList is only for conditions that were validated before.
func isEmptyList(conditions jsontext.Value) bool {
	var list []jsontext.Value
	return json.Unmarshal(conditions, &list) == nil && len(list) == 0
}

// undecided returns the criteria the marketer has not decided about yet.
func (d *Dialog) undecided(criteria []string) (open []string) {
	for _, c := range criteria {
		if !slices.ContainsFunc(d.Decisions.Unsupported, func(accepted string) bool { return content.Same(c, accepted) }) {
			open = append(open, c)
		}
	}
	return open
}

func audienceQuestions(a llm.Analysis, changed *Question, confirm bool, texts []string) (questions []Question) {
	if changed != nil {
		for i, o := range changed.Options {
			changed.Options[i].Assumptions = assumptions(o.Conditions, texts)
		}
		questions = append(questions, *changed)
	}
	for i, q := range a.Questions {
		question := Question{ID: fmt.Sprintf("q%d", i+1), Kind: AboutAudience, Text: q.Text, Quote: q.Quote}
		for j, o := range q.Options {
			question.Options = append(question.Options, Option{
				ID: string(rune('a' + j)), Label: o.Label, Detail: o.Detail, Conditions: o.Conditions,
				Assumptions: assumptions(o.Conditions, append([]string{o.Label, o.Detail}, texts...)),
			})
		}
		if r := q.Recommendation; r != nil {
			question.Recommended = &Recommended{Option: question.Options[0].ID, Reason: r.Reason, Quote: r.Quote}
		}
		questions = append(questions, question)
	}
	if len(questions) == 0 && isEmptyList(a.Conditions) {
		return []Question{{
			ID: "audience", Kind: AboutAudience, Code: NoConditions, Criteria: a.Unsupported,
			Options: []Option{{ID: "all", Code: EveryCustomer}},
		}}
	}
	if confirm {
		questions = append(questions, Question{
			ID: "confirm", Kind: AboutAudience, Code: Confirm, Options: []Option{{ID: "yes", Code: Confirmed}},
		})
	}
	return questions
}

func offerQuestion(offer llm.Offer) Question {
	q := Question{ID: "offer", Kind: AboutOffer, Code: OfferUnclear, Quote: offer.Quote}
	for _, percent := range offer.Values {
		q.Options = append(q.Options, Option{ID: fmt.Sprintf("flat_%d", percent), Code: FlatDiscount, Percent: percent})
	}
	q.Options = append(q.Options, Option{ID: "none", Code: NoOffer})
	return q
}

// Answer takes the answers to the current questions. It returns the resolution, or
// nil if an own text needs another analysis. After an error, nothing has changed.
func (d *Dialog) Answer(brief string, s Submission, at time.Time) (*Resolution, error) {
	if d.Current == nil || s.ClarificationID != d.Current.ID {
		return nil, ErrStaleAnswers
	}
	c := *d.Current
	answers, invalid := c.check(s)
	next := Dialog{History: slices.Clone(d.History), Decisions: d.Decisions}
	next.History = append(next.History, Round{Clarification: c, Submission: s, AnsweredAt: at})

	if s.Rule != nil {
		// Checked like every rule of a marketer: an empty one is an error, and every
		// customer needs the scope that says so.
		rule, err := segment.ParseJSON(s.Rule)
		var problems segment.InvalidRule
		if errors.As(err, &problems) {
			for _, p := range problems {
				invalid = append(invalid, content.Problem(p))
			}
		} else if err != nil {
			return nil, fmt.Errorf("answer: %w", err)
		} else if next.Decisions.Rule, err = rule.JSON(); err != nil {
			return nil, fmt.Errorf("answer: %w", err)
		}
	}
	if len(invalid) > 0 {
		return nil, invalid
	}

	needsAnalysis := false
	for _, q := range c.Questions {
		a, answered := answers[q.ID]
		switch option := q.option(a.Option); {
		case !answered: // replaced by the rule of the marketer
		case a.Text != "":
			needsAnalysis = true
		case option.Code == FlatDiscount, option.Code == NoOffer:
			next.Decisions.OfferPercent = &option.Percent
		case option.Code == ContinueWith:
			next.Decisions.Unsupported = append(slices.Clone(next.Decisions.Unsupported), q.Criteria...)
		}
	}
	if s.Rule != nil {
		next.Decisions.EveryCustomer, next.Decisions.Settled, next.Decisions.Removed = false, nil, nil
	} else {
		var err error
		if next.Decisions, err = next.Decisions.settle(c, answers); err != nil {
			return nil, fmt.Errorf("answer: %w", err)
		}
	}
	var r *Resolution
	if !needsAnalysis {
		var err error
		r, err = next.resolve(brief, c, answers)
		// Possible in rare combinations with a condition the marketer dropped earlier.
		var problems segment.InvalidRule
		if errors.As(err, &problems) {
			for _, p := range problems {
				invalid = append(invalid, content.Problem(p))
			}
			return nil, invalid
		}
		if err != nil {
			return nil, err
		}
	}
	*d = next
	return r, nil
}

func (q Question) option(id string) Option {
	i := slices.IndexFunc(q.Options, func(o Option) bool { return o.ID == id })
	if i < 0 {
		return Option{}
	}
	return q.Options[i]
}

// check returns the answers by question. Every question needs exactly one, except
// those about the audience if the marketer wrote the rule.
func (c Clarification) check(s Submission) (answers map[string]Answer, invalid InvalidInput) {
	report := func(code, field string, meta map[string]any) {
		invalid = append(invalid, content.Problem{Code: code, Field: field, Meta: meta})
	}
	answers = map[string]Answer{}
	for _, a := range s.Answers {
		i := slices.IndexFunc(c.Questions, func(q Question) bool { return q.ID == a.Question })
		if i < 0 {
			report("unknown_value", "question", nil)
			continue
		}
		q := c.Questions[i]
		if _, ok := answers[q.ID]; ok {
			report("duplicate_answer", q.ID, nil)
			continue
		}
		answers[q.ID] = a

		switch {
		case a.Option == "" && a.Text == "":
			report("missing_value", q.ID, nil)
		case a.Option != "" && a.Text != "", s.Rule != nil && q.Kind == AboutAudience:
			report("not_allowed", q.ID, nil)
		case a.Option != "":
			if q.option(a.Option).ID == "" {
				report("unknown_value", q.ID, nil)
			}
		case strings.TrimSpace(a.Text) == "":
			report("missing_value", q.ID, nil)
		case content.Length(a.Text) > maxOwnText:
			report("too_long", q.ID, map[string]any{"limit": maxOwnText})
		case strings.ContainsFunc(a.Text, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }):
			report("control_character", q.ID, nil)
		case !c.OwnTextAllowed:
			report("last_round", q.ID, map[string]any{"limit": maxRounds})
		}
	}
	for _, q := range c.Questions {
		if _, ok := answers[q.ID]; !ok && (s.Rule == nil || q.Kind != AboutAudience) {
			report("missing_value", q.ID, nil)
		}
	}
	return answers, invalid
}

// resolve builds the result once nothing is open.
func (d Dialog) resolve(brief string, c Clarification, answers map[string]Answer) (*Resolution, error) {
	intent, _, err := content.ParseIntent(c.Intent)
	if err != nil {
		return nil, fmt.Errorf("resolve: %w", err)
	}
	r := &Resolution{Intent: intent, Channels: c.Channels}
	if d.Decisions.OfferPercent != nil {
		r.Intent.OfferPercent = *d.Decisions.OfferPercent
	} else if c.Offer.Status == llm.OfferClear {
		r.Evidence = &Evidence{Quote: c.Offer.Quote, Source: c.Offer.Source}
	}

	// The marketer decided these two, so they contain no assumptions.
	switch {
	case d.Decisions.Rule != nil:
		r.Rule, err = segment.ParseJSON(d.Decisions.Rule)
	case d.Decisions.EveryCustomer:
		r.Rule, err = segment.Parse(segment.AllCustomers, nil)
	}
	if err != nil {
		return nil, fmt.Errorf("resolve: %w", err)
	}
	if d.Decisions.Rule != nil || d.Decisions.EveryCustomer {
		return r, nil
	}
	parts := [][]byte{c.Conditions}
	for _, q := range c.Questions {
		if o := q.option(answers[q.ID].Option); o.Conditions != nil {
			parts = append(parts, o.Conditions)
		}
	}
	if r.Rule, err = segment.ParseParts(parts...); err != nil {
		return nil, fmt.Errorf("resolve: %w", err)
	}
	r.Assumptions = r.Rule.Assumptions(append([]string{brief}, d.words()...)...)
	return r, nil
}

// words returns what the marketer typed, and the options they chose: whoever
// clicks "At least 1,000 TL" has seen that number.
func (d Dialog) words() (texts []string) {
	for _, round := range d.History {
		for _, a := range round.Submission.Answers {
			if a.Text != "" {
				texts = append(texts, a.Text)
			}
			for _, q := range round.Clarification.Questions {
				if o := q.option(a.Option); q.ID == a.Question && o.Label != "" {
					texts = append(texts, o.Label, o.Detail)
				}
			}
		}
	}
	return texts
}

func (d Dialog) typed() (texts []string) {
	for _, round := range d.History {
		for _, a := range round.Submission.Answers {
			if a.Text != "" {
				texts = append(texts, a.Text)
			}
		}
	}
	return texts
}

// inWords says what a question of the backend asks. Only the LLM reads it, as the
// context of an own text.
var inWords = map[string]string{
	NoConditions: "Who should receive this?",
	Confirm:      "Was everything understood?",
	OfferUnclear: "What is the offer?",
	NotSupported: "Continue without the criteria that are not supported?",
}

// AnalysisInput returns what the next analysis receives: every own text, and the
// chosen options of the LLM. Answers to questions of the backend are decisions, so
// the LLM does not need them.
func (d Dialog) AnalysisInput(brief string) llm.AnalysisInput {
	in := llm.AnalysisInput{Brief: brief, Settled: d.Decisions.settledJSON()}
	for _, round := range d.History {
		for _, q := range round.Clarification.Questions {
			for _, a := range round.Submission.Answers {
				if a.Question != q.ID {
					continue
				}
				question := cmp.Or(q.Text, inWords[q.Code])
				if a.Text != "" {
					in.Answers = append(in.Answers, llm.Answer{Question: question, Text: a.Text, Typed: true})
				} else if o := q.option(a.Option); o.Label != "" {
					in.Answers = append(in.Answers, llm.Answer{Question: question, Text: o.Label})
				}
			}
		}
	}
	return in
}

// Combination is one way to answer all questions about the audience, with the
// rule it leads to.
type Combination struct {
	Choice map[string]string // the option for each question
	Rule   segment.Rule
}

// MaxCombinations is the most that Combinations returns: three questions of the LLM
// with three options, and the one question about changed conditions.
const MaxCombinations = 3 * 3 * 3 * 2

// Combinations returns every way to answer the questions about the audience. The
// audience is counted for each of them, so a number on the screen stays correct
// when another answer changes.
func (c Clarification) Combinations() (list []Combination, err error) {
	var questions []Question
	var options []int
	for _, q := range c.Questions {
		if q.Kind == AboutAudience {
			questions = append(questions, q)
			options = append(options, len(q.Options))
		}
	}
	if len(questions) == 0 {
		return nil, nil
	}
	for choice := range llm.Choices(options) {
		combination := Combination{Choice: map[string]string{}}
		parts := [][]byte{c.Conditions}
		everyone := false
		for i, option := range choice {
			o := questions[i].Options[option]
			combination.Choice[questions[i].ID] = o.ID
			everyone = everyone || o.Code == EveryCustomer
			if o.Conditions != nil {
				parts = append(parts, o.Conditions)
			}
		}
		if everyone {
			combination.Rule, err = segment.Parse(segment.AllCustomers, nil)
		} else {
			combination.Rule, err = segment.ParseParts(parts...)
		}
		var invalid segment.InvalidRule
		if errors.As(err, &invalid) {
			continue // Answer rejects it as well
		}
		if err != nil {
			return nil, fmt.Errorf("combinations: %w", err)
		}
		list = append(list, combination)
	}
	return list, nil
}
