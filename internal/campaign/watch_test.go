package campaign

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

func (s *serviceTest) watch() <-chan Event {
	s.t.Helper()
	events, stop, err := s.Watch(context.Background(), s.id)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(stop)
	return events
}

// next returns the next event, or false if the stream ended.
func (s *serviceTest) next(events <-chan Event) (Event, bool) {
	s.t.Helper()
	select {
	case e, ok := <-events:
		return e, ok
	case <-time.After(10 * time.Second):
		s.t.Fatal("no event")
		return Event{}, false
	}
}

func (s *serviceTest) mustNext(events <-chan Event) Event {
	s.t.Helper()
	e, ok := s.next(events)
	if !ok {
		s.t.Fatal("the stream ended")
	}
	return e
}

func (s *serviceTest) wantQuiet(events <-chan Event) {
	s.t.Helper()
	select {
	case e, ok := <-events:
		s.t.Errorf("got an event (%v, only delivery: %v) although nothing changed", ok, e.OnlyDelivery)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestWatchChanges(t *testing.T) {
	t.Parallel()
	text, finish := waits(writes(goodSMS))
	s := newReview(t, text)
	s.waitForTexts(1)
	events := s.watch()
	if e := s.mustNext(events); e.OnlyDelivery || e.View.ID != s.id || e.View.Texts[0].Status != Generating {
		t.Errorf("first: got %+v", e)
	}
	s.wantQuiet(events)

	// A result in the background.
	close(finish)
	if e := s.mustNext(events); e.OnlyDelivery || e.View.Texts[0].Status != Ready || e.View.Version != 1 {
		t.Errorf("text: got %+v", e)
	}
	// A request of a person, for example in another tab.
	s.mustEdit(1, Edit{Channels: []string{"email"}})
	if e := s.mustNext(events); e.View.Version != 2 {
		t.Errorf("edit: got version %d", e.View.Version)
	}
	// Every new viewer starts with the current state.
	if e := s.mustNext(s.watch()); e.View.Version != 2 || e.OnlyDelivery {
		t.Errorf("second viewer: got %+v", e)
	}
	// A refused request is no change.
	s.mustNext(events) // from the second viewer
	if err := s.Edit(context.Background(), s.id, 1, Edit{}); !errors.Is(err, ErrVersionConflict) {
		t.Fatal(err)
	}
	s.wantQuiet(events)
}

func TestWatchAnalysis(t *testing.T) {
	t.Parallel()
	finish := make(chan struct{})
	s := newServiceTest(t, func(context.Context) (string, error) { <-finish; return "", errors.New("outage") })
	s.mustCreate(ankaraBrief)
	events := s.watch()
	if e := s.mustNext(events); e.View.Status != Analyzing {
		t.Errorf("got %s", e.View.Status)
	}
	close(finish)
	if e := s.mustNext(events); e.View.Status != AnalysisFailed {
		t.Errorf("got %s", e.View.Status)
	}
}

// The periodic check changes campaigns too, without going through a request.
func TestWatchStuckCalls(t *testing.T) {
	t.Parallel()
	text, finish := late(writes(goodSMS))
	s := newReview(t, text)
	defer close(finish)
	s.waitForTexts(1)
	events := s.watch()
	s.mustNext(events)
	if err := s.failStuck(context.Background(), 0, "timeout"); err != nil {
		t.Fatal(err)
	}
	if e := s.mustNext(events); e.View.Texts[0].Status != Incomplete {
		t.Errorf("got %+v", e.View.Texts[0])
	}
}

// Other processes send the messages, so the counts are read again and again.
func TestWatchDelivery(t *testing.T) {
	t.Parallel()
	s, a := newApproval(t)
	s.refresh = 10 * time.Millisecond
	events := s.watch()
	s.mustNext(events)
	s.exec(`UPDATE channel_limits SET consecutive_failures = 1`) // nothing the marketer sees
	s.wantQuiet(events)
	if err := s.approve(a); err != nil {
		t.Fatal(err)
	}
	if e := s.mustNext(events); e.OnlyDelivery || e.View.Status != Sending || e.View.Delivery[0].Pending != 3 {
		t.Errorf("approved: got %+v", e)
	}
	s.wantQuiet(events)
	s.exec(`UPDATE messages SET status = 'sent' WHERE channel = 'sms'`)
	if e := s.mustNext(events); !e.OnlyDelivery || e.View.Delivery[0].Sent != 3 || e.View.Version != a.Version+1 {
		t.Errorf("sent: got %+v", e)
	}
	s.wantQuiet(events)
	s.exec(`WITH done AS (UPDATE messages SET status = 'sent') UPDATE campaigns SET status = 'completed'`)
	if e := s.mustNext(events); e.OnlyDelivery || e.View.Status != Completed || e.View.Delivery[1].Sent != 3 {
		t.Errorf("completed: got %+v", e)
	}
	s.wantQuiet(events)
}

// A viewer who does not read must not stop the others, or fill the memory.
func TestSlowViewerIsDropped(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	slow, fast := s.watch(), s.watch()
	version := 1
	for range 40 {
		s.mustEdit(version, Edit{Channels: []string{"sms"}})
		version++
		for s.mustNext(fast).View.Version != version {
		}
	}
	n := 0
	for range slow { // ends only if the stream was closed
		n++
	}
	if n == 0 || n > 20 {
		t.Errorf("%d events were kept", n)
	}
}

func TestWatchEnds(t *testing.T) {
	t.Parallel()
	s := newReview(t)
	s.waitText("sms", Ready)
	if _, _, err := s.Watch(context.Background(), "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown campaign: got %v", err)
	}

	watching := func() int {
		s.watchers.Lock()
		defer s.watchers.Unlock()
		return len(s.watchers.campaigns)
	}
	_, stop, err := s.Watch(context.Background(), s.id)
	if err != nil {
		t.Fatal(err)
	}
	if n := watching(); n != 1 {
		t.Errorf("%d campaigns are watched", n)
	}
	stop()
	stop() // twice is harmless
	if n := watching(); n != 0 {
		t.Errorf("%d campaigns are watched by nobody", n)
	}

	// The database is gone. The browser connects again and gets an error.
	broken := s.watch()
	s.mustNext(broken)
	s.exec(`ALTER TABLE campaign_contents RENAME TO away`)
	s.notify(s.id)
	if _, ok := s.next(broken); ok {
		t.Error("got an event without a state")
	}
	s.exec(`ALTER TABLE away RENAME TO campaign_contents`)

	// A shutdown must not wait for the browser.
	events := s.watch()
	s.mustNext(events)
	s.Stop()
	if _, ok := s.next(events); ok {
		t.Error("the stream continues after the shutdown")
	}
	late := s.watch()
	testdb.WaitFor(t, "the late stream to end", func() bool {
		select {
		case _, ok := <-late:
			return !ok
		default:
			return false
		}
	})
}
