package llm

import "strings"

// Example is a brief the marketer can start with. This list is the only place for
// them: the UI receives it from the API, and the mock knows the same texts.
type Example struct {
	Title string
	Brief string

	// What the mock answers. Claude never sees it.
	goal string
	text exampleText
}

// exampleText is the Turkish text of the mock. The offer is a sentence of its own,
// because the marketer can change or remove it. %d is the percentage.
type exampleText struct {
	sms, smsOffer            string
	subject, body, bodyOffer string
}

var examples = []Example{
	{
		Title: "New coffee collection",
		Brief: "Announce our new coffee collection to customers in Ankara and İzmir who bought from us recently. Offer 15% off this week. Write a warm, friendly SMS and email in Turkish.",
		goal:  "Announce our new coffee collection",
		text: exampleText{
			sms:       "Merhaba {{first_name}}, yeni kahve koleksiyonumuz {{city}} mağazalarımızda!",
			smsOffer:  "Bu hafta yeni çekirdeklerde %%%d indirim var.",
			subject:   "Yeni kahve koleksiyonumuz seni bekliyor",
			body:      "Yeni kahve koleksiyonumuz raflardaki yerini aldı. Çekirdeklerimizi özenle seçtik ve taze taze kavurduk.",
			bodyOffer: "Bu hafta boyunca tüm yeni çekirdeklerde %%%d indirim var. İster filtre, ister espresso, sana uygun bir kahve mutlaka var.",
		},
	},
	{
		Title: "Weekend tasting",
		Brief: "Ankara ve İzmir’de son 60 günde alışveriş yapan müşterilerimizi hafta sonu kahve tadımına davet et. Bu hafta %15 indirim sun. Türkçe, samimi bir SMS ve e-posta yaz.",
		goal:  "Hafta sonu kahve tadımına davet et",
		text: exampleText{
			sms:       "Merhaba {{first_name}}, bu hafta sonu {{city}} mağazamızda tadıma bekliyoruz.",
			smsOffer:  "Tüm kahvelerde %%%d indirim var.",
			subject:   "Bu hafta sonu kahve tadımına davetlisin",
			body:      "Hafta sonu mağazamızda dünyanın farklı köşelerinden kahveler tadıyoruz.",
			bodyOffer: "Bu hafta tüm çekirdeklerde %%%d indirim seni bekliyor.",
		},
	},
	{
		Title: "Winter brew guide",
		Brief: "Email customers in Ankara and İzmir who purchased in the past 60 days. Share our winter brewing guide and offer 15% off this week. Write in Turkish with a friendly tone.",
		goal:  "Share our winter brewing guide",
		text: exampleText{
			sms:       "Merhaba {{first_name}}, kışın kahveni nasıl demliyorsun? Yeni tariflerimiz hazır.",
			smsOffer:  "Bu hafta kış kahveleri %%%d indirimli.",
			subject:   "Kış kahveni birlikte demleyelim",
			body:      "Soğuk günlerde sıcak bir kahve için yeni tariflerimizi dene.",
			bodyOffer: "Bu hafta tüm kış kahvelerinde %%%d indirim var.",
		},
	},
	{
		Title: "Abandoned cart reminder",
		Brief: "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
		goal:  "Sepete eklenen ürünleri hatırlat",
		text: exampleText{
			sms:       "Merhaba {{first_name}}, sepetindeki ürünler seni bekliyor!",
			smsOffer:  "Şimdi %%%d indirim var.",
			subject:   "Sepetin seni bekliyor",
			body:      "Sepetine eklediğin ürünler hâlâ seni bekliyor.",
			bodyOffer: "Alışverişini şimdi %%%d indirimle tamamlayabilirsin.",
		},
	},
}

// Examples returns the briefs that the UI offers.
func Examples() []Example { return append([]Example(nil), examples...) }

// IsExample says whether a brief is one of the examples, without any change. For
// every other brief, the mock can miss something without noticing.
func IsExample(brief string) bool {
	_, ok := findExample(brief)
	return ok
}

func findExample(brief string) (Example, bool) {
	for _, e := range examples {
		if strings.TrimSpace(brief) == e.Brief {
			return e, true
		}
	}
	return Example{}, false
}
