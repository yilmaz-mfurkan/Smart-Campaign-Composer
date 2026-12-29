package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Worker sends the messages of approved campaigns. Several workers can run at the
// same time, because all shared state is in the database.
type Worker struct {
	queue    *queue
	limiter  *limiter
	provider *providerClient
}

func NewWorker(db *pgxpool.Pool, providerURL string) *Worker {
	return &Worker{queue: &queue{db}, limiter: &limiter{db}, provider: newProviderClient(providerURL)}
}

// deliver sends one claimed message and stores what happened.
func (w *Worker) deliver(ctx context.Context, c claim, p permit) {
	r := w.provider.send(ctx, c)

	// Nobody else knows this result. If ctx was cancelled in the meantime, it must
	// still be stored: losing a 202 would mean another request later, or a message
	// that ends as unknown although it was accepted.
	ctx, cancel := cleanupContext(ctx)
	defer cancel()

	// Never the claim itself: it contains the recipient and the text.
	log := slog.With("message_id", c.messageID, "claim_no", c.no, "channel", c.channel, "outcome", r.Outcome)
	if r.Outcome == KeyConflict {
		log.Error("the provider knows this message with different content")
	}
	stored, err := w.queue.save(ctx, c, r)
	if err != nil {
		log.Error("result not stored, the message will be retried when its lease expires", "error", err)
	} else if !stored {
		log.Warn("result discarded, the claim is not the current one")
	}
	if err := w.limiter.report(ctx, p, r); err != nil {
		log.Error("result not reported to the limiter", "error", err)
	}
}

// cleanupTimeout keeps shutdown short if the database does not answer. A cleanup
// that fails is covered by the lease and by testFor.
const cleanupTimeout = 2 * time.Second

// cleanupContext is for work that has to be finished even if ctx was cancelled.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
}
