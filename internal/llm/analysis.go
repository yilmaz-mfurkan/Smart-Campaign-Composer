package llm

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"unicode"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Analysis is what a model understood of a brief, after validation.
type Analysis struct {
	Conditions  jsontext.Value // only what is certain. Can be an empty list
	Channels    []string
	Intent      content.Intent // has an offer only if Offer.Status is OfferClear
	Offer       Offer
	Unsupported []string
	Questions   []Question // about the audience
}

// Offer says how certain the offer is.
type Offer struct {
	Status string `json:"status"`
	Quote  string `json:"quote,omitzero"`
	Source string `json:"source,omitzero"` // content.FromBrief or content.FromAnswer
	Values []int  `json:"values,omitzero"` // possible readings of an unclear offer
}

// Status of an offer.
const (
	OfferNone    = "none"
	OfferClear   = "clear"
	OfferUnclear = "unclear" // only the marketer can tell what is meant
	// OfferUnproven means that the model quoted nothing that proves its offer. It
	// deserves one corrective call. After that, the marketer is asked.
	OfferUnproven = "unproven"
)

// Question is a question about the audience. It has no ID, because the backend
// adds questions of its own.
type Question struct {
	Text    string
	Quote   string // the unclear words of the brief, or empty
	Options []Option
	// Recommendation is about the first option. It is nil if nothing in the brief
	// speaks for one.
	Recommendation *Recommendation
}

// Option is one possible answer with the conditions it adds to the rule.
type Option struct {
	Label      string
	Detail     string
	Conditions jsontext.Value
}

// Recommendation is the reason for the first option and the words it is based on.
type Recommendation struct {
	Reason string
	Quote  string
}

const (
	maxQuestions = 3
	minOptions   = 2
	maxOptions   = 3
	maxText      = 200 // characters of every text a model writes
	maxListed    = 10  // unsupported criteria
)

// analysisJSON is the output of a model. Every field is required, because a model
// that leaves one out has not said that it is empty.
type analysisJSON struct {
	Conditions  jsontext.Value  `json:"conditions"`
	Channels    *[]string       `json:"channels"`
	Intent      jsontext.Value  `json:"intent"`
	Unsupported *[]string       `json:"unsupported"`
	Questions   *[]questionJSON `json:"questions"`
}

type questionJSON struct {
	Text    string  `json:"text"`
	Quote   *string `json:"quote"`
	Options []struct {
		Label      string         `json:"label"`
		Detail     *string        `json:"detail"`
		Conditions jsontext.Value `json:"conditions"`
	} `json:"options"`
	// Raw, because null is an answer and a missing field is a mistake.
	Recommendation jsontext.Value `json:"recommendation"`
}

type recommendationJSON struct {
	Reason string  `json:"reason"`
	Quote  *string `json:"quote"`
}

// ParseAnalysis validates the output of a model. The error is InvalidOutput.
//
// An offer without proof is not an error. The caller decides whether it still has
// a corrective call or asks the marketer.
func ParseAnalysis(data []byte, in AnalysisInput) (Analysis, error) {
	var out analysisJSON
	if err := json.Unmarshal(data, &out, json.RejectUnknownMembers(true)); err != nil {
		return Analysis{}, InvalidOutput{{Code: "invalid_json", Field: "analysis"}}
	}
	p := &problems{}
	present := func(ok bool, field string) bool {
		if !ok {
			p.add("missing_value", field, nil)
		}
		return ok
	}
	hasValue := func(v jsontext.Value) bool { return len(v) > 0 && v.Kind() != 'n' }

	var a Analysis
	conditionsOK := present(hasValue(out.Conditions), "conditions") && p.conditions(out.Conditions, "")
	a.Conditions = out.Conditions
	if present(out.Channels != nil, "channels") {
		a.Channels = p.channels(*out.Channels)
	}
	if present(hasValue(out.Intent), "intent") {
		a.Intent, a.Offer = p.intent(out.Intent, in)
	}
	if present(out.Unsupported != nil, "unsupported") {
		a.Unsupported = *out.Unsupported
		if len(a.Unsupported) > maxListed {
			p.add("too_many", "unsupported", map[string]any{"limit": maxListed})
		}
		for i, text := range a.Unsupported {
			p.text(text, fmt.Sprintf("unsupported[%d]", i), true)
		}
	}
	if present(out.Questions != nil, "questions") {
		a.Questions = p.questions(*out.Questions, in, out.Conditions, conditionsOK)
	}
	if len(p.list) > 0 {
		return Analysis{}, p.list
	}
	return a, nil
}

// problems collects what is wrong with an output.
type problems struct{ list InvalidOutput }

func (p *problems) add(code, field string, meta map[string]any) {
	p.list = append(p.list, content.Problem{Code: code, Field: field, Meta: meta})
}

// text checks a text that is shown to the marketer.
func (p *problems) text(text, field string, required bool) {
	if strings.ContainsFunc(text, unicode.IsControl) {
		p.add("control_character", field, nil)
	}
	if required && strings.TrimSpace(text) == "" {
		p.add("missing_value", field, nil)
	}
	if content.Length(text) > maxText {
		p.add("too_long", field, map[string]any{"limit": maxText})
	}
}

// quote checks a quote and returns it if the marketer wrote it. A line break is
// fine, because the brief can contain one.
func (p *problems) quote(quote *string, field string, texts []string) string {
	switch {
	case quote == nil:
		p.add("missing_value", field, nil)
	case content.Length(*quote) > maxText:
		p.add("too_long", field, map[string]any{"limit": maxText})
	case content.Contains(*quote, texts...):
		return *quote
	}
	return ""
}

// recommendation reads the recommendation of a question. One without words of the
// marketer is left out, and nothing is preselected. A corrective call would cost
// more than one additional click.
func (p *problems) recommendation(data jsontext.Value, field string, texts []string) *Recommendation {
	switch {
	case len(data) == 0:
		p.add("missing_value", field, nil)
		return nil
	case data.Kind() == 'n':
		return nil
	}
	var r recommendationJSON
	if json.Unmarshal(data, &r, json.RejectUnknownMembers(true)) != nil {
		p.add("invalid_json", field, nil)
		return nil
	}
	p.text(r.Reason, field+".reason", true)
	quote := p.quote(r.Quote, field+".quote", texts)
	if quote == "" {
		return nil
	}
	return &Recommendation{Reason: r.Reason, Quote: quote}
}

// conditions checks a list of conditions, which may be empty.
func (p *problems) conditions(data jsontext.Value, prefix string) bool {
	_, err := segment.ParseSegment(data)
	var invalid segment.InvalidRule
	if err == nil || !errors.As(err, &invalid) || isEmpty(invalid) {
		return true
	}
	for _, problem := range invalid {
		problem.Field = prefix + problem.Field
		p.list = append(p.list, content.Problem(problem))
	}
	return false
}

func isEmpty(invalid segment.InvalidRule) bool {
	return len(invalid) == 1 && invalid[0].Code == "empty_rule"
}

// channels returns the channels without repetitions. Both are used if the brief
// mentions none.
func (p *problems) channels(names []string) (channels []string) {
	all := []string{content.SMS, content.Email}
	for _, name := range names {
		if !slices.Contains(all, name) {
			p.add("unknown_value", "channels", map[string]any{"allowed": all})
			return nil
		}
	}
	for _, channel := range all {
		if len(names) == 0 || slices.Contains(names, channel) {
			channels = append(channels, channel)
		}
	}
	return channels
}

// intent reads the intent and decides how certain the offer is. The intent itself
// can only hold a flat percentage or none, so an unclear offer cannot reach the
// content call.
func (p *problems) intent(data jsontext.Value, in AnalysisInput) (content.Intent, Offer) {
	offer := Offer{Status: OfferNone}
	data, unsure, ok := p.unclearOffer(data)
	if !ok {
		return content.Intent{}, offer
	}
	intent, quote, err := content.ParseIntent(data)
	if err != nil {
		var invalid content.InvalidIntent
		if errors.As(err, &invalid) {
			p.list = append(p.list, invalid...)
		} else {
			p.add("invalid_json", "intent", nil)
		}
		return content.Intent{}, offer
	}

	typed := in.typed()
	unclear := unsure != nil
	if unclear {
		quote = unsure.Evidence
	} else if intent.OfferPercent != 0 {
		evidence, source := content.FindEvidence(intent.OfferPercent, quote, in.Brief, typed)
		switch evidence {
		case content.EvidenceMatches:
			return intent, Offer{Status: OfferClear, Quote: quote, Source: source}
		case content.EvidenceUnclear:
			unclear = true
		default:
			offer.Status = OfferUnproven
		}
	}
	// Only a certain offer stays in the intent.
	intent.OfferPercent = 0
	if !unclear {
		return intent, offer
	}

	// The suggestions come from the words of the marketer. A number from the model
	// could be invented, also next to a real quote.
	values, source := content.ReadOffer(quote, in.Brief, typed)
	if source == "" {
		return intent, Offer{Status: OfferUnproven}
	}
	if len(values) > maxOptions {
		values = nil // no reason to leave out one of them
	}
	return intent, Offer{Status: OfferUnclear, Quote: quote, Source: source, Values: values}
}

type unclearOffer struct {
	Type     string `json:"type"`
	Evidence string `json:"evidence"`
}

// unclearOffer takes an offer of the type "unclear" out of an intent. Only a model
// may use this type, so content.ParseIntent does not know it.
func (p *problems) unclearOffer(data jsontext.Value) (rest jsontext.Value, offer *unclearOffer, ok bool) {
	var fields map[string]jsontext.Value
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &fields) != nil || json.Unmarshal(fields["offer"], &head) != nil || head.Type != OfferUnclear {
		return data, nil, true // ParseIntent reports what is wrong with it
	}
	offer = &unclearOffer{}
	if err := json.Unmarshal(fields["offer"], offer, json.RejectUnknownMembers(true)); err != nil {
		p.add("invalid_json", "intent.offer", nil)
		return nil, nil, false
	}
	if strings.TrimSpace(offer.Evidence) == "" {
		p.add("missing_value", "intent.offer.evidence", nil)
	}
	if content.Length(offer.Evidence) > maxText {
		p.add("too_long", "intent.offer.evidence", map[string]any{"limit": maxText})
	}
	fields["offer"] = jsontext.Value(`{"type":"none"}`)
	rest, err := json.Marshal(fields)
	return rest, offer, err == nil
}

// questions checks the questions and that every combination of answers gives a
// valid rule.
func (p *problems) questions(list []questionJSON, in AnalysisInput, base jsontext.Value, baseOK bool) (questions []Question) {
	if len(list) > maxQuestions {
		p.add("too_many", "questions", map[string]any{"limit": maxQuestions})
		return nil
	}
	texts := append(in.typed(), in.Brief)
	allOK := baseOK
	for i, q := range list {
		field := fmt.Sprintf("questions[%d]", i)
		p.text(q.Text, field+".text", true)
		question := Question{
			Text:           q.Text,
			Quote:          p.quote(q.Quote, field+".quote", texts), // left out if it is invented
			Recommendation: p.recommendation(q.Recommendation, field+".recommendation", texts),
		}
		if len(q.Options) < minOptions || len(q.Options) > maxOptions {
			p.add("out_of_range", field+".options", map[string]any{"min": minOptions, "max": maxOptions})
			allOK = false
		}
		var seen []segment.Rule
		for j, o := range q.Options {
			field := fmt.Sprintf("%s.options[%d]", field, j)
			p.text(o.Label, field+".label", true)
			detail := ""
			if o.Detail == nil {
				p.add("missing_value", field+".detail", nil)
			} else {
				detail = *o.Detail
			}
			p.text(detail, field+".detail", false)
			if !p.conditions(o.Conditions, field+".") {
				allOK = false
			}
			rule, _ := segment.ParseSegment(o.Conditions) // the zero rule for an empty list
			if slices.ContainsFunc(seen, func(s segment.Rule) bool { return sameRule(s, rule) }) {
				p.add("duplicate_option", field, nil)
				allOK = false
			}
			seen = append(seen, rule)
			question.Options = append(question.Options, Option{o.Label, detail, o.Conditions})
		}
		questions = append(questions, question)
	}
	if allOK && len(questions) > 0 {
		var options []int
		for _, q := range questions {
			options = append(options, len(q.Options))
		}
		for choice := range Choices(options) {
			parts := [][]byte{base}
			for i, option := range choice {
				parts = append(parts, questions[i].Options[option].Conditions)
			}
			var invalid segment.InvalidRule
			if _, err := segment.ParseParts(parts...); errors.As(err, &invalid) {
				p.add(invalid[0].Code, "questions", nil)
				break
			}
		}
	}
	return questions
}

func sameRule(a, b segment.Rule) bool {
	aText, aErr := a.ConditionsJSON()
	bText, bErr := b.ConditionsJSON()
	return string(aText) == string(bText) && (aErr == nil) == (bErr == nil)
}

// Choices goes through every combination of answers, one option for each question.
// It receives the number of options of each question.
func Choices(options []int) iter.Seq[[]int] {
	return func(yield func([]int) bool) {
		choice := make([]int, len(options))
		for {
			if !yield(slices.Clone(choice)) {
				return
			}
			i := len(choice) - 1
			for ; i >= 0; i-- {
				if choice[i]++; choice[i] < options[i] {
					break
				}
				choice[i] = 0
			}
			if i < 0 {
				return
			}
		}
	}
}
