package campaign

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

const (
	refreshEvery = time.Second
	// maxWaiting is how many events a viewer can be behind before it is dropped.
	maxWaiting = 16
)

// Event is a new state of a campaign.
type Event struct {
	View View
	// OnlyDelivery means that nothing except the delivery counts can be different.
	OnlyDelivery bool
}

// watchers are the campaigns that somebody looks at.
type watchers struct {
	sync.Mutex
	campaigns map[string]*watched
}

// watched is one campaign. One goroutine reads it for all viewers.
type watched struct {
	changed chan struct{} // has room for one, so many changes at once are read once
	done    chan struct{} // closed when nobody is left
	viewers map[*viewer]struct{}
}

type viewer struct {
	events  chan Event
	started bool // got its first state
}

// Watch sends the current state, and a new one after every change. The channel is
// closed if the viewer reads too slowly, if the state cannot be read, or at a
// shutdown. Whoever connects again starts with the current state, so nothing is lost.
func (s *Service) Watch(ctx context.Context, id string) (events <-chan Event, stop func(), err error) {
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM campaigns WHERE id = $1)`, id).Scan(&exists); err != nil {
		return nil, nil, fmt.Errorf("watch campaign: %w", err)
	}
	if !exists {
		return nil, nil, ErrNotFound
	}
	s.watchers.Lock()
	defer s.watchers.Unlock()
	w := s.watchers.campaigns[id]
	if w == nil {
		w = &watched{changed: make(chan struct{}, 1), done: make(chan struct{}), viewers: map[*viewer]struct{}{}}
		s.watchers.campaigns[id] = w
		go s.watch(id, w)
	}
	v := &viewer{events: make(chan Event, maxWaiting)}
	w.viewers[v] = struct{}{}
	w.notify() // for the first state
	return v.events, func() {
		s.watchers.Lock()
		defer s.watchers.Unlock()
		s.drop(id, w, v)
	}, nil
}

// notify says that the state of a campaign may be different. Call it after the commit.
func (s *Service) notify(id string) {
	s.watchers.Lock()
	defer s.watchers.Unlock()
	if w := s.watchers.campaigns[id]; w != nil {
		w.notify()
	}
}

func (w *watched) notify() {
	select {
	case w.changed <- struct{}{}:
	default: // the next read has not started yet and will see this change too
	}
}

// drop ends the events of a viewer. The caller holds the lock.
func (s *Service) drop(id string, w *watched, v *viewer) {
	if _, ok := w.viewers[v]; !ok {
		return
	}
	delete(w.viewers, v)
	close(v.events)
	if len(w.viewers) == 0 {
		close(w.done)
		delete(s.watchers.campaigns, id)
	}
}

// watch reads a campaign after every change. The worker is another process and cannot
// tell when it has sent something, so while sending the campaign is also read
// regularly.
func (s *Service) watch(id string, w *watched) {
	ticker := time.NewTicker(s.refresh)
	defer ticker.Stop()
	var last View
	for {
		regular := false
		select {
		case <-s.ctx.Done():
			s.dropAll(id, w)
			return
		case <-w.done:
			return
		case <-w.changed:
		case <-ticker.C:
			if last.Status != Sending {
				continue
			}
			regular = true
		}
		ctx, cancel := context.WithTimeout(s.ctx, storeLimit)
		view, err := s.View(ctx, id)
		cancel()
		if err != nil {
			if s.ctx.Err() == nil {
				s.log.Error("cannot read a watched campaign", "campaign_id", id, "error", err)
			}
			s.dropAll(id, w)
			return
		}
		onlyDelivery := regular && view.Status == last.Status && view.Version == last.Version
		if onlyDelivery && slices.Equal(view.Delivery, last.Delivery) {
			continue
		}
		last = view
		s.send(id, w, Event{View: view, OnlyDelivery: onlyDelivery})
	}
}

// send never waits, so one viewer cannot stop the others.
func (s *Service) send(id string, w *watched, e Event) {
	s.watchers.Lock()
	defer s.watchers.Unlock()
	for v := range w.viewers {
		if e.OnlyDelivery && !v.started {
			continue // its first state is about to be read
		}
		v.started = true
		select {
		case v.events <- e:
		default:
			s.drop(id, w, v)
		}
	}
}

func (s *Service) dropAll(id string, w *watched) {
	s.watchers.Lock()
	defer s.watchers.Unlock()
	for v := range w.viewers {
		s.drop(id, w, v)
	}
}
