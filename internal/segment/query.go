package segment

import (
	"fmt"
	"strings"
	"time"
)

// Everyone matches all customers who had signed up at the reference time, which
// is the first parameter.
const Everyone = `c.signed_up_at <= $1`

// nobody is the SQL that comes with an error. A caller that ignores the error
// selects no customers instead of all of them.
const nobody = `false`

// Where returns the SQL condition for the matching rows of `customers c`. The
// parameters are numbered from $1, so a caller can add its own after them.
//
// The reference time is a parameter, because the clock of the database would give
// a different answer each time. Everything after it is ignored.
func (r Rule) Where(reference time.Time) (sql string, args []any, err error) {
	args = []any{reference}
	switch {
	case r.scope == AllCustomers && len(r.conditions) == 0:
		return Everyone, args, nil
	case r.scope == Segment && len(r.conditions) > 0:
	default:
		return nobody, nil, errNotValidated
	}

	// param adds a value and returns its placeholder. Values reach the query only
	// through it.
	param := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	parts := []string{Everyone}
	for _, c := range r.conditions {
		part, err := c.sql(reference, param)
		if err != nil {
			return nobody, nil, err
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "\n AND "), args, nil
}

// sql returns the condition for one customer c. Leaving out a condition would
// make the audience larger, so an unusable one is an error.
func (c condition) sql(reference time.Time, param func(any) string) (string, error) {
	switch c.kind {
	case city:
		if len(c.cities) == 0 {
			return "", errNotValidated
		}
		return `c.city = ANY(` + param(c.cities) + `)`, nil
	case totalSpent:
		return c.spentSQL(param)
	}

	if c.withinDays < 1 {
		return "", errNotValidated
	}
	// 24 hours per day, so the result does not depend on a time zone.
	start := func() string { return param(reference.Add(-time.Duration(c.withinDays) * 24 * time.Hour)) }

	switch c.kind {
	case signedUp:
		return `c.signed_up_at > ` + start(), nil
	case addedToCart:
		return eventSince("cart_add", start(), ""), nil
	case purchased:
		return eventSince("purchase", start(), ""), nil
	case notPurchased:
		return `NOT ` + eventSince("purchase", start(), ""), nil
	case abandonedCart:
		// One cart addition without a later purchase is enough.
		return eventSince("cart_add", start(), `
			AND NOT EXISTS (SELECT FROM customer_events p
			                WHERE p.customer_id = c.id AND p.type = 'purchase'
			                  AND p.occurred_at > e.occurred_at AND p.occurred_at <= $1)`), nil
	}
	return "", errNotValidated
}

// eventSince is true if the customer has an event of this type after the start
// and until the reference time.
func eventSince(eventType, start, and string) string {
	return `EXISTS (SELECT FROM customer_events e
			WHERE e.customer_id = c.id AND e.type = '` + eventType + `'
			  AND e.occurred_at > ` + start + ` AND e.occurred_at <= $1` + and + `)`
}

// spentSQL compares the sum of all purchases. Both limits are included. Amounts
// are sent as text and compared as numeric, so the comparison is exact.
func (c condition) spentSQL(param func(any) string) (string, error) {
	// Without a purchase the sum is null, but the customer has spent 0.
	const spent = `(SELECT coalesce(sum(p.amount), 0) FROM customer_events p
			WHERE p.customer_id = c.id AND p.type = 'purchase' AND p.occurred_at <= $1)`
	switch {
	case c.min != nil && c.max != nil:
		return spent + ` BETWEEN ` + param(c.min.String()) + `::numeric AND ` + param(c.max.String()) + `::numeric`, nil
	case c.min != nil:
		return spent + ` >= ` + param(c.min.String()) + `::numeric`, nil
	case c.max != nil:
		return spent + ` <= ` + param(c.max.String()) + `::numeric`, nil
	}
	return "", errNotValidated
}
