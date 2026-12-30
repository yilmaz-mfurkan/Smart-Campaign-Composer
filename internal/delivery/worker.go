package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Worker sends the messages of approved campaigns. Several workers can run at the
// same time, because all shared state is in the database.
type Worker struct {
	queue    *queue
	limiter  *limiter
	provider *providerClient

	senders       int           // requests at the same time, per channel
	checkInterval time.Duration // between the periodic checks
	checkTimeout  time.Duration // for one periodic check
	finishTimeout time.Duration // for running work at shutdown
}

func NewWorker(db *pgxpool.Pool, providerURL string) *Worker {
	return &Worker{
		queue:         &queue{db},
		limiter:       &limiter{db},
		provider:      newProviderClient(providerURL),
		senders:       20,
		checkInterval: time.Second,
		checkTimeout:  5 * time.Second,
		finishTimeout: 6 * time.Second,
	}
}

// Run sends messages until ctx is cancelled. It returns when all running requests
// are finished and their results are stored.
//
// There are two contexts. ctx says "do not start anything new". work belongs to
// everything that has already started, and ends later.
func (w *Worker) Run(ctx context.Context) {
	work, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()

	var wg sync.WaitGroup
	for _, channel := range []string{"sms", "email"} {
		// Nothing is shared, so a pause in one channel does not stop the other.
		wg.Go(func() { w.sendChannel(ctx, work, channel) })
	}
	wg.Go(func() { w.runChecks(ctx) })
	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()

	<-ctx.Done()
	select {
	case <-finished:
	case <-time.After(w.finishTimeout):
		// Requests that still run become ambiguous. Storing that has its own limit.
		stopWork()
		<-finished
	}
}

// sendChannel is the pacer of a channel: one goroutine gets permits and claims
// messages one after the other, and every request runs in a goroutine of its own.
func (w *Worker) sendChannel(ctx, work context.Context, channel string) {
	senders := make(chan struct{}, w.senders)
	var requests sync.WaitGroup
	defer requests.Wait()
	for {
		// A free sender comes first. A permit and a claim cannot wait for one.
		select {
		case senders <- struct{}{}:
		case <-ctx.Done():
			return
		}
		c, p, found := w.waitForMessage(ctx, work, channel)
		if !found {
			return
		}
		requests.Go(func() {
			defer func() { <-senders }()
			w.deliver(work, c, p)
		})
	}
}

// waitForMessage returns a message that must be sent immediately, or false if ctx
// was cancelled. While it waits, it holds no database connection.
func (w *Worker) waitForMessage(ctx, work context.Context, channel string) (c claim, p permit, found bool) {
	idle := minIdle
	for ctx.Err() == nil {
		// Asking first keeps an idle worker from using up permits. It changes
		// nothing, so it can simply be cancelled.
		due, err := w.queue.hasDue(ctx, channel)
		if ctx.Err() != nil {
			break
		}
		if err == nil && !due {
			sleep(ctx, idle)
			idle = min(2*idle, maxIdle)
			continue
		}
		var retryIn time.Duration
		if err == nil {
			c, p, found, retryIn, err = w.takeMessage(ctx, work, channel)
		}
		// Also during a shutdown: a permit that could not be given back blocks the
		// channel for a while, and nobody else knows why.
		if err != nil {
			slog.Error("cannot get the next message", "channel", channel, "error", err)
			retryIn = errorPause
		}
		if found {
			return c, p, true
		}
		sleep(ctx, retryIn)
	}
	return claim{}, permit{}, false
}

// takeMessage makes one try. If the channel may not send yet, retryIn says when to
// ask again.
func (w *Worker) takeMessage(ctx, work context.Context, channel string) (c claim, p permit, found bool, retryIn time.Duration, err error) {
	// Not cancelled by a shutdown: we would not learn whether the permit was
	// granted, and could not give it back.
	p, granted, err := w.limiter.request(work, channel)
	if err != nil {
		return claim{}, permit{}, false, 0, err
	}
	if !granted {
		retryIn, err = w.limiter.waitingTime(work, channel)
		return claim{}, permit{}, false, retryIn, err
	}
	c, found, err = nextMessage(ctx, work, w.queue, w.limiter, p)
	return c, p, found, 0, err
}

// runChecks repeats the periodic checks. They can be cancelled at any time, because
// each change is one transaction and other workers run them as well.
func (w *Worker) runChecks(ctx context.Context) {
	checks := []struct {
		name string
		run  func(context.Context) (int, error)
	}{
		{"expired leases", w.expireLeases},
		{"passed deadlines", w.passDeadlines},
		{"completed campaigns", w.completeCampaigns},
	}
	for ctx.Err() == nil {
		for _, check := range checks {
			// If a check is blocked after all, the next one still gets its turn.
			checkCtx, cancel := context.WithTimeout(ctx, w.checkTimeout)
			changed, err := check.run(checkCtx)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Error("periodic check failed", "check", check.name, "error", err)
			}
			if changed > 0 {
				slog.Info("periodic check", "check", check.name, "changed", changed)
			}
		}
		sleep(ctx, w.checkInterval)
	}
}

const (
	minIdle    = 100 * time.Millisecond
	maxIdle    = time.Second
	errorPause = time.Second
)

// sleep waits, but not longer than ctx.
func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}

// deliver sends one claimed message and stores what happened.
func (w *Worker) deliver(ctx context.Context, c claim, p permit) {
	// This goroutine may have been scheduled late, so the permit is checked again
	// right before it is used.
	r := Result{Outcome: NotSent, Error: "permit_expired"}
	if !p.expired() {
		r = w.provider.send(ctx, c)
	}

	// Never the claim itself: it contains the recipient and the text.
	log := slog.With("message_id", c.messageID, "claim_no", c.no, "channel", c.channel, "outcome", r.Outcome)
	if r.Outcome == KeyConflict {
		log.Error("the provider knows this message with different content")
	}
	// Nobody else knows this result, so it is stored even if ctx was cancelled.
	// Losing a 202 would mean another request later, or a message that ends as
	// unknown although it was accepted. Losing a 429 would mean that all workers
	// continue although the provider told us to stop.
	err := cleanUp(ctx,
		func(ctx context.Context) error {
			stored, err := w.queue.save(ctx, c, r)
			if err == nil && !stored {
				log.Warn("result discarded, the claim is not the current one")
			}
			return err
		},
		func(ctx context.Context) error { return w.limiter.report(ctx, p, r) },
	)
	if err != nil {
		log.Error("result not completely stored, the lease covers the message", "error", err)
	}
}

// cleanupTimeout keeps shutdown short if the database does not answer. A cleanup
// that fails is covered by the lease and by testFor.
const cleanupTimeout = 2 * time.Second

// cleanUp runs steps that have to happen even if ctx was cancelled. They run at the
// same time, so a step that is blocked does not use up the time of the others.
func cleanUp(ctx context.Context, steps ...func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	errs := make([]error, len(steps)) // one place each, so no lock is needed
	var wg sync.WaitGroup
	for i, step := range steps {
		wg.Go(func() { errs[i] = step(ctx) })
	}
	wg.Wait()
	return errors.Join(errs...)
}
