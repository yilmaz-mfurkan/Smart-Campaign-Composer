package segment

import (
	"slices"
	"testing"
)

func TestCityNames(t *testing.T) {
	tests := map[string]string{
		"İstanbul":       "İstanbul",
		"istanbul":       "İstanbul",
		"Istanbul":       "İstanbul", // English keyboard
		"ISTANBUL":       "İstanbul",
		"ıstanbul":       "İstanbul",
		"I\u0307stanbul": "İstanbul", // decomposed
		" İzmir ":        "İzmir",
		"IĞDIR":          "Iğdır",
		"iğdir":          "Iğdır",
		"Isparta":        "Isparta",
		"isparta":        "Isparta",
		"eskisehir":      "Eskişehir",
		"ŞANLIURFA":      "Şanlıurfa",
		"s\u0327irnak":   "Şırnak",
		"Hakkâri":        "Hakkari",
	}
	for typed, want := range tests {
		if got, ok := findCity(typed); !ok || got != want {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
	for _, typed := range []string{"", " ", "İstanbul Ankara", "Urfa", "Paris"} {
		if got, ok := findCity(typed); ok {
			t.Errorf("%q: got %q, want no city", typed, got)
		}
	}
}

// If two provinces had the same key, one of them could not be selected.
func TestProvincesAreComplete(t *testing.T) {
	if len(provinces) != 81 || len(provinceByKey) != 81 {
		t.Fatalf("got %d provinces with %d different keys, want 81", len(provinces), len(provinceByKey))
	}
	for _, p := range provinces {
		if got, _ := findCity(p); got != p {
			t.Errorf("%q is found as %q", p, got)
		}
	}
}

func TestCitiesInAText(t *testing.T) {
	for text, want := range map[string][]string{
		"Customers in Ankara and İzmir":            {"Ankara", "İzmir"},
		"İZMİR'de ve ankara'da yaşayanlar":         {"Ankara", "İzmir"},
		"Müşterilere karşılama mesajı, avantajlar": nil, // not Muş, Kars or Van
		"Vandaki müşteriler":                       {"Van"},
	} {
		if got := Cities(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
