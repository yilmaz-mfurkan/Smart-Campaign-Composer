package content

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ReadOffer returns the percentages that a quote of the marketer mentions, in
// ascending order, and where the quote is. The newest answer comes first.
//
// The values are possible answers to "what is the offer?". The LLM only points to
// the words, because a number from it could be invented. There are no values if one
// of them cannot be read for certain. The source is empty if the quote is not in
// the texts or contains no percentage at all.
func ReadOffer(quote, brief string, answers []string) (values []int, source string) {
	for _, answer := range slices.Backward(answers) {
		if values, ok := quotedValues(quote, answer); ok {
			return values, FromAnswer
		}
	}
	if values, ok := quotedValues(quote, brief); ok {
		return values, FromBrief
	}
	return nil, ""
}

// quotedValues reads the percentages of a text that the quote touches. It reads
// them in the text, so the quote "%2" from "%20" gives 20.
func quotedValues(quote, text string) (values []int, found bool) {
	quote, text = normalize(quote), normalize(text)
	if quote == "" {
		return nil, false
	}
	certain := true
	all := percentages(text)
	for from := 0; ; {
		i := strings.Index(text[from:], quote)
		if i < 0 {
			break
		}
		start, end := from+i, from+i+len(quote)
		for _, p := range all {
			read, length := readValues(text, p)
			if p.end+length <= start || p.start >= end {
				continue
			}
			found = true
			certain = certain && len(read) > 0
			values = append(values, read...)
		}
		from = end
	}
	if !certain {
		return nil, found
	}
	slices.Sort(values)
	return slices.Compact(values), found
}

var digitsOnly = regexp.MustCompile(`\d+(?:[.,]\d+)?`)

// readValues returns the number of a percentage, or both numbers of a range. The
// length is that of a number in words, which is not part of the percentage.
func readValues(text string, p percentage) (values []int, length int) {
	before, after := text[:p.start], text[p.end:]
	digits := digitsOnly.FindString(text[p.start:p.end])
	if digits == "" {
		if !strings.HasSuffix(text[:p.end], "yüzde") {
			return nil, 0
		}
		value, length := numberInWords(after)
		if value == 0 {
			return nil, length
		}
		return []int{value}, length
	}
	value, err := strconv.Atoi(digits)
	if err != nil || fraction.MatchString(after) {
		return nil, 0
	}
	values = []int{value}
	if match := rangeContinues.FindStringSubmatch(after); match != nil && isInRange(value, "", after) {
		other, _ := strconv.Atoi(match[2]) // digits only
		values = append(values, other)
	}
	if match := rangeStarted.FindStringSubmatch(before); match != nil && isInRange(value, before, "") {
		other, _ := strconv.Atoi(match[2])
		values = append(values, other)
	}
	if slices.ContainsFunc(values, func(v int) bool { return v < 1 || v > 100 }) {
		return nil, 0
	}
	return values, 0
}

// The numbers that are understood in words: 1 to 9, the tens, and the tens with 5.
// The list is short on purpose. "Yüzde elli bir üründe" can be 51 or 50 on one
// product, and then the marketer has to say it.
var (
	wordValues = map[string]int{
		"bir": 1, "iki": 2, "üç": 3, "dört": 4, "dörd": 4, "beş": 5, "altı": 6, "yedi": 7, "sekiz": 8, "dokuz": 9,
		"on": 10, "yirmi": 20, "otuz": 30, "kırk": 40, "elli": 50, "altmış": 60, "yetmiş": 70, "seksen": 80, "doksan": 90, "yüz": 100,
	}
	tenWords  = `on|yirmi|otuz|kırk|elli|altmış|yetmiş|seksen|doksan`
	unitWords = `bir|iki|üç|dört|dörd|beş|altı|yedi|sekiz|dokuz`

	// yüzde elliye, yüzde kırk'a, yüzde yirmiden, yüzde yirmi beşe
	inWords = regexp.MustCompile(`^\s(?:(` + tenWords + `)(?:\s?(beş))?|(` + unitWords + `|yüz))(?:['’]?(?:y?[eaıiuü]|[dt][ae]n?))?(?:[^\p{L}]|$)`)

	// Another number behind it: "yüzde yirmi otuz", "yüzde yirmi ile otuz",
	// "yüzde iki buçuk", "yüzde yirmi-30".
	moreNumbers = regexp.MustCompile(`^[\s,\-–—/]*(?:(?:ile|ila|ve|veya|ya da)\s)?(?:\d|(?:` + tenWords + `|` + unitWords + `|yüz|buçuk|virgül)(?:[^\p{L}]|['’]?\p{L}{1,3}(?:[^\p{L}]|$)|$))`)
)

// numberInWords reads the number directly after "yüzde". It returns 0 if there is
// none or if it is not certain, and the length of what it looked at.
func numberInWords(after string) (value, length int) {
	match := inWords.FindStringSubmatchIndex(after)
	if match == nil {
		return 0, 0
	}
	for group := 1; group <= 3; group++ {
		if from, to := match[2*group], match[2*group+1]; from >= 0 {
			value += wordValues[after[from:to]]
			length = to
		}
	}
	// The match can include the character behind the number, such as a dash.
	rest := strings.TrimLeft(after[length:], "'’")
	rest = suffix.ReplaceAllString(rest, "")
	if moreNumbers.MatchString(rest) {
		return 0, length
	}
	return value, length
}

var suffix = regexp.MustCompile(`^\p{L}+`)

// Same says whether two texts only differ in case, spaces or encoding. The letters
// i and ı count as one, because Turkish makes "VIP" to "vıp".
func Same(a, b string) bool {
	key := func(text string) string { return strings.ReplaceAll(normalize(text), "ı", "i") }
	return key(a) != "" && key(a) == key(b)
}
