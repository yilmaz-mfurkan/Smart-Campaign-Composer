// Package segment decides which customers a campaign is for. It turns untrusted
// JSON into a validated rule, and a rule into SQL.
package segment

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Scopes of a rule. Only the marketer can select AllCustomers.
const (
	Segment      = "SEGMENT"
	AllCustomers = "ALL_CUSTOMERS"
)

// Rule is a validated audience rule. Its fields are private, so other packages
// can only get a usable one from Parse or ParseSegment.
//
// Go also allows Rule{}, which was never validated. It has no scope and is not
// the same as "all customers": building SQL or JSON from it is an error.
type Rule struct {
	scope      string
	conditions []condition // in normal form: sorted by type, cities sorted
}

type condition struct {
	kind       string
	cities     []string
	withinDays int
	min, max   *kurus // at least one of them
}

// Condition types.
const (
	city          = "city"
	abandonedCart = "abandoned_cart"
	addedToCart   = "added_to_cart"
	purchased     = "purchased"
	notPurchased  = "not_purchased"
	totalSpent    = "total_spent"
	signedUp      = "signed_up"
)

const maxDays = 3650

// Problem is one reason why a rule is invalid.
type Problem struct {
	Code  string
	Field string
	Meta  map[string]any
}

// InvalidRule lists everything that is wrong with a rule.
type InvalidRule []Problem

// Error contains no values, because it may be logged and the rule can come from
// the LLM.
func (e InvalidRule) Error() string {
	var problems []string
	for _, p := range e {
		problems = append(problems, p.Code+" in "+p.Field)
	}
	return "invalid rule: " + strings.Join(problems, ", ")
}

// Codes of a Problem.
const (
	codeInvalidJSON      = "invalid_json"
	codeInvalidScope     = "invalid_scope"
	codeEmptyRule        = "empty_rule"
	codeNotAllowed       = "not_allowed"
	codeUnknownCondition = "unknown_condition"
	codeDuplicate        = "duplicate_condition"
	codeMissing          = "missing_value"
	codeUnknownCity      = "unknown_city"
	codeInvalidAmount    = "invalid_amount"
	codeOutOfRange       = "out_of_range"
	codeInvalidRange     = "invalid_range"
)

var errNotValidated = errors.New("the rule was never validated")

// conditionJSON is a condition as it is received and stored. Amounts stay text, so
// that they never become a floating point number.
type conditionJSON struct {
	Type       string         `json:"type"`
	In         []string       `json:"in,omitempty"`
	WithinDays *int           `json:"within_days,omitempty"`
	Min        jsontext.Value `json:"min,omitempty"`
	Max        jsontext.Value `json:"max,omitempty"`
}

// Parse reads a rule chosen by the marketer or stored in the database.
func Parse(scope string, conditions []byte) (Rule, error) {
	switch scope {
	case Segment:
		return ParseSegment(conditions)
	case AllCustomers:
		var list []jsontext.Value
		if len(conditions) > 0 && json.Unmarshal(conditions, &list) != nil {
			return Rule{}, InvalidRule{{Code: codeInvalidJSON, Field: "conditions"}}
		}
		if len(list) > 0 {
			return Rule{}, InvalidRule{{Code: codeNotAllowed, Field: "conditions"}}
		}
		return Rule{scope: AllCustomers}, nil
	default:
		return Rule{}, InvalidRule{{Code: codeInvalidScope, Field: "audience_scope"}}
	}
}

// ParseSegment reads a list of conditions. It is the only way to read a rule from
// the LLM, because it can never return one for all customers.
func ParseSegment(conditions []byte) (Rule, error) {
	var list []jsontext.Value
	if err := json.Unmarshal(conditions, &list); err != nil {
		return Rule{}, InvalidRule{{Code: codeInvalidJSON, Field: "conditions"}}
	}
	if len(list) == 0 {
		return Rule{}, InvalidRule{{Code: codeEmptyRule, Field: "conditions"}}
	}

	r := Rule{scope: Segment}
	var problems InvalidRule
	seen := map[string]bool{}
	for i, data := range list {
		field := fmt.Sprintf("conditions[%d]", i)
		c, found := parseCondition(data, field)
		if seen[c.kind] {
			found = append(found, Problem{Code: codeDuplicate, Field: field + ".type"})
		}
		if c.kind != "" {
			seen[c.kind] = true
		}
		problems = append(problems, found...)
		r.conditions = append(r.conditions, c)
	}
	if len(problems) > 0 {
		return Rule{}, problems
	}
	slices.SortFunc(r.conditions, func(a, b condition) int { return cmp.Compare(a.kind, b.kind) })
	return r, nil
}

// parseCondition reads one condition. The result is only usable without problems.
func parseCondition(data []byte, field string) (c condition, problems []Problem) {
	report := func(code, name string, meta map[string]any) {
		problems = append(problems, Problem{Code: code, Field: field + name, Meta: meta})
	}
	var in conditionJSON
	if err := json.Unmarshal(data, &in, json.RejectUnknownMembers(true)); err != nil {
		report(codeInvalidJSON, "", nil)
		return c, problems
	}
	hasMin, hasMax := hasValue(in.Min), hasValue(in.Max)

	// Each type has its own values. The others must be absent.
	var usesCities, usesDays, usesAmounts bool
	switch in.Type {
	case city:
		usesCities = true
	case abandonedCart, addedToCart, purchased, notPurchased, signedUp:
		usesDays = true
	case totalSpent:
		usesAmounts = true
	default:
		report(codeUnknownCondition, ".type", map[string]any{"value": in.Type})
		return c, problems
	}
	c.kind = in.Type
	if in.In != nil && !usesCities {
		report(codeNotAllowed, ".in", nil)
	}
	if in.WithinDays != nil && !usesDays {
		report(codeNotAllowed, ".within_days", nil)
	}
	if hasMin && !usesAmounts {
		report(codeNotAllowed, ".min", nil)
	}
	if hasMax && !usesAmounts {
		report(codeNotAllowed, ".max", nil)
	}

	switch {
	case usesCities:
		if len(in.In) == 0 {
			report(codeMissing, ".in", nil)
		}
		for i, name := range in.In {
			known, ok := findCity(name)
			if !ok {
				report(codeUnknownCity, fmt.Sprintf(".in[%d]", i), map[string]any{"value": name})
			}
			c.cities = append(c.cities, known)
		}
		slices.Sort(c.cities)
		c.cities = slices.Compact(c.cities)

	case usesDays:
		if in.WithinDays == nil {
			report(codeMissing, ".within_days", nil)
		} else if c.withinDays = *in.WithinDays; c.withinDays < 1 || c.withinDays > maxDays {
			report(codeOutOfRange, ".within_days", map[string]any{"min": 1, "max": maxDays})
		}

	case usesAmounts:
		bound := func(present bool, text, name string) *kurus {
			if !present {
				return nil
			}
			amount, problem := parseLira(text)
			if problem != "" {
				report(problem, name, nil)
			}
			return &amount
		}
		c.min = bound(hasMin, string(in.Min), ".min")
		c.max = bound(hasMax, string(in.Max), ".max")
		if len(problems) > 0 {
			break
		}
		// Everybody has spent at least nothing, so this is not a limit.
		if c.min != nil && *c.min == 0 {
			c.min = nil
		}
		if c.min == nil && c.max == nil {
			report(codeMissing, ".min", nil)
		}
		if c.min != nil && c.max != nil && *c.min > *c.max {
			report(codeInvalidRange, ".min", nil)
		}
	}
	return c, problems
}

func hasValue(v jsontext.Value) bool { return len(v) > 0 && v.Kind() != 'n' }

// Equal says whether both rules mean the same. A rule that was never validated is
// not equal to anything.
func (r Rule) Equal(other Rule) bool {
	return r.scope != "" && reflect.DeepEqual(r, other)
}

// ConditionsJSON returns the conditions in normal form, as they are stored. All
// customers have an empty list.
func (r Rule) ConditionsJSON() ([]byte, error) {
	if r.scope == "" {
		return nil, errNotValidated
	}
	list := make([]conditionJSON, 0, len(r.conditions))
	for _, c := range r.conditions {
		out := conditionJSON{Type: c.kind, In: c.cities}
		if c.withinDays != 0 {
			out.WithinDays = &c.withinDays
		}
		if c.min != nil {
			out.Min = jsontext.Value(c.min.String())
		}
		if c.max != nil {
			out.Max = jsontext.Value(c.max.String())
		}
		list = append(list, out)
	}
	return json.Marshal(list)
}

// ruleJSON is a complete rule. A campaign has a column for the scope, but a text
// that remembers its rule has only one for everything.
type ruleJSON struct {
	Scope      string         `json:"scope"`
	Conditions jsontext.Value `json:"conditions"`
}

// JSON returns the complete rule with its scope, for ParseJSON.
func (r Rule) JSON() ([]byte, error) {
	conditions, err := r.ConditionsJSON()
	if err != nil {
		return nil, err
	}
	return json.Marshal(ruleJSON{r.scope, conditions})
}

// ParseJSON reads a rule that JSON returned. It is only for our own data and never
// for the LLM, because the result can be a rule for all customers.
func ParseJSON(data []byte) (Rule, error) {
	var in ruleJSON
	if err := json.Unmarshal(data, &in, json.RejectUnknownMembers(true)); err != nil {
		return Rule{}, InvalidRule{{Code: codeInvalidJSON, Field: "rule"}}
	}
	return Parse(in.Scope, in.Conditions)
}

// ParseParts reads a rule whose conditions are in several lists, such as the
// certain ones and those of an answer. Like ParseSegment, it can never return a
// rule for all customers.
func ParseParts(parts ...[]byte) (Rule, error) {
	var all []jsontext.Value
	for _, part := range parts {
		var list []jsontext.Value
		// A null would be read as an empty list, and a condition would be missing.
		if err := json.Unmarshal(part, &list); err != nil || list == nil {
			return Rule{}, InvalidRule{{Code: codeInvalidJSON, Field: "conditions"}}
		}
		all = append(all, list...)
	}
	joined, err := json.Marshal(all)
	if err != nil {
		return Rule{}, InvalidRule{{Code: codeInvalidJSON, Field: "conditions"}}
	}
	return ParseSegment(joined)
}

// Cities returns the cities a customer can live in, or nil if the rule names none.
func (r Rule) Cities() []string {
	for _, c := range r.conditions {
		if c.kind == city {
			return slices.Clone(c.cities)
		}
	}
	return nil
}

// Scope is Segment or AllCustomers, and empty for a rule that was never validated.
func (r Rule) Scope() string { return r.scope }

// SameConditions compares two lists of conditions by their meaning. Never compare
// their JSON as text: jsonb changes the order of the fields and the spaces. An
// invalid list equals nothing, also not itself.
func SameConditions(a, b []byte) bool {
	first, errA := Split(a) // writes both in normal form
	second, errB := Split(b)
	return errA == nil && errB == nil && reflect.DeepEqual(first, second)
}

// Single is one condition of a list. Compare two of them with SameConditions.
type Single struct {
	Type string
	JSON jsontext.Value
}

// Split returns the conditions of a list one by one. Unlike a rule, the list can
// be empty.
func Split(data []byte) (list []Single, err error) {
	var raw []jsontext.Value
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return nil, InvalidRule{{Code: codeInvalidJSON, Field: "conditions"}}
	}
	if len(raw) == 0 {
		return nil, nil
	}
	rule, err := ParseSegment(data)
	if err != nil {
		return nil, err
	}
	for _, c := range rule.conditions {
		normal, err := Rule{scope: Segment, conditions: []condition{c}}.ConditionsJSON()
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(normal, &raw); err != nil {
			return nil, err
		}
		list = append(list, Single{Type: c.kind, JSON: raw[0]})
	}
	return list, nil
}
