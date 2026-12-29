package seed

// edgeCases are the first customers in the data. Random data might not contain
// these situations, and each one separates two rules that are easy to confuse or
// breaks a naive implementation.
//
// The shopping cases are all in İstanbul with a 30-day window in mind, so they
// also separate rules that contain a city.
var edgeCases = []struct {
	name     string
	customer customer
	events   []event
}{
	// Shopping history: which customers "added to cart but did not purchase"?
	{
		name:     "cart, never purchased",
		customer: istanbul("Deniz", "Aktaş"),
		events:   []event{{CartAdd, "450.00", 10 * day}},
	},
	{
		// abandoned_cart matches, not_purchased does not.
		name:     "purchased before the cart addition",
		customer: istanbul("Selin", "Ergin"),
		events:   []event{{Purchase, "300.00", 20 * day}, {CartAdd, "450.00", 10 * day}},
	},
	{
		name:     "purchased after the cart addition",
		customer: istanbul("Barış", "Tunç"),
		events:   []event{{CartAdd, "450.00", 20 * day}, {Purchase, "450.00", 10 * day}},
	},
	{
		name:     "cart addition outside the window",
		customer: istanbul("Ceren", "Uslu"),
		events:   []event{{CartAdd, "450.00", 45 * day}},
	},
	{
		name:     "purchase outside the window, cart inside",
		customer: istanbul("Tolga", "Işık"),
		events:   []event{{Purchase, "900.00", 60 * day}, {CartAdd, "450.00", 5 * day}},
	},
	{
		// not_purchased matches, although there was never a cart.
		name:     "no shopping history",
		customer: istanbul("Pınar", "Sezer"),
	},

	// Consent.
	{
		name:     "no consent at all",
		customer: customer{"Kaan", "Bulut", "Ankara", false, false, 200 * day},
		events:   []event{{CartAdd, "120.00", 3 * day}},
	},
	{
		name:     "sms consent only",
		customer: customer{"Melis", "Taş", "Ankara", true, false, 200 * day},
		events:   []event{{CartAdd, "120.00", 3 * day}},
	},
	{
		name:     "email consent only",
		customer: customer{"Onur", "Güler", "Ankara", false, true, 200 * day},
		events:   []event{{CartAdd, "120.00", 3 * day}},
	},

	// Names that end up inside messages.
	{
		name:     "very long name",
		customer: istanbul("Abdurrahman Muhammed Selahaddin", "Karamanoğluhacıosmanzade"),
		events:   []event{{CartAdd, "450.00", 10 * day}},
	},
	{
		// The ş and ü are a letter plus a combining mark: more code points than
		// the same name in NFC.
		name:     "name in decomposed Unicode",
		customer: istanbul("S\u0327u\u0308kran", "Acar"),
		events:   []event{{CartAdd, "450.00", 10 * day}},
	},
	{
		name:     "name with HTML characters",
		customer: istanbul("Ada <b>", "O'Neil & Koç"),
		events:   []event{{CartAdd, "450.00", 10 * day}},
	},
	{
		// Values must not be expanded a second time.
		name:     "name that looks like a variable",
		customer: istanbul("{{city}}", "Ünal"),
		events:   []event{{CartAdd, "450.00", 10 * day}},
	},
}

func istanbul(firstName, lastName string) customer {
	return customer{firstName, lastName, "İstanbul", true, true, 200 * day}
}
