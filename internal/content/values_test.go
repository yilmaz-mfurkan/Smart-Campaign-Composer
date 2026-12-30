package content

import (
	"slices"
	"testing"
)

// These values are shown to the marketer as possible answers. If one cannot be
// read for certain, there must be none: a wrong suggestion is one click away from
// a promise to every customer.
func TestReadOffer(t *testing.T) {
	for _, tt := range []struct {
		brief, quote string
		want         []int
	}{
		{"İstanbul'a %20'ye varan indirim", "%20'ye varan", []int{20}},
		{"İstanbul'a %20'ye varan indirim", "%2", []int{20}}, // the brief counts, not the piece
		{"İstanbul'a %20'ye varan indirim", "İSTANBUL'A  %20", []int{20}},
		{"up to 50% off", "up to 50% off", []int{50}},
		{"yüzde 15 indirim", "yüzde 15", []int{15}},
		{"%20 yerine %30", "%20 yerine %30", []int{20, 30}},
		{"%20 yerine %30", "%30", []int{30}},
		{"%30 yerine %20 ya da %20", "%30 yerine %20 ya da %20", []int{20, 30}}, // each one once
		{"%20-30 indirim", "%20-30", []int{20, 30}},
		{"20-30% off", "20-30% off", []int{20, 30}},
		{"%20 ile 30 arası", "%20 ile 30", []int{20, 30}},
		{"%30 - 3 gün geçerli", "%30 - 3 gün", []int{30}},
		{"500 TL üzeri %20", "500 TL üzeri %20", []int{20}},

		// Words, only directly after "yüzde".
		{"Yüzde elliye varan indirim", "yüzde elliye varan", []int{50}},
		{"Yüzde elliye varan indirim", "elliye varan", []int{50}},
		{"YÜZDE KIRK'A kadar", "yüzde kırk'a kadar", []int{40}},
		{"yüzde ona varan", "yüzde ona varan", []int{10}},
		{"yüzde otuza kadar", "yüzde otuza", []int{30}},
		{"yüzde altmışa varan", "yüzde altmışa", []int{60}},
		{"yüzde altıya varan", "yüzde altıya", []int{6}},
		{"yüzde dörde varan", "yüzde dörde", []int{4}},
		{"yüzde yirmi beşe varan", "yüzde yirmi beşe varan", []int{25}},
		{"yüzde yirmiden başlayan", "yüzde yirmiden", []int{20}},
		{"yüzde yüz", "yüzde yüz", []int{100}},

		// Nothing that can be read for certain.
		{"yüzde yirmi otuz indirim", "yüzde yirmi otuz", nil},
		{"yüzde yirmi ile otuz arası", "yüzde yirmi ile otuz", nil},
		{"yüzde yirmi-otuz", "yüzde yirmi-otuz", nil},
		{"yüzde yirmiden otuza", "yüzde yirmiden otuza", nil},
		{"yüzde elli bir üründe", "yüzde elli bir üründe", nil}, // 51, or 50 on one product
		{"yüzde yüz elli", "yüzde yüz elli", nil},
		{"yüzde iki buçuk", "yüzde iki buçuk", nil},
		{"yüzde iki virgül beş", "yüzde iki virgül beş", nil},
		{"yüzde 2 buçuk", "yüzde 2 buçuk", nil},
		{"%2,5 indirim", "%2,5", nil},
		{"yüzde yirmi 5", "yüzde yirmi 5", nil},
		{"yüzde onlarca ürün", "yüzde onlarca", nil},
		{"yüzde ellilere varan", "yüzde ellilere", nil},
		{"yüzde kaç olsun", "yüzde kaç", nil},
		{"%150 indirim", "%150", nil},
		{"%0 faiz", "%0", nil},
		{"up to fifty percent", "up to fifty percent", nil},
	} {
		values, source := ReadOffer(tt.quote, tt.brief, nil)
		if !slices.Equal(values, tt.want) || source != FromBrief {
			t.Errorf("%q in %q: got %v from %q, want %v from the brief", tt.quote, tt.brief, values, source, tt.want)
		}
	}
}

func TestReadOfferNeedsAPercentageInTheQuote(t *testing.T) {
	const brief = "İstanbul'da %20'ye varan indirim, bu yüzden elli kişi, yarı fiyatına"
	for _, quote := range []string{"İstanbul", "bu yüzden elli", "yarı fiyatına", "%90", "", " "} {
		if values, source := ReadOffer(quote, brief, nil); values != nil || source != "" {
			t.Errorf("%q: got %v from %q", quote, values, source)
		}
	}
}

// The newest answer decides, and values are never collected from several texts.
func TestReadOfferSource(t *testing.T) {
	answers := []string{"%30 ile %40", "%30'a varan"}
	if values, source := ReadOffer("%30", "%30 veya %50", answers); !slices.Equal(values, []int{30}) || source != FromAnswer {
		t.Errorf("got %v from %q", values, source)
	}
	if values, source := ReadOffer("%30 veya %50", "%30 veya %50", answers); !slices.Equal(values, []int{30, 50}) || source != FromBrief {
		t.Errorf("got %v from %q", values, source)
	}
}

func TestSame(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"kadın müşterilere", " Kadın  MÜŞTERİLERE ", true},
		{"u\u0308ye", "üye", true},
		{"VIP customers", "vip customers", true}, // Turkish makes this "vıp"
		{"exclude non vip customers", "vip customers", false},
		{"vip customers", "exclude non vip customers", false},
		{"kadın müşterilere", "kadın müşteriler", false},
		{"", "", false},
		{"", "x", false},
	} {
		if got := Same(tt.a, tt.b); got != tt.want {
			t.Errorf("%q and %q: got %v", tt.a, tt.b, got)
		}
	}
}
