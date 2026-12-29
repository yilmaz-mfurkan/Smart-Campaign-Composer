package provider

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimiterWindow(t *testing.T) {
	const ms = time.Millisecond
	// Close to the end of a calendar second.
	start := time.Date(2026, 1, 1, 0, 0, 0, int(950*ms), time.UTC)

	type batch struct {
		at           time.Duration // after start
		requests     int
		wantRefusals int
	}
	tests := []struct {
		name        string
		batches     []batch
		wantHighest int
	}{
		{"up to the limit", []batch{{0, 100, 0}}, 100},
		{"one over the limit", []batch{{0, 101, 1}}, 101},
		{"across a full second", []batch{{0, 60, 0}, {100 * ms, 60, 20}}, 120},
		{"just inside the window", []batch{{0, 100, 0}, {999 * ms, 1, 1}}, 101},
		{"window has passed", []batch{{0, 100, 0}, {1000 * ms, 100, 0}}, 100},
		{"refused requests count", []batch{{0, 150, 50}, {900 * ms, 100, 100}, {1800 * ms, 1, 1}}, 250},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l limiter
			for _, b := range tt.batches {
				refused := 0
				for range b.requests {
					if !l.allow(func() time.Time { return start.Add(b.at) }) {
						refused++
					}
				}
				if refused != b.wantRefusals {
					t.Errorf("after %v: %d of %d requests refused, want %d", b.at, refused, b.requests, b.wantRefusals)
				}
			}
			if l.highest != tt.wantHighest {
				t.Errorf("highest rate %d, want %d", l.highest, tt.wantHighest)
			}
		})
	}
}

func TestLimiterCountsParallelRequests(t *testing.T) {
	var l limiter
	var allowed atomic.Int64
	now := time.Now()
	parallel(200, func(int) {
		if l.allow(func() time.Time { return now }) {
			allowed.Add(1)
		}
	})
	if allowed.Load() != requestsPerSecond || l.total != 200 {
		t.Fatalf("allowed %d of %d requests, want 100 of 200", allowed.Load(), l.total)
	}
}

// A replay is cheap for the provider but still a request. If it did not count,
// a client could retry without limit.
func TestReplaysCountTowardsRateLimit(t *testing.T) {
	p := newTestProvider(t)
	fixed := time.Now()
	p.now = func() time.Time { return fixed }

	p.wantStatus(p.send("key-1", sms("hello")), http.StatusAccepted)
	for range requestsPerSecond - 1 {
		p.wantStatus(p.send("key-1", sms("hello")), http.StatusOK)
	}
	limited := p.send("key-1", sms("hello"))
	p.wantStatus(limited, http.StatusTooManyRequests)
	if got := limited.header.Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After %q, want 1", got)
	}
	// A new message is refused as well, and not stored.
	p.wantStatus(p.send("key-2", sms("hello")), http.StatusTooManyRequests)
	p.wantAcceptances("key-2", 0)

	email := message{CampaignID: "campaign-1", Channel: "email", To: "a@example.com", Subject: "s", Body: "b"}
	p.wantStatus(p.send("key-3", email), http.StatusAccepted)
}
