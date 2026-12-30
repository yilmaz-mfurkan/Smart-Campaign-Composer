package campaign

import (
	"encoding/json/jsontext"
	"slices"
	"strings"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Settled is a condition the marketer has seen or chosen in an earlier round. The
// LLM reads the brief again in every round, and what it forgets or changes would
// otherwise change the audience without anybody noticing.
type Settled struct {
	Type      string         `json:"type"`
	Condition jsontext.Value `json:"condition"`
	// Chosen conditions were selected by the marketer. They are kept if an analysis
	// leaves them out. The others are only what the LLM understood, so the marketer
	// is asked.
	Chosen bool   `json:"chosen,omitzero"`
	Quote  string `json:"quote,omitzero"` // the words the choice was about
}

type byType map[string]jsontext.Value

// split returns validated conditions as a list and by type. A type is never there
// twice.
func split(conditions jsontext.Value) (list []segment.Single, types byType, err error) {
	list, err = segment.Split(conditions)
	types = byType{}
	for _, c := range list {
		types[c.Type] = c.JSON
	}
	return list, types, err
}

// join is the opposite of split. No conditions are an empty list and not null.
func join(list []jsontext.Value) jsontext.Value {
	parts := make([]string, len(list))
	for i, c := range list {
		parts[i] = string(c)
	}
	return jsontext.Value("[" + strings.Join(parts, ",") + "]")
}

func (d Decisions) settled(conditionType string) (Settled, bool) {
	i := slices.IndexFunc(d.Settled, func(s Settled) bool { return s.Type == conditionType })
	if i < 0 {
		return Settled{}, false
	}
	return d.Settled[i], true
}

func (d Decisions) settledJSON() jsontext.Value {
	if len(d.Settled) == 0 {
		return nil
	}
	var list []jsontext.Value
	for _, s := range d.Settled {
		list = append(list, s.Condition)
	}
	return join(list)
}

// protect compares a new analysis with what is settled. It adds the conditions
// that must not get lost, and returns the question about those that contradict each
// other, or nil.
//
// There is one question for all of them, so it at most doubles the combinations.
func (d Decisions) protect(a llm.Analysis) (llm.Analysis, *Question, error) {
	found, now, err := split(a.Conditions)
	if err != nil {
		return a, nil, err
	}
	if d.EveryCustomer {
		if len(a.Questions) > 0 || len(found) == 0 {
			return a, nil, nil // the questions ask for a new decision anyway
		}
		var list []jsontext.Value
		for _, c := range found {
			list = append(list, c.JSON)
		}
		q := conflict(nil, list, true)
		a.Conditions = join(nil)
		return a, q, nil
	}

	asked, err := d.protectQuestions(&a)
	if err != nil {
		return a, nil, err
	}
	var base, earlier, changed []jsontext.Value
	for _, c := range found {
		s, ok := d.settled(c.Type)
		switch {
		case ok && string(s.Condition) != string(c.JSON):
			earlier, changed = append(earlier, s.Condition), append(changed, c.JSON)
		case !ok && slices.Contains(d.Removed, c.Type):
			changed = append(changed, c.JSON)
		default:
			base = append(base, c.JSON)
		}
	}
	for _, s := range d.Settled {
		switch {
		case now[s.Type] != nil || asked[s.Type]:
		case s.Chosen:
			base = append(base, s.Condition)
		default:
			earlier = append(earlier, s.Condition)
		}
	}
	a.Conditions = join(base)
	if len(earlier)+len(changed) == 0 {
		return a, nil, nil
	}
	return a, conflict(earlier, changed, len(base)+len(a.Questions) == 0), nil
}

// protectQuestions adds settled conditions to the options of new questions that
// lack them: without this, choosing "at least 1,000 TL" could remove the cart. A
// question about the same words of the brief replaces the earlier choice instead.
// It returns the types that the questions decide.
func (d Decisions) protectQuestions(a *llm.Analysis) (asked map[string]bool, err error) {
	asked = map[string]bool{}
	a.Questions = slices.Clone(a.Questions)
	for i, q := range a.Questions {
		options := slices.Clone(q.Options)
		var types []byType
		inQuestion := map[string]bool{}
		for _, o := range options {
			_, t, err := split(o.Conditions)
			if err != nil {
				return nil, err
			}
			types = append(types, t)
			for conditionType := range t {
				inQuestion[conditionType], asked[conditionType] = true, true
			}
		}
		for _, s := range d.Settled {
			if !inQuestion[s.Type] || content.Same(s.Quote, q.Quote) {
				continue
			}
			for j := range options {
				if types[j][s.Type] != nil {
					continue
				}
				list, _, err := split(options[j].Conditions)
				if err != nil {
					return nil, err
				}
				conditions := []jsontext.Value{s.Condition}
				for _, c := range list {
					conditions = append(conditions, c.JSON)
				}
				options[j].Conditions = join(conditions)
			}
		}
		// Two equal options mean that the question is about the settled condition
		// itself. Adding it to both would leave no choice.
		if !equalOptions(options) {
			a.Questions[i].Options = options
		}
	}
	return asked, nil
}

func equalOptions(options []llm.Option) bool {
	seen := map[string]bool{}
	for _, o := range options {
		list, _, err := split(o.Conditions)
		if err != nil {
			return false // not possible, they were split before
		}
		var key []string
		for _, c := range list {
			key = append(key, string(c.JSON))
		}
		slices.Sort(key)
		k := strings.Join(key, ",")
		if seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}

// conflict returns the question about conditions that changed. If nothing else
// limits the audience, a side without conditions would select everyone, so that
// side says so.
func conflict(earlier, changed []jsontext.Value, nothingElse bool) *Question {
	side := func(id, code string, list []jsontext.Value) Option {
		if len(list) == 0 && nothingElse {
			return Option{ID: "all", Code: EveryCustomer}
		}
		return Option{ID: id, Code: code, Conditions: join(list)}
	}
	return &Question{
		ID: "changed", Kind: AboutAudience, Code: ConditionsChanged,
		Options: []Option{side("earlier", KeepEarlier, earlier), side("new", UseNew, changed)},
	}
}

// settle returns the decisions after the answers to the questions about the
// audience. An own text decides nothing yet, so what was settled before stays.
func (d Decisions) settle(c Clarification, answers map[string]Answer) (Decisions, error) {
	next := d
	next.Settled = nil

	certain, _, err := split(c.Conditions)
	if err != nil {
		return d, err
	}
	for _, condition := range certain {
		s := Settled{Type: condition.Type, Condition: condition.JSON}
		if before, ok := d.settled(s.Type); ok && string(before.Condition) == string(s.Condition) {
			s = before
		}
		next.Settled = append(next.Settled, s)
	}

	var removed []string
	for _, q := range c.Questions {
		if q.Kind != AboutAudience {
			continue
		}
		answer := answers[q.ID]
		option := q.option(answer.Option)
		if option.Code == EveryCustomer {
			next.EveryCustomer, next.Settled, next.Removed = true, nil, nil
			return next, nil
		}
		next.EveryCustomer = false

		chosen := byType{}
		if option.Conditions != nil {
			var list []segment.Single
			if list, chosen, err = split(option.Conditions); err != nil {
				return d, err
			}
			for _, condition := range list {
				s := Settled{Type: condition.Type, Condition: condition.JSON, Chosen: true, Quote: q.Quote}
				if before, ok := d.settled(s.Type); ok && string(before.Condition) == string(s.Condition) {
					s.Quote = before.Quote // it was only added to this option
				}
				next.Settled = append(next.Settled, s)
			}
		}
		others, err := q.types()
		if err != nil {
			return d, err
		}
		for _, conditionType := range others {
			if chosen[conditionType] != nil {
				continue
			}
			if answer.Option != "" {
				removed = append(removed, conditionType)
			} else if before, ok := d.settled(conditionType); ok {
				next.Settled = append(next.Settled, before)
			}
		}
	}

	next.Removed = slices.DeleteFunc(slices.Concat(d.Removed, removed), func(conditionType string) bool {
		_, ok := next.settled(conditionType)
		return ok
	})
	return next, nil
}

// types returns the condition types in the options of a question, each one once.
func (q Question) types() (types []string, err error) {
	for _, o := range q.Options {
		if o.Conditions == nil {
			continue
		}
		list, _, err := split(o.Conditions)
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			if !slices.Contains(types, c.Type) {
				types = append(types, c.Type)
			}
		}
	}
	return types, nil
}
