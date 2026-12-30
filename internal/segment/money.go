package segment

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// kurus is an amount of money in hundredths of a lira. A whole number is exact,
// and a floating point number is not: it cannot even hold 0.10.
type kurus int64

const maxSpent kurus = 10_000_000_00 // 10,000,000 TL

// Plain digits only. JSON also allows 5e3 and -1, which nobody types as a price.
var liraFormat = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]{1,2}))?$`)

// parseLira reads the text of a JSON number, such as 5000 or 149.9, so the value
// is never a floating point number on the way. A third decimal is an error,
// because rounding would silently change the limit.
func parseLira(text string) (amount kurus, problem string) {
	parts := liraFormat.FindStringSubmatch(text)
	if parts == nil {
		return 0, codeInvalidAmount
	}
	decimals := (parts[2] + "00")[:2] // .9 means 90 kuruş
	n, err := strconv.ParseInt(parts[1]+decimals, 10, 64)
	if err != nil || kurus(n) > maxSpent {
		return 0, codeOutOfRange
	}
	return kurus(n), ""
}

// String returns the amount in lira, as JSON and Postgres read it.
func (k kurus) String() string {
	return strings.TrimSuffix(fmt.Sprintf("%d.%02d", k/100, k%100), ".00")
}
