package delivery

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// The time limits depend on each other. Changing one of them alone can break a
// guarantee without breaking anything that is easy to see.
func TestTimeLimitsFitTogether(t *testing.T) {
	// Requests that leave in one second can only use permits that were requested in
	// that second or up to permitLifetime before it. The provider allows 100, and one
	// is kept in reserve. See entry 3 in DECISIONS.md.
	if most := int((time.Second+permitLifetime)/slot) + 1; most > 99 {
		t.Errorf("up to %d requests can leave in one second, want at most 99", most)
	}

	w := newTestWorker(t)
	w.add(1, "sms")
	w.limits.halfOpen()
	w.prepare()
	// The time from the claim until the result is stored, in the worst case.
	longest := permitLifetime + w.worker.provider.timeout + cleanupTimeout
	var lease, testRequest time.Duration
	w.scan(`SELECT lease_until - now() FROM messages`, nil, &lease)
	w.scan(`SELECT circuit_open_until - now() FROM channel_limits WHERE channel = 'sms'`, nil, &testRequest)
	if lease <= longest {
		t.Errorf("the lease lasts %s, but a request can take %s: its result would be discarded", lease, longest)
	}
	if testRequest <= longest {
		t.Errorf("the channel waits %s for its test request, which can take %s: a second one would start", testRequest, longest)
	}

	const dockerKills = 10 * time.Second
	if stop := w.worker.finishTimeout + cleanupTimeout; stop >= dockerKills {
		t.Errorf("stopping can take %s, but Docker kills the process after %s", stop, dockerKills)
	}
	if w.worker.finishTimeout <= w.worker.provider.timeout {
		t.Errorf("a stopping worker waits %s, less than a request can take", w.worker.finishTimeout)
	}

	// The checks run one after the other, so a blocked one delays all the others.
	if limit := w.worker.checkTimeout; limit <= 0 || limit > 5*time.Second {
		t.Errorf("a periodic check can take %s, want at most 5s", limit)
	}
}

// One channel hangs. It may use all of its own senders and not one more, and none of
// the other channel.
func TestEachChannelHasItsOwnSenders(t *testing.T) {
	for hanging, other := range map[string]string{"sms": "email", "email": "sms"} {
		t.Run(hanging, func(t *testing.T) {
			t.Parallel()
			w := newTestWorker(t)
			for customer := 1; customer <= 50; customer++ {
				w.add(customer, hanging)
				w.add(customer, other)
			}
			var requests atomic.Int64
			release := make(chan struct{})
			w.worker.provider = newProviderClient(serve(t, func(rw http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), `"channel":"`+hanging+`"`) {
					requests.Add(1)
					<-release
				}
				rw.WriteHeader(http.StatusAccepted)
			}))
			w.worker.provider.timeout = time.Minute // nothing ends before release
			w.worker.finishTimeout = time.Minute
			stop := start(t, w.worker)
			defer stop()
			defer close(release)

			// Both channels are equally fast. When the other one has sent 50 messages,
			// the hanging one had more than enough time for a 21st request.
			testdb.WaitFor(t, "the other channel to finish", func() bool { return w.count("sent") == 50 })
			testdb.WaitFor(t, "20 requests", func() bool { return requests.Load() >= 20 })
			if n := requests.Load(); n != 20 {
				t.Errorf("%d requests at the same time, want 20", n)
			}
			if n := w.count("sending"); n != 20 {
				t.Errorf("%d messages are claimed, want 20", n)
			}
		})
	}
}
