// Package provider simulates an SMS and email vendor. It stands for an outside
// company, so it knows nothing about the application and imports none of its
// packages.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxBodyBytes = 64 << 10
	maxKeyLength = 255

	acceptTimeout = 5 * time.Second
)

type Server struct {
	db       *pgxpool.Pool
	limiters map[string]*limiter // by channel, never changed after New
	scripts  scripts
	requests requestCounter
	rates    Rates

	// Replaced in tests.
	now   func() time.Time
	sleep func(time.Duration)
}

// New creates the tables of the provider if they do not exist yet.
func New(ctx context.Context, db *pgxpool.Pool, rates Rates) (*Server, error) {
	if err := rates.validate(); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		return nil, fmt.Errorf("create provider schema: %w", err)
	}
	return &Server{
		db:       db,
		limiters: map[string]*limiter{channelSMS: {}, channelEmail: {}},
		scripts:  scripts{steps: map[string][]step{}},
		requests: requestCounter{byKey: map[string]int{}},
		rates:    rates,
		now:      time.Now,
		sleep:    time.Sleep,
	}, nil
}

func (s *Server) AddRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/messages", s.sendMessage)
	mux.HandleFunc("PUT /admin/scripts", s.setScript)
	mux.HandleFunc("GET /admin/report", s.getReport)
	mux.HandleFunc("GET /admin/messages", s.getMessages)
	mux.HandleFunc("GET /admin/keys/{key}", s.getKey)
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	m, err := decodeMessage(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	key := r.Header.Get("Idempotency-Key")
	validKey := key != "" && len(key) <= maxKeyLength
	if validKey {
		s.requests.add(key)
	}
	if !s.limiters[m.Channel].allow(s.now) {
		// After one second without requests the window is empty.
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "more than 100 requests in the last second")
		return
	}
	if !validKey {
		writeError(w, http.StatusBadRequest, "invalid_request", "the Idempotency-Key header is missing or too long")
		return
	}
	if err := m.validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	step, scripted := s.scripts.next(m.To)
	if !scripted {
		step = s.rates.randomStep(rand.Float64, s.now())
	}
	if s.fail(w, step.Before, step.RetryAfter) {
		return
	}

	// From here on the provider finishes its work even if the client is gone.
	// r.Context() is cancelled when the client disconnects, and using it would
	// cancel the acceptance. A real provider does not notice that we stopped
	// waiting, and "timed out but accepted" is the case the application must
	// survive. The database gets its own time limit instead.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), acceptTimeout)
	defer cancel()
	result, id, err := accept(ctx, s.db, key, m)
	if err != nil {
		// The message may have been stored although we did not get an answer, so
		// this must not be a 503.
		slog.Error("accept message", "idempotency_key", key, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "the result is not known")
		return
	}
	if result == conflict {
		// Nothing was accepted, so faults after acceptance do not apply. Hiding a
		// conflict would make the client retry instead of raising an alert.
		writeError(w, http.StatusUnprocessableEntity, "key_conflict", "the key was already used for a different message")
		return
	}
	if s.fail(w, step.After, "") {
		return
	}

	status := http.StatusAccepted
	if result == replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]string{"id": id, "status": "accepted"})
}

// fail waits and fails as described by the phase. It reports whether the request
// is finished.
func (s *Server) fail(w http.ResponseWriter, p phase, retryAfter string) bool {
	if p.DelayMS > 0 {
		s.sleep(time.Duration(p.DelayMS) * time.Millisecond)
	}
	switch p.Fault {
	case "":
		return false
	case faultDrop:
		// The documented way to close a connection without an answer. The HTTP
		// server handles this panic and does not log it.
		panic(http.ErrAbortHandler)
	case faultRateLimit:
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		writeError(w, http.StatusTooManyRequests, "rate_limited", "simulated fault")
	default:
		status, _ := strconv.Atoi(p.Fault) // validated when the step was created
		writeError(w, status, "simulated_fault", "simulated fault")
	}
	return true
}

// setScript replaces the script of one recipient. After its last step, requests
// to the recipient are treated like all others.
func (s *Server) setScript(w http.ResponseWriter, r *http.Request) {
	var script struct {
		Recipient string `json:"recipient"`
		Steps     []step `json:"steps"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&script); err != nil || script.Recipient == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "the body is not a valid script")
		return
	}
	for i, step := range script.Steps {
		if err := step.validate(); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("step %d: %v", i+1, err))
			return
		}
	}
	s.scripts.set(script.Recipient, script.Steps)
	w.WriteHeader(http.StatusNoContent)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The only possible error is a client that is gone.
	_ = json.NewEncoder(w).Encode(body)
}
