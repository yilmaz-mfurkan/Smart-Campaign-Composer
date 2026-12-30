package content

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// percentage is a percentage that was found in a text.
type percentage struct {
	value int
	// clear is false if it is not one certain number, for example in "yüzde otuz",
	// "%20-30" or "%50'ye varan". The value is then meaningless.
	clear      bool
	start, end int // position in the normalized text
}

const number = `\d+(?:[.,]\d+)?`

var (
	percentMarker = regexp.MustCompile(`%|yüzde|percent`)

	numberRightAfter  = regexp.MustCompile(`^` + number)
	numberRightBefore = regexp.MustCompile(number + `$`)
	numberAfter       = regexp.MustCompile(`^\s?` + number)
	numberBefore      = regexp.MustCompile(number + `\s?$`)

	// %20-30, 20-30%, %20 - %30
	rangeContinues = regexp.MustCompile(`^(?:[-–—]|\s[-–—]\s)(?:%\s?|yüzde\s)?\d`)
	rangeStarted   = regexp.MustCompile(`\d%?(?:[-–—]|\s[-–—]\s)$`)

	// %50'ye varan, %50 indirime varan, %50'ye kadar. "kadar" must follow directly,
	// because "%30 indirim yarına kadar" is about the time.
	upperLimitAfter  = regexp.MustCompile(`^(?:\s?['’]?\p{L}*(?:\s\p{L}+)?\svaran|(?:['’]\p{L}{1,4}|\s?y?[ea])\skadar)`)
	upperLimitBefore = regexp.MustCompile(`(?:up to|en fazla|en çok)\s?$`)
)

// normalize makes texts comparable that only differ in case, spaces or encoding.
func normalize(text string) string {
	text = strings.ReplaceAll(norm.NFC.String(text), "％", "%")
	return strings.Join(strings.Fields(strings.ToLowerSpecial(unicode.TurkishCase, text)), " ")
}

// percentages finds every percentage in a normalized text. It only understands
// digits. Anything else that looks like a percentage is reported as unclear.
func percentages(text string) (found []percentage) {
	for _, at := range percentMarker.FindAllStringIndex(text, -1) {
		p := percentage{start: at[0], end: at[1]}
		before, marker, after := text[:p.start], text[p.start:p.end], text[p.end:]

		var digits string
		switch {
		case marker == "%":
			// The closer number wins: "18.00 %30" is 30 and "30% 40 TL" as well.
			if digits = numberRightAfter.FindString(after); digits != "" {
				p.end += len(digits)
			} else if digits = numberRightBefore.FindString(before); digits != "" {
				p.start -= len(digits)
			} else if digits = numberAfter.FindString(after); digits != "" {
				p.end += len(digits)
			} else if digits = numberBefore.FindString(before); digits != "" {
				p.start -= len(digits)
			}
		case isPartOfWord(before, after):
			continue // "bu yüzden" means "therefore"
		case marker == "yüzde":
			digits = numberAfter.FindString(after)
			p.end += len(digits)
		default: // percent
			digits = numberBefore.FindString(before)
			p.start -= len(digits)
		}

		// Fails without digits, with decimals and with a number that is too large.
		value, err := strconv.Atoi(strings.TrimSpace(digits))
		before, after = text[:p.start], text[p.end:]
		p.clear = err == nil &&
			!rangeContinues.MatchString(after) && !rangeStarted.MatchString(before) &&
			!upperLimitAfter.MatchString(after) && !upperLimitBefore.MatchString(before)
		if p.clear {
			p.value = value
		}
		found = append(found, p)
	}
	return found
}

func isPartOfWord(before, after string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	next, _ := utf8.DecodeRuneInString(after)
	return unicode.IsLetter(last) || unicode.IsLetter(next)
}

// Evidence says whether the quote of the LLM proves the offer.
type Evidence int

const (
	EvidenceWrong   Evidence = iota // the LLM contradicts the brief or itself
	EvidenceUnclear                 // only the marketer can tell what is meant
	EvidenceMatches
)

// CheckEvidence compares the percentage the LLM understood with its quote from
// the brief or an answer. The quote alone is not enough: from "%50'ye varan", the
// LLM could quote only "%50". So this looks at the percentages in the brief that
// the quote touches, together with the words around them.
func CheckEvidence(percent int, quote string, sources ...string) Evidence {
	quote = normalize(quote)
	if quote == "" {
		return EvidenceWrong
	}
	quoted, unclear := false, false
	var values []int
	for _, source := range sources {
		source = normalize(source)
		all := percentages(source)
		for from := 0; ; {
			i := strings.Index(source[from:], quote)
			if i < 0 {
				break
			}
			quoted = true
			start, end := from+i, from+i+len(quote)
			for _, p := range all {
				switch {
				case p.end <= start || p.start >= end: // not part of the quote
				case !p.clear:
					unclear = true
				case !slices.Contains(values, p.value):
					values = append(values, p.value)
				}
			}
			from = end
		}
	}
	switch {
	case !quoted:
		return EvidenceWrong
	case unclear || len(values) == 0:
		return EvidenceUnclear
	case !slices.Contains(values, percent):
		return EvidenceWrong
	case len(values) > 1:
		return EvidenceUnclear
	}
	return EvidenceMatches
}

// Codes of the problems that depend on the offer.
const (
	OfferMismatch = "offer_mismatch"
	OfferMissing  = "offer_missing"
)

// CheckOffer compares the percentages in a text with the offer, which is 0 if
// there is none. For edited text this is only a warning, because "%100 pamuk" is a
// legitimate text.
func CheckOffer(channel string, m Message, percent int) (problems []Problem) {
	mentioned := false
	for _, f := range fields(channel, m) {
		wrong := false
		for _, p := range percentages(normalize(f.text)) {
			if p.clear && p.value == percent {
				mentioned = true
			} else {
				wrong = true
			}
		}
		if wrong {
			problems = append(problems, Problem{Code: OfferMismatch, Field: f.name, Meta: map[string]any{"offer": percent}})
		}
	}
	if percent > 0 && !mentioned && len(problems) == 0 {
		problems = append(problems, Problem{Code: OfferMissing, Field: channel + ".body", Meta: map[string]any{"offer": percent}})
	}
	return problems
}

var (
	// Not every domain, because "başlıyor.Kaçırma" is only a missing space.
	link = regexp.MustCompile(`https?://|www\.|[\p{L}\d-]\.(?:com|net|org|info|biz|io|co|app|shop|store|online|site|xyz|link|ly|gl|tr|eu)(?:[^\p{L}\d]|$)`)

	phoneNumber = regexp.MustCompile(
		// 0500 000 00 00, 0(500) 000-00-00, 0850 000 00 00
		`(?:^|\D)(?:\+?90|0)?[\s.(-]{0,2}[2-58]\d{2}[\s.)-]{0,2}\d{3}[\s.-]?\d{2}[\s.-]?\d{2}(?:\D|$)` +
			// 444 0 000
			`|(?:^|\D)444[\s.-]?\d[\s.-]?\d{3}(?:\D|$)` +
			// +44 20 0000 0000
			`|\+\d(?:[\s().-]?\d){7,}`)
)

// CheckGenerated returns the problems that only matter for text of the LLM. They
// lead to one corrective call. After it, a text that only leaves out the offer
// can still be used, and any other problem means that the text is not stored.
//
// Links and phone numbers are the way a hijacked LLM could do the most harm.
func CheckGenerated(channel string, m Message, percent int) []Problem {
	problems := CheckOffer(channel, m, percent)
	for _, f := range fields(channel, m) {
		if link.MatchString(strings.ToLower(f.text)) {
			problems = append(problems, Problem{Code: "link", Field: f.name})
		}
		if phoneNumber.MatchString(f.text) {
			problems = append(problems, Problem{Code: "phone_number", Field: f.name})
		}
	}
	return problems
}
