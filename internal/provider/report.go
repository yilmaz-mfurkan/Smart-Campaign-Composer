package provider

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// The reports let tests check what really arrived at the provider, instead of
// trusting what the application believes it sent.
//
// Request counts are kept in memory and are lost on a restart. Accepted messages
// are read from the database.

// requestCounter counts requests per key, including refused ones.
type requestCounter struct {
	mu    sync.Mutex
	byKey map[string]int
}

func (c *requestCounter) add(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byKey[key]++
}

func (c *requestCounter) get(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byKey[key]
}

type channelReport struct {
	Requests         int `json:"requests"`
	HighestPerSecond int `json:"highest_per_second"`
	Accepted         int `json:"accepted"`
}

// duplicate is a recipient that got a campaign more than once in one channel.
// Different keys make this possible, so idempotency does not prevent it.
type duplicate struct {
	CampaignID string   `json:"campaign_id"`
	Channel    string   `json:"channel"`
	To         string   `json:"to"`
	Keys       []string `json:"keys"`
}

type report struct {
	Channels   map[string]channelReport `json:"channels"`
	Duplicates []duplicate              `json:"duplicates"`
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	result, err := s.report(r.Context())
	if err != nil {
		reportFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) report(ctx context.Context) (report, error) {
	result := report{Channels: map[string]channelReport{}}
	for channel, limiter := range s.limiters {
		total, highest := limiter.stats()
		var accepted int
		err := s.db.QueryRow(ctx, `SELECT count(*) FROM accepted_messages WHERE channel = $1`, channel).Scan(&accepted)
		if err != nil {
			return report{}, err
		}
		result.Channels[channel] = channelReport{total, highest, accepted}
	}

	rows, err := s.db.Query(ctx, `
		SELECT campaign_id, channel, recipient, array_agg(idempotency_key ORDER BY idempotency_key)
		FROM accepted_messages
		GROUP BY campaign_id, channel, recipient
		HAVING count(*) > 1
		ORDER BY campaign_id, channel, recipient`)
	if err != nil {
		return report{}, err
	}
	result.Duplicates, err = pgx.CollectRows(rows, pgx.RowToStructByPos[duplicate])
	return result, err
}

type acceptedMessage struct {
	Key        string    `json:"key"`
	ID         string    `json:"id"`
	Channel    string    `json:"channel"`
	To         string    `json:"to"`
	Subject    string    `json:"subject"`
	Body       string    `json:"body"`
	AcceptedAt time.Time `json:"accepted_at"`
}

// getMessages lists the accepted messages of one campaign.
func (s *Server) getMessages(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `
		SELECT idempotency_key, provider_message_id::text, channel, recipient, subject, body, accepted_at
		FROM accepted_messages WHERE campaign_id = $1
		ORDER BY accepted_at, idempotency_key`, r.URL.Query().Get("campaign_id"))
	if err != nil {
		reportFailed(w, err)
		return
	}
	messages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[acceptedMessage])
	if err != nil {
		reportFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, messages)
}

// getKey reports the requests for one key, also if none was accepted.
func (s *Server) getKey(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var accepted bool
	err := s.db.QueryRow(r.Context(),
		`SELECT EXISTS (SELECT FROM accepted_messages WHERE idempotency_key = $1)`, key).Scan(&accepted)
	if err != nil {
		reportFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": s.requests.get(key), "accepted": accepted})
}

func reportFailed(w http.ResponseWriter, err error) {
	slog.Error("report", "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "the report is not available")
}
