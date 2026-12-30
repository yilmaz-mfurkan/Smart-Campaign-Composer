package segment

import (
	"fmt"
	"slices"
	"testing"
)

func TestAssumptions(t *testing.T) {
	const (
		cart  = `{"type":"abandoned_cart","within_days":30}`
		spent = `{"type":"total_spent","min":1000}`
	)
	days, amount := []string{"abandoned_cart.within_days 30"}, []string{"total_spent.min 1000"}
	city := func(name string) string { return `{"type":"city","in":["` + name + `"]}` }
	cityOf := func(name string) []string { return []string{"city.in " + name} }

	tests := []struct {
		name, conditions string
		texts            []string
		want             []string
	}{
		{"no period", cart, []string{"Sepete ekleyip almayanlar"}, days},
		{"written period", cart, []string{"Son 30 günde sepete ekleyip almayanlar"}, nil},
		{"upper case", cart, []string{"SON 30 GÜN"}, nil},
		{"joined", cart, []string{"30-day abandoned carts"}, nil},
		{"written in an answer", cart, []string{"Sepete ekleyenler", "30 gün olsun"}, nil},
		// The number is there, but it means something else.
		{"number of the offer", cart, []string{"Sepette kalanlara %30 indirim"}, days},
		{"number of the offer in words", cart, []string{"yüzde 30 indirim"}, days},
		{"number of the offer in English", cart, []string{"30% off, 30 percent"}, days},
		{"amount", cart, []string{"30 TL üzeri"}, days},
		{"part of a number", cart, []string{"130 gün, 300 gün"}, days},
		{"other period", cart, []string{"son 7 gün"}, days},
		// Our reading of a month. The marketer should see it.
		{"month", cart, []string{"son 1 ayda"}, days},

		{"no amount", spent, []string{"çok harcayanlar"}, amount},
		{"amount with a dot", spent, []string{"1.000 TL üzeri harcayanlar"}, nil},
		{"amount with a comma", spent, []string{"spent over 1,000 TL"}, nil},
		{"amount with decimals", spent, []string{"1.000,00 TL"}, nil},
		{"sign first", spent, []string{"₺1000"}, nil},
		{"thousand as a word", spent, []string{"1 bin TL"}, nil},
		{"without a currency", spent, []string{"1000'den fazla harcayan"}, nil},
		{"days are no amount", spent, []string{"1000 gün"}, amount},
		{"other amount", spent, []string{"10.000 TL"}, amount},
		{"kuruş", `{"type":"total_spent","max":149.9}`, []string{"en çok 149,90 TL"}, nil},
		{"both limits", `{"type":"total_spent","min":100,"max":200}`, []string{"100 TL üzeri"}, []string{"total_spent.max 200"}},

		{"city", city("İstanbul"), []string{"istanbul'daki müşteriler"}, nil},
		{"city without an apostrophe", city("Van"), []string{"vandaki müşteriler"}, nil},
		{"region", city("İzmir"), []string{"Ege bölgesi"}, cityOf("İzmir")},
		{"part of a word", city("Van"), []string{"avantajlı"}, cityOf("Van")},
		{"start of a word", city("Muş"), []string{"müşteriler"}, cityOf("Muş")},
		{"start of another word", city("Kars"), []string{"karşılama mesajı"}, cityOf("Kars")},
		{"one of two cities", `{"type":"city","in":["Ankara","Konya"]}`, []string{"Ankara"}, cityOf("Konya")},

		{"every condition", "[" + cart + "," + spent + "]", nil, append(slices.Clone(days), amount...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conditions := tt.conditions
			if conditions[0] != '[' {
				conditions = "[" + conditions + "]"
			}
			var got []string
			for _, a := range mustParse(t, conditions).Assumptions(tt.texts...) {
				got = append(got, fmt.Sprintf("%s.%s %v", a.Condition, a.Field, a.Value))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAssumptionsLeaveTheTextsAlone(t *testing.T) {
	texts := []string{"İstanbul"}
	mustParse(t, `[{"type":"city","in":["İstanbul"]}]`).Assumptions(texts...)
	if texts[0] != "İstanbul" {
		t.Errorf("the text of the caller is now %q", texts[0])
	}
}
