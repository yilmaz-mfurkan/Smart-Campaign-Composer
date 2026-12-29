package service

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func status(t *testing.T, ping func(context.Context) error, path string) int {
	t.Helper()
	mux := http.NewServeMux()
	AddHealthRoutes(mux, ping)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest("GET", path, nil))
	return recorder.Code
}

func TestHealthRoutes(t *testing.T) {
	up := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("connection refused") }

	tests := []struct {
		name string
		ping func(context.Context) error
		path string
		want int
	}{
		{"ready", up, "/readyz", http.StatusOK},
		{"not ready without a database", down, "/readyz", http.StatusServiceUnavailable},
		{"still healthy without a database", down, "/healthz", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := status(t, tt.ping, tt.path); got != tt.want {
				t.Fatalf("GET %s = %d, want %d", tt.path, got, tt.want)
			}
		})
	}
}

// A frozen database does not refuse connections, it just never answers.
func TestReadyzGivesUpOnUnresponsiveDatabase(t *testing.T) {
	hang := func(ctx context.Context) error {
		if _, limited := ctx.Deadline(); !limited {
			return nil // would wait forever
		}
		<-ctx.Done()
		return ctx.Err()
	}
	// synctest uses a fake clock, so the timeout passes immediately.
	synctest.Test(t, func(t *testing.T) {
		if got := status(t, hang, "/readyz"); got != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz = %d, want %d", got, http.StatusServiceUnavailable)
		}
	})
}

func TestShutdownFinishesRunningRequest(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-finish
		io.WriteString(w, "complete")
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, listener, handler) }()

	type response struct {
		body string
		err  error
	}
	responses := make(chan response, 1)
	go func() {
		resp, err := http.Get("http://" + address)
		if err != nil {
			responses <- response{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		responses <- response{string(body), err}
	}()

	<-started
	stop()

	// Wait until shutdown has begun: new connections are refused.
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("the server still accepts connections after shutdown began")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-served:
		t.Fatalf("Serve returned while a request was running: %v", err)
	default:
	}

	close(finish)
	if got := <-responses; got.err != nil || got.body != "complete" {
		t.Fatalf("running request got %q, %v", got.body, got.err)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}
