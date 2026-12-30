package llm

import (
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

// ParseText reads the complete output of a content call. Whether the text may be
// used is decided by the rules of the content package.
func ParseText(channel string, data []byte) (content.Message, error) {
	var sms struct {
		Body *string `json:"body"`
	}
	var email struct {
		Subject *string `json:"subject"`
		Body    *string `json:"body"`
	}
	var into any = &sms
	if channel == content.Email {
		into = &email
	}
	if err := json.Unmarshal(data, into, json.RejectUnknownMembers(true)); err != nil {
		return content.Message{}, InvalidOutput{{Code: "invalid_json", Field: "text"}}
	}

	var m content.Message
	var p problems
	body := sms.Body
	if channel == content.Email {
		body = email.Body
		if email.Subject == nil {
			p.add("missing_value", "subject", nil)
		} else {
			m.Subject = *email.Subject
		}
	}
	if body == nil {
		p.add("missing_value", "body", nil)
	} else {
		m.Body = *body
	}
	if len(p.list) > 0 {
		return content.Message{}, p.list
	}
	return m, nil
}

// TextReader reads the JSON of a content call while it arrives, so that the
// marketer sees the text early. It only shows a draft: ParseText reads the
// complete output again and is the one that decides.
//
// The decoder of the standard library cannot do this, because it returns a string
// only when it is complete.
type TextReader struct {
	emit  func(field, text string)
	state readState
	seen  []string

	field   string          // the name in front of the current value
	text    strings.Builder // decoded, but not emitted yet
	pending []byte          // an incomplete escape or letter
	high    rune            // the first half of an emoji such as \ud83c\udf81

	// Inside a value that is not shown
	depth             int
	quoted, backslash bool
}

type readState int

const (
	beforeObject readState = iota
	beforeName
	inName
	beforeColon
	beforeValue
	inText
	inOther
	afterValue
	finished // the end, or something that is not JSON
)

// NewTextReader returns a reader that calls emit with each new piece of the
// subject and the body.
func NewTextReader(emit func(field, text string)) *TextReader {
	return &TextReader{emit: emit}
}

// Read continues with the next piece of the JSON. It can end anywhere, also in the
// middle of a letter.
func (r *TextReader) Read(piece string) {
	for i := range len(piece) {
		r.next(piece[i])
	}
	if r.state == inText {
		r.flush()
	}
}

func (r *TextReader) flush() {
	if r.text.Len() > 0 {
		r.emit(r.field, r.text.String())
		r.text.Reset()
	}
}

func (r *TextReader) next(c byte) {
	switch r.state {
	case inName, inText:
		r.nextInString(c)
		return
	case inOther:
		r.nextInOther(c)
		return
	case finished:
		return
	}
	if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
		return
	}
	switch {
	case r.state == beforeObject && c == '{':
		r.state = beforeName
	case r.state == beforeName && c == '"':
		r.state = inName
	case r.state == beforeColon && c == ':':
		r.state = beforeValue
	case r.state == beforeValue:
		if c == '"' && (r.field == "subject" || r.field == "body") && !slices.Contains(r.seen, r.field) {
			r.seen = append(r.seen, r.field)
			r.state = inText
			return
		}
		r.state, r.depth, r.quoted, r.backslash = inOther, 0, false, false
		r.nextInOther(c)
	case r.state == afterValue && c == ',':
		r.state = beforeName
	default:
		r.state = finished
	}
}

// nextInString decodes one byte of a name or a text.
func (r *TextReader) nextInString(c byte) {
	if len(r.pending) == 0 {
		switch {
		case c == '"' && r.high == 0:
			if r.state == inName {
				r.field = r.text.String()
				r.text.Reset()
				r.state = beforeColon
			} else {
				r.flush()
				r.state = afterValue
			}
			return
		case c < ' ' || r.high != 0 && c != '\\':
			r.state = finished
			return
		case c != '\\' && c < utf8.RuneSelf:
			r.text.WriteByte(c)
			return
		}
	}
	r.pending = append(r.pending, c)
	letter, complete := r.decodePending()
	if !complete {
		return
	}
	r.pending = r.pending[:0]
	switch {
	case r.high != 0:
		letter, r.high = utf16.DecodeRune(r.high, letter), 0
	case letter >= 0xd800 && letter < 0xdc00:
		r.high = letter
		return
	}
	if letter == utf8.RuneError {
		r.state = finished
		return
	}
	r.text.WriteRune(letter)
}

// decodePending returns the letter of an escape or of several bytes, once all of
// it has arrived.
func (r *TextReader) decodePending() (letter rune, complete bool) {
	p := r.pending
	if p[0] != '\\' {
		if !utf8.FullRune(p) {
			return 0, false
		}
		letter, _ = utf8.DecodeRune(p)
		return letter, true
	}
	switch {
	case len(p) == 1:
		return 0, false
	case p[1] != 'u':
		const names, letters = `"\/bfnrt`, "\"\\/\b\f\n\r\t"
		if i := strings.IndexByte(names, p[1]); i >= 0 {
			return rune(letters[i]), true
		}
		return utf8.RuneError, true
	case len(p) < len(`\u0000`):
		return 0, false
	}
	code, err := strconv.ParseUint(string(p[2:]), 16, 32)
	if err != nil {
		return utf8.RuneError, true
	}
	return rune(code), true
}

// nextInOther skips a value that is not shown, with everything inside it.
func (r *TextReader) nextInOther(c byte) {
	switch {
	case r.backslash:
		r.backslash = false
	case r.quoted:
		r.backslash = c == '\\'
		r.quoted = c != '"'
	case c == '"':
		r.quoted = true
	case c == '{' || c == '[':
		r.depth++
	case r.depth > 0 && (c == '}' || c == ']'):
		r.depth--
	case r.depth == 0 && c == ',':
		r.state = beforeName
	case r.depth == 0 && c == '}':
		r.state = finished
	}
}
