package content

// Preview is a text as one invented customer would get it.
type Preview struct {
	Customer Customer
	Message  Message
}

// sampleCustomers are invented, so a preview never shows the data of a real one.
var sampleCustomers = []Customer{
	{FirstName: "Ayşe", LastName: "Yılmaz", City: "İstanbul"},
	{FirstName: "Can", LastName: "Ak", City: "Van"},
	{FirstName: "Muhammed Selahaddin", LastName: "Karamanoğlu", City: "Afyonkarahisar"},
}

// Previews renders a text for some invented customers, exactly like the messages
// that are sent. It says nothing about whether the text is valid: the longest name
// in the audience can be longer than these.
func Previews(channel string, m Message) (previews []Preview) {
	for _, c := range sampleCustomers {
		previews = append(previews, Preview{Customer: c, Message: Render(channel, m, c)})
	}
	return previews
}
