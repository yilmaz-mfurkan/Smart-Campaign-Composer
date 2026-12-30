package content

import (
	"slices"
	"strings"
	"testing"
)

func TestPreviews(t *testing.T) {
	m := Message{Subject: "{{city}}", Body: "Merhaba {{first_name}} {{last_name}}, <b>{typo}"}
	for _, channel := range []string{SMS, Email} {
		previews := Previews(channel, m, nil)
		if len(previews) < 2 {
			t.Fatalf("%s: got %d previews, want several", channel, len(previews))
		}
		for _, p := range previews {
			// The marketer must see what a customer would get.
			want := Render(channel, m, p.Customer)
			if channel == Email {
				want.Body = Personalize(m.Body, p.Customer) // the same text without HTML
			}
			if p.Message != want {
				t.Errorf("%s: got %q, want %q", channel, p.Message, want)
			}
			if p.Customer.FirstName == "" || !strings.Contains(p.Message.Body, p.Customer.FirstName) {
				t.Errorf("%s: %q does not contain the name of %+v", channel, p.Message.Body, p.Customer)
			}
			// A mistake stays visible. Finding it is not the job of a preview.
			if !strings.Contains(p.Message.Body, "{typo}") {
				t.Errorf("%s: the mistake is hidden in %q", channel, p.Message.Body)
			}
		}
	}
}

// Nobody in the preview may live where the campaign sends nothing.
func TestPreviewsShowTheAudience(t *testing.T) {
	m := Message{Body: "{{first_name}} {{city}}"}
	for _, test := range []struct{ cities, want []string }{
		{nil, []string{"Ayşe İstanbul", "Can Van", "Muhammed Selahaddin Afyonkarahisar"}},
		{[]string{"Ankara"}, []string{"Ayşe Ankara", "Can Ankara", "Muhammed Selahaddin Ankara"}},
		{[]string{"Ankara", "İzmir"}, []string{"Ayşe Ankara", "Can İzmir", "Muhammed Selahaddin Ankara"}},
		{[]string{"Ankara", "Bursa", "İzmir", "Van"}, []string{"Ayşe Ankara", "Can Bursa", "Muhammed Selahaddin İzmir"}},
	} {
		var got []string
		for _, p := range Previews(SMS, m, test.cities) {
			got = append(got, p.Message.Body)
			if !strings.HasSuffix(p.Message.Body, p.Customer.City) {
				t.Errorf("%q shows another city than %+v", p.Message.Body, p.Customer)
			}
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%q: got %q, want %q", test.cities, got, test.want)
		}
	}
}
