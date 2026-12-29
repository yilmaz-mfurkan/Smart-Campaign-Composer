package provider

import (
	"sync"
	"time"
)

const (
	requestsPerSecond = 100
	window            = time.Second
)

// limiter counts the requests of one channel in the last second. It remembers
// the time of each request instead of counting per calendar second. Otherwise
// 200 requests could pass within a few milliseconds around a full second.
type limiter struct {
	mu      sync.Mutex
	recent  []time.Time // requests of the last second, oldest first
	total   int
	highest int // most requests seen in any one-second window
}

// allow counts a request and reports whether it is within the limit. Refused
// requests count as well: a client that keeps sending too fast stays blocked.
func (l *limiter) allow(now func() time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	// The time is read under the lock, so the entries are always in order.
	t := now()
	expired := 0
	for expired < len(l.recent) && t.Sub(l.recent[expired]) >= window {
		expired++
	}
	l.recent = append(l.recent[expired:], t)
	l.total++
	l.highest = max(l.highest, len(l.recent))
	return len(l.recent) <= requestsPerSecond
}

func (l *limiter) stats() (total, highest int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total, l.highest
}
