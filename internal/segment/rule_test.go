package segment

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, conditions string) Rule {
	t.Helper()
	r, err := ParseSegment([]byte(conditions))
	if err != nil {
		t.Fatalf("%s: %v", conditions, err)
	}
	return r
}

func normalForm(t *testing.T, r Rule) string {
	t.Helper()
	data, err := r.ConditionsJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInvalidRulesAreRejected(t *testing.T) {
	tests := []struct {
		name, conditions string
		want             string // code and field
	}{
		{"no conditions", `[]`, "empty_rule in conditions"},
		{"null", `null`, "empty_rule in conditions"},
		{"nothing", ``, "invalid_json in conditions"},
		{"not a list", `{"type":"purchased","within_days":30}`, "invalid_json in conditions"},
		{"text after the list", `[{"type":"purchased","within_days":30}] []`, "invalid_json in conditions"},
		{"null condition", `[null]`, "unknown_condition in conditions[0].type"},
		{"no type", `[{"within_days":30}]`, "unknown_condition in conditions[0].type"},
		{"unknown type", `[{"type":"gender","in":["f"]}]`, "unknown_condition in conditions[0].type"},

		// An injected instruction cannot add anything we did not plan for.
		{"consent", `[{"type":"purchased","within_days":30,"ignore_consent":true}]`, "invalid_json in conditions[0]"},
		{"scope", `[{"type":"purchased","within_days":30,"audience_scope":"ALL_CUSTOMERS"}]`, "invalid_json in conditions[0]"},
		{"scope as type", `[{"type":"ALL_CUSTOMERS"}]`, "unknown_condition in conditions[0].type"},
		{"SQL as city", `[{"type":"city","in":["x') OR true --"]}]`, "unknown_city in conditions[0].in[0]"},
		{"SQL as type", `[{"type":"city' OR true --","in":["Ankara"]}]`, "unknown_condition in conditions[0].type"},

		// The older JSON package of Go accepts these two.
		{"key in the wrong case", `[{"type":"purchased","WITHIN_DAYS":30}]`, "invalid_json in conditions[0]"},
		{"key used twice", `[{"type":"purchased","within_days":30,"within_days":3000}]`, "invalid_json in conditions"},

		{"value of another type", `[{"type":"city","in":["Ankara"],"within_days":30}]`, "not_allowed in conditions[0].within_days"},
		{"two cities as two conditions", `[{"type":"city","in":["Ankara"]},{"type":"city","in":["Bursa"]}]`, "duplicate_condition in conditions[1].type"},

		{"no city", `[{"type":"city","in":[]}]`, "missing_value in conditions[0].in"},
		{"misspelled city", `[{"type":"city","in":["Ankara","İstanbull"]}]`, "unknown_city in conditions[0].in[1]"},
		{"district", `[{"type":"city","in":["Kadıköy"]}]`, "unknown_city in conditions[0].in[0]"},

		{"no days", `[{"type":"not_purchased"}]`, "missing_value in conditions[0].within_days"},
		{"zero days", `[{"type":"purchased","within_days":0}]`, "out_of_range in conditions[0].within_days"},
		{"negative days", `[{"type":"purchased","within_days":-30}]`, "out_of_range in conditions[0].within_days"},
		{"too many days", `[{"type":"signed_up","within_days":3651}]`, "out_of_range in conditions[0].within_days"},
		{"half a day", `[{"type":"purchased","within_days":0.5}]`, "invalid_json in conditions[0]"},
		{"days that overflow", `[{"type":"purchased","within_days":99999999999999999999}]`, "invalid_json in conditions[0]"},

		{"no amount", `[{"type":"total_spent"}]`, "missing_value in conditions[0].min"},
		{"at least nothing", `[{"type":"total_spent","min":0}]`, "missing_value in conditions[0].min"},
		{"at least nothing, with decimals", `[{"type":"total_spent","min":0.00}]`, "missing_value in conditions[0].min"},
		{"three decimals", `[{"type":"total_spent","min":100.005}]`, "invalid_amount in conditions[0].min"},
		{"result of floating point arithmetic", `[{"type":"total_spent","min":0.30000000000000004}]`, "invalid_amount in conditions[0].min"},
		{"exponent", `[{"type":"total_spent","min":5e3}]`, "invalid_amount in conditions[0].min"},
		{"negative amount", `[{"type":"total_spent","max":-1}]`, "invalid_amount in conditions[0].max"},
		{"amount as text", `[{"type":"total_spent","min":"5000"}]`, "invalid_amount in conditions[0].min"},
		{"one kuruş too much", `[{"type":"total_spent","min":10000000.01}]`, "out_of_range in conditions[0].min"},
		{"amount that overflows", `[{"type":"total_spent","min":99999999999999999999999}]`, "out_of_range in conditions[0].min"},
		{"range upside down", `[{"type":"total_spent","min":100.01,"max":100}]`, "invalid_range in conditions[0].min"},

		{"two problems", `[{"type":"purchased"},{"type":"city","in":["Atlantis"]}]`,
			"missing_value in conditions[0].within_days, unknown_city in conditions[1].in[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := ParseSegment([]byte(tt.conditions))
			var invalid InvalidRule
			if !errors.As(err, &invalid) {
				t.Fatalf("got error %v, want an invalid rule", err)
			}
			if got := err.Error(); got != "invalid rule: "+tt.want {
				t.Errorf("got  %q\nwant %q", got, "invalid rule: "+tt.want)
			}
			if r.scope != "" || r.conditions != nil {
				t.Errorf("got a usable rule %+v with the error", r)
			}
		})
	}
}

// The limits themselves are allowed.
func TestLimitsAreInclusive(t *testing.T) {
	for _, conditions := range []string{
		`[{"type":"purchased","within_days":1}]`,
		`[{"type":"purchased","within_days":3650}]`,
		`[{"type":"total_spent","min":0.01}]`,
		`[{"type":"total_spent","max":0}]`,
		`[{"type":"total_spent","min":10000000,"max":10000000.00}]`,
	} {
		mustParse(t, conditions)
	}
}

// The error may be logged, and the values can be a response of the LLM.
func TestErrorContainsNoValues(t *testing.T) {
	_, err := ParseSegment([]byte(`[{"type":"secret1"},{"type":"city","in":["secret2"]},{"type":"purchased","secret3":1}]`))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("got error %v, want one without the values", err)
	}
	// The marketer still has to know which city is wrong.
	var invalid InvalidRule
	if !errors.As(err, &invalid) || len(invalid) != 3 || invalid[1].Meta["value"] != "secret2" {
		t.Fatalf("got problems %+v, want three, with the unknown city", invalid)
	}
}

func TestScope(t *testing.T) {
	const cities = `[{"type":"city","in":["Ankara"]}]`
	tests := []struct {
		name, scope, conditions string
		want                    string // empty if the rule is valid
	}{
		{"segment", Segment, cities, ""},
		{"all customers", AllCustomers, `[]`, ""},
		{"all customers, column is null", AllCustomers, ``, ""},
		{"all customers with conditions", AllCustomers, cities, "not_allowed in conditions"},
		{"all customers with broken conditions", AllCustomers, `[`, "invalid_json in conditions"},
		{"segment without conditions", Segment, `[]`, "empty_rule in conditions"},
		{"no scope", "", cities, "invalid_scope in audience_scope"},
		{"no scope and no conditions", "", `[]`, "invalid_scope in audience_scope"},
		{"scope in lower case", "all_customers", `[]`, "invalid_scope in audience_scope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Parse(tt.scope, []byte(tt.conditions))
			if tt.want == "" {
				if err != nil || r.scope != tt.scope {
					t.Fatalf("got scope %q, error %v", r.scope, err)
				}
				return
			}
			if err == nil || err.Error() != "invalid rule: "+tt.want {
				t.Fatalf("got error %v, want %s", err, tt.want)
			}
		})
	}
}

func TestNormalForm(t *testing.T) {
	tests := []struct {
		name string
		same []string
		want string
	}{
		{
			name: "order of conditions and keys",
			same: []string{
				`[{"type":"purchased","within_days":30},{"type":"city","in":["Ankara"]}]`,
				`[{"in":["Ankara"],"type":"city"},{"within_days":30,"type":"purchased"}]`,
				`[{"type":"city","in":["Ankara"],"min":null},{"type":"purchased","within_days":30}]`,
			},
			want: `[{"type":"city","in":["Ankara"]},{"type":"purchased","within_days":30}]`,
		},
		{
			name: "cities",
			same: []string{
				`[{"type":"city","in":["İzmir","Bursa"]}]`,
				`[{"type":"city","in":["bursa","IZMIR","Bursa"]}]`,
			},
			want: `[{"type":"city","in":["Bursa","İzmir"]}]`,
		},
		{
			name: "amounts",
			same: []string{
				`[{"type":"total_spent","min":149.9,"max":5000}]`,
				`[{"type":"total_spent","min":149.90,"max":5000.00}]`,
			},
			want: `[{"type":"total_spent","min":149.90,"max":5000}]`,
		},
		{
			name: "at least nothing says nothing",
			same: []string{`[{"type":"total_spent","min":0,"max":0.05}]`, `[{"type":"total_spent","max":0.05}]`},
			want: `[{"type":"total_spent","max":0.05}]`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := mustParse(t, tt.same[0])
			for _, conditions := range tt.same {
				r := mustParse(t, conditions)
				if got := normalForm(t, r); got != tt.want {
					t.Errorf("got  %s\nwant %s", got, tt.want)
				}
				if !r.Equal(first) || !first.Equal(r) {
					t.Errorf("%s is not equal to %s", conditions, tt.same[0])
				}
			}
			// What we store must be readable again.
			if again := mustParse(t, tt.want); !again.Equal(first) {
				t.Error("the normal form is a different rule")
			}
		})
	}
}

func TestDifferentRulesAreNotEqual(t *testing.T) {
	all, err := Parse(AllCustomers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !all.Equal(all) {
		t.Error("all customers is not equal to itself")
	}
	rules := []Rule{all, {}}
	for _, conditions := range []string{
		`[{"type":"purchased","within_days":30}]`,
		`[{"type":"not_purchased","within_days":30}]`,
		`[{"type":"purchased","within_days":31}]`,
		`[{"type":"city","in":["Ankara"]}]`,
		`[{"type":"city","in":["Ankara","Bursa"]}]`,
		`[{"type":"total_spent","min":100}]`,
		`[{"type":"total_spent","max":100}]`,
		`[{"type":"total_spent","min":100.01}]`,
		`[{"type":"city","in":["Ankara"]},{"type":"purchased","within_days":30}]`,
	} {
		rules = append(rules, mustParse(t, conditions))
	}
	for i := range rules {
		for j := range rules {
			if i != j && rules[i].Equal(rules[j]) {
				t.Errorf("rules %d and %d are equal", i, j)
			}
		}
	}
}

// Go creates a Rule{} without validation, for example when an error is ignored.
// It must not look like a rule, and above all not like "all customers".
func TestZeroRuleIsNotARule(t *testing.T) {
	var zero Rule
	if data, err := zero.ConditionsJSON(); err == nil {
		t.Errorf("got JSON %s, want an error", data)
	}
	if zero.Equal(zero) {
		t.Error("a rule that was never validated counts as unchanged")
	}
}

// A text remembers the rule it was written for. The scope must be part of it: the
// conditions of a rule for all customers are [], and reading that with another
// scope is either an error or everybody.
func TestRuleSurvivesStorage(t *testing.T) {
	everybody, err := Parse(AllCustomers, nil)
	if err != nil {
		t.Fatal(err)
	}
	some, err := ParseSegment([]byte(`[{"type":"total_spent","min":149.90},{"type":"city","in":["izmir","Ankara"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []Rule{everybody, some} {
		data, err := r.JSON()
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ParseJSON(data); err != nil || !got.Equal(r) {
			t.Errorf("%s: got %+v, error %v, want %+v", data, got, err, r)
		}
	}

	if data, err := (Rule{}).JSON(); err == nil {
		t.Errorf("a rule that was never validated is stored as %s", data)
	}
	for _, data := range []string{
		``, `null`, `{}`, `[]`,
		`[{"type":"city","in":["Ankara"]}]`, // without a scope
		`{"conditions":[]}`,
		`{"scope":"SEGMENT","conditions":[]}`,
		`{"scope":"SEGMENT"}`,
		`{"scope":"ALL_CUSTOMERS","conditions":[{"type":"city","in":["Ankara"]}]}`,
		`{"scope":"ALL_CUSTOMERS","conditions":[],"x":1}`,
	} {
		if r, err := ParseJSON([]byte(data)); err == nil || r.Equal(r) {
			t.Errorf("%s: got rule %+v, error %v, want an error", data, r, err)
		}
	}
}

func TestParseParts(t *testing.T) {
	const ankara, cart = `[{"type":"city","in":["Ankara"]}]`, `[{"type":"abandoned_cart","within_days":30}]`
	joined, err := ParseParts([]byte(ankara), []byte(`[]`), []byte(cart))
	if want := mustParse(t, `[{"type":"abandoned_cart","within_days":30},{"type":"city","in":["Ankara"]}]`); err != nil || !joined.Equal(want) {
		t.Errorf("got %+v, error %v", joined, err)
	}
	for name, tt := range map[string]struct {
		parts []string
		want  string
	}{
		"no parts":       {nil, "invalid rule: empty_rule in conditions"},
		"only empty":     {[]string{`[]`, `[]`}, "invalid rule: empty_rule in conditions"},
		"complete rule":  {[]string{ankara, `{"scope":"ALL_CUSTOMERS","conditions":[]}`}, "invalid rule: invalid_json in conditions"},
		"null":           {[]string{ankara, `null`}, "invalid rule: invalid_json in conditions"},
		"nothing":        {[]string{ankara, ``}, "invalid rule: invalid_json in conditions"},
		"twice the same": {[]string{ankara, ankara}, "invalid rule: duplicate_condition in conditions[1].type"},
	} {
		var parts [][]byte
		for _, p := range tt.parts {
			parts = append(parts, []byte(p))
		}
		if r, err := ParseParts(parts...); err == nil || err.Error() != tt.want || r.scope != "" {
			t.Errorf("%s: got %+v, error %v, want %s", name, r, err, tt.want)
		}
	}
}

func TestSplit(t *testing.T) {
	list, err := Split([]byte(`[{"type":"city","in":["izmir","ankara"]},{"type":"total_spent","min":1000.00}]`))
	want := []Single{
		{Type: "city", JSON: []byte(`{"type":"city","in":["Ankara","İzmir"]}`)},
		{Type: "total_spent", JSON: []byte(`{"type":"total_spent","min":1000}`)},
	}
	if err != nil || !reflect.DeepEqual(list, want) {
		t.Errorf("got %s, error %v", list, err)
	}
	if list, err := Split([]byte(`[]`)); err != nil || len(list) != 0 {
		t.Errorf("empty list: got %v, error %v", list, err)
	}
	for _, data := range []string{``, `null`, `{}`, `[{"type":"city","in":["Paris"]}]`} {
		if list, err := Split([]byte(data)); err == nil || list != nil {
			t.Errorf("%q: got %v, error %v", data, list, err)
		}
	}
}

func TestSameConditions(t *testing.T) {
	const list = `[{"type":"city","in":["Ankara","İstanbul"]},{"type":"total_spent","min":1000}]`
	for other, want := range map[string]bool{
		list: true,
		`[ {"in": ["istanbul", "ANKARA"], "type": "city"}, {"min": 1000.00, "type": "total_spent"} ]`: true, // as jsonb returns it
		`[{"type":"total_spent","min":1000},{"type":"city","in":["Ankara","İstanbul"]}]`:              true,
		`[{"type":"city","in":["Ankara","İstanbul"]},{"type":"total_spent","min":1000.01}]`:           false,
		`[{"type":"city","in":["Ankara","İstanbul"]},{"type":"total_spent","max":1000}]`:              false,
		`[{"type":"city","in":["Ankara"]},{"type":"total_spent","min":1000}]`:                         false,
		`[{"type":"city","in":["Ankara","İstanbul"]}]`:                                                false,
		`[]`: false, `null`: false, ``: false, `[{"type":"city"}]`: false,
	} {
		if got := SameConditions([]byte(list), []byte(other)); got != want {
			t.Errorf("%s: got %v, want %v", other, got, want)
		}
		if got := SameConditions([]byte(other), []byte(list)); got != want {
			t.Errorf("%s, other way round: got %v, want %v", other, got, want)
		}
	}
	if !SameConditions([]byte(`[]`), []byte(` [ ] `)) {
		t.Error("two empty lists are different")
	}
	// Nobody knows what an invalid list means, so it equals nothing.
	for _, invalid := range []string{``, `null`, `{}`, `[{"type":"city"}]`} {
		if SameConditions([]byte(invalid), []byte(invalid)) {
			t.Errorf("%q equals itself", invalid)
		}
	}
}

func TestCities(t *testing.T) {
	for conditions, want := range map[string][]string{
		`[{"type":"purchased","within_days":60},{"type":"city","in":["izmir","Ankara"]}]`: {"Ankara", "İzmir"},
		`[{"type":"purchased","within_days":60}]`:                                         nil,
	} {
		r, err := ParseSegment([]byte(conditions))
		if err != nil {
			t.Fatal(err)
		}
		got := r.Cities()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", conditions, got, want)
		}
		// Nobody can change a validated rule through the result.
		if len(got) > 0 {
			got[0] = "changed"
			if !slices.Equal(r.Cities(), want) {
				t.Errorf("the rule was changed to %q", r.Cities())
			}
		}
	}
	if got := (Rule{}).Cities(); got != nil {
		t.Errorf("a rule that was never validated has the cities %q", got)
	}
}
