// Package provider simulates an SMS and email vendor. It stands for an outside
// company, so it knows nothing about the application and imports none of its
// packages.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxBodyBytes = 64 << 10
	maxKeyLength = 255
)

type Server struct {
	db       *pgxpool.Pool
	limiters map[string]*limiter // by channel, never changed after New

	now func() time.Time // replaced in tests
}

// New creates the tables of the provider if they do not exist yet.
func New(ctx context.Context, db *pgxpool.Pool) (*Server, error) {
	if _, err := db.Exec(ctx, schema); err != nil {
		return nil, fmt.Errorf("create provider schema: %w", err)
	}
	return &Server{
		db:       db,
		limiters: map[string]*limiter{channelSMS: {}, channelEmail: {}},
		now:      time.Now,
	}, nil
}

func (s *Server) AddRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/messages", s.sendMessage)
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	m, err := decodeMessage(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if !s.limiters[m.Channel].allow(s.now) {
		// After one second without requests the window is empty.
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "more than 100 requests in the last second")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > maxKeyLength {
		writeError(w, http.StatusBadRequest, "invalid_request", "the Idempotency-Key header is missing or too long")
		return
	}
	if err := m.validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	result, id, err := accept(r.Context(), s.db, key, m)
	if err != nil {
		// The message may have been stored although we did not get an answer, so
		// this must not be a 503.
		slog.Error("accept message", "idempotency_key", key, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "the result is not known")
		return
	}
	switch result {
	case accepted:
		writeJSON(w, http.StatusAccepted, map[string]string{"id": id, "status": "accepted"})
	case replayed:
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "accepted"})
	case conflict:
		writeError(w, http.StatusUnprocessableEntity, "key_conflict", "the key was already used for a different message")
	}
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
