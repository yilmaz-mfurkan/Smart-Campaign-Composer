package campaign

import (
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

const (
	basisRule   = `[{"type":"city","in":["Ankara","İstanbul"]},{"type":"abandoned_cart","within_days":30}]`
	basisIntent = `{"offer":{"type":"percent","value":30,"evidence":"%30 indirim"},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`
)

func basis(t *testing.T, conditions, intent string) Basis {
	t.Helper()
	i, _, err := content.ParseIntent([]byte(intent))
	if err != nil {
		t.Fatalf("%s: %v", intent, err)
	}
	return Basis{Rule: rule(t, segment.Segment, conditions), Intent: i}
}

func TestStale(t *testing.T) {
	written := basis(t, basisRule, basisIntent)
	tests := []struct {
		name               string
		conditions, intent string
		want               bool
	}{
		{"nothing changed, or changed and restored", basisRule, basisIntent, false},
		{"other order and spelling", `[{"within_days":30,"type":"abandoned_cart"},{"type":"city","in":["istanbul","ANKARA"]}]`, basisIntent, false},
		{"other quote", basisRule, `{"offer":{"type":"percent","value":30,"evidence":"yüzde 30"},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`, false},
		{"no quote and other spaces", basisRule, `{"message_goal":"Sepette kalan  ürünleri hatırlat ","offer":{"value":30,"type":"percent"},"language":"tr","tone":"friendly"}`, false},

		{"another city", `[{"type":"city","in":["Ankara","İstanbul","İzmir"]},{"type":"abandoned_cart","within_days":30}]`, basisIntent, true},
		{"one condition less", `[{"type":"abandoned_cart","within_days":30}]`, basisIntent, true},
		{"other offer", basisRule, `{"offer":{"type":"percent","value":20},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`, true},
		{"no offer", basisRule, `{"offer":{"type":"none"},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`, true},
		{"other tone", basisRule, `{"offer":{"type":"percent","value":30},"tone":"formal","language":"tr","message_goal":"Sepette kalan ürünleri hatırlat"}`, true},
		{"other language", basisRule, `{"offer":{"type":"percent","value":30},"tone":"friendly","language":"en","message_goal":"Sepette kalan ürünleri hatırlat"}`, true},
		{"other goal", basisRule, `{"offer":{"type":"percent","value":30},"tone":"friendly","language":"tr","message_goal":"Sepette kalan ürünleri nazikçe hatırlat"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := written.stale(basis(t, tt.conditions, tt.intent)); got != tt.want {
				t.Errorf("stale = %v, want %v", got, tt.want)
			}
		})
	}

	all := Basis{Rule: rule(t, segment.AllCustomers, ""), Intent: written.Intent}
	if !written.stale(all) || !all.stale(written) || all.stale(all) {
		t.Error("changing the scope to all customers must make content stale, and nothing else")
	}
	// Nobody knows what such a text was written for.
	if !(Basis{}).stale(written) || !(Basis{}).stale(Basis{}) {
		t.Error("a text without a basis is not stale")
	}
}

// Text is stale if the rule or the intent changed. Postgres writes both in another
// way than we do, and that must not count as a change.
func TestStoredBasisIsNotStale(t *testing.T) {
	c := newTestCampaign(t)
	b := basis(t, `[{"type":"total_spent","min":1000.50},{"type":"city","in":["Ankara","İstanbul"]}]`, basisIntent)
	written, err := b.Rule.JSON()
	if err != nil {
		t.Fatal(err)
	}
	intent, err := b.Intent.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var storedRule, storedIntent []byte
	c.scan(`UPDATE campaigns SET rule = $1, intent = $2 WHERE id = $3 RETURNING rule::text, intent::text`,
		[]any{string(written), string(intent), c.id}, &storedRule, &storedIntent)
	if string(storedRule) == string(written) || string(storedIntent) == string(intent) {
		t.Fatalf("jsonb changed nothing, so this test proves nothing: %s, %s", storedRule, storedIntent)
	}
	stored := Basis{}
	if stored.Rule, err = segment.ParseJSON(storedRule); err != nil {
		t.Fatal(err)
	}
	if stored.Intent, _, err = content.ParseIntent(storedIntent); err != nil {
		t.Fatal(err)
	}
	if stored.stale(b) || b.stale(stored) {
		t.Errorf("stale after storing: %s, %s", storedRule, storedIntent)
	}
}
