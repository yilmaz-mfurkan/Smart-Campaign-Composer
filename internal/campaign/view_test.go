package campaign

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

func (s *serviceTest) view() View {
	s.t.Helper()
	v, err := s.View(context.Background(), s.id)
	if err != nil {
		s.t.Fatal(err)
	}
	return v
}

func (s *serviceTest) wantTitle(want string) {
	s.t.Helper()
	list, err := s.List(context.Background())
	if err != nil || len(list) != 1 {
		s.t.Fatalf("got list %+v, %v", list, err)
	}
	if got := s.view().Title; got != want || list[0].Title != want {
		s.t.Errorf("got title %q and %q in the list, want %q", got, list[0].Title, want)
	}
}

func TestTitle(t *testing.T) {
	t.Parallel()
	const brief = "Ankara'daki müşterilere yüzde elliye varan indirimi duyuralım"
	ctx := context.Background()
	s := newServiceTest(t, fails(errors.New("outage")), says(output(inAnkaraRule, unclearOffer, `[]`)), hangs)
	s.mustCreate(brief)
	s.wait(AnalysisFailed)
	s.wantTitle(brief) // nothing better exists

	if err := s.Retry(ctx, s.id, 1); err != nil {
		t.Fatal(err)
	}
	c := s.wait(NeedsInput)
	s.wantTitle("Sepeti hatırlat")
	if !c.Dialog.Current.OwnTextAllowed {
		t.Error("the first round allows no own text")
	}

	// It must not change back to the brief while the next analysis is running.
	answer := `{"clarification_id":"` + c.Dialog.Current.ID + `","answers":[{"question":"offer","text":"%50 olsun"}]}`
	if err := s.submit(2, answer); err != nil {
		t.Fatal(err)
	}
	s.waitForCalls(3)
	s.wantTitle("Sepeti hatırlat")
}

func TestTitleFollowsTheGoal(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	s.wantTitle("Sepeti hatırlat")
	s.mustEdit(1, Edit{Intent: []byte(`{"offer":{"type":"none"},"tone":"formal","language":"tr","message_goal":"Yeni hedef"}`)})
	s.wantTitle("Yeni hedef")
}

func TestList(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t)
	list, err := s.List(context.Background())
	if err != nil || list == nil || len(list) != 0 {
		t.Errorf("without campaigns: got %#v, %v", list, err)
	}
	s.exec(`INSERT INTO campaigns (id, brief, status, created_at) VALUES
		('00000000-0000-0000-0000-000000000001', 'old', 'completed', '2020-01-01'),
		('00000000-0000-0000-0000-000000000002', 'new', 'sending', '2020-01-02')`)
	s.exec(`INSERT INTO messages (campaign_id, customer_id, channel, recipient, body, status)
		SELECT '00000000-0000-0000-0000-000000000001', id, 'sms', phone, 'a', CASE WHEN id <= 3 THEN 'unknown' ELSE 'sent' END FROM customers`)
	list, err = s.List(context.Background())
	if err != nil || len(list) != 2 {
		t.Fatalf("got %+v, %v", list, err)
	}
	if list[0].Title != "new" || list[0].Status != Sending || list[0].UnknownCount != 0 || list[1].Title != "old" || list[1].UnknownCount != 3 {
		t.Errorf("got %+v", list)
	}
	if want := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC); !list[1].CreatedAt.Equal(want) && list[1].CreatedAt.IsZero() {
		t.Errorf("got %v", list[1].CreatedAt)
	}
}

func TestViewInReview(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	v := s.view()
	if v.ID != s.id || v.Brief != ankaraBrief || v.CreatedAt.IsZero() || v.ApprovedAt != nil || v.Delivery != nil || !v.ReadAt.After(v.CreatedAt) {
		t.Errorf("got %+v", v)
	}
	if v.Snapshot == nil || v.Snapshot.Audience != (Audience{Customers: 10, Matched: 6, SMS: 3, Email: 3}) || v.Change != nil {
		t.Errorf("got snapshot %+v, change %+v", v.Snapshot, v.Change)
	}
	// 6 of 10 is more than half.
	if len(v.Review.Blockers) != 0 || len(v.Review.Warnings) != 1 || !reflect.DeepEqual(v.Review.Lengths, []Length{{Field: "sms.body", Limit: 160, Longest: 19}}) {
		t.Errorf("got review %+v", v.Review)
	}

	// Two more in Ankara, and one who left.
	s.exec(`UPDATE customers SET city = 'Ankara' WHERE id IN (7, 8)`)
	s.exec(`UPDATE customers SET city = 'Bursa' WHERE id = 1`)
	if err := s.Refresh(context.Background(), s.id, 1); err != nil {
		t.Fatal(err)
	}
	if v = s.view(); v.Change == nil || *v.Change != (Change{Added: 2, Removed: 1}) {
		t.Errorf("after a new count: got %+v", v.Change)
	}
	// Another rule has another audience, so a difference would say nothing.
	s.mustEdit(2, Edit{Rule: []byte(everyone)})
	if v = s.view(); v.Change != nil {
		t.Errorf("after another rule: got %+v", v.Change)
	}
	if len(v.Review.Blockers) != 1 || v.Review.Blockers[0].Code != "content_stale" {
		t.Errorf("got blockers %+v", v.Review.Blockers)
	}

	// The time of the state decides, not the time of the last change.
	s.exec(`UPDATE audience_snapshots SET reference_time = reference_time - interval '15 minutes'`)
	if v = s.view(); !slices.ContainsFunc(v.Review.Blockers, func(p content.Problem) bool { return p.Code == "snapshot_expired" }) {
		t.Errorf("got blockers %+v", v.Review.Blockers)
	}
	s.exec(`UPDATE campaigns SET status = 'completed'`)
	if v = s.view(); v.Review.Blockers != nil || v.Review.Warnings != nil {
		t.Errorf("a finished campaign has a review: %+v", v.Review)
	}
}

func TestViewOfAnUnknownCampaign(t *testing.T) {
	t.Parallel()
	s := newServiceTest(t)
	if _, err := s.View(context.Background(), "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestDelivery(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	if v := s.view(); v.ApprovedAt == nil || !slices.Equal(v.Delivery, []ChannelDelivery{{Channel: "sms", Pending: 3}, {Channel: "email", Pending: 3}}) {
		t.Errorf("got %+v", v.Delivery)
	}
	s.exec(`UPDATE messages SET status = 'sent' WHERE channel = 'sms' AND customer_id = 1`)
	s.exec(`UPDATE messages SET status = 'sending', lease_until = now() WHERE channel = 'sms' AND customer_id = 3`)
	s.exec(`UPDATE messages SET status = 'unknown' WHERE channel = 'sms' AND customer_id = 5`)
	s.exec(`UPDATE messages SET status = 'failed' WHERE channel = 'email' AND customer_id = 1`)
	s.exec(`UPDATE messages SET status = 'skipped' WHERE channel = 'email' AND customer_id > 1`)
	later := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	s.exec(`UPDATE channel_limits SET cooldown_until = $1, circuit_open_until = $1::timestamptz - interval '1 minute'`, later)
	want := []ChannelDelivery{
		{Channel: "sms", Sent: 1, Sending: 1, Unknown: 1, PausedUntil: later},
		// Nothing is left, so nobody has to wait for anything.
		{Channel: "email", Failed: 1, Skipped: 2},
	}
	if v := s.view(); !slices.Equal(v.Delivery, want) {
		t.Errorf("got %+v, want %+v", v.Delivery, want)
	}
	s.exec(`UPDATE channel_limits SET cooldown_until = now() - interval '1 second', circuit_open_until = $1`, later)
	if v := s.view(); v.Delivery[0].PausedUntil != later {
		t.Errorf("open circuit: got %+v", v.Delivery[0])
	}
	s.exec(`UPDATE channel_limits SET circuit_open_until = now() - interval '1 second'`)
	if v := s.view(); !v.Delivery[0].PausedUntil.IsZero() {
		t.Errorf("a pause in the past: got %+v", v.Delivery[0])
	}
}

// The worker completes the campaign while a state is read. The state must be the one
// from before or the one from after, and not a part of both.
func TestViewIsOneMoment(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := s.testCampaign.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `LOCK TABLE messages`); err != nil {
		t.Fatal(err)
	}
	result := make(chan View, 1)
	go func() {
		v, err := s.View(ctx, s.id)
		if err != nil {
			t.Error(err)
		}
		result <- v
	}()
	testdb.WaitFor(t, "the read to reach the messages", func() bool {
		return s.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1
	})
	if _, err := tx.Exec(ctx, `WITH done AS (UPDATE messages SET status = 'sent') UPDATE campaigns SET status = 'completed'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if v := <-result; v.Status != Sending || len(v.Delivery) != 2 || v.Delivery[0].Pending != 3 {
		t.Errorf("got status %s with %+v", v.Status, v.Delivery)
	}
}

// The browser ignores the state with the earlier read_at, so that one must never be
// the newer state.
func TestReadAtFollowsTheOrderOfTheStates(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	ctx := context.Background()
	stop := make(chan struct{})
	var changing, reading sync.WaitGroup
	changing.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				if _, err := s.testCampaign.db.Exec(ctx, `UPDATE campaigns SET version = version + 1`); err != nil {
					t.Error(err)
					return
				}
			}
		}
	})
	views := make([][]View, 12)
	for i := range views {
		reading.Go(func() {
			for range 80 {
				v, err := s.View(ctx, s.id)
				if err != nil {
					t.Error(err)
					return
				}
				views[i] = append(views[i], v)
			}
		})
	}
	reading.Wait()
	close(stop)
	changing.Wait()
	all := slices.Concat(views...)
	slices.SortFunc(all, func(a, b View) int { return a.ReadAt.Compare(b.ReadAt) })
	if !slices.IsSortedFunc(all, func(a, b View) int { return cmp.Compare(a.Version, b.Version) }) {
		t.Error("a newer state has an earlier read_at")
	}
	if all[0].Version == all[len(all)-1].Version {
		t.Error("nothing changed during the test")
	}
}
