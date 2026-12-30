package content

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

var ayse = Customer{FirstName: "Ayşe", LastName: "Yılmaz", City: "İzmir"}

func TestPersonalize(t *testing.T) {
	tests := []struct {
		name, text string
		customer   Customer
		want       string
	}{
		{"all variables", "{{first_name}} {{last_name}}, {{city}}! {{first_name}}", ayse, "Ayşe Yılmaz, İzmir! Ayşe"},
		{"no variables", "Merhaba", ayse, "Merhaba"},
		// Values must not be expanded a second time.
		{"name that looks like a variable", "{{first_name}}, {{city}}", Customer{"{{city}}", "", "Van"}, "{{city}}, Van"},
		{"variable built from a name", "{{first_name}}city}}", Customer{"{{", "", "Van"}, "{{city}}"},
		// A line break would add a header to an email.
		{"name with a line break", "Merhaba {{first_name}}", Customer{FirstName: " Ada\r\nBcc: x "}, "Merhaba Ada Bcc: x"},
		{"decomposed name", "{{first_name}}", Customer{FirstName: "S\u0327u\u0308kran"}, "Şükran"},
		{"mark at the start of a value", "s{{first_name}}", Customer{FirstName: "\u0327en"}, "şen"},
	}
	for _, tt := range tests {
		if got := Personalize(tt.text, tt.customer); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

// Characters are neither bytes nor the parts of a decomposed letter.
func TestLength(t *testing.T) {
	for text, want := range map[string]int{"": 0, "abc": 3, "Şükrü": 5, "S\u0327u\u0308kru\u0308": 5, "İ": 1, "🎉": 1, "a\nb": 3} {
		if got := Length(text); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	customer := Customer{"Ada <b>", "O'Neil & Koç", "İzmir"}
	m := Message{Subject: "{{first_name}} & sen", Body: "<i>Merhaba</i> {{first_name}} {{last_name}}\nHoşça kal"}

	sms := Render(SMS, m, customer)
	if want := (Message{Body: "<i>Merhaba</i> Ada <b> O'Neil & Koç\nHoşça kal"}); sms != want {
		t.Errorf("sms: got %q, want %q", sms, want)
	}

	email := Render(Email, m, customer)
	if want := "Ada <b> & sen"; email.Subject != want {
		t.Errorf("a subject is plain text: got %q, want %q", email.Subject, want)
	}
	// Everything is escaped, the text of the marketer as well as the values.
	const want = "&lt;i&gt;Merhaba&lt;/i&gt; Ada &lt;b&gt; O&#39;Neil &amp; Koç<br>\nHoşça kal"
	if !strings.Contains(email.Body, want) {
		t.Errorf("got body %q, want it to contain %q", email.Body, want)
	}
	if !strings.HasPrefix(email.Body, "<!DOCTYPE html>") || !strings.Contains(email.Body, `<meta charset="utf-8">`) {
		t.Errorf("got body %q, want a complete HTML page", email.Body)
	}
}

// The provider refuses requests over 64 KB. Escaping makes a character longer,
// first in HTML and then in JSON, so the limit in characters must leave room.
func TestLongestEmailFitsIntoARequest(t *testing.T) {
	fields := Fields(Email, Message{})
	subject, body := fields[0], fields[1]
	characters := []string{"\n", "\t", "ş", "🎉", "\u2028"}
	for c := ' '; c <= '~'; c++ {
		characters = append(characters, string(c))
	}
	for _, c := range characters {
		m := Render(Email, Message{Subject: strings.Repeat(c, subject.Limit), Body: strings.Repeat(c, body.Limit)}, Customer{})
		request, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		// 1 KB is more than enough for the address and the ID of the campaign.
		if len(request) > 63<<10 {
			t.Errorf("%d times %q needs %d bytes", body.Limit, c, len(request))
		}
	}
}

func codes(problems []Problem) (list []string) {
	for _, p := range problems {
		list = append(list, p.Code+" "+p.Field)
	}
	return list
}

func TestCheckText(t *testing.T) {
	tests := []struct {
		name, channel string
		m             Message
		want          []string
	}{
		{"valid sms", SMS, Message{Body: "{{first_name}} {{last_name}} {{city}}"}, nil},
		{"valid email", Email, Message{Subject: "Merhaba {{first_name}}", Body: "a\nb"}, nil},
		{"nothing", SMS, Message{}, []string{"content_missing sms.body"}},
		{"only spaces", SMS, Message{Body: " \n"}, []string{"content_missing sms.body"}},
		{"email without a subject", Email, Message{Body: "a"}, []string{"content_missing email.subject"}},
		{"nothing in the email", Email, Message{}, []string{"content_missing email.subject", "content_missing email.body"}},
		{"subject of an sms is ignored", SMS, Message{Subject: "{x}", Body: "a"}, nil},
		{"unknown variable", SMS, Message{Body: "{{phone}}"}, []string{"unknown_variable sms.body"}},
		{"spaces in a variable", SMS, Message{Body: "{{ first_name }}"}, []string{"unknown_variable sms.body"}},
		{"upper case", SMS, Message{Body: "{{First_Name}}"}, []string{"unknown_variable sms.body"}},
		{"single braces", SMS, Message{Body: "{first_name}"}, []string{"unknown_variable sms.body"}},
		{"not closed", SMS, Message{Body: "{{first_name}"}, []string{"unknown_variable sms.body"}},
		{"too many braces", SMS, Message{Body: "{{{first_name}}}"}, []string{"unknown_variable sms.body"}},
		{"in the subject", Email, Message{Subject: "}", Body: "a"}, []string{"unknown_variable email.subject"}},
		{"line break after the subject", Email, Message{Subject: "a\n", Body: "a"}, []string{"subject_not_one_line email.subject"}},
		{"null character", SMS, Message{Body: "a\x00b"}, []string{"control_character sms.body"}},
		{"control character in the subject", Email, Message{Subject: "a\x1b", Body: "a"}, []string{"control_character email.subject"}},
		{"line breaks and tabs", Email, Message{Subject: "a", Body: "a\r\n\tb"}, nil},
		{"subject with two lines", Email, Message{Subject: "a\nb", Body: "a"}, []string{"subject_not_one_line email.subject"}},
		{"line separator in the subject", Email, Message{Subject: "a\u2028b", Body: "a"}, []string{"subject_not_one_line email.subject"}},
		{"paragraph separator in the subject", Email, Message{Subject: "a\u2029b", Body: "a"}, []string{"subject_not_one_line email.subject"}},
		{"line separator in the body", Email, Message{Subject: "a", Body: "a\u2028b"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codes(CheckText(tt.channel, tt.m)); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	problems := CheckText(SMS, Message{Body: "{{first_name}} {{phone}} {x"})
	if len(problems) != 1 || !slices.Equal(problems[0].Meta["values"].([]string), []string{"{{phone}}", "{x"}) {
		t.Errorf("got %+v, want one problem that names both", problems)
	}
}
