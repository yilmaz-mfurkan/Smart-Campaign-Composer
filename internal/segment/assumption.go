package segment

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Assumption is a value of a rule that the marketer did not write.
type Assumption struct {
	Condition string `json:"condition"`
	Field     string `json:"field"`
	Value     any    `json:"value"`
}

// Equal compares by meaning: a number is a float64 after it was stored as JSON.
func (a Assumption) Equal(other Assumption) bool {
	return a.Condition == other.Condition && a.Field == other.Field && fmt.Sprint(a.Value) == fmt.Sprint(other.Value)
}

// Assumptions returns the values of a rule that are not in the texts of the
// marketer. For "added to cart but did not buy", every period is an assumption.
//
// The LLM is not asked for this, because it could forget one. The search is
// strict: "son 1 ay" does not contain 30 days, so our reading of it is listed.
// Listing too much costs a look, and listing too little hides a guess.
func (r Rule) Assumptions(texts ...string) (list []Assumption) {
	var days, amounts []kurus
	texts = slices.Clone(texts) // with texts..., the slice belongs to the caller
	for i, text := range texts {
		texts[i] = cityKey(text)
		d, a := numbers(texts[i])
		days, amounts = append(days, d...), append(amounts, a...)
	}
	for _, c := range r.conditions {
		add := func(field string, value any) {
			list = append(list, Assumption{Condition: c.kind, Field: field, Value: value})
		}
		for _, name := range c.cities {
			if !slices.ContainsFunc(texts, func(text string) bool { return mentionsCity(text, name) }) {
				add("in", name)
			}
		}
		if c.withinDays != 0 && !slices.Contains(days, kurus(c.withinDays)*100) {
			add("within_days", c.withinDays)
		}
		if c.min != nil && !slices.Contains(amounts, *c.min) {
			add("min", c.min.String())
		}
		if c.max != nil && !slices.Contains(amounts, *c.max) {
			add("max", c.max.String())
		}
	}
	return list
}

var (
	anyNumber     = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	percentBefore = regexp.MustCompile(`(?:%|yuzde)\s?$`)
	percentAfter  = regexp.MustCompile(`^\s?(?:%|percent)`)
	dayAfter      = regexp.MustCompile(`^[\s-]?(?:gun|day)`)
	thousandAfter = regexp.MustCompile(`^\s?bin(?:[^\p{L}]|$)`)
)

// numbers returns the numbers of a text that count days, and all others that are
// not a percentage. Both are in hundredths.
func numbers(text string) (days, others []kurus) {
	for _, at := range anyNumber.FindAllStringIndex(text, -1) {
		before, after := text[:at[0]], text[at[1]:]
		n, ok := writtenNumber(text[at[0]:at[1]])
		switch {
		case !ok || percentBefore.MatchString(before) || percentAfter.MatchString(after):
		case dayAfter.MatchString(after):
			days = append(days, n)
		case thousandAfter.MatchString(after):
			others = append(others, n*1000)
		default:
			others = append(others, n)
		}
	}
	return days, others
}

// writtenNumber reads 1000, 1.000, 1,000.50 and 1.000,50. One or two digits after
// the last separator are decimals.
func writtenNumber(text string) (n kurus, ok bool) {
	decimals := ""
	if last := strings.LastIndexAny(text, ".,"); last >= 0 && len(text)-last-1 <= 2 {
		text, decimals = text[:last], text[last+1:]
	}
	digits := strings.NewReplacer(".", "", ",", "").Replace(text) + (decimals + "00")[:2]
	value, err := strconv.ParseInt(digits, 10, 64)
	return kurus(value), err == nil && kurus(value) <= maxSpent
}

// mentionsCity looks for a whole word, because "karşılama" is not Kars. Only the
// most common endings are known: "Vanda", "Vandan", "Vanlı".
func mentionsCity(text, name string) bool {
	word := regexp.MustCompile(`(?:^|[^\p{L}])` + regexp.QuoteMeta(cityKey(name)) + `(?:[dt][ae](?:n|ki\p{L}*)?|l[iu]\p{L}*)?(?:[^\p{L}]|$)`)
	return word.MatchString(text)
}

// Cities returns the cities a text mentions, sorted as in the list of provinces.
func Cities(text string) (cities []string) {
	text = cityKey(text)
	for _, name := range provinces {
		if mentionsCity(text, name) {
			cities = append(cities, name)
		}
	}
	return cities
}
