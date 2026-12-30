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

// Previews renders a text for some invented customers, with the same values as the
// messages that are sent. It is plain text also for an email, so the UI never has to
// show HTML. It says nothing about whether the text is valid: the longest name in the
// audience can be longer than these.
func Previews(channel string, m Message) (previews []Preview) {
	for _, c := range sampleCustomers {
		p := Preview{Customer: c, Message: Message{Body: Personalize(m.Body, c)}}
		if channel == Email {
			p.Message.Subject = Personalize(m.Subject, c)
		}
		previews = append(previews, p)
	}
	return previews
}
