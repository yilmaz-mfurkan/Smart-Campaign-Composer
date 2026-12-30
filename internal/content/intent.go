package content

import (
	"encoding/json/v2"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Intent is what a text should say. It is exactly what the content call receives
// about it. The quote from the brief is not part of it, so raw text from the
// brief cannot reach that call by accident, and another quote does not make a text
// stale.
type Intent struct {
	OfferPercent int // 0 without an offer
	Tone         string
	Language     string
	MessageGoal  string
}

var (
	tones     = []string{"friendly", "formal", "playful", "urgent"}
	languages = []string{"tr", "en"}
)

const (
	maxGoal  = 200
	maxQuote = 200
)

// InvalidIntent lists everything that is wrong with an intent.
type InvalidIntent []Problem

// Error contains no values, because it may be logged.
func (e InvalidIntent) Error() string {
	var problems []string
	for _, p := range e {
		problems = append(problems, p.Code+" in "+p.Field)
	}
	return "invalid intent: " + strings.Join(problems, ", ")
}

// ParseIntent reads an intent from the LLM, the marketer or the database. The
// quote is returned separately and is empty if the marketer entered the offer.
func ParseIntent(data []byte) (intent Intent, quote string, err error) {
	var in intentJSON
	if err := json.Unmarshal(data, &in, json.RejectUnknownMembers(true)); err != nil {
		return Intent{}, "", InvalidIntent{{Code: "invalid_json", Field: "intent"}}
	}

	var problems InvalidIntent
	report := func(code, name string, meta map[string]any) {
		problems = append(problems, Problem{Code: code, Field: "intent." + name, Meta: meta})
	}
	intent = Intent{Tone: in.Tone, Language: in.Language, MessageGoal: singleSpaces(in.MessageGoal)}

	switch {
	case in.Offer == nil:
		// "No offer" must be said. A field that was forgotten is not the same.
		report("missing_value", "offer", nil)
	case in.Offer.Type == "none":
		if in.Offer.Value != 0 || in.Offer.Evidence != "" {
			report("not_allowed", "offer", nil)
		}
	case in.Offer.Type == "percent":
		intent.OfferPercent, quote = in.Offer.Value, in.Offer.Evidence
		if intent.OfferPercent < 1 || intent.OfferPercent > 100 {
			report("out_of_range", "offer.value", map[string]any{"min": 1, "max": 100})
		}
		if hasControlCharacter(quote) {
			report("control_character", "offer.evidence", nil)
		}
		if Length(quote) > maxQuote {
			report("too_long", "offer.evidence", map[string]any{"limit": maxQuote})
		}
	default:
		report("unknown_value", "offer.type", nil)
	}
	if !slices.Contains(tones, intent.Tone) {
		report("unknown_value", "tone", map[string]any{"allowed": tones})
	}
	if !slices.Contains(languages, intent.Language) {
		report("unknown_value", "language", map[string]any{"allowed": languages})
	}
	if hasControlCharacter(in.MessageGoal) {
		report("control_character", "message_goal", nil)
	}
	if intent.MessageGoal == "" {
		report("missing_value", "message_goal", nil)
	} else if Length(intent.MessageGoal) > maxGoal {
		report("too_long", "message_goal", map[string]any{"limit": maxGoal})
	}
	// The goal reaches the content call. A "%50'ye varan" in it would come back in
	// the text, where every percentage must be the offer.
	if len(percentages(normalize(intent.MessageGoal))) > 0 {
		report("percentage_not_allowed", "message_goal", nil)
	}

	if len(problems) > 0 {
		return Intent{}, "", problems
	}
	return intent, quote, nil
}

type offerJSON struct {
	Type     string `json:"type"`
	Value    int    `json:"value,omitzero"`
	Evidence string `json:"evidence,omitzero"`
}

type intentJSON struct {
	Offer       *offerJSON `json:"offer"`
	Tone        string     `json:"tone"`
	Language    string     `json:"language"`
	MessageGoal string     `json:"message_goal"`
}

// JSON returns the intent as ParseIntent reads it. An intent that was never
// validated is an error.
func (i Intent) JSON() ([]byte, error) {
	offer := offerJSON{Type: "none"}
	if i.OfferPercent != 0 {
		offer = offerJSON{Type: "percent", Value: i.OfferPercent}
	}
	data, err := json.Marshal(intentJSON{&offer, i.Tone, i.Language, i.MessageGoal})
	if err != nil {
		return nil, err
	}
	if _, _, err := ParseIntent(data); err != nil {
		return nil, err
	}
	return data, nil
}

// singleSpaces removes differences nobody can see, so that they do not make a
// text stale.
func singleSpaces(text string) string {
	return strings.Join(strings.Fields(norm.NFC.String(text)), " ")
}
