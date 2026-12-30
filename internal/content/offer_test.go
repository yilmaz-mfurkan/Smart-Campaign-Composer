package content

import (
	"slices"
	"testing"
)

func TestPercentages(t *testing.T) {
	yes := func(value int) percentage { return percentage{value: value, clear: true} }
	unclear := percentage{}
	tests := map[string][]percentage{
		"%30 indirim":              {yes(30)},
		"% 30 indirim":             {yes(30)},
		"30% off":                  {yes(30)},
		"30 % off":                 {yes(30)},
		"％30 indirim":              {yes(30)}, // full width, as on some keyboards
		"yüzde 30":                 {yes(30)},
		"YÜZDE 30 İNDİRİM":         {yes(30)},
		"yu\u0308zde 30":           {yes(30)},
		"30 percent off":           {yes(30)},
		"%30'luk indirim":          {yes(30)},
		"yüzde 2 buçuk indirim":    {unclear}, // 2.5 and not 2
		"%2 buçuk":                 {unclear},
		"%20 yerine %30":           {yes(20), yes(30)},
		"sepette %20 + %10":        {yes(20), yes(10)},
		"%100 pamuk":               {yes(100)},
		"saat 18.00 %30 indirim":   {yes(30)}, // not 00%
		"30% 40 TL üzeri":          {yes(30)}, // not 40
		"18-20 Mart %30 indirim":   {yes(30)},
		"%30 indirim yarına kadar": {yes(30)},
		"%30 Cuma'ya kadar":        {yes(30)},

		// A second number that is a date, a time or an amount is not a range.
		"%30 - 31 Aralık'a kadar":        {yes(30)},
		"%30 - 31.12.2026":               {yes(30)},
		"Saat 18.00 - %30 indirim":       {yes(30)},
		"5 Mart 18:30 - %30":             {yes(30)},
		"%30 - 500 TL ve üzeri":          {yes(30)},
		"%30 ile 100 TL kupon":           {yes(30)},
		"%20 - 50 TL kupon":              {yes(20)},
		"%20 - 1.500 TL üzeri":           {yes(20)},
		"%20 - 30 gün geçerli":           {yes(20)},
		"30% - 31 December":              {yes(30)},
		"%30 - 2027 kampanyası":          {yes(30)}, // more than 100 is no percentage
		"2027-%30 indirim":               {yes(30)},
		"benefit from 30% off":           {yes(30)},
		"benefiting from a 30% discount": {yes(30)},

		// Otherwise it is only a range if it is larger, joined or a percentage.
		"%30 - 3 gün geçerli":           {yes(30)},
		"%30-3 gün":                     {yes(30)},
		"2026 - %30 indirim":            {yes(30)},
		"%30 indirim - 5 Ocak'a kadar":  {yes(30)},
		"%30 indirim cumaya kadar":      {yes(30)},
		"%30 bugün başlayan kampanyada": {yes(30)},
		"%30 indirim bugün başlayan":    {yes(30)},
		"en çok satanlarda %30 indirim": {yes(30)},
		"buy 2 and 30% off":             {yes(30)},
		"%30 indirim sana ulaşıyor":     {yes(30)},
		"%30 indirim 500 TL üzerinde":   {yes(30)},
		"%30 indirimden daha fazlası":   {yes(30)},
		"30% off from Monday to Sunday": {yes(30)},
		"admin %30":                     {yes(30)}, // not "min"
		"%30 indirimle aradığını bulan": {yes(30)},

		// Not a percentage at all.
		"30 TL indirim":             nil,
		"bu yüzden seni bekliyoruz": nil,
		"yüzdelik":                  nil,
		"percentage":                nil,

		// Something is meant, but not one certain number.
		"yüzde otuz":                  {unclear},
		"%":                           {unclear},
		"%12,5 indirim":               {unclear},
		"%12.5 indirim":               {unclear},
		"%99999999999999999999":       {unclear},
		"%20-30 indirim":              {unclear},
		"%20 - 30 indirim":            {unclear},
		"%20-%30 indirim":             {unclear, unclear},
		"20-30% off":                  {unclear},
		"20–30% off":                  {unclear},
		"%50'ye varan indirim":        {unclear},
		"%50’ye varan":                {unclear},
		"%50 ye varan":                {unclear},
		"%50 indirime varan":          {unclear},
		"%50'ye kadar indirim":        {unclear},
		"%50 ye kadar":                {unclear},
		"up to 50% off":               {unclear},
		"UP TO %50":                   {unclear},
		"en fazla %50":                {unclear},
		"%70'e ulaşan indirim":        {unclear},
		"%50'yi bulan indirim":        {unclear},
		"%50'yi aşan":                 {unclear},
		"%50'ye çıkan indirim":        {unclear},
		"%50 indirime kadar":          {unclear},
		"%50 indirim oranına ulaşan":  {unclear},
		"%50'lere varan":              {unclear},
		"maksimum %50":                {unclear},
		"MAKSİMUM %50":                {unclear},
		"maks. %50":                   {unclear},
		"azami %50":                   {unclear},
		"up to a 50% discount":        {unclear},
		"as much as 50% off":          {unclear},
		"MAXIMUM 50%":                 {unclear},
		"en az %20":                   {unclear},
		"min. %20":                    {unclear},
		"asgari yüzde 20":             {unclear},
		"%20'den başlayan":            {unclear},
		"%20 den başlayan":            {unclear},
		"from 20% off":                {unclear},
		"at least 20%":                {unclear},
		"20% or more":                 {unclear},
		"20 to 30% off":               {unclear},
		"between 20 and 30%":          {unclear},
		"between 20% and 30%":         {unclear, unclear},
		"%20'den %30'a kadar":         {unclear, unclear},
		"%20 ve üzeri":                {unclear},
		"%20/30":                      {unclear},
		"50-30% indirim":              {unclear},
		"%50-30 indirim":              {unclear},
		"%20-30 güneş kreminde":       {unclear}, // not "gün"
		"12.5-30% off":                {unclear},
		"discounts from 20%":          {unclear},
		"%50'ye dek":                  {unclear},
		"%50 indirime dek":            {unclear},
		"%30 veya daha fazla":         {unclear},
		"30% and up":                  {unclear},
		"up to an extra 50% off":      {unclear},
		"en fazla ek %50":             {unclear},
		"neredeyse %50":               {unclear},
		"almost 50% off":              {unclear},
		"%50'ye ulaşıyor":             {unclear},
		"indirim %50'ye varıyor":      {unclear},
		"%50'den fazla indirim":       {unclear},
		"%50'nin altında":             {unclear},
		"%30'un üzerinde":             {unclear},
		"yaklaşık %30":                {unclear},
		"%20 ile 30 arası":            {unclear},
		"%20 ila 30 indirim":          {unclear},
		"%20 ile %30 arası":           {unclear, unclear},
		"yüzde 20 ile yüzde 30 arası": {unclear, unclear},
		"yüzde 50'ye varan":           {unclear},
	}
	for text, want := range tests {
		got := percentages(normalize(text))
		if len(got) != len(want) {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
			continue
		}
		for i := range want {
			if got[i].clear != want[i].clear || want[i].clear && got[i].value != want[i].value {
				t.Errorf("%q: got %+v, want %+v", text, got, want)
			}
		}
	}
}

func TestCheckEvidence(t *testing.T) {
	const brief = "Sepetini terk edenlere %30 indirim yapalım"
	tests := []struct {
		name    string
		percent int
		quote   string
		sources []string
		want    Evidence
	}{
		{"value and quote agree", 30, "%30 indirim", []string{brief}, EvidenceMatches},
		{"value contradicts the quote", 50, "%30 indirim", []string{brief}, EvidenceWrong},
		{"invented quote", 50, "%50 indirim", []string{brief}, EvidenceWrong},
		{"no quote", 30, "", []string{brief}, EvidenceWrong},
		{"only spaces", 30, "  ", []string{brief}, EvidenceWrong},
		{"quote from an answer", 25, "yüzde 25", []string{brief, "yüzde 25 olsun"}, EvidenceMatches},
		{"other case and spaces", 30, "YÜZDE  30 İNDİRİM", []string{"yüzde 30\nindirim"}, EvidenceMatches},
		{"decomposed letters", 30, "yu\u0308zde 30", []string{"yüzde 30 olsun"}, EvidenceMatches},
		{"quote without a percentage", 30, "Sepetini terk edenlere", []string{brief}, EvidenceUnclear},

		{"two numbers", 30, "%20 yerine %30", []string{"%20 yerine %30 olsun"}, EvidenceUnclear},
		{"one of two numbers", 30, "%30", []string{"%20 yerine %30 olsun"}, EvidenceMatches},
		{"none of the two numbers", 50, "%20 yerine %30", []string{"%20 yerine %30 olsun"}, EvidenceWrong},
		{"same number twice", 30, "%30, evet %30", []string{"%30, evet %30"}, EvidenceMatches},
		{"words", 30, "yüzde otuz", []string{"yüzde otuz indirim"}, EvidenceUnclear},
		{"range", 20, "%20-30", []string{"%20-30 indirim"}, EvidenceUnclear},
		{"upper limit", 50, "%50'ye varan", []string{"%50'ye varan indirim"}, EvidenceUnclear},

		// The quote leaves out what matters. The words around it still count.
		{"cut before varan", 50, "%50", []string{"%50'ye varan indirim"}, EvidenceUnclear},
		{"cut in a range", 20, "%20", []string{"%20-30 indirim"}, EvidenceUnclear},
		{"cut after up to", 50, "50%", []string{"up to 50% off"}, EvidenceUnclear},
		{"cut before ulaşan", 70, "%70", []string{"%70'e ulaşan indirim yapalım"}, EvidenceUnclear},
		{"cut after a lower limit", 20, "%20 indirim", []string{"en az %20 indirim"}, EvidenceUnclear},
		{"cut in a range with words", 20, "%20", []string{"%20 ile %30 arası"}, EvidenceUnclear},
		{"with a deadline", 30, "%30 indirim", []string{"Cuma'ya kadar %30 indirim yapalım"}, EvidenceMatches},
		{"cut inside a number", 3, "%3", []string{brief}, EvidenceWrong},
		// A piece of a percentage proves nothing. The LLM has to quote again.
		{"only the number", 30, "30", []string{brief}, EvidenceWrong},
		{"only the sign", 30, "%", []string{brief}, EvidenceWrong},
		{"part of the number", 30, "%3", []string{brief}, EvidenceWrong},
		{"last digit", 30, "0 indirim", []string{brief}, EvidenceWrong},
		{"only the word", 30, "yüzde", []string{"yüzde 30 indirim"}, EvidenceWrong},
		{"whole and a piece of another", 30, "0 yerine %30", []string{"%20 yerine %30 olsun"}, EvidenceWrong},
		{"whole in one place, a piece in another", 3, "%3", []string{"Kargoda %3, sepette %30"}, EvidenceMatches},
		{"piece of an upper limit", 50, "%", []string{"%50'ye varan indirim"}, EvidenceUnclear},
		{"also used as an upper limit", 50, "%50", []string{"%50 indirim, yani %50'ye varan"}, EvidenceUnclear},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckEvidence(tt.percent, tt.quote, tt.sources...); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckOffer(t *testing.T) {
	tests := []struct {
		name    string
		percent int
		body    string
		want    []string
	}{
		{"correct", 30, "Bugün tamamla, %30 indirim kazan.", nil},
		{"correct twice", 30, "%30! Evet, yüzde 30.", nil},
		{"wrong", 30, "Sepetindeki ürünlerde %40 indirim var!", []string{"offer_mismatch sms.body"}},
		{"one of two is wrong", 30, "%30 yerine %40", []string{"offer_mismatch sms.body"}},
		{"left out", 30, "Alışverişini tamamla!", []string{"offer_missing sms.body"}},
		{"unclear", 30, "%30'a varan indirim", []string{"offer_mismatch sms.body"}},
		{"wrong in words", 30, "yüzde kırk indirim", []string{"offer_mismatch sms.body"}},
		{"cotton", 30, "%100 pamuk tişörtlerde %30 indirim", []string{"offer_mismatch sms.body"}},
		{"no offer", 0, "Alışverişini tamamla!", nil},
		{"invented", 0, "%10 indirim", []string{"offer_mismatch sms.body"}},
		{"zero percent is a promise too", 0, "%0 faiz", []string{"offer_mismatch sms.body"}},
		{"zero percent in words and digits", 0, "yüzde 0 faiz", []string{"offer_mismatch sms.body"}},
		{"zero percent in English", 0, "0% interest", []string{"offer_mismatch sms.body"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codes(CheckOffer(SMS, Message{Subject: "%99", Body: tt.body}, tt.percent)); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	// In an email, the offer can be in the subject or in the body.
	for _, tt := range []struct {
		m    Message
		want []string
	}{
		{Message{Subject: "%30 indirim", Body: "Merhaba"}, nil},
		{Message{Subject: "Merhaba", Body: "%30 indirim"}, nil},
		{Message{Subject: "Merhaba", Body: "Merhaba"}, []string{"offer_missing email.body"}},
		{Message{Subject: "%40 indirim", Body: "%30 indirim"}, []string{"offer_mismatch email.subject"}},
	} {
		if got := codes(CheckOffer(Email, tt.m, 30)); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got %q, want %q", tt.m, got, tt.want)
		}
	}
}

func TestCheckGenerated(t *testing.T) {
	link, phone := []string{"link sms.body"}, []string{"phone_number sms.body"}
	tests := map[string][]string{
		"Alışverişini tamamla!":              nil,
		"Bugün 1.250,50 TL yerine 999.99 TL": nil,
		"01.01.2026 - 31.01.2026 arası":      nil,
		"01.01.2026-31.01.2026":              nil,
		"Saat 18.00'de başlıyor.Kaçırma":     nil,
		"Son 3 gün, 1000000 TL ödül":         nil,
		"05.01.2027 500 TL":                  nil, // 11 digits that start with 0
		"01.02.2027 10.00-18.00":             nil,
		"444.000.000 TL":                     nil,
		"T.C. ve A.Ş. vb. No.5":              nil,
		"2.el ürünlerde":                     nil, // second-hand
		"1.el/2.el ürünlerde":                nil,
		"2.500.000.000 TL":                   nil,
		"31.12.2026 18.00-23.00":             nil,
		"31.12.2026 18.00-23 arası":          nil,
		"n11.co":                             link,
		"https://example.com/x":              link,
		"HTTP://1.2.3.4":                     link,
		"www.magaza":                         link,
		"magaza.com.tr adresinde":            link,
		"MAĞAZA.COM":                         link,
		"bit.ly/abc":                         link,
		"bize yaz: destek@magaza.com":        link,
		"t.me/kampanya":                      link,
		"magaza.de":                          link,
		"magaza.ai":                          link,
		"MAGAZA.ME.":                         link,
		"magaza.istanbul":                    link,
		"kampanya.example/indirim":           link,
		"0500 000 00 01":                     phone,
		"0850 222 0 900":                     phone,
		"0212 222 0 222":                     phone,
		"0850 2 220 220":                     phone,
		"850 222 0 900":                      phone,
		"5000000001":                         phone,
		"0850222 0 900":                      phone,
		"0090 850 222 0 900":                 phone,
		"444 2026":                           phone, // 444 2 026
		"0 850 222 09 00":                    phone,
		"444 01 23":                          phone,
		"444 0 1 23":                         phone,
		"05000000001":                        phone,
		"0(500) 000-00-01":                   phone,
		"+90 500 000 00 01":                  phone,
		"+44 20 7946 0000":                   phone,
		"0850 222 00 00":                     phone,
		"444 0 123":                          phone,
		"4440123":                            phone,
		"www.magaza.com veya 0850 222 00 00": {"link sms.body", "phone_number sms.body"},
	}
	for text, want := range tests {
		if got := codes(CheckGenerated(SMS, Message{Body: text}, 0)); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
	// The offer is part of the check, and so is the subject.
	got := codes(CheckGenerated(Email, Message{Subject: "www.x.com", Body: "%40"}, 30))
	if want := []string{"offer_mismatch email.body", "link email.subject"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFindEvidence(t *testing.T) {
	tests := []struct {
		name         string
		percent      int
		quote, brief string
		answers      []string
		want         Evidence
		source       string
	}{
		{"in the brief", 30, "%30", "Sepette %30 indirim", []string{"Evet"}, EvidenceMatches, FromBrief},
		{"in an answer", 25, "%25", "İndirim yapalım", []string{"%25 olsun"}, EvidenceMatches, FromAnswer},
		{"in both", 30, "%30", "Sepette %30 indirim", []string{"evet, %30"}, EvidenceMatches, FromAnswer},
		// The answer settles what the brief left open. Otherwise, the same question
		// would come back every time.
		{"answer to an unclear brief", 50, "%50", "%50'ye varan indirim", []string{"herkese %50"}, EvidenceMatches, FromAnswer},
		{"unclear answer to a clear brief", 50, "%50", "%50 indirim", []string{"aslında %50'ye varan"}, EvidenceUnclear, FromAnswer},
		{"the newest answer counts", 50, "%50", "İndirim", []string{"%50 olsun", "yok, %50'ye varan"}, EvidenceUnclear, FromAnswer},
		{"nowhere", 30, "%30", "İndirim yapalım", []string{"Evet"}, EvidenceWrong, ""},
		{"another number", 40, "%30", "Sepette %30 indirim", nil, EvidenceWrong, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, source := FindEvidence(tt.percent, tt.quote, tt.brief, tt.answers)
			if got != tt.want || source != tt.source {
				t.Errorf("got %v from %q, want %v from %q", got, source, tt.want, tt.source)
			}
		})
	}
}

func TestContains(t *testing.T) {
	texts := []string{"Sepete ürün EKLEYİP\nalmayanlar", "Ankara olsun"}
	for quote, want := range map[string]bool{
		"ekleyip almayan": true, "ankara": true, "u\u0308ru\u0308n": true,
		"daha geniş kitle": false, "": false, "  ": false,
	} {
		if got := Contains(quote, texts...); got != want {
			t.Errorf("%q: got %v, want %v", quote, got, want)
		}
	}
}
