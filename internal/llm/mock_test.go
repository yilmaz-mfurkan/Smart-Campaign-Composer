package llm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// analyze runs the mock through the same parser as Claude.
func analyze(t *testing.T, in AnalysisInput) Analysis {
	t.Helper()
	reply, err := Mock{}.Analyze(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	a, err := ParseAnalysis(reply.JSON, in)
	if err != nil {
		t.Fatalf("%q: %v\n%s", in.Brief, err, reply.JSON)
	}
	return a
}

func wantConditions(t *testing.T, a Analysis, want string) {
	t.Helper()
	got, err := segment.ParseSegment(a.Conditions)
	if err != nil {
		t.Fatalf("conditions %s: %v", a.Conditions, err)
	}
	expected, err := segment.ParseSegment([]byte(want))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(expected) {
		t.Errorf("got %s, want %s", a.Conditions, want)
	}
}

func example(t *testing.T, title string) Example {
	t.Helper()
	for _, e := range Examples() {
		if e.Title == title {
			return e
		}
	}
	t.Fatalf("there is no example %q", title)
	return Example{}
}

func TestExamples(t *testing.T) {
	const cities = `{"type":"city","in":["Ankara","İzmir"]}`
	const last60 = `[` + cities + `,{"type":"purchased","within_days":60}]`
	if n := len(Examples()); n != 4 {
		t.Fatalf("got %d examples, want 4", n)
	}

	coffee := example(t, "New coffee collection")
	a := analyze(t, AnalysisInput{Brief: coffee.Brief})
	wantConditions(t, a, `[`+cities+`]`)
	if len(a.Questions) != 1 || a.Questions[0].Quote != "recently" || len(a.Questions[0].Options) != 3 {
		t.Fatalf("coffee: got questions %+v", a.Questions)
	}
	for i, want := range []string{"Last 60 days", "Last 30 days", "Last 90 days"} {
		if got := a.Questions[0].Options[i].Label; got != want {
			t.Errorf("option %d: got %q, want %q", i, got, want)
		}
	}
	// "Recently" does not speak for any of the three.
	if a.Questions[0].Recommendation != nil {
		t.Errorf("coffee: got recommendation %+v", a.Questions[0].Recommendation)
	}

	tasting := analyze(t, AnalysisInput{Brief: example(t, "Weekend tasting").Brief})
	wantConditions(t, tasting, last60)
	winter := analyze(t, AnalysisInput{Brief: example(t, "Winter brew guide").Brief})
	wantConditions(t, winter, last60)

	for name, tt := range map[string]struct {
		a        Analysis
		channels []string
	}{
		"coffee":  {a, []string{"sms", "email"}},
		"tasting": {tasting, []string{"sms", "email"}},
		"winter":  {winter, []string{"email"}},
	} {
		i := tt.a.Intent
		if i.OfferPercent != 15 || i.Language != "tr" || i.Tone != "friendly" || !slices.Equal(tt.a.Channels, tt.channels) {
			t.Errorf("%s: got intent %+v, channels %q", name, i, tt.a.Channels)
		}
		if name != "coffee" && len(tt.a.Questions) != 0 {
			t.Errorf("%s: got questions %+v", name, tt.a.Questions)
		}
	}
}

// The brief of the case can mean two audiences. A reminder about the cart speaks for
// the first one, so this example shows a recommendation.
func TestCartExample(t *testing.T) {
	e := example(t, "Abandoned cart reminder")
	if e.Brief != "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun." {
		t.Errorf("the brief is not the one of the case: %q", e.Brief)
	}
	a := analyze(t, AnalysisInput{Brief: e.Brief})
	wantConditions(t, a, `[{"type":"city","in":["İstanbul"]}]`)
	if a.Intent != (content.Intent{OfferPercent: 30, Tone: "friendly", Language: "tr", MessageGoal: "Sepete eklenen ürünleri hatırlat"}) || a.Offer.Quote != "%30" {
		t.Errorf("got intent %+v, offer %+v", a.Intent, a.Offer)
	}
	if !slices.Equal(a.Channels, []string{"sms", "email"}) || len(a.Unsupported) != 0 {
		t.Errorf("got channels %q, unsupported %q", a.Channels, a.Unsupported)
	}
	if len(a.Questions) != 1 || len(a.Questions[0].Options) != 2 {
		t.Fatalf("got questions %+v", a.Questions)
	}
	q := a.Questions[0]
	for i, want := range []string{
		`[{"type":"abandoned_cart","within_days":30}]`,
		`[{"type":"added_to_cart","within_days":30},{"type":"not_purchased","within_days":30}]`,
	} {
		if !segment.SameConditions(q.Options[i].Conditions, []byte(want)) {
			t.Errorf("option %d: got %s, want %s", i, q.Options[i].Conditions, want)
		}
	}
	if q.Quote != "alışveriş yapmayan" || q.Recommendation == nil || q.Recommendation.Quote != "indirim hatırlatması" {
		t.Errorf("got quote %q, recommendation %+v", q.Quote, q.Recommendation)
	}

	// Nothing is preselected unless the brief clearly asks for a reminder. Turkish
	// says "not" inside the word, so the start of a word proves nothing.
	for _, end := range []string{
		"duyuralım", "yaz ama sepeti hatırlatmayın", "sepeti hatırlatmadan indirim duyur", "indirim hatırlatması gönderme",
		"indirim hatırlatması göndermeyin", "indirim hatırlatması istemiyoruz", "hatırlatma değil, teşekkür mesajı gönder",
	} {
		other := analyze(t, AnalysisInput{Brief: "Sepetine ürün ekleyip alışveriş yapmayan kullanıcılara " + end})
		if len(other.Questions) != 1 || other.Questions[0].Recommendation != nil {
			t.Errorf("%q: got questions %+v", end, other.Questions)
		}
	}

	// An own answer about the period changes both options.
	a = analyze(t, AnalysisInput{Brief: e.Brief, Answers: []Answer{{Text: "son 7 gün olsun", Typed: true}}})
	if len(a.Questions) != 1 || !segment.SameConditions(a.Questions[0].Options[0].Conditions, []byte(`[{"type":"abandoned_cart","within_days":7}]`)) {
		t.Errorf("own period: got %+v", a.Questions)
	}
}

func TestIsExample(t *testing.T) {
	for _, e := range Examples() {
		if !IsExample(e.Brief) || !IsExample(" "+e.Brief+"\r\n") {
			t.Errorf("%s is not recognized", e.Title)
		}
		// One more word can change the audience, and the mock would not notice.
		if IsExample(e.Brief + " Only women.") {
			t.Errorf("%s: a changed brief counts as the example", e.Title)
		}
	}
	if IsExample("") {
		t.Error("an empty brief is an example")
	}
}

func TestMockAnalysis(t *testing.T) {
	cart := `{"type":"abandoned_cart","within_days":30}`
	for name, tt := range map[string]struct {
		in         AnalysisInput
		conditions string // empty if the mock finds none
		offer      Offer
	}{
		"cart":     {AnalysisInput{Brief: "İstanbul'da sepete ekleyip almayanlara %30 indirim"}, `[{"type":"city","in":["İstanbul"]},` + cart + `]`, Offer{Status: OfferClear, Quote: "%30"}},
		"period":   {AnalysisInput{Brief: "Son 7 günde alışveriş yapanlar"}, `[{"type":"purchased","within_days":7}]`, Offer{Status: OfferNone}},
		"negative": {AnalysisInput{Brief: "Customers who did not buy in 90 days"}, `[{"type":"not_purchased","within_days":90}]`, Offer{Status: OfferNone}},
		"nothing":  {AnalysisInput{Brief: "Yılbaşı için %20 indirim duyuralım"}, ``, Offer{Status: OfferClear, Quote: "%20"}},
		"limit":    {AnalysisInput{Brief: "Sepette kalanlara %50'ye varan indirim"}, `[` + cart + `]`, Offer{Status: OfferUnclear, Quote: "%50"}},
		"words":    {AnalysisInput{Brief: "Sepette kalanlara yüzde elliye varan indirim"}, `[` + cart + `]`, Offer{Status: OfferUnclear, Quote: "yüzde elliye"}},
		"two":      {AnalysisInput{Brief: "Sepette kalanlara %20 yerine %30"}, `[` + cart + `]`, Offer{Status: OfferUnclear, Quote: "%20 yerine %30"}},
		"answer": {AnalysisInput{Brief: "Ankara'ya %50'ye varan indirim", Answers: []Answer{{Text: "Sadece İzmir, %10 olsun", Typed: true}}},
			`[{"type":"city","in":["İzmir"]}]`, Offer{Status: OfferClear, Quote: "%10"}},
	} {
		t.Run(name, func(t *testing.T) {
			a := analyze(t, tt.in)
			if tt.conditions == "" {
				if string(a.Conditions) != "[]" {
					t.Errorf("got conditions %s", a.Conditions)
				}
			} else {
				wantConditions(t, a, tt.conditions)
			}
			if a.Offer.Status != tt.offer.Status || a.Offer.Quote != tt.offer.Quote {
				t.Errorf("got offer %+v, want %+v", a.Offer, tt.offer)
			}
		})
	}
}

// The longest names of the seed data. The mock must follow the rules it is there
// to demonstrate.
var longCustomer = content.Customer{FirstName: "Abdurrahman Muhammed Selahaddin", LastName: "Karamanoğluhacıosmanzade", City: "Afyonkarahisar"}

func TestMockTextFollowsTheRules(t *testing.T) {
	goals := []string{"Something else"}
	for _, e := range Examples() {
		goals = append(goals, analyze(t, AnalysisInput{Brief: e.Brief}).Intent.MessageGoal)
	}
	texts := map[string]bool{}
	for _, goal := range goals {
		for _, language := range []string{"tr", "en"} {
			for _, percent := range []int{0, 15, 100} {
				for _, channel := range []string{content.SMS, content.Email} {
					for _, problems := range [][]content.Problem{nil, {{Code: "content_too_long", Field: channel + ".body"}}} {
						in := WriteInput{Channel: channel, Problems: problems,
							Intent: content.Intent{OfferPercent: percent, Tone: "friendly", Language: language, MessageGoal: goal}}
						var streamed strings.Builder
						reply, err := Mock{}.Write(t.Context(), in, func(piece string) { streamed.WriteString(piece) })
						if err != nil {
							t.Fatal(err)
						}
						if streamed.String() != string(reply.JSON) {
							t.Fatalf("the pieces are %q, the reply is %q", streamed.String(), reply.JSON)
						}
						m, err := ParseText(channel, reply.JSON)
						if err != nil {
							t.Fatalf("%v: %s", err, reply.JSON)
						}
						found := append(content.CheckText(channel, m), content.CheckGenerated(channel, m, percent)...)
						if len(found) > 0 {
							t.Errorf("%s, %s, %d percent: %+v in %+v", goal, language, percent, found, m)
						}
						for _, f := range content.Fields(channel, m) {
							if n := content.Length(content.Personalize(f.Text, longCustomer)); n > f.Limit {
								t.Errorf("%s, %s: %s has %d characters", goal, language, f.Name, n)
							}
						}
						texts[m.Body] = true
					}
				}
			}
		}
	}
	if len(texts) < 20 {
		t.Errorf("got only %d different texts", len(texts))
	}
}

func TestMockStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	pieces := 0
	in := WriteInput{Channel: content.Email, Intent: content.Intent{Tone: "friendly", Language: "tr", MessageGoal: "x"}}
	_, err := Mock{Pause: time.Millisecond}.Write(ctx, in, func(string) {
		if pieces++; pieces == 2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || pieces != 2 {
		t.Errorf("got error %v after %d pieces, want 2", err, pieces)
	}
	if _, err := (Mock{}).Analyze(ctx, AnalysisInput{Brief: brief}); !errors.Is(err, context.Canceled) {
		t.Errorf("analysis: got error %v", err)
	}
}

// The goal is in the language of the brief, because the marketer reads it.
func TestMockGoalLanguage(t *testing.T) {
	for brief, want := range map[string]string{
		"Toplam otomobil alanlara duyuralım":    "Kampanyayı duyur",
		"Sepette kalanlara duyuralım":           "Sepette kalan ürünleri hatırlat",
		"Tell the customers about our products": "Announce the campaign",
		"Remind customers about their cart":     "Remind about products left in the cart",
	} {
		if got := analyze(t, AnalysisInput{Brief: brief}).Intent.MessageGoal; got != want {
			t.Errorf("%q: got %q, want %q", brief, got, want)
		}
	}
}
