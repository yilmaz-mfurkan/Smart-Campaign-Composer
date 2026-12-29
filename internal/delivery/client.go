package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	providerTimeout = 5 * time.Second // must be shorter than the lease and testFor

	minRetryAfter = time.Second
	maxRetryAfter = 365 * 24 * time.Hour
)

// providerClient sends one HTTP request per call, never more.
type providerClient struct {
	url     string
	http    *http.Client
	timeout time.Duration
}

func newProviderClient(baseURL string) *providerClient {
	return &providerClient{
		url:     baseURL + "/v1/messages",
		timeout: providerTimeout,
		http: &http.Client{
			// All requests go to one host. The default keeps only 2 connections.
			Transport: &http.Transport{MaxIdleConnsPerHost: 100, IdleConnTimeout: time.Minute},
			// Following a redirect would be a second request without a permit.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// send makes one request and says what we know afterwards. It has no error,
// because every failure is a result that the message must record.
func (p *providerClient) send(ctx context.Context, c claim) Result {
	body, err := json.Marshal(struct {
		CampaignID string `json:"campaign_id"`
		Channel    string `json:"channel"`
		To         string `json:"to"`
		Subject    string `json:"subject,omitempty"`
		Body       string `json:"body"`
	}{c.campaignID, c.channel, c.recipient, c.subject, c.body})
	if err != nil {
		return Result{Outcome: NotSent, Error: "invalid_request"}
	}

	// Go reports a timeout with the same error whether it was still connecting or
	// already waiting for the answer. This hook tells the two apart. Without a
	// connection, nothing can have been sent.
	var connected atomic.Bool
	requestCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	requestCtx = httptrace.WithClientTrace(requestCtx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})

	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return Result{Outcome: NotSent, Error: "invalid_request"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", c.messageID)
	// Without GetBody, Go cannot read the body a second time. Otherwise it would
	// silently repeat a request with an Idempotency-Key when a reused connection
	// breaks, without a permit and without an attempt row.
	req.GetBody = nil

	resp, err := p.http.Do(req)
	if err != nil {
		return failedRequest(ctx, err, connected.Load())
	}
	// The status is the answer. The body is only read so that the connection can be
	// used again, and an error while reading it changes nothing.
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 64<<10)
	return resultOf(resp)
}

// failedRequest classifies a request without a response. ctx is the context of the
// caller: if it has ended, we stopped ourselves and the provider is not to blame.
func failedRequest(ctx context.Context, err error, connected bool) Result {
	switch {
	case !connected && ctx.Err() != nil:
		return Result{Outcome: NotSent, Error: "cancelled"}
	case !connected:
		return Result{Outcome: ConnectionFailed, Error: "no_connection"}
	case ctx.Err() != nil:
		return Result{Outcome: Ambiguous, Error: "cancelled"}
	case errors.Is(err, context.DeadlineExceeded):
		return Result{Outcome: Ambiguous, Error: "timeout"}
	default:
		return Result{Outcome: Ambiguous, Error: "connection_lost"}
	}
}

// resultOf follows the contract of the provider. A status that the contract does
// not explain may mean anything, so it is ambiguous.
func resultOf(resp *http.Response) Result {
	r := Result{Outcome: Ambiguous, HTTPStatus: resp.StatusCode}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
		r.Outcome = Accepted
	case http.StatusBadRequest:
		r.Outcome = Rejected
	case http.StatusUnprocessableEntity:
		r.Outcome = KeyConflict
	case http.StatusTooManyRequests:
		r.Outcome = RateLimited
		r.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
	case http.StatusServiceUnavailable:
		r.Outcome = TemporaryError
	}
	return r
}

// parseRetryAfter reads both allowed forms: seconds and an HTTP date.
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		// Limited before the multiplication, which could overflow.
		seconds = min(seconds, uint64(maxRetryAfter/time.Second))
		return max(time.Duration(seconds)*time.Second, minRetryAfter)
	}
	if date, err := http.ParseTime(value); err == nil {
		return min(max(date.Sub(now), minRetryAfter), maxRetryAfter)
	}
	return connectionPause // missing or invalid
}
