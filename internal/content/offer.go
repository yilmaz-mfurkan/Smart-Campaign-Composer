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

	// %20-30, %20/30, 20 - 30%, %20 ile %30, %20'den %30'a, 20 to 30%. isRange decides,
	// because "%30 - 3 gün geçerli" is not a range.
	rangeContinues = regexp.MustCompile(`^` + rangeSign + `(%\s?|yüzde\s)?(\d+)(\s?%|\spercent)?`)
	rangeStarted   = regexp.MustCompile(`(%\s?|yüzde\s)?(\d+)(\s?%|\spercent)?` + rangeSign + `$`)

	// The other number is a time, a date or an amount: "%30 - 31 Aralık'a kadar",
	// "%30 ile 100 TL kupon", "18.00 - %30".
	otherUseAfter = regexp.MustCompile(`^` + rangeSign + `\d+(?:[.:]\d{2,3}|\s?(?:[₺€$£]|(?:` + months +
		`|tl|lira|kuruş|euro|eur|usd|dolar|try|gün(?:lük|de|e)?|saat(?:lik|te)?|hafta(?:lık)?|ay|yıl|adet|ürün(?:e|de)?` +
		`|days?|hours?|weeks?|months?|items?)(?:[^\p{L}]|$)))`)
	otherUseBefore = regexp.MustCompile(`(?:\d[.:]\d{2,3}|(?:` + months + `)\s\d+)` + rangeSign + `$`)

	// The words around a limit. This list cannot be complete.
	limitBefore = regexp.MustCompile(`(?:^|[^\p{L}])(?:up to|as much as|at most|at least|almost|nearly|from|starting at|between(?:\s\d+(?:\s?%|\spercent)?\sand)?|` +
		`en fazla|en çok|en az|azami|asgari|yaklaşık|neredeyse|(?:maks|max|m[iı]n)(?:[iı]mum|\.)?)(?:\san?)?(?:\s(?:extra|additional|ek|ekstra))?\s?$`)
	benefitFrom = regexp.MustCompile(`(?:benefit|profit)\p{L}*\sfrom(?:\san?)?\s?$`)
	limitAfter  = regexp.MustCompile(`^(?:` +
		// %50'ye varan, %50 indirime varan, %50 indirim oranına ulaşan
		`\s?['’]?\p{L}*(?:\s\p{L}+)?\s(?:varan|ulaşan)` +
		// %50'yi bulan, %30'un üzerinde. Must follow directly: "%30 indirimle aradığını
		// bulan" is no limit.
		`|(?:\s?['’]?\p{L}{1,4}|\sindirim[ei])\s(?:bulan|aşan|çıkan|ulaşıyor|varıyor|altında|üzerinde)` +
		// %50'ye kadar. Also directly: "%30 indirim yarına kadar" is about the time.
		`|(?:['’]\p{L}{1,4}|\s?y?[ea]|\sindirime)\s(?:kadar|dek)` +
		// %20'den başlayan, %20'den fazla, but not "%30 bugün başlayan"
		`|(?:\s?['’]?(?:l[ae]r)?|\sindirim)[dt][ae]n\s(?:başlayan|fazla)` +
		`|\s(?:or more|or less|and up|(?:ve|veya)\s(?:üzeri|üstü|daha fazla)))`)
)

// "yüzde 2 buçuk" is 2.5 and not 2.
var fraction = regexp.MustCompile(`^\s?(?:buçuk|virgül)(?:[^\p{L}]|$)`)

const months = `ocak|şubat|mart|nisan|mayıs|haziran|temmuz|ağustos|eylül|ekim|kasım|aralık` +
	`|january|february|march|april|may|june|july|august|september|october|november|december`

const rangeSign = `(?:[-–—/]|\s[-–—]\s|\s(?:ile|ila|to)\s|\s?['’]?[dt][ae]n\s)`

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
		p.clear = err == nil && !isInRange(value, before, after) && !isLimit(before, after) && !fraction.MatchString(after)
		if p.clear {
			p.value = value
		}
		found = append(found, p)
	}
	return found
}

// isInRange says whether a percentage is one end of a range.
func isInRange(value int, before, after string) bool {
	if match := rangeContinues.FindStringSubmatch(after); match != nil && !otherUseAfter.MatchString(after) {
		if isRange(match, func(other int) bool { return other > value }) {
			return true
		}
	}
	if match := rangeStarted.FindStringSubmatch(before); match != nil && !otherUseBefore.MatchString(before) {
		return isRange(match, func(other int) bool { return other < value })
	}
	return false
}

// isRange decides whether the number next to a percentage makes it a range. That
// number must be a percentage as well, be joined to it, or go up: "%20 - %30",
// "%50-30" and "%20 - 30" are ranges, but "%30 - 3 kişi" is not.
func isRange(match []string, goesUp func(other int) bool) bool {
	if match[1] != "" || match[3] != "" {
		return true
	}
	other, err := strconv.Atoi(match[2])
	if err != nil || other > 100 { // a year, for example
		return false
	}
	joined := !strings.Contains(match[0], " ")
	return joined || goesUp(other)
}

// isLimit says whether the words around a percentage make it an upper or a lower
// limit. Someone who can "benefit from 30%" gets exactly that.
func isLimit(before, after string) bool {
	return limitAfter.MatchString(after) ||
		limitBefore.MatchString(before) && !benefitFrom.MatchString(before)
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
//
// A quote that cuts through a percentage, such as "%3" from "%30", is no quote of
// it. The same words can still be complete in another place.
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
			start, end := from+i, from+i+len(quote)
			var here []int
			cut := false
			for _, p := range all {
				switch {
				case p.end <= start || p.start >= end: // not part of the quote
				case !p.clear:
					unclear = true
				case p.start < start || p.end > end:
					cut = true
				default:
					here = append(here, p.value)
				}
			}
			if !cut {
				quoted = true
				values = append(values, here...)
			}
			from = end
		}
	}
	slices.Sort(values)
	values = slices.Compact(values)
	switch {
	case unclear:
		return EvidenceUnclear
	case !quoted:
		return EvidenceWrong
	case len(values) == 0:
		return EvidenceUnclear
	case !slices.Contains(values, percent):
		return EvidenceWrong
	case len(values) > 1:
		return EvidenceUnclear
	}
	return EvidenceMatches
}

// Where the marketer wrote the evidence for an offer.
const (
	FromBrief  = "brief"
	FromAnswer = "answer"
)

// FindEvidence is CheckEvidence for a brief and the answers to questions about
// it, oldest first. It also returns where the evidence is.
//
// The newest answer that contains the quote decides. It settles what the brief
// left open, so the same question does not come back every time.
func FindEvidence(percent int, quote, brief string, answers []string) (result Evidence, source string) {
	for _, answer := range slices.Backward(answers) {
		if result = CheckEvidence(percent, quote, answer); result != EvidenceWrong {
			return result, FromAnswer
		}
	}
	if result = CheckEvidence(percent, quote, brief); result != EvidenceWrong {
		return result, FromBrief
	}
	return EvidenceWrong, ""
}

// Contains says whether one of the texts contains the quote. Case, spaces and
// encoding do not matter.
func Contains(quote string, texts ...string) bool {
	quote = normalize(quote)
	return quote != "" && slices.ContainsFunc(texts, func(text string) bool {
		return strings.Contains(normalize(text), quote)
	})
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
	for _, f := range Fields(channel, m) {
		wrong := false
		for _, p := range percentages(normalize(f.Text)) {
			// Without an offer, "%0 faiz" is a promise nobody made.
			if percent > 0 && p.clear && p.value == percent {
				mentioned = true
			} else {
				wrong = true
			}
		}
		if wrong {
			problems = append(problems, Problem{Code: OfferMismatch, Field: f.Name, Meta: map[string]any{"offer": percent}})
		}
	}
	if percent > 0 && !mentioned && len(problems) == 0 {
		problems = append(problems, Problem{Code: OfferMissing, Field: channel + ".body", Meta: map[string]any{"offer": percent}})
	}
	return problems
}

var (
	// Every ending with two letters is a country. "başlıyor.Kaçırma" is only a
	// missing space, but "evde.de" is not distinguishable from a domain.
	link = regexp.MustCompile(`https?://|www\.` +
		// The name needs a letter: "2.el" means second-hand.
		`|\p{L}[\p{L}\d-]*\.[a-z]{2}(?:[^\p{L}\d]|$)` +
		`|[\p{L}\d-]\.(?:com|net|org|info|biz|app|dev|shop|store|online|site|xyz|link|istanbul|web|blog|club|live|mobi|page|tech|click|top|vip)(?:[^\p{L}\d]|$)` +
		// Any other ending, if a path follows.
		`|\p{L}[\p{L}\d-]*\.[a-z]{2,}/[\p{L}\d]`)

	phoneNumber = regexp.MustCompile(
		// 0500 000 00 00, 0(500) 000-00-00, 5000000001
		`(?:^|\D)(?:\+?90|0090|0)?[\s.(-]{0,2}[2-58]\d{2}[\s.)-]{0,2}\d{3}[\s.-]?\d{2}[\s.-]?\d{2}(?:\D|$)` +
			// The same in any groups: 0850 222 0 900, 850 222 0 900. The area code must
			// stand out, because "2026 18.00-23.00" has as many digits.
			`|(?:^|\D)(?:(?:\+?90|0090|0)[\s.(-]{0,2}[2-58]\d{2}|[2-58]\d{2}[\s.)-])(?:[\s.)-]{0,2}\d){7}(?:\D|$)` +
			// 444 0 000, also in any groups
			`|(?:^|\D)444(?:[\s.-]?\d){4}(?:\D|$)` +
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
	for _, f := range Fields(channel, m) {
		if link.MatchString(strings.ToLower(f.Text)) {
			problems = append(problems, Problem{Code: "link", Field: f.Name})
		}
		if phoneNumber.MatchString(f.Text) {
			problems = append(problems, Problem{Code: "phone_number", Field: f.Name})
		}
	}
	return problems
}
