package campaign

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/seed"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// The most combinations with the slowest rules, on the demo data. Every rule has six
// types of conditions, and they are so wide that hardly any customer is ruled out
// early. The time is only logged, because it depends on the machine:
//
//	make test ARGS="-run MostExpensiveCounts -v"
func TestMostExpensiveCounts(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	if _, err := seed.InsertIfEmpty(ctx, db); err != nil {
		t.Fatal(err)
	}
	question := func(id, format string, values ...int) Question {
		q := Question{ID: id, Kind: AboutAudience}
		for _, v := range values {
			q.Options = append(q.Options, Option{ID: fmt.Sprint(v), Conditions: jsontext.Value("[" + fmt.Sprintf(format, v) + "]")})
		}
		return q
	}
	c := Clarification{
		Conditions: jsontext.Value(`[{"type":"signed_up","within_days":3650},{"type":"purchased","within_days":3650}]`),
		Questions: []Question{
			question("changed", `{"type":"not_purchased","within_days":%d}`, 1, 2),
			question("q1", `{"type":"abandoned_cart","within_days":%d}`, 3650, 3649, 3648),
			question("q2", `{"type":"added_to_cart","within_days":%d}`, 3650, 3649, 3648),
			question("q3", `{"type":"total_spent","min":%d}`, 1, 2, 3),
		},
	}

	for range 3 {
		start := time.Now()
		counts, err := CountCombinations(ctx, db, c)
		if err != nil || len(counts.Combinations) != MaxCombinations {
			t.Fatalf("got %+v, error %v", counts, err)
		}
		t.Logf("%d combinations in %v, %d of %d customers in the first", len(counts.Combinations),
			time.Since(start).Round(time.Millisecond), counts.Combinations[0].Matched, counts.Customers)

		// Each number belongs to its combination.
		combinations, err := c.Combinations()
		if err != nil {
			t.Fatal(err)
		}
		for i, combination := range combinations {
			want, err := CountAudience(ctx, db, combination.Rule, counts.ReferenceTime)
			got := counts.Combinations[i]
			if err != nil || got.Matched != want.Matched || got.SMS != want.SMS || got.Email != want.Email || want.Matched == 0 ||
				fmt.Sprint(got.Choice) != fmt.Sprint(combination.Choice) {
				t.Fatalf("%v: got %+v, want %+v, error %v", combination.Choice, got, want, err)
			}
		}
	}
}

// Every number on the screen describes one moment. Here two options always select
// the same customers, while others sign up all the time.
func TestCountsDescribeOneMoment(t *testing.T) {
	t.Parallel()
	c := newTestCampaign(t)
	question := `{"text":"T","quote":"yeni","options":[{"label":"A","detail":"","conditions":[{"type":"signed_up","within_days":3650}]},{"label":"B","detail":"","conditions":[{"type":"signed_up","within_days":3649}]},{"label":"C","detail":"","conditions":[{"type":"signed_up","within_days":3648}]}],"recommendation":null}`
	a, err := llm.ParseAnalysis([]byte(output(`[]`, noOffer, `[]`, question)), llm.AnalysisInput{Brief: "yeni"})
	if err != nil {
		t.Fatal(err)
	}
	var d Dialog
	if _, err := d.Receive("yeni", "round-1", a, false); err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var signups atomic.Int64
	go func() {
		var err error
		for id := 11; ctx.Err() == nil && err == nil; id++ {
			_, err = c.db.Exec(context.Background(), insertCustomers, id, id, reference)
			signups.Add(1)
		}
		done <- err
	}()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for range 50 {
		before := signups.Load()
		counts, err := CountCombinations(ctx, c.db, *d.Current)
		if err != nil {
			t.Fatal(err)
		}
		if counts == nil || len(counts.Combinations) != 3 {
			t.Fatalf("got %+v", counts)
		}
		for _, count := range counts.Combinations {
			if count.Matched != counts.Customers || count.Matched < 10 {
				t.Fatalf("different moments: %+v", counts)
			}
		}
		if counts.ReferenceTime.IsZero() {
			t.Fatal("no reference time")
		}
		testdb.WaitFor(t, "another signup", func() bool { return signups.Load() > before })
	}
}
