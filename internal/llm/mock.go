package llm

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// MockModel is the model name of the mock.
const MockModel = "mock"

// Mock stands in for Claude when there is no API key. It is a small parser for
// keywords and cannot know what it missed, so the backend asks the marketer to
// confirm every brief that is not an example.
type Mock struct {
	Pause time.Duration // between two pieces of a text, to make the stream visible
}

// Analyze returns raw JSON that is parsed like the one of Claude.
func (m Mock) Analyze(ctx context.Context, in AnalysisInput) (Reply, error) {
	if err := ctx.Err(); err != nil {
		return Reply{}, err
	}
	conditions, questions := audience(in)
	data, err := json.Marshal(map[string]any{
		"conditions":  conditions,
		"channels":    channelsOf(in.Brief),
		"unsupported": []string{},
		"questions":   questions,
		"intent": map[string]any{
			"offer":        offerOf(in),
			"tone":         toneOf(in.Brief),
			"language":     languageOf(in.Brief),
			"message_goal": goalOf(in.Brief),
		},
	}, json.Deterministic(true))
	return Reply{JSON: data, Model: MockModel}, err
}

type object = map[string]any

// newest calls find for the answers, newest first, and then for the brief. An
// answer replaces what the brief said.
func newest[T any](in AnalysisInput, find func(text string) (T, bool)) (result T, ok bool) {
	for _, a := range slices.Backward(in.Answers) {
		if result, ok = find(a.Text); ok {
			return result, true
		}
	}
	return find(in.Brief)
}

func has(text string, words ...string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return content.Contains(word, text) })
}

var dayNumber = regexp.MustCompile(`(?i)(\d+)[\s-]?(?:gün|day)`)

// audience finds the certain conditions. It asks what "recently" means, and which
// customers with a cart "did not buy".
func audience(in AnalysisInput) (conditions, questions []object) {
	conditions, questions = []object{}, []object{}
	if cities, ok := newest(in, func(text string) ([]string, bool) {
		cities := segment.Cities(text)
		return cities, len(cities) > 0
	}); ok {
		conditions = append(conditions, object{"type": "city", "in": cities})
	}

	kind, ok := newest(in, func(text string) (string, bool) {
		switch {
		case has(text, "sepet", "cart"):
			return "abandoned_cart", true
		case has(text, "almayan", "alışveriş yapmayan", "did not buy", "not purchased"):
			return "not_purchased", true
		case has(text, "alışveriş yapan", "satın alan", "purchased", "bought"):
			return "purchased", true
		}
		return "", false
	})
	if !ok {
		return conditions, questions
	}
	days, ok := newest(in, func(text string) (int, bool) {
		if found := dayNumber.FindStringSubmatch(text); found != nil {
			n, err := strconv.Atoi(found[1])
			return n, err == nil
		}
		return 0, false
	})
	switch {
	case ok:
	case kind == "purchased" && has(in.Brief, "recently"):
		return conditions, append(questions, recentlyQuestion())
	default:
		days = 30 // listed as an assumption, because the brief does not contain it
	}
	if kind == "abandoned_cart" && has(in.Brief, notPurchased) {
		return conditions, append(questions, cartQuestion(in.Brief, days))
	}
	return append(conditions, object{"type": kind, "within_days": days}), questions
}

func recentlyQuestion() object {
	option := func(days int, detail string) object {
		return object{"label": fmt.Sprintf("Last %d days", days), "detail": detail,
			"conditions": []object{{"type": "purchased", "within_days": days}}}
	}
	return object{
		"text": "How recent was their purchase?", "quote": "recently",
		"options": []object{
			option(60, "Includes buyers from last month without going back a full quarter."),
			option(30, "Focus on your most recent buyers."),
			option(90, "Include people who last shopped two to three months ago."),
		},
		// Nothing in the brief speaks for one of them.
		"recommendation": nil,
	}
}

const notPurchased = "alışveriş yapmayan"

// reminder matches one complete request and no other form of the words, because
// "hatırlatmayın" and "gönderme" say the opposite. Missing a reminder only means
// that nothing is preselected.
var reminder = regexp.MustCompile(`(?i)(indirim\shatırlatması)\sgönder(?:[^\p{L}]|$)`)

// cartQuestion asks whether a purchase before the cart addition counts. The first
// option is recommended only if the brief clearly asks for a reminder.
func cartQuestion(brief string, days int) object {
	var recommendation any
	if found := reminder.FindStringSubmatch(brief); found != nil {
		recommendation = object{"quote": found[1],
			"reason": "A reminder is about the cart they left, not about what they bought before it."}
	}
	return object{
		"text": "Which customers did not buy?", "quote": notPurchased,
		"options": []object{
			{"label": "Nothing after adding to cart", "detail": "Includes people who bought something before that.",
				"conditions": []object{{"type": "abandoned_cart", "within_days": days}}},
			{"label": fmt.Sprintf("Nothing at all in the last %d days", days), "detail": "Leaves out people who bought something before adding to cart.",
				"conditions": []object{{"type": "added_to_cart", "within_days": days}, {"type": "not_purchased", "within_days": days}}},
		},
		"recommendation": recommendation,
	}
}

func channelsOf(brief string) []string {
	var channels []string
	if has(brief, "sms") {
		channels = append(channels, content.SMS)
	}
	if has(brief, "email", "e-posta", "e-mail") {
		channels = append(channels, content.Email)
	}
	if channels == nil {
		return []string{content.SMS, content.Email}
	}
	return channels
}

var mockPercent = regexp.MustCompile(`(?i)%\s?\d+|\d+\s?%|yüzde\s\d+|\d+\spercent|yüzde\s\p{L}+`)

// offerOf quotes the percentage. Whether it is a flat one is decided by the
// backend, which reads the words around the quote.
func offerOf(in AnalysisInput) object {
	offer, ok := newest(in, func(text string) (object, bool) {
		at := mockPercent.FindAllStringIndex(text, -1)
		if at == nil {
			return nil, false
		}
		values := []int{}
		for _, a := range at {
			digits := strings.Trim(strings.ToLower(text[a[0]:a[1]]), "% yüzdepercnt")
			if n, err := strconv.Atoi(digits); err == nil && n >= 1 && n <= 100 && !slices.Contains(values, n) {
				values = append(values, n)
			}
		}
		quote := text[at[0][0]:at[len(at)-1][1]]
		if content.Length(quote) > maxText {
			quote = text[at[0][0]:at[0][1]]
		}
		if len(values) == 1 {
			return object{"type": "percent", "value": values[0], "evidence": quote}, true
		}
		return object{"type": "unclear", "evidence": quote}, true
	})
	if !ok {
		return object{"type": "none"}
	}
	return offer
}

func toneOf(brief string) string {
	switch {
	case has(brief, "formal", "resmi"):
		return "formal"
	case has(brief, "playful", "eğlenceli"):
		return "playful"
	case has(brief, "urgent", "acil"):
		return "urgent"
	}
	return "friendly"
}

func languageOf(brief string) string {
	if has(brief, "in english", "ingilizce") {
		return "en"
	}
	return "tr"
}

var englishWord = regexp.MustCompile(`(?i)\b(?:the|our|to|who|customers)\b`)

func goalOf(brief string) string {
	if e, ok := findExample(brief); ok {
		return e.goal
	}
	english := englishWord.MatchString(brief)
	switch cart := has(brief, "sepet", "cart"); {
	case english && cart:
		return "Remind about products left in the cart"
	case english:
		return "Announce the campaign"
	case cart:
		return "Sepette kalan ürünleri hatırlat"
	}
	return "Kampanyayı duyur"
}

// Write returns a prepared text, piece by piece.
func (m Mock) Write(ctx context.Context, in WriteInput, onChunk func(piece string)) (Reply, error) {
	message := mockText(in)
	fields := map[string]string{"body": message.Body}
	if in.Channel == content.Email {
		fields["subject"] = message.Subject
	}
	// The body comes first in alphabetical order. The reader has to handle that.
	data, err := json.Marshal(fields, json.Deterministic(true))
	if err != nil {
		return Reply{}, err
	}
	const size = 12
	for piece := range slices.Chunk(data, size) {
		if err := ctx.Err(); err != nil {
			return Reply{}, err
		}
		onChunk(string(piece))
		select {
		case <-ctx.Done():
			return Reply{}, ctx.Err()
		case <-time.After(m.Pause):
		}
	}
	return Reply{JSON: data, Model: MockModel}, nil
}

func mockText(in WriteInput) content.Message {
	text := exampleText{
		sms: "Merhaba {{first_name}}, sana güzel bir haberimiz var!", smsOffer: "%%%d indirim seni bekliyor.",
		subject: "Sana güzel bir haberimiz var", body: "Sana özel yeni kampanyamız başladı. Hemen keşfet.",
		bodyOffer: "Kampanya boyunca %%%d indirim seni bekliyor.",
	}
	hello, bye := "Merhaba {{first_name}},", "Sevgiler"
	if in.Intent.Language == "en" {
		text = exampleText{
			sms: "Hi {{first_name}}, we have good news for you!", smsOffer: "Enjoy %d%% off.",
			subject: "We have good news for you", body: "Our new campaign has started. Take a look today.",
			bodyOffer: "Enjoy %d%% off during the campaign.",
		}
		hello, bye = "Hi {{first_name}},", "Best wishes"
	} else {
		for _, e := range examples {
			if e.goal == in.Intent.MessageGoal {
				text = e.text
			}
		}
	}
	// Without the name, every text is short enough.
	if slices.ContainsFunc(in.Problems, func(p content.Problem) bool { return p.Code == "content_too_long" }) {
		text.sms = map[string]string{"tr": "Yeni kampanyamız başladı!", "en": "Our new campaign has started!"}[cmp.Or(in.Intent.Language, "tr")]
	}

	offer := func(format, before string) string {
		if in.Intent.OfferPercent == 0 {
			return ""
		}
		return before + fmt.Sprintf(format, in.Intent.OfferPercent)
	}
	if in.Channel == content.SMS {
		return content.Message{Body: text.sms + offer(text.smsOffer, " ")}
	}
	return content.Message{
		Subject: text.subject,
		Body:    hello + "\n\n" + text.body + offer(text.bodyOffer, "\n\n") + "\n\n" + bye,
	}
}
