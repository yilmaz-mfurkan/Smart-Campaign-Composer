package segment

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// provinces are the cities a rule can contain, spelled as in the database.
var provinces = []string{
	"Adana", "Adıyaman", "Afyonkarahisar", "Ağrı", "Aksaray", "Amasya", "Ankara", "Antalya", "Ardahan",
	"Artvin", "Aydın", "Balıkesir", "Bartın", "Batman", "Bayburt", "Bilecik", "Bingöl", "Bitlis", "Bolu",
	"Burdur", "Bursa", "Çanakkale", "Çankırı", "Çorum", "Denizli", "Diyarbakır", "Düzce", "Edirne", "Elazığ",
	"Erzincan", "Erzurum", "Eskişehir", "Gaziantep", "Giresun", "Gümüşhane", "Hakkari", "Hatay", "Iğdır",
	"Isparta", "İstanbul", "İzmir", "Kahramanmaraş", "Karabük", "Karaman", "Kars", "Kastamonu", "Kayseri",
	"Kilis", "Kırıkkale", "Kırklareli", "Kırşehir", "Kocaeli", "Konya", "Kütahya", "Malatya", "Manisa",
	"Mardin", "Mersin", "Muğla", "Muş", "Nevşehir", "Niğde", "Ordu", "Osmaniye", "Rize", "Sakarya", "Samsun",
	"Siirt", "Sinop", "Sivas", "Şanlıurfa", "Şırnak", "Tekirdağ", "Tokat", "Trabzon", "Tunceli", "Uşak",
	"Van", "Yalova", "Yozgat", "Zonguldak",
}

var provinceByKey = func() map[string]string {
	m := make(map[string]string, len(provinces))
	for _, p := range provinces {
		m[cityKey(p)] = p
	}
	return m
}()

// findCity returns the spelling we use for a city, however it was typed.
func findCity(name string) (city string, ok bool) {
	city, ok = provinceByKey[cityKey(name)]
	return city, ok
}

// cityKey is the same for every way to type a city. Lower case alone is not
// enough: "Istanbul" from an English keyboard would become "ıstanbul" in Turkish.
func cityKey(name string) string {
	// NFD splits ş into s and a mark, and İ into I and a mark. ı has no mark.
	withoutMarks := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'ı':
			return 'i'
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(name))
	return strings.TrimSpace(withoutMarks)
}
