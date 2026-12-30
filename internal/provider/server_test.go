package provider

import (
	"context"
	"encoding/json"
	"go/build"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// testProvider is a provider behind a real HTTP server with its own database.
type testProvider struct {
	*Server
	t   *testing.T
	url string
	// onRequest receives the context of each request, if it is set.
	onRequest func(context.Context)
}

func newTestProvider(t *testing.T) *testProvider {
	t.Helper()
	return startTestProvider(t, testdb.Connect(t, testdb.NewEmpty(t)))
}

func startTestProvider(t *testing.T, db *pgxpool.Pool) *testProvider {
	t.Helper()
	server, err := New(context.Background(), db, Rates{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server.AddRoutes(mux)
	p := &testProvider{Server: server, t: t}
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.onRequest != nil {
			p.onRequest(r.Context())
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(httpServer.Close)
	p.url = httpServer.URL
	return p
}

// response is what a client sees. The status is 0 if the connection was lost.
type response struct {
	status int
	header http.Header
	id     string
	code   string
}

// client opens a new connection for each request. On a reused connection, Go
// silently repeats a request that has an Idempotency-Key, and the tests would
// count requests they never made.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func (p *testProvider) send(key string, m message) response {
	p.t.Helper()
	return p.sendContext(context.Background(), key, m)
}

func (p *testProvider) sendContext(ctx context.Context, key string, m message) response {
	p.t.Helper()
	body, err := json.Marshal(m)
	if err != nil {
		p.t.Error(err)
	}
	return p.sendBody(ctx, key, string(body))
}

func (p *testProvider) sendBody(ctx context.Context, key, body string) response {
	p.t.Helper()
	request, err := http.NewRequestWithContext(ctx, "POST", p.url+"/v1/messages", strings.NewReader(body))
	if err != nil {
		p.t.Error(err)
		return response{}
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	resp, err := client.Do(request)
	if err != nil {
		return response{}
	}
	defer resp.Body.Close()
	var content struct{ ID, Code string }
	if err := json.NewDecoder(resp.Body).Decode(&content); err != nil {
		p.t.Errorf("status %d without a JSON body: %v", resp.StatusCode, err)
	}
	return response{resp.StatusCode, resp.Header, content.ID, content.Code}
}

func (p *testProvider) wantStatus(got response, want int) {
	p.t.Helper()
	if got.status != want {
		p.t.Fatalf("got status %d (%s), want %d", got.status, got.code, want)
	}
}

// wantAcceptances counts stored rows, which does not depend on any response.
func (p *testProvider) wantAcceptances(key string, want int) {
	p.t.Helper()
	var got int
	err := p.db.QueryRow(context.Background(),
		`SELECT count(*) FROM accepted_messages WHERE idempotency_key = $1`, key).Scan(&got)
	if err != nil {
		p.t.Fatal(err)
	}
	if got != want {
		p.t.Fatalf("key %s was accepted %d times, want %d", key, got, want)
	}
}

func sms(body string) message {
	return message{CampaignID: "campaign-1", Channel: "sms", To: "+905000000001", Body: body}
}

// sendTogether sends the messages under one key. The lock lets every request
// read but not insert, so all of them reach the INSERT before one succeeds.
func (p *testProvider) sendTogether(key string, messages []message) []response {
	p.t.Helper()
	responses := make([]response, len(messages))
	testdb.Overlap(p.t, p.db, `LOCK TABLE accepted_messages IN SHARE MODE`, len(messages), func(i int) {
		responses[i] = p.send(key, messages[i])
	})
	return responses
}

// parallel calls f n times in parallel and waits for all of them.
func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { f(i) })
	}
	wg.Wait()
}

func TestReplayReturnsOriginalResult(t *testing.T) {
	p := newTestProvider(t)
	first := p.send("key-1", sms("hello"))
	p.wantStatus(first, http.StatusAccepted)
	again := p.send("key-1", sms("hello"))
	p.wantStatus(again, http.StatusOK)
	if first.id == "" || first.id != again.id {
		t.Fatalf("IDs %q and %q, want the same", first.id, again.id)
	}
	p.wantStatus(p.send("key-1", sms("something else")), http.StatusUnprocessableEntity)
	p.wantAcceptances("key-1", 1)
}

func TestSameKeyAtTheSameTime(t *testing.T) {
	p := newTestProvider(t)
	responses := p.sendTogether("key-1", slices.Repeat([]message{sms("hello")}, 8))

	statuses, ids := map[int]int{}, map[string]bool{}
	for _, r := range responses {
		statuses[r.status]++
		ids[r.id] = true
	}
	if statuses[http.StatusAccepted] != 1 || statuses[http.StatusOK] != len(responses)-1 {
		t.Errorf("got statuses %v, want one 202 and the rest 200", statuses)
	}
	if len(ids) != 1 {
		t.Errorf("clients saw %d different message IDs, want 1", len(ids))
	}
	p.wantAcceptances("key-1", 1)
}

func TestSameKeyWithTwoPayloadsAtTheSameTime(t *testing.T) {
	p := newTestProvider(t)
	responses := p.sendTogether("key-1", []message{sms("one"), sms("two")})

	statuses := map[int]int{responses[0].status: 1}
	statuses[responses[1].status]++
	if statuses[http.StatusAccepted] != 1 || statuses[http.StatusUnprocessableEntity] != 1 {
		t.Errorf("got statuses %v, want one 202 and one 422", statuses)
	}
	p.wantAcceptances("key-1", 1)
}

// Keys held in memory would be lost here, and the message accepted again.
// The key belongs to the whole payload. The application must hear about it if any part
// of a message changes between two attempts. New fields are covered automatically.
func TestEveryFieldBelongsToTheKey(t *testing.T) {
	p := newTestProvider(t)
	original := message{CampaignID: "campaign-1", Channel: "email", To: "a@example.com", Subject: "subject", Body: "hello"}
	want := func(m message, want result) {
		t.Helper()
		got, _, err := accept(context.Background(), p.db, "key-1", m)
		if err != nil || got != want {
			t.Errorf("%+v: got result %d, error %v, want %d", m, got, err, want)
		}
	}
	want(original, accepted)
	for i := range reflect.TypeFor[message]().NumField() {
		changed := original
		reflect.ValueOf(&changed).Elem().Field(i).SetString("changed")
		want(changed, conflict)
	}
	want(original, replayed)
	p.wantAcceptances("key-1", 1)
}

// If the database does not answer, the message may have been stored. A 503 would
// promise that it was not.
func TestStorageFailureIsNotATemporaryError(t *testing.T) {
	p := newTestProvider(t)
	rename := func(from, to string) {
		t.Helper()
		if _, err := p.db.Exec(context.Background(), "ALTER TABLE "+from+" RENAME TO "+to); err != nil {
			t.Fatal(err)
		}
	}
	rename("accepted_messages", "broken")
	got := p.send("key-1", sms("hello"))
	if got.status != http.StatusInternalServerError || got.code != "internal_error" {
		t.Errorf("got status %d, code %q, want 500, internal_error", got.status, got.code)
	}
	rename("broken", "accepted_messages")
	p.wantStatus(p.send("key-1", sms("hello")), http.StatusAccepted)
}

func TestKeysSurviveRestart(t *testing.T) {
	db := testdb.Connect(t, testdb.NewEmpty(t))
	before := startTestProvider(t, db)
	first := before.send("key-1", sms("hello"))
	before.wantStatus(first, http.StatusAccepted)

	after := startTestProvider(t, db)
	again := after.send("key-1", sms("hello"))
	after.wantStatus(again, http.StatusOK)
	if first.id != again.id {
		t.Fatalf("IDs %q and %q, want the same", first.id, again.id)
	}
	after.wantAcceptances("key-1", 1)
}

func TestInvalidMessages(t *testing.T) {
	p := newTestProvider(t)
	tests := []struct{ name, key, body string }{
		{"not JSON", "key", `hello`},
		{"two messages", "key", `{"channel":"sms"} {"channel":"sms"}`},
		{"unknown field", "key", `{"campaign_id":"c","channel":"sms","to":"+905000000001","body":"b","extra":1}`},
		{"unknown channel", "key", `{"campaign_id":"c","channel":"fax","to":"+905000000001","body":"b"}`},
		{"no key", "", `{"campaign_id":"c","channel":"sms","to":"+905000000001","body":"b"}`},
		{"no campaign", "key", `{"channel":"sms","to":"+905000000001","body":"b"}`},
		{"no body", "key", `{"campaign_id":"c","channel":"sms","to":"+905000000001"}`},
		{"invalid phone", "key", `{"campaign_id":"c","channel":"sms","to":"0500 000 00 01","body":"b"}`},
		{"SMS with a subject", "key", `{"campaign_id":"c","channel":"sms","to":"+905000000001","subject":"s","body":"b"}`},
		{"invalid email", "key", `{"campaign_id":"c","channel":"email","to":"nobody","subject":"s","body":"b"}`},
		{"email without a subject", "key", `{"campaign_id":"c","channel":"email","to":"a@example.com","body":"b"}`},
		{"null character", "key", `{"campaign_id":"c","channel":"sms","to":"+905000000001","body":"a\u0000b"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p.wantStatus(p.sendBody(context.Background(), tt.key, tt.body), http.StatusBadRequest)
		})
	}
	p.wantAcceptances("key", 0)
}

// The provider stands for an outside company. Sharing code with the application
// could hide a mistake on both sides.
func TestProviderIsIndependent(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range pkg.Imports { // does not include test files
		if strings.Contains(path, "/Smart-Campaign-Composer/") {
			t.Errorf("the provider imports %s", path)
		}
	}
}
