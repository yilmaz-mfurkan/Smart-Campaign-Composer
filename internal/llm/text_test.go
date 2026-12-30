package llm

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

func TestParseText(t *testing.T) {
	got, err := ParseText(content.SMS, []byte(`{"body":"Merhaba {{first_name}}"}`))
	if err != nil || got != (content.Message{Body: "Merhaba {{first_name}}"}) {
		t.Errorf("sms: got %+v, error %v", got, err)
	}
	got, err = ParseText(content.Email, []byte(`{"subject":"Selam","body":"a\nb"}`))
	if err != nil || got != (content.Message{Subject: "Selam", Body: "a\nb"}) {
		t.Errorf("email: got %+v, error %v", got, err)
	}

	for name, tt := range map[string]struct{ channel, data, want string }{
		"nothing":               {content.SMS, ``, "invalid_json in text"},
		"text around":           {content.SMS, `Here: {"body":"a"}`, "invalid_json in text"},
		"cut off":               {content.SMS, `{"body":"a`, "invalid_json in text"},
		"unknown field":         {content.SMS, `{"body":"a","to":"all"}`, "invalid_json in text"},
		"subject in an sms":     {content.SMS, `{"subject":"a","body":"a"}`, "invalid_json in text"},
		"email without subject": {content.Email, `{"body":"a"}`, "missing_value in subject"},
		"email without body":    {content.Email, `{"subject":"a"}`, "missing_value in body"},
		"null":                  {content.SMS, `{"body":null}`, "missing_value in body"},
	} {
		got, err := ParseText(tt.channel, []byte(tt.data))
		var invalid InvalidOutput
		if !errors.As(err, &invalid) || err.Error() != "invalid output: "+tt.want || got != (content.Message{}) {
			t.Errorf("%s: got %+v, error %v, want %s", name, got, err, tt.want)
		}
	}
}

// read returns what a client would have after all pieces.
func read(pieces ...string) (m content.Message, emitted int) {
	r := NewTextReader(func(field, text string) {
		emitted++
		if field == "subject" {
			m.Subject += text
		} else {
			m.Body += text
		}
	})
	for _, p := range pieces {
		r.Read(p)
	}
	return m, emitted
}

// The network can cut the JSON anywhere, also inside a letter or an escape. The
// pieces must always add up to the text that is stored in the end.
func TestStreamedTextEqualsStoredText(t *testing.T) {
	for _, data := range []string{
		`{"subject":"Çok özel İndirim","body":"Merhaba {{first_name}},\n\n\"Şimdi\" \\ \/ \t başla 🎁"}`,
		`{ "subject" : "\u0130zmir\u2019de" , "body" : "\ud83c\udf81 hediye \u00e7ok" }`,
		`{"body":"önce gövde \b\f\r","subject":""}`,
	} {
		want, err := ParseText(content.Email, []byte(data))
		if err != nil || want.Body == "" {
			t.Fatalf("got %+v, error %v", want, err)
		}
		for i := range len(data) + 1 {
			for j := i; j <= len(data); j++ {
				if got, _ := read(data[:i], data[i:j], data[j:]); got != want {
					t.Fatalf("cut at %d and %d:\ngot  %+q\nwant %+q", i, j, got, want)
				}
			}
		}
		if got, _ := read(strings.Split(data, "")...); got != want {
			t.Errorf("letter by letter: got %+q, want %+q", got, want)
		}
	}
}

// Without this, the text would only appear at the end.
func TestTextArrivesEarly(t *testing.T) {
	if got, _ := read(`{"body":"Merhaba `); got.Body != "Merhaba " {
		t.Errorf("got %q before the end of the text", got.Body)
	}
	if got, _ := read(`{"body":"a\u0`); got.Body != "a" {
		t.Errorf("got %q in the middle of an escape", got.Body)
	}
	// Half a letter must never be shown.
	if got, _ := read("{\"body\":\"a\xc5"); got.Body != "a" {
		t.Errorf("got %q in the middle of a letter", got.Body)
	}
	if got, _ := read(`{"body":"a\ud83c`); got.Body != "a" {
		t.Errorf("got %q in the middle of an emoji", got.Body)
	}
}

// Only the two texts are shown. ParseText rejects the whole output afterwards.
func TestReaderIgnoresEverythingElse(t *testing.T) {
	for name, data := range map[string]string{
		"other field":      `{"note":"secret","body":"a"}`,
		"other values":     `{"x":[1,{"body":"secret"},"]"],"y":{"body":"secret"},"z":true,"body":"a"}`,
		"escaped name":     `{"\u0062ody":"a"}`,
		"not JSON":         `Sure! {"body":"a"}`,
		"after the end":    `{"body":"a"} {"body":"secret"}`,
		"number as a body": `{"body":12}`,
		"broken":           `{"body":"a",,,"subject":"secret"}`,
	} {
		got, _ := read(strings.Split(data, "")...)
		if strings.Contains(got.Body+got.Subject, "secret") || strings.Contains(got.Body, "12") {
			t.Errorf("%s: got %+q", name, got)
		}
		if want := []string{"", "a"}; !slices.Contains(want, got.Body) {
			t.Errorf("%s: got body %q", name, got.Body)
		}
	}
	if got, _ := read(`{"note":"x","body":"a"}`); got.Body != "a" {
		t.Errorf("after another field: got %q", got.Body)
	}
}
