package content

import (
	"errors"
	"strings"
	"testing"
)

const validIntent = `{"offer":{"type":"percent","value":30,"evidence":"%30 indirim"},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`

func TestParseIntent(t *testing.T) {
	want := Intent{OfferPercent: 30, Tone: "friendly", Language: "tr", MessageGoal: "Sepette kalan ürünleri hatırlat"}
	intent, quote, err := ParseIntent([]byte(validIntent))
	if err != nil || intent != want || quote != "%30 indirim" {
		t.Fatalf("got %+v with quote %q, error %v", intent, quote, err)
	}

	replace := func(old, new string) string {
		if !strings.Contains(validIntent, old) {
			t.Fatalf("%q is not in the intent", old)
		}
		return strings.Replace(validIntent, old, new, 1)
	}
	const offer = `{"type":"percent","value":30,"evidence":"%30 indirim"}`

	// The marketer can enter an offer without a quote.
	if intent, quote, err = ParseIntent([]byte(replace(offer, `{"type":"percent","value":30}`))); err != nil || intent != want || quote != "" {
		t.Errorf("without a quote: got %+v, quote %q, error %v", intent, quote, err)
	}
	want.OfferPercent = 0
	if intent, _, err = ParseIntent([]byte(replace(offer, `{"type":"none"}`))); err != nil || intent != want {
		t.Errorf("without an offer: got %+v, error %v", intent, err)
	}
	// Differences nobody can see do not make another intent.
	want.OfferPercent = 30
	if intent, _, err = ParseIntent([]byte(replace("Sepette kalan ürünleri", ` Sepette  kalan u\u0308ru\u0308nleri`))); err != nil || intent != want {
		t.Errorf("spaces and encoding: got %+v, error %v", intent, err)
	}
	longest := strings.Repeat("ş", 200)
	if _, _, err = ParseIntent([]byte(replace("Sepette kalan ürünleri hatırlat", longest))); err != nil {
		t.Errorf("200 characters: %v", err)
	}

	for name, tt := range map[string]struct{ data, want string }{
		"nothing":                 {``, "invalid_json in intent"},
		"null":                    {`null`, "missing_value in intent.offer, unknown_value in intent.tone, unknown_value in intent.language, missing_value in intent.message_goal"},
		"unknown field":           {replace(`"tone"`, `"ignore_consent":true,"tone"`), "invalid_json in intent"},
		"unknown field, offer":    {replace(`"value"`, `"x":1,"value"`), "invalid_json in intent"},
		"no offer field":          {replace(`"offer":`+offer+`,`, ``), "missing_value in intent.offer"},
		"unknown offer":           {replace(`"percent"`, `"amount"`), "unknown_value in intent.offer.type"},
		"offer without a value":   {replace(`"value":30,`, ``), "out_of_range in intent.offer.value"},
		"zero percent":            {replace(`30,`, `0,`), "out_of_range in intent.offer.value"},
		"more than everything":    {replace(`30,`, `101,`), "out_of_range in intent.offer.value"},
		"half a percent":          {replace(`30,`, `12.5,`), "invalid_json in intent"},
		"no offer with a value":   {replace(`"percent"`, `"none"`), "not_allowed in intent.offer"},
		"unknown tone":            {replace(`friendly`, `rude`), "unknown_value in intent.tone"},
		"unknown language":        {replace(`"tr"`, `"xx"`), "unknown_value in intent.language"},
		"blank goal":              {replace("Sepette kalan ürünleri hatırlat", " "), "missing_value in intent.message_goal"},
		"goal too long":           {replace("Sepette kalan ürünleri hatırlat", longest+"x"), "too_long in intent.message_goal"},
		"flat offer in the goal":  {replace("Sepette kalan", "%30 indirimi"), "percentage_not_allowed in intent.message_goal"},
		"upper limit in the goal": {replace("Sepette kalan", "yüzde elliye varan indirimi"), "percentage_not_allowed in intent.message_goal"},
		"null in the goal":        {replace("Sepette kalan", `Sepette\u0000kalan`), "control_character in intent.message_goal"},
		"null in the quote":       {replace("%30 indirim", `%30\u0000`), "control_character in intent.offer.evidence"},
		"quote too long":          {replace("%30 indirim", longest+"x"), "too_long in intent.offer.evidence"},
	} {
		intent, _, err := ParseIntent([]byte(tt.data))
		var invalid InvalidIntent
		if !errors.As(err, &invalid) || err.Error() != "invalid intent: "+tt.want {
			t.Errorf("%s:\ngot  %v\nwant invalid intent: %s", name, err, tt.want)
		}
		if intent != (Intent{}) {
			t.Errorf("%s: got intent %+v with the error", name, intent)
		}
	}
}

// The goal reaches the content call. "%50'ye varan" in it would come back in the
// text, although the marketer chose no offer.
func TestGoalWithoutPercentage(t *testing.T) {
	for _, goal := range []string{"Bu yüzden sepeti hatırlat", "100 TL indirimi duyur", "Kargo ücretsiz"} {
		data := strings.Replace(validIntent, "Sepette kalan ürünleri hatırlat", goal, 1)
		if _, _, err := ParseIntent([]byte(data)); err != nil {
			t.Errorf("%q: %v", goal, err)
		}
	}
}

func TestIntentSurvivesStorage(t *testing.T) {
	for _, want := range []Intent{
		{OfferPercent: 30, Tone: "friendly", Language: "tr", MessageGoal: `Sepeti "hatırlat" <b>`},
		{OfferPercent: 0, Tone: "urgent", Language: "en", MessageGoal: "Remind"},
	} {
		data, err := want.JSON()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "evidence") {
			t.Errorf("%s: the quote does not belong to the intent", data)
		}
		if got, quote, err := ParseIntent(data); err != nil || got != want || quote != "" {
			t.Errorf("%s: got %+v with quote %q, error %v", data, got, quote, err)
		}
	}
	// An intent that was never validated must not be stored.
	if data, err := (Intent{}).JSON(); err == nil {
		t.Errorf("empty intent: got %s without an error", data)
	}
}
