// Package content holds the rules for message texts: variables, lengths and
// offers. It knows nothing about campaigns or the database.
package content

import (
	"encoding/json/v2"
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Channels.
const (
	SMS   = "sms"
	Email = "email"
)

// Message is a text with variables, or the final text for one customer.
type Message struct {
	Subject string // only for email
	Body    string
}

// messageJSON is a message with only the parts its channel has.
type messageJSON struct {
	Subject *string `json:"subject,omitzero"`
	Body    *string `json:"body"`
}

// JSON returns the message for ParseMessage.
func (m Message) JSON(channel string) ([]byte, error) {
	out := messageJSON{Body: &m.Body}
	if channel == Email {
		out.Subject = &m.Subject
	}
	return json.Marshal(out)
}

// ParseMessage reads a message of the LLM or of a request. An email needs both
// parts, and an SMS has no subject. Whether the text may be used is decided by the
// checks below.
func ParseMessage(channel string, data []byte) (Message, []Problem) {
	var in messageJSON
	if err := json.Unmarshal(data, &in, json.RejectUnknownMembers(true)); err != nil {
		return Message{}, []Problem{{Code: "invalid_json", Field: "text"}}
	}
	var m Message
	var problems []Problem
	switch {
	case channel == Email && in.Subject == nil:
		problems = append(problems, Problem{Code: "missing_value", Field: "subject"})
	case channel == Email:
		m.Subject = *in.Subject
	case in.Subject != nil:
		return Message{}, []Problem{{Code: "invalid_json", Field: "text"}}
	}
	if in.Body == nil {
		problems = append(problems, Problem{Code: "missing_value", Field: "body"})
	} else {
		m.Body = *in.Body
	}
	if len(problems) > 0 {
		return Message{}, problems
	}
	return m, nil
}

// Customer has the values a message can contain.
type Customer struct {
	FirstName, LastName, City string
}

// Problem is something that is wrong with a text. Meta can contain parts of the
// text, so it must not be logged.
type Problem struct {
	Code  string         `json:"code"`
	Field string         `json:"field"`
	Meta  map[string]any `json:"meta,omitzero"`
}

// Length counts characters as the marketer sees them. len would count bytes, and
// a letter such as ş can also be stored as two characters.
func Length(text string) int {
	return utf8.RuneCountInString(norm.NFC.String(text))
}

// Personalize replaces the variables with the values of a customer. Lengths,
// previews and the messages that are sent all use it, so they cannot differ.
func Personalize(text string, c Customer) string {
	// singleSpaces also removes line breaks. In the subject of an email, a line
	// break in a name could add another header.
	//
	// The replacer goes through the text once. A customer whose name is
	// "{{city}}" is therefore not expanded again.
	text = strings.NewReplacer(
		"{{first_name}}", singleSpaces(c.FirstName),
		"{{last_name}}", singleSpaces(c.LastName),
		"{{city}}", singleSpaces(c.City),
	).Replace(text)
	// Last, because a value can change the letter before it.
	return norm.NFC.String(text)
}

// Render returns the final message for one customer. The body of an email is
// HTML. The marketer writes plain text, so everything in it is escaped.
func Render(channel string, m Message, c Customer) Message {
	body := Personalize(m.Body, c)
	if channel != Email {
		return Message{Body: body}
	}
	body = strings.ReplaceAll(html.EscapeString(body), "\n", "<br>\n")
	return Message{
		Subject: Personalize(m.Subject, c),
		Body:    "<!DOCTYPE html>\n<html>\n<head><meta charset=\"utf-8\"></head>\n<body>\n" + body + "\n</body>\n</html>\n",
	}
}

var (
	knownVariable = regexp.MustCompile(`\{\{(?:first_name|last_name|city)\}\}`)
	// What is left of a variable that is misspelled or not closed.
	leftover = regexp.MustCompile(`\{+\s?[^{}\s]*\s?\}*|\}+`)
)

// CheckText returns the problems of a text that do not depend on the customers.
// They are the same for generated and for edited text, and block the approval.
func CheckText(channel string, m Message) (problems []Problem) {
	for _, f := range Fields(channel, m) {
		if strings.TrimSpace(f.Text) == "" {
			problems = append(problems, Problem{Code: "content_missing", Field: f.Name})
			continue
		}
		if hasControlCharacter(f.Text) {
			problems = append(problems, Problem{Code: "control_character", Field: f.Name})
		}
		// Any brace is a problem. A customer should never read "{first_name}", and
		// a brace on purpose is unlikely in a message.
		if found := leftover.FindAllString(knownVariable.ReplaceAllString(f.Text, " "), -1); len(found) > 0 {
			problems = append(problems, Problem{Code: "unknown_variable", Field: f.Name, Meta: map[string]any{"values": found}})
		}
	}
	// U+2028 and U+2029 are the line and paragraph separators of Unicode.
	if channel == Email && strings.ContainsAny(m.Subject, "\r\n\u2028\u2029") {
		problems = append(problems, Problem{Code: "subject_not_one_line", Field: "email.subject"})
	}
	return problems
}

// hasControlCharacter finds characters nobody can see or type. Postgres cannot
// store a null character, and the marketer would get a server error.
func hasControlCharacter(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	})
}

// Field is one text of a channel. Its limit applies to the personalized text.
type Field struct {
	Name  string
	Text  string
	Limit int
}

// Fields returns the texts a channel has.
//
// The provider refuses requests over 64 KB. A line break takes the most room, 16
// bytes after HTML and JSON escaping, so 3000 characters always fit.
func Fields(channel string, m Message) []Field {
	if channel == Email {
		return []Field{{"email.subject", m.Subject, 80}, {"email.body", m.Body, 3000}}
	}
	return []Field{{channel + ".body", m.Body, 160}}
}
