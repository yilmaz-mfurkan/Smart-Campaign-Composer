package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The provider sees every recipient and every text. None of it may reach the log,
// whatever happens to a request.
func TestLogsContainNoCustomerData(t *testing.T) {
	messages := []message{
		{CampaignID: "campaign-1", Channel: "sms", To: "+905000000001", Body: "secret text"},
		{CampaignID: "campaign-1", Channel: "email", To: "secret@example.com", Subject: "secret subject", Body: "secret text"},
	}
	for _, m := range messages {
		t.Run(m.Channel, func(t *testing.T) {
			// Also receives what the HTTP server logs.
			var logs bytes.Buffer
			before := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
			defer slog.SetDefault(before)

			p := newTestProvider(t)
			p.sleep = func(time.Duration) {}
			body, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			p.wantStatus(p.send("key-1", m), http.StatusAccepted)
			p.wantStatus(p.send("key-1", m), http.StatusOK)
			changed := m
			changed.Body = "other secret text"
			p.wantStatus(p.send("key-1", changed), http.StatusUnprocessableEntity)

			// All faults, and a delay.
			steps := []step{{Before: phase{DelayMS: 1}, After: phase{DelayMS: 1}}}
			for _, fault := range faultsBefore {
				steps = append(steps, step{Before: phase{Fault: fault}, RetryAfter: "1"})
			}
			for _, fault := range faultsAfter {
				steps = append(steps, step{After: phase{Fault: fault}})
			}
			p.scripts.set(m.To, steps)
			for range steps {
				p.send("key-2", m)
			}

			// Refused requests.
			invalid := m
			invalid.CampaignID = ""
			p.wantStatus(p.send("key-3", invalid), http.StatusBadRequest)
			p.wantStatus(p.send("", m), http.StatusBadRequest)
			p.wantStatus(p.sendBody(context.Background(), "key-3", string(body)+string(body)), http.StatusBadRequest)
			p.wantStatus(p.sendBody(context.Background(), "key-3", string(body[:len(body)-1])), http.StatusBadRequest)

			// The database fails.
			if _, err := p.db.Exec(context.Background(), `ALTER TABLE accepted_messages RENAME TO broken`); err != nil {
				t.Fatal(err)
			}
			p.wantStatus(p.send("key-4", m), http.StatusInternalServerError)
			for _, path := range []string{"/admin/report", "/admin/messages?campaign_id=campaign-1", "/admin/keys/key-1"} {
				resp, err := client.Get(p.url + path)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusInternalServerError {
					t.Errorf("%s: got status %d, want 500", path, resp.StatusCode)
				}
			}

			// Too many requests, for a real reason this time.
			for range requestsPerSecond {
				p.limiters[m.Channel].allow(time.Now)
			}
			p.wantStatus(p.send("key-5", m), http.StatusTooManyRequests)

			got := logs.String()
			for _, secret := range []string{"secret", m.To, strings.TrimPrefix(m.To, "+")} {
				if strings.Contains(got, secret) {
					t.Errorf("the log contains %q:\n%s", secret, got)
				}
			}
			// The test would prove nothing if the errors were not logged at all.
			if !strings.Contains(got, "key-4") || strings.Count(got, `"level":"ERROR"`) != 4 {
				t.Errorf("want 4 errors, one of them about key-4:\n%s", got)
			}
		})
	}
}
