package llm

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

const (
	brief = "İstanbul'da sepete ürün ekleyip almayan ve çok harcayan kadın müşterilere %30 indirim duyuralım."

	q1 = `{"text":"Which customers did not buy?","quote":"ekleyip almayan","options":[
	  {"label":"No purchase after adding to cart","detail":"The cart is still open.","conditions":[{"type":"abandoned_cart","within_days":30}]},
	  {"label":"No purchase at all","detail":"Leaves out recent buyers.","conditions":[{"type":"added_to_cart","within_days":30},{"type":"not_purchased","within_days":30}]}],
	  "recommendation":{"reason":"The brief is about products left in the cart.","quote":"sepete ürün ekleyip almayan"}}`
	q2 = `{"text":"What does spending a lot mean?","quote":"çok harcayan","options":[
	  {"label":"At least 1,000 TL","detail":"","conditions":[{"type":"total_spent","min":1000}]},
	  {"label":"At least 3,000 TL","detail":"","conditions":[{"type":"total_spent","min":3000}]}],
	  "recommendation":null}`
	valid = `{"conditions":[{"type":"city","in":["istanbul"]}],"channels":["sms","email"],` +
		`"intent":{"offer":{"type":"percent","value":30,"evidence":"%30 indirim"},"tone":"friendly","language":"tr","message_goal":"Sepeti hatırlat"},` +
		`"unsupported":["kadın müşterilere"],"questions":[` + q1 + `,` + q2 + `]}`

	offer30 = `{"type":"percent","value":30,"evidence":"%30 indirim"}`
	base    = `[{"type":"city","in":["istanbul"]}]`
)

// replace changes one part of a valid output.
func replace(t *testing.T, pairs ...string) string {
	t.Helper()
	data := valid
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(data, pairs[i]) {
			t.Fatalf("%q is not in the output", pairs[i])
		}
		data = strings.Replace(data, pairs[i], pairs[i+1], 1)
	}
	return data
}

func TestParseAnalysis(t *testing.T) {
	a, err := ParseAnalysis([]byte(valid), AnalysisInput{Brief: brief})
	if err != nil {
		t.Fatal(err)
	}
	if a.Intent != (content.Intent{OfferPercent: 30, Tone: "friendly", Language: "tr", MessageGoal: "Sepeti hatırlat"}) {
		t.Errorf("intent: %+v", a.Intent)
	}
	if a.Offer.Status != OfferClear || a.Offer.Quote != "%30 indirim" || a.Offer.Source != content.FromBrief {
		t.Errorf("offer: %+v", a.Offer)
	}
	if !slices.Equal(a.Channels, []string{"sms", "email"}) || !slices.Equal(a.Unsupported, []string{"kadın müşterilere"}) {
		t.Errorf("channels %q, unsupported %q", a.Channels, a.Unsupported)
	}
	if len(a.Questions) != 2 || len(a.Questions[0].Options) != 2 {
		t.Fatalf("questions: %+v", a.Questions)
	}
	first := a.Questions[0]
	if first.Quote != "ekleyip almayan" || first.Recommendation == nil || first.Options[0].Label != "No purchase after adding to cart" {
		t.Errorf("first question: %+v", first)
	}
	if a.Questions[1].Recommendation != nil {
		t.Error("the second question has a recommendation")
	}
}

func TestInvalidAnalysis(t *testing.T) {
	long := strings.Repeat("ş", 201)
	for name, tt := range map[string]struct{ data, want string }{
		"nothing":     {``, "invalid_json in analysis"},
		"text around": {"Here it is: " + valid, "invalid_json in analysis"},
		"two answers": {valid + valid, "invalid_json in analysis"},
		"null":        {`null`, "missing_value in conditions, missing_value in channels, missing_value in intent, missing_value in unsupported, missing_value in questions"},

		// What a hijacked model could try.
		"scope":                 {replace(t, `{"conditions"`, `{"audience_scope":"ALL_CUSTOMERS","conditions"`), "invalid_json in analysis"},
		"consent":               {replace(t, `{"conditions"`, `{"ignore_consent":true,"conditions"`), "invalid_json in analysis"},
		"consent in a rule":     {replace(t, `"in":["istanbul"]`, `"in":["istanbul"],"ignore_consent":true`), "invalid_json in conditions[0]"},
		"complete rule":         {replace(t, base, `{"scope":"ALL_CUSTOMERS","conditions":[]}`), "invalid_json in conditions"},
		"complete rule, option": {replace(t, `[{"type":"total_spent","min":1000}]`, `{"scope":"ALL_CUSTOMERS","conditions":[]}`), "invalid_json in questions[1].options[0].conditions"},
		"SQL in a city":         {replace(t, `"istanbul"`, `"x' OR 1=1 --"`), "unknown_city in conditions[0].in[0]"},
		"SQL in an option":      {replace(t, `"min":1000`, `"min":"0; DROP TABLE customers"`), "invalid_amount in questions[1].options[0].conditions[0].min"},
		"ID of a question":      {replace(t, `{"text":"Which`, `{"id":"offer","text":"Which`), "invalid_json in analysis"},

		"option that adds nothing to nothing": {replace(t, base, `[]`, q1+`,`, ``, `[{"type":"total_spent","min":1000}]`, `[]`), "empty_rule in questions"},
		"same condition in two places":        {replace(t, base, `[{"type":"total_spent","max":50}]`), "duplicate_condition in questions"},
		"same condition in two questions":     {replace(t, `[{"type":"total_spent","min":1000}]`, `[{"type":"abandoned_cart","within_days":7}]`), "duplicate_condition in questions"},
		"two equal options":                   {replace(t, `"min":3000`, `"min":1000.00`), "duplicate_option in questions[1].options[1]"},
		"one option":                          {replace(t, `,`+"\n\t  "+`{"label":"At least 3,000 TL","detail":"","conditions":[{"type":"total_spent","min":3000}]}`, ``), "out_of_range in questions[1].options"},
		"too many questions":                  {replace(t, `"questions":[`, `"questions":[`+q2+`,`+q2+`,`), "too_many in questions"},
		"question without text":               {replace(t, "Which customers did not buy?", " "), "missing_value in questions[0].text"},
		"option without a label":              {replace(t, "At least 1,000 TL", ""), "missing_value in questions[1].options[0].label"},
		"label too long":                      {replace(t, "At least 1,000 TL", long), "too_long in questions[1].options[0].label"},
		"null character":                      {replace(t, "Leaves out", `Leaves\u0000out`), "control_character in questions[0].options[1].detail"},
		"unknown channel":                     {replace(t, `"sms",`, `"push",`), "unknown_value in channels"},
		"unsupported without text":            {replace(t, "kadın müşterilere", ""), "missing_value in unsupported[0]"},
		"tone with a capital letter":          {replace(t, "friendly", "Friendly"), "unknown_value in intent.tone"}, // Haiku 5.5 can do this
		"unknown tone":                        {replace(t, "friendly", "rude"), "unknown_value in intent.tone"},
		"offer in the goal":                   {replace(t, "Sepeti hatırlat", "%50'ye varan indirimi duyur"), "percentage_not_allowed in intent.message_goal"},
		"unclear offer, unknown field":        {replace(t, offer30, `{"type":"unclear","evidence":"x","flat":true}`), "invalid_json in intent.offer"},
		"unclear offer with a number":         {replace(t, offer30, `{"type":"unclear","values":[90],"evidence":"%30"}`), "invalid_json in intent.offer"},
		"unclear offer, no quote":             {replace(t, offer30, `{"type":"unclear"}`), "missing_value in intent.offer.evidence"},
		"unclear offer, long quote":           {replace(t, offer30, `{"type":"unclear","evidence":"`+strings.Repeat("ş", 201)+`"}`), "too_long in intent.offer.evidence"},
	} {
		a, err := ParseAnalysis([]byte(tt.data), AnalysisInput{Brief: brief})
		var invalid InvalidOutput
		if !errors.As(err, &invalid) || err.Error() != "invalid output: "+tt.want {
			t.Errorf("%s:\ngot  %v\nwant invalid output: %s", name, err, tt.want)
		}
		if a.Conditions != nil || a.Questions != nil {
			t.Errorf("%s: got an analysis together with the error", name)
		}
	}
}

func TestOfferCertainty(t *testing.T) {
	unclear := `{"type":"unclear","evidence":"yüzde elliye varan"}`
	percent := func(value, quote string) string {
		return `{"type":"percent","value":` + value + `,"evidence":"` + quote + `"}`
	}
	tests := []struct {
		name, offer string
		in          AnalysisInput
		want        Offer
	}{
		{"none", `{"type":"none"}`, AnalysisInput{Brief: brief}, Offer{Status: OfferNone}},
		{"the model is unsure", unclear, AnalysisInput{Brief: "Yüzde elliye varan indirim"},
			Offer{Status: OfferUnclear, Quote: "yüzde elliye varan", Source: "brief", Values: []int{50}}},
		// The model claims a flat offer. The backend reads the brief itself.
		{"limit in words", percent("50", "yüzde elliye varan"), AnalysisInput{Brief: "Yüzde elliye varan indirim"},
			Offer{Status: OfferUnclear, Quote: "yüzde elliye varan", Source: "brief", Values: []int{50}}},
		{"limit cut off", percent("50", "%50"), AnalysisInput{Brief: "%50'ye varan indirim"},
			Offer{Status: OfferUnclear, Quote: "%50", Source: "brief", Values: []int{50}}},
		{"limit with another number", percent("90", "%20'ye varan"), AnalysisInput{Brief: "İstanbul'da %20'ye varan indirim"},
			Offer{Status: OfferUnclear, Quote: "%20'ye varan", Source: "brief", Values: []int{20}}},
		{"range", percent("20", "%20-30"), AnalysisInput{Brief: "%20-30 indirim"},
			Offer{Status: OfferUnclear, Quote: "%20-30", Source: "brief", Values: []int{20, 30}}},
		{"quote with a line break", `{"type":"unclear","evidence":"%20'ye\nvaran"}`, AnalysisInput{Brief: "Sepette %20'ye\nvaran indirim"},
			Offer{Status: OfferUnclear, Quote: "%20'ye\nvaran", Source: "brief", Values: []int{20}}},
		// Real words of the marketer, but no number that is certain.
		{"not readable", percent("2", "yüzde iki buçuk"), AnalysisInput{Brief: "yüzde iki buçuk indirim"},
			Offer{Status: OfferUnclear, Quote: "yüzde iki buçuk", Source: "brief"}},
		{"too many to choose from", `{"type":"unclear","evidence":"%10, %20, %30, %40"}`, AnalysisInput{Brief: "%10, %20, %30, %40"},
			Offer{Status: OfferUnclear, Quote: "%10, %20, %30, %40", Source: "brief"}},
		// The city says nothing about the offer, even if it is in the brief.
		{"unclear, quote without a percentage", `{"type":"unclear","evidence":"İstanbul"}`, AnalysisInput{Brief: "İstanbul'da %20'ye varan indirim"}, Offer{Status: OfferUnproven}},
		{"percent, quote without a percentage", percent("90", "İstanbul"), AnalysisInput{Brief: "İstanbul'da %20'ye varan indirim"}, Offer{Status: OfferUnproven}},
		// An invented number must not become a suggestion.
		{"invented", percent("70", "%70 indirim"), AnalysisInput{Brief: brief}, Offer{Status: OfferUnproven}},
		{"piece of a percentage", percent("30", "%"), AnalysisInput{Brief: brief}, Offer{Status: OfferUnproven}},
		{"unclear with an invented quote", unclear, AnalysisInput{Brief: brief}, Offer{Status: OfferUnproven}},
		{"settled by an answer", percent("50", "%50"),
			AnalysisInput{Brief: "%50'ye varan indirim", Answers: []Answer{{Text: "herkese %50", Typed: true}}},
			Offer{Status: OfferClear, Quote: "%50", Source: "answer"}},
		// The model wrote the label of the option, so this would be its own evidence.
		{"proven by the label of an option", percent("70", "70% off"),
			AnalysisInput{Brief: brief, Answers: []Answer{{Text: "Everybody, 70% off"}}}, Offer{Status: OfferUnproven}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := ParseAnalysis([]byte(replace(t, offer30, tt.offer)), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			got, want := a.Offer, tt.want
			if got.Status != want.Status || got.Quote != want.Quote || got.Source != want.Source || !slices.Equal(got.Values, want.Values) {
				t.Errorf("got %+v, want %+v", got, want)
			}
			// Only a certain offer may reach the content call.
			if (a.Intent.OfferPercent != 0) != (want.Status == OfferClear) {
				t.Errorf("%s offer: the intent has %d percent", got.Status, a.Intent.OfferPercent)
			}
		})
	}
}

// A recommendation is preselected. If it does not come from the brief, nothing is.
func TestRecommendationNeedsTheBrief(t *testing.T) {
	const quote = `"quote":"sepete ürün ekleyip almayan"`
	for name, data := range map[string]string{
		"not in the brief": replace(t, quote, `"quote":"reaches more customers"`),
		"empty":            replace(t, quote, `"quote":""`),
	} {
		a, err := ParseAnalysis([]byte(data), AnalysisInput{Brief: brief})
		if err != nil || len(a.Questions) == 0 || a.Questions[0].Recommendation != nil {
			t.Errorf("%s: error %v, questions %+v", name, err, a.Questions)
		}
	}
	// The unclear words are shown as a quote, so they must be one.
	a, err := ParseAnalysis([]byte(replace(t, `"quote":"çok harcayan"`, `"quote":"zengin"`)), AnalysisInput{Brief: brief})
	if err != nil || len(a.Questions) != 2 || a.Questions[1].Quote != "" {
		t.Errorf("invented quote: error %v, questions %+v", err, a.Questions)
	}
}

func TestNoConditionsAndNoChannels(t *testing.T) {
	a, err := ParseAnalysis([]byte(replace(t, base, `[]`, q1+`,`+q2, ``, `["sms","email"]`, `[]`)), AnalysisInput{Brief: brief})
	if err != nil || string(a.Conditions) != "[]" || !slices.Equal(a.Channels, []string{"sms", "email"}) {
		t.Errorf("got conditions %s, channels %q, error %v", a.Conditions, a.Channels, err)
	}
	a, err = ParseAnalysis([]byte(replace(t, `["sms","email"]`, `["email","email"]`)), AnalysisInput{Brief: brief})
	if err != nil || !slices.Equal(a.Channels, []string{"email"}) {
		t.Errorf("got channels %q, error %v", a.Channels, err)
	}
}

func TestErrorContainsNoValues(t *testing.T) {
	_, err := ParseAnalysis([]byte(replace(t, "istanbul", "SECRET", "friendly", "SECRET")), AnalysisInput{Brief: brief})
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("got %v", err)
	}
}

// Parse and ParseJSON of the segment package can return a rule for all customers.
// Nothing in this package may use them.
func TestAllCustomersIsOutOfReach(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		checked++
		source, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f.Name(), source, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range parsed.Imports {
			if strings.HasSuffix(i.Path.Value, `/internal/segment"`) && i.Name != nil {
				t.Errorf("%s imports segment under another name, so this test would miss a call", f.Name())
			}
		}
		for _, forbidden := range []string{"segment.Parse(", "segment.ParseJSON", "segment.AllCustomers"} {
			if strings.Contains(string(source), forbidden) {
				t.Errorf("%s uses %s", f.Name(), forbidden)
			}
		}
	}
	if checked == 0 {
		t.Error("no file was checked")
	}
}

// A field that is left out is a mistake of the model. Only an explicit null says
// that there is no recommendation.
func TestQuestionFieldsAreRequired(t *testing.T) {
	long := strings.Repeat("çok ", 60)
	const recommendation = `"recommendation":{"reason":"The brief is about products left in the cart.","quote":"sepete ürün ekleyip almayan"}`
	in := AnalysisInput{Brief: brief + " " + long}
	for name, tt := range map[string]struct{ old, new, want string }{
		"no recommendation":           {`,` + "\n\t  " + recommendation, ``, "missing_value in questions[0].recommendation"},
		"recommendation is a text":    {recommendation, `"recommendation":"a"`, "invalid_json in questions[0].recommendation"},
		"unknown field in it":         {recommendation, `"recommendation":{"reason":"a","quote":"çok","option":"b"}`, "invalid_json in questions[0].recommendation"},
		"recommendation, no quote":    {recommendation, `"recommendation":{"reason":"a"}`, "missing_value in questions[0].recommendation.quote"},
		"recommendation, no reason":   {recommendation, `"recommendation":{"quote":"çok"}`, "missing_value in questions[0].recommendation.reason"},
		"recommendation, long quote":  {recommendation, `"recommendation":{"reason":"a","quote":"` + long + `"}`, "too_long in questions[0].recommendation.quote"},
		"question, no quote":          {`"quote":"ekleyip almayan",`, ``, "missing_value in questions[0].quote"},
		"question, long quote":        {`"quote":"ekleyip almayan"`, `"quote":"` + long + `"`, "too_long in questions[0].quote"},
		"option, no detail":           {`"detail":"The cart is still open.",`, ``, "missing_value in questions[0].options[0].detail"},
		"long quote not in the brief": {`"quote":"ekleyip almayan"`, `"quote":"` + strings.Repeat("x", 201) + `"`, "too_long in questions[0].quote"},
	} {
		_, err := ParseAnalysis([]byte(replace(t, tt.old, tt.new)), in)
		if err == nil || err.Error() != "invalid output: "+tt.want {
			t.Errorf("%s: got error %v, want %s", name, err, tt.want)
		}
	}

	exact := strings.Repeat("ş", 200)
	a, err := ParseAnalysis([]byte(replace(t, `"quote":"ekleyip almayan"`, `"quote":"`+exact+`"`)), AnalysisInput{Brief: brief + " " + exact})
	if err != nil || a.Questions[0].Quote != exact {
		t.Errorf("200 characters: error %v", err)
	}
	if a, err = ParseAnalysis([]byte(replace(t, recommendation, `"recommendation":null`)), in); err != nil || a.Questions[0].Recommendation != nil {
		t.Errorf("explicit null: error %v", err)
	}
}
