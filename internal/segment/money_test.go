package segment

import (
	"slices"
	"testing"
)

func TestLira(t *testing.T) {
	for text, want := range map[string]kurus{
		"0": 0, "0.01": 1, "0.1": 10, "0.29": 29, "1.15": 115, "149.9": 14990, "4999.99": 499999, "5000.00": 500000,
	} {
		got, problem := parseLira(text)
		if problem != "" || got != want {
			t.Errorf("%s: got %d kuruş and problem %q, want %d", text, got, problem, want)
		}
	}
	// Every amount survives being written and read again.
	for k := kurus(0); k <= 100_00; k++ {
		if got, problem := parseLira(k.String()); problem != "" || got != k {
			t.Fatalf("%d kuruş became %q and then %d", k, k, got)
		}
	}
	if !slices.Equal([]string{kurus(5).String(), kurus(500000).String(), kurus(14990).String()}, []string{"0.05", "5000", "149.90"}) {
		t.Error("amounts are written differently")
	}
}
