// Package seed creates the demo customers and their shopping history.
package seed

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

const (
	customerCount = 5000

	// The same seed always produces the same customers, so counts in tests,
	// demos and evaluations can be compared.
	randomSeed = 20260101

	day = 24 * time.Hour
)

const (
	CartAdd  = "cart_add"
	Purchase = "purchase"
)

type Customer struct {
	ID           int64
	FirstName    string
	LastName     string
	City         string
	Phone        string
	Email        string
	SMSConsent   bool
	EmailConsent bool
	SignedUpAt   time.Time
}

type Event struct {
	CustomerID int64
	Type       string
	Amount     string // decimal, for example "149.90"
	OccurredAt time.Time
}

type Data struct {
	Customers []Customer
	Events    []Event
}

// Generate returns the same data for the same reference time. All dates are
// relative to it, so "in the last 30 days" always matches someone.
func Generate(reference time.Time) Data {
	// Postgres stores microseconds. Truncating keeps both sides equal.
	reference = reference.UTC().Truncate(time.Microsecond)
	rng := rand.New(rand.NewPCG(randomSeed, 0))

	var data Data
	for _, c := range edgeCases {
		data.add(c.customer, c.events, reference)
	}
	for len(data.Customers) < customerCount {
		c := randomCustomer(rng)
		data.add(c, randomEvents(rng, c.signedUpAge), reference)
	}
	return data
}

// customer and event describe dates as an age relative to the reference time.
type customer struct {
	firstName, lastName, city string
	smsConsent, emailConsent  bool
	signedUpAge               time.Duration
}

type event struct {
	kind   string
	amount string
	age    time.Duration
}

func (d *Data) add(c customer, events []event, reference time.Time) {
	id := int64(len(d.Customers) + 1)
	d.Customers = append(d.Customers, Customer{
		ID:        id,
		FirstName: c.firstName,
		LastName:  c.lastName,
		City:      c.city,
		// Numbered addresses are unique and recognizable as fake. example.com
		// is reserved for documentation.
		Phone:        fmt.Sprintf("+90500%07d", id),
		Email:        fmt.Sprintf("customer%04d@example.com", id),
		SMSConsent:   c.smsConsent,
		EmailConsent: c.emailConsent,
		SignedUpAt:   reference.Add(-c.signedUpAge),
	})
	for _, e := range events {
		d.Events = append(d.Events, Event{
			CustomerID: id,
			Type:       e.kind,
			Amount:     e.amount,
			OccurredAt: reference.Add(-e.age),
		})
	}
}

var (
	firstNames = strings.Fields(`Ayşe Fatma Emine Zeynep Elif Merve Büşra Esra
		Özlem Gül Şeyma İrem Çiğdem Defne Ece Mehmet Mustafa Ahmet Ali Hüseyin
		Hasan İbrahim Can Emre Burak Oğuz Ömer Çağrı Umut Kerem`)
	lastNames = strings.Fields(`Yılmaz Kaya Demir Çelik Şahin Yıldız Yıldırım
		Öztürk Aydın Özdemir Arslan Doğan Kılıç Aslan Çetin Kara Koç Kurt Özkan
		Şimşek Polat Korkmaz Erdoğan Güneş Aksoy`)
	// Larger cities appear more often.
	cities = strings.Fields(`İstanbul İstanbul İstanbul İstanbul İstanbul
		İstanbul Ankara Ankara Ankara İzmir İzmir Bursa Bursa Antalya Antalya
		Konya Adana Gaziantep Eskişehir Trabzon`)
)

func randomCustomer(rng *rand.Rand) customer {
	return customer{
		firstName:    pick(rng, firstNames),
		lastName:     pick(rng, lastNames),
		city:         pick(rng, cities),
		smsConsent:   rng.IntN(100) < 70,
		emailConsent: rng.IntN(100) < 80,
		signedUpAge:  randomAge(rng, 730*day),
	}
}

// randomEvents returns purchases of the last 180 days and cart additions of the
// last 90 days, but none from before the customer signed up.
func randomEvents(rng *rand.Rand, signedUpAge time.Duration) []event {
	var events []event
	for range rng.IntN(4) {
		events = append(events, event{Purchase, randomAmount(rng), randomAge(rng, min(180*day, signedUpAge))})
	}
	for range rng.IntN(3) {
		events = append(events, event{CartAdd, randomAmount(rng), randomAge(rng, min(90*day, signedUpAge))})
	}
	return events
}

// randomAge returns a duration from zero up to and including the oldest age.
func randomAge(rng *rand.Rand, oldest time.Duration) time.Duration {
	return time.Duration(rng.Int64N(int64(oldest) + 1))
}

func randomAmount(rng *rand.Rand) string {
	return fmt.Sprintf("%d.%02d", 50+rng.IntN(2950), rng.IntN(100))
}

func pick(rng *rand.Rand, values []string) string {
	return values[rng.IntN(len(values))]
}
