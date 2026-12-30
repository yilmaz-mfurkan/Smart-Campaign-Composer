package delivery

import (
	"context"
	"encoding/json"
	"go/build"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var testClaim = claim{messageID: "key-1", campaignID: "campaign", no: 1, channel: "email",
	recipient: "a@example.com", subject: "subject", body: "hello"}

// serve starts a server that is stopped when the test ends.
func serve(t *testing.T, handler http.HandlerFunc) (url string) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func drop(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func TestClientRequest(t *testing.T) {
	var got map[string]string
	var key, contentType, path string
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		key, contentType, path = r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type"), r.Method+" "+r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusAccepted)
	})
	client := newProviderClient(url)
	if r := client.send(context.Background(), testClaim); r != (Result{Outcome: Accepted, HTTPStatus: 202}) {
		t.Errorf("got %+v", r)
	}
	if key != "key-1" || contentType != "application/json" || path != "POST /v1/messages" {
		t.Errorf("got key %q, content type %q, %s", key, contentType, path)
	}
	if got["campaign_id"] != "campaign" || got["channel"] != "email" || got["to"] != "a@example.com" ||
		got["subject"] != "subject" || got["body"] != "hello" || len(got) != 5 {
		t.Errorf("got body %v", got)
	}

	sms := claim{messageID: "key-2", channel: "sms", recipient: "+905000000001", body: "hello"}
	got = nil
	client.send(context.Background(), sms)
	if _, found := got["subject"]; found {
		t.Error("an sms was sent with a subject")
	}
}

func TestClientStatus(t *testing.T) {
	tests := map[int]Outcome{
		200: Accepted, 202: Accepted, 400: Rejected, 422: KeyConflict, 429: RateLimited, 503: TemporaryError,
		// Nothing in the contract says that these were not accepted.
		201: Ambiguous, 204: Ambiguous, 401: Ambiguous, 404: Ambiguous, 409: Ambiguous,
		500: Ambiguous, 502: Ambiguous, 504: Ambiguous,
	}
	for status, want := range tests {
		url := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		r := newProviderClient(url).send(context.Background(), testClaim)
		if r.Outcome != want || r.HTTPStatus != status {
			t.Errorf("status %d: got %+v, want %s", status, r, want)
		}
	}
}

// Go reports the same error for a timeout before and after sending. Only the first
// one proves that nothing was sent.
func TestClientWithoutResponse(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	slow := func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}
	tests := []struct {
		name, url string
		dial      func(context.Context, string, string) (net.Conn, error)
		want      Result
	}{
		{"connection refused", "http://" + closed.Addr().String(), nil,
			Result{Outcome: ConnectionFailed, Error: "no_connection"}},
		{"unknown host", "http://provider.invalid", nil,
			Result{Outcome: ConnectionFailed, Error: "no_connection"}},
		{"no answer while connecting", "http://127.0.0.1", func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}, Result{Outcome: ConnectionFailed, Error: "no_connection"}},
		{"timeout after sending", serve(t, slow), nil,
			Result{Outcome: Ambiguous, Error: "timeout"}},
		{"connection dropped", serve(t, drop), nil,
			Result{Outcome: Ambiguous, Error: "connection_lost"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newProviderClient(tt.url)
			client.timeout = 200 * time.Millisecond
			if tt.dial != nil {
				client.http.Transport.(*http.Transport).DialContext = tt.dial
			}
			if got := client.send(context.Background(), testClaim); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// The worker had to stop. That says nothing about the provider, so it must not
// pause the channel for the other workers.
func TestClientCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := newProviderClient("http://127.0.0.1")
	client.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		cancel()
		return nil, ctx.Err()
	}
	if got := client.send(ctx, testClaim); got != (Result{Outcome: NotSent, Error: "cancelled"}) {
		t.Errorf("before sending: got %+v", got)
	}

	ctx, cancel = context.WithCancel(context.Background())
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	})
	if got := newProviderClient(url).send(ctx, testClaim); got != (Result{Outcome: Ambiguous, Error: "cancelled"}) {
		t.Errorf("after sending: got %+v", got)
	}
}

// Go repeats a request with an Idempotency-Key by itself if a reused connection
// breaks. That request would have no permit and no attempt row.
func TestClientNeverRepeatsARequest(t *testing.T) {
	var requests atomic.Int64
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if requests.Add(1) == 2 {
			drop(w, r)
		}
		w.WriteHeader(http.StatusAccepted)
	})
	client := newProviderClient(url)
	client.send(context.Background(), testClaim)
	if r := client.send(context.Background(), testClaim); r.Outcome != Ambiguous {
		t.Errorf("got %+v, want an ambiguous result", r)
	}
	if n := requests.Load(); n != 2 {
		t.Errorf("sent 2 requests, the server received %d", n)
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	for _, status := range []int{302, 307, 308} {
		var requests atomic.Int64
		url := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if requests.Add(1) == 1 {
				http.Redirect(w, r, "/elsewhere", status)
				return
			}
			w.WriteHeader(http.StatusOK)
		})
		r := newProviderClient(url).send(context.Background(), testClaim)
		if r.Outcome != Ambiguous || r.HTTPStatus != status || requests.Load() != 1 {
			t.Errorf("status %d: got %+v after %d requests", status, r, requests.Load())
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		value string
		want  time.Duration
	}{
		{"3", 3 * time.Second},
		{" 3 ", 3 * time.Second},
		{"Fri, 02 Jan 2026 03:04:15 GMT", 10 * time.Second},
		// Missing or invalid: the same pause as after a failed connection.
		{"", 5 * time.Second},
		{"soon", 5 * time.Second},
		{"-3", 5 * time.Second},
		{"1.5", 5 * time.Second},
		// Never zero. Otherwise the next request would get a 429 immediately.
		{"0", time.Second},
		{"Fri, 02 Jan 2026 03:04:05 GMT", time.Second},
		{"Thu, 01 Jan 2026 03:04:05 GMT", time.Second},
		// Long pauses are respected, but the number must not overflow.
		{"86400", 24 * time.Hour},
		{"99999999999", maxRetryAfter},
		{"99999999999999999999999", maxRetryAfter},
		{"Fri, 02 Jan 2999 03:04:05 GMT", maxRetryAfter},
	}
	for _, tt := range tests {
		if got := parseRetryAfter(tt.value, now); got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.value, got, tt.want)
		}
	}
}

// Delivery sends exactly what a human approved, so it must not be able to ask an
// LLM. The provider is an outside company that is only reached over HTTP.
func TestDeliveryDoesNotImportLLMOrProvider(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.Imports) == 0 {
		t.Fatal("found no imports")
	}
	for _, path := range pkg.Imports {
		// The campaign package imports llm, so it would bring it along.
		for _, forbidden := range []string{"/internal/llm", "/internal/campaign", "/internal/provider"} {
			if strings.HasSuffix(path, forbidden) {
				t.Errorf("delivery imports %s", path)
			}
		}
	}
}
