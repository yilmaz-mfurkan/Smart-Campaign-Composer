package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

// gate is the mock with content calls that can be held back.
type gate struct {
	llm.Mock
	mu   sync.Mutex
	held chan struct{} // nil: open
}

func (g *gate) Write(ctx context.Context, in llm.WriteInput, onChunk func(string)) (llm.Reply, error) {
	g.mu.Lock()
	held := g.held
	g.mu.Unlock()
	if held != nil {
		select {
		case <-held:
		case <-ctx.Done():
			return llm.Reply{}, ctx.Err()
		}
	}
	return g.Mock.Write(ctx, in, onChunk)
}

func (g *gate) hold() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held = make(chan struct{})
}

type buffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}

func (b *buffer) String() string {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.String()
}

type test struct {
	t       *testing.T
	db      *pgxpool.Pool
	url     string
	gate    *gate
	service *campaign.Service
	api     *API
	seen    buffer // everything the API answered
	logs    buffer
	path    string // of the campaign
}

// The customers live in İstanbul. 1 to 4 have a cart from yesterday, and 4 bought
// something after it. 1 and 2 agreed to SMS, and 1 to 3 to email. The names cannot be
// part of a text, so a test can search for them.
func newTest(t *testing.T) *test {
	t.Helper()
	s := &test{t: t, db: testdb.New(t), gate: &gate{}}
	s.exec(`INSERT INTO customers (id, first_name, last_name, city, phone, email, sms_consent, email_consent, signed_up_at)
		SELECT n, 'Secretfirst' || n, 'Secretlast' || n, 'İstanbul', '+90500' || lpad(n::text, 7, '0'), 'secret' || n || '@example.com', n <= 2, n <= 3, now() - interval '1 year'
		FROM generate_series(1, 20) n`)
	s.exec(`INSERT INTO customer_events (customer_id, type, amount, occurred_at)
		SELECT n, 'cart_add', 100, now() - interval '1 day' FROM generate_series(1, 4) n
		UNION ALL SELECT 4, 'purchase', 100, now() - interval '1 hour'`)
	log := slog.New(slog.NewJSONHandler(&s.logs, nil))
	s.service = campaign.NewService(s.db, campaign.Model{LLM: s.gate, Provider: campaign.Mock, Name: llm.MockModel}, log)
	s.api = New(s.service, campaign.Mock, log)
	mux := http.NewServeMux()
	s.api.AddRoutes(mux)
	server := httptest.NewServer(mux)
	s.url = server.URL
	t.Cleanup(func() {
		s.service.Stop() // ends the streams
		server.Close()
		s.service.Close()
		for name, text := range map[string]string{"an answer": s.seen.String(), "the logs": s.logs.String()} {
			for _, secret := range []string{"Secret", "secret", "+90500"} {
				if strings.Contains(text, secret) {
					t.Errorf("%s contains customer data", name)
				}
			}
		}
		for _, text := range []string{"Sepet", "sepet", "Merhaba", "indirim"} {
			if strings.Contains(s.logs.String(), text) {
				t.Errorf("the logs contain a brief or a text:\n%s", s.logs.String())
			}
		}
	})
	return s
}

func (s *test) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.db.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

type object = map[string]any

// call returns the status and the body.
func (s *test) call(method, path string, body any) (int, object) {
	s.t.Helper()
	data, ok := body.(string)
	if !ok && body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		data = string(encoded)
	}
	req, err := http.NewRequest(method, s.url+path, strings.NewReader(data))
	if err != nil {
		s.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.TeeReader(resp.Body, &s.seen))
	if err != nil {
		s.t.Fatal(err)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		s.t.Fatalf("%s %s: got %d with content type %q: %s", method, path, resp.StatusCode, got, answer)
	}
	var result object
	if err := json.Unmarshal(answer, &result); err != nil {
		s.t.Fatalf("%s %s: %v in %s", method, path, err, answer)
	}
	return resp.StatusCode, result
}

func (s *test) must(status int, method, path string, body any) object {
	s.t.Helper()
	got, answer := s.call(method, path, body)
	if got != status {
		s.t.Fatalf("%s %s: got %d %v, want %d", method, path, got, answer, status)
	}
	return answer
}

// refuse checks the code of an error, and that a conflict carries the campaign.
func (s *test) refuse(status int, code, method, path string, body any) object {
	s.t.Helper()
	got, answer := s.call(method, path, body)
	if got != status || answer["code"] != code {
		s.t.Errorf("%s %s with %.200v: got %d %v, want %d %s", method, path, body, got, answer["code"], status, code)
	}
	if status == 409 && at(answer, "campaign", "id") == nil {
		s.t.Errorf("%s %s: the conflict has no campaign", method, path)
	}
	return answer
}

// at follows keys and indexes.
func at(value any, path ...any) any {
	for _, step := range path {
		switch step := step.(type) {
		case string:
			o, _ := value.(object)
			value = o[step]
		case int:
			list, _ := value.([]any)
			if step >= len(list) {
				return nil
			}
			value = list[step]
		}
	}
	return value
}

func (s *test) want(value any, want any, path ...any) {
	s.t.Helper()
	if got := at(value, path...); fmt.Sprint(got) != fmt.Sprint(want) {
		s.t.Errorf("%v: got %v, want %v", path, got, want)
	}
}

// waitFor reads the campaign until the condition is true.
func (s *test) waitFor(what string, done func(c object) bool) (c object) {
	s.t.Helper()
	testdb.WaitFor(s.t, what, func() bool {
		c = s.must(200, "GET", s.path, nil)
		return done(c)
	})
	return c
}

func (s *test) waitForStatus(status string) object {
	s.t.Helper()
	return s.waitFor(status, func(c object) bool { return c["status"] == status })
}

const cartBrief = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."

func (s *test) create(brief string) object {
	s.t.Helper()
	c := s.must(202, "POST", "/campaigns", object{"brief": brief})
	s.path = "/campaigns/" + c["id"].(string)
	return c
}

// inReview answers the question of the example with its first option, and waits for
// both texts.
func (s *test) inReview() object {
	s.t.Helper()
	s.create(cartBrief)
	c := s.waitForStatus("needs_input")
	question := at(c, "clarification", "questions", 0)
	s.must(202, "POST", s.path+"/answers", object{"version": c["version"], "clarification_id": at(c, "clarification", "id"),
		"answers": []object{{"question": at(question, "id"), "option": at(question, "options", 0, "id")}}})
	return s.waitFor("both texts", func(c object) bool {
		return at(c, "channels", 0, "status") == "ready" && at(c, "channels", 1, "status") == "ready"
	})
}

func (s *test) approval(c object) object {
	acknowledged := []any{}
	for _, w := range c["warnings"].([]any) {
		if at(w, "requires_acknowledgement") == true {
			acknowledged = append(acknowledged, at(w, "code"))
		}
	}
	return object{"version": c["version"], "snapshot_id": at(c, "snapshot", "id"), "acknowledged": acknowledged, "rule": c["rule"], "intent": c["intent"],
		"channels": []string{"sms", "email"},
		"messages": object{"sms": at(c, "channels", 0, "message"), "email": at(c, "channels", 1, "message")}}
}

func TestConfig(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.must(200, "GET", "/config", nil)
	s.want(c, "mock", "llm")
	s.want(c, false, "demo_tools")
	if n := len(c["examples"].([]any)); n != 4 {
		t.Errorf("got %d examples", n)
	}
	s.want(c, cartBrief, "examples", 3, "brief")
	s.want(c, "Abandoned cart reminder", "examples", 3, "title")
	if len(c) != 3 || len(at(c, "examples", 0).(object)) != 2 {
		t.Errorf("got other fields: %v", c)
	}
}

var lists = []string{"history", "assumptions", "unsupported", "channels", "blockers", "warnings", "lengths", "delivery"}

// The way of a campaign from the brief to the approval, as the browser goes it.
func TestCampaign(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.create(cartBrief)
	s.want(c, "analyzing", "status")
	s.want(c, 1, "version")
	s.want(c, cartBrief, "title")
	for _, name := range lists {
		if list, ok := c[name].([]any); !ok || (len(list) != 0) != (name == "channels") {
			t.Errorf("%s: got %#v", name, c[name])
		}
	}
	for _, name := range []string{"approved_at", "error", "clarification", "rule", "intent", "offer_evidence", "snapshot"} {
		if value, ok := c[name]; !ok || value != nil {
			t.Errorf("%s: got %#v, want null", name, value)
		}
	}
	if readAt := c["read_at"].(string); len(readAt) != len("2026-12-31T14:03:07.120400Z") || !strings.HasSuffix(readAt, "Z") {
		t.Errorf("got read_at %q", readAt)
	}

	c = s.waitForStatus("needs_input")
	s.want(c, "Sepete eklenen ürünleri hatırlat", "title")
	clarification := c["clarification"]
	s.want(clarification, true, "own_text_allowed")
	s.want(clarification, 1, "round")
	s.want(clarification, "[]", "assumptions")
	s.want(clarification, 3, "counts", "combinations", 0, "matched")
	s.want(clarification, 20, "counts", "customers")
	if time := at(clarification, "counts", "reference_time").(string); !strings.HasSuffix(time, "Z") {
		t.Errorf("got the time %q", time)
	}
	s.want(clarification, "clear", "offer", "status")

	question := at(clarification, "questions", 0)
	answers := object{"version": 1, "clarification_id": at(clarification, "id"),
		"answers": []object{{"question": at(question, "id"), "option": at(question, "recommended", "option")}}}
	c = s.must(202, "POST", s.path+"/answers", answers)
	s.want(c, "review", "status")
	s.want(c, 2, "version")
	s.want(c, answers["clarification_id"], "history", 0, "submission", "clarification_id")
	s.want(c, clarification, "history", 0, "clarification")
	s.want(c, nil, "clarification")

	c = s.waitFor("both texts", func(c object) bool {
		return at(c, "channels", 0, "status") == "ready" && at(c, "channels", 1, "status") == "ready"
	})
	s.want(c, 2, "version")
	s.want(c, "SEGMENT", "rule", "scope")
	s.want(c, "map[type:percent value:30]", "intent", "offer")
	s.want(c, "brief", "offer_evidence", "source")
	s.want(c, 3, "snapshot", "matched")
	s.want(c, 20, "snapshot", "customers")
	counted, _ := time.Parse(time.RFC3339Nano, at(c, "snapshot", "counted_at").(string))
	expires, _ := time.Parse(time.RFC3339Nano, at(c, "snapshot", "expires_at").(string))
	if expires.Sub(counted) != 15*time.Minute {
		t.Errorf("the snapshot expires after %v", expires.Sub(counted))
	}
	s.want(c, "sms", "channels", 0, "channel")
	s.want(c, true, "channels", 0, "selected")
	s.want(c, 2, "channels", 0, "recipients")
	s.want(c, 3, "channels", 1, "recipients")
	s.want(c, "[]", "blockers")
	if len(c["lengths"].([]any)) != 3 {
		t.Errorf("got lengths %v", c["lengths"])
	}
	if sms := at(c, "channels", 0, "message").(object); sms["body"] == "" || len(sms) != 1 {
		t.Errorf("got the SMS %v", sms)
	}
	if email := at(c, "channels", 1, "message").(object); email["subject"] == "" || len(email) != 2 {
		t.Errorf("got the email %v", email)
	}
	if preview := at(c, "channels", 1, "previews", 0, "message", "body").(string); strings.Contains(preview, "{{") || strings.Contains(preview, "<") {
		t.Errorf("got the preview %q", preview)
	}
	s.want(c, "Ayşe", "channels", 0, "previews", 0, "customer", "first_name")

	// Another tone makes both texts stale, and the earlier values are there to undo it.
	before := c["intent"]
	intent := object{"offer": object{"type": "percent", "value": 30}, "tone": "formal", "language": "tr", "message_goal": "Hatırlat"}
	c = s.must(200, "PATCH", s.path, object{"version": 2, "intent": intent})
	s.want(c, "[tone message_goal]", "channels", 0, "stale", "changed")
	s.want(c, before, "channels", 0, "stale", "intent")
	s.want(c, c["rule"], "channels", 0, "stale", "rule")
	s.want(c, "content_stale", "blockers", 0, "code")
	s.want(c, "sms", "blockers", 0, "field")
	c = s.must(200, "POST", s.path+"/content/sms/keep", object{"version": 3})
	s.want(c, nil, "channels", 0, "stale")
	c = s.must(200, "PATCH", s.path, object{"version": 4, "channel": "email", "message": object{"subject": "Selam", "body": "%30 indirim"}})
	s.want(c, "%30 indirim", "channels", 1, "message", "body")
	s.must(202, "POST", s.path+"/content/email", object{"version": 5})
	c = s.waitFor("the new email", func(c object) bool { return at(c, "channels", 1, "status") == "ready" })
	s.want(c, nil, "channels", 1, "stale")
	s.must(202, "POST", s.path+"/content/sms", object{"version": 6, "shorten": true})
	s.waitFor("the shorter SMS", func(c object) bool { return at(c, "channels", 0, "status") == "ready" })
	c = s.must(200, "POST", s.path+"/snapshot", object{"version": 7})
	s.want(c, "map[added:0 removed:0]", "snapshot", "change")

	approval := s.approval(c)
	c = s.must(200, "POST", s.path+"/approve", approval)
	s.want(c, "sending", "status")
	s.want(c, 9, "version")
	s.want(c, "map[failed:0 pending:2 sending:0 sent:0 skipped:0 unknown:0]", "delivery", 0, "counts")
	s.want(c, "email", "delivery", 1, "channel")
	if value, ok := at(c, "delivery", 0).(object)["paused_until"]; !ok || value != nil {
		t.Errorf("got paused_until %v", value)
	}
	if c["approved_at"] == nil {
		t.Error("no approved_at")
	}
	// The answer got lost, so the browser sends it again.
	s.want(s.must(200, "POST", s.path+"/approve", approval), 9, "version")
	approval["channels"] = []string{"sms"}
	s.refuse(409, "already_approved", "POST", s.path+"/approve", approval)
	s.refuse(409, "campaign_locked", "PATCH", s.path, object{"version": 9, "channels": []string{"sms"}})

	var messages int
	if err := s.db.QueryRow(context.Background(), `SELECT count(*) FROM messages`).Scan(&messages); err != nil || messages != 5 {
		t.Errorf("%d messages, %v", messages, err)
	}
}

func TestListCampaigns(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	read := func() (list []object) {
		resp, err := http.Get(s.url + "/campaigns")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if err := json.UnmarshalRead(resp.Body, &list); err != nil || resp.StatusCode != 200 || list == nil {
			t.Fatalf("got %d %v %v", resp.StatusCode, list, err)
		}
		return list
	}
	if list := read(); len(list) != 0 {
		t.Errorf("got %v", list)
	}
	c := s.create("Kadın müşterilere duyuru")
	list := read()
	if len(list) != 1 || list[0]["id"] != c["id"] || list[0]["created_at"] != c["created_at"] || list[0]["unknown_count"] != 0.0 || list[0]["title"] == "" || list[0]["status"] == nil || len(list[0]) != 5 {
		t.Errorf("got %v", list)
	}
}

func TestInvalidRequests(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.inReview()
	version := c["version"]

	routes := []struct{ method, path string }{
		{"PATCH", ""}, {"POST", "/analyze"}, {"POST", "/answers"}, {"POST", "/content/sms"}, {"POST", "/content/sms/keep"}, {"POST", "/snapshot"}, {"POST", "/approve"},
	}
	for _, r := range routes {
		for name, body := range map[string]string{
			"not JSON": `{`, "no object": `[]`, "nothing": ``, "unknown field": `{"version":2,"ignore_consent":true}`,
			"twice": `{"version":2,"version":2}`, "wrong type": `{"version":"2"}`, "two values": `{"version":2}{}`,
			"too large": `{"version":2,"x":"` + strings.Repeat("a", maxBody) + `"}`,
		} {
			if status, answer := s.call(r.method, s.path+r.path, body); status != 400 || answer["code"] != "invalid_json" {
				t.Errorf("%s %s: got %d %v", name, r.path, status, answer)
			}
		}
		answer := s.refuse(422, "invalid_input", r.method, s.path+r.path, `{}`)
		s.want(answer, "missing_value", "problems", 0, "code")
		s.want(answer, "version", "problems", 0, "field")

		for _, id := range []string{"00000000-0000-0000-0000-000000000000", "1", "x'%20OR%201=1"} {
			if r.path == "/approve" || r.path == "/answers" {
				continue // need a complete body, see below
			}
			s.refuse(404, "not_found", r.method, "/campaigns/"+id+r.path, `{"version":2}`)
		}
	}
	s.refuse(404, "not_found", "POST", "/campaigns/00000000-0000-0000-0000-000000000000/approve", s.approval(c))
	s.refuse(404, "not_found", "POST", "/campaigns/1/approve", s.approval(c))
	s.refuse(404, "not_found", "GET", "/campaigns/00000000-0000-0000-0000-000000000000", nil)
	s.refuse(404, "not_found", "GET", "/campaigns/1", nil)
	s.refuse(404, "not_found", "GET", "/campaigns/1/events", nil)
	s.refuse(404, "not_found", "GET", "/campaigns/00000000-0000-0000-0000-000000000000/events", nil)
	s.refuse(404, "not_found", "POST", s.path+"/content/push", object{"version": version})

	// A form of another website can send JSON, but not with this content type.
	resp, err := http.Post(s.url+"/campaigns", "text/plain", strings.NewReader(`{"brief":"a"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("text/plain: got %d", resp.StatusCode)
	}

	s.want(s.refuse(422, "invalid_input", "POST", "/campaigns", object{"brief": " "}), "map[code:missing_value field:brief]", "problems", 0)
	s.want(s.refuse(422, "invalid_input", "PATCH", s.path, object{"version": version, "rule": object{"scope": "SEGMENT", "conditions": []any{}}}), "empty_rule", "problems", 0, "code")
	s.want(s.refuse(422, "invalid_input", "PATCH", s.path, object{"version": version, "message": object{"body": "a"}}), "channel", "problems", 0, "field")
	s.want(s.refuse(422, "invalid_input", "PATCH", s.path, object{"version": version, "channels": []string{"push"}}), "channels", "problems", 0, "field")

	s.refuse(409, "version_conflict", "PATCH", s.path, object{"version": 1, "channels": []string{}})
	s.refuse(409, "wrong_status", "POST", s.path+"/analyze", object{"version": version})
	s.refuse(409, "wrong_status", "POST", s.path+"/answers", object{"version": version, "clarification_id": "x", "answers": []any{}})

	// Without a change in between, all of that left the campaign alone.
	after := s.must(200, "GET", s.path, nil)
	delete(c, "read_at")
	delete(after, "read_at")
	s.want(after, c)
}

func TestConflicts(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.inReview()
	approval := s.approval(c)

	change := func(key string, value any) object {
		changed := object{}
		for k, v := range approval {
			changed[k] = v
		}
		changed[key] = value
		return changed
	}
	s.want(s.refuse(409, "payload_mismatch", "POST", s.path+"/approve", change("snapshot_id", 999)), "snapshot_id", "field")
	s.want(s.refuse(409, "payload_mismatch", "POST", s.path+"/approve", change("rule", object{"scope": "ALL_CUSTOMERS"})), "rule", "field")
	answer := s.refuse(422, "acknowledgement_required", "POST", s.path+"/approve", change("acknowledged", []string{"large_audience"}))
	s.want(answer, "[]", "meta", "required")
	s.want(answer, c["id"], "campaign", "id")

	s.gate.hold()
	s.must(202, "POST", s.path+"/content/sms", object{"version": 2})
	s.want(s.refuse(409, "generation_in_progress", "POST", s.path+"/content/sms/keep", object{"version": 3}), "sms", "field")
	s.want(s.refuse(409, "generation_in_progress", "PATCH", s.path, object{"version": 3, "channel": "sms", "message": object{"body": "a"}}), "sms", "field")
	answer = s.refuse(422, "approval_blocked", "POST", s.path+"/approve", change("version", 3))
	s.want(answer, "map[code:generation_in_progress field:sms]", "problems", 0)
	s.want(answer, 3, "campaign", "version")

	c = s.must(200, "PATCH", s.path, object{"version": 3, "channels": []string{"email"}})
	s.want(c, "ready", "channels", 0, "status")
	s.want(c, false, "channels", 0, "selected")
	s.want(s.refuse(409, "channel_not_selected", "POST", s.path+"/content/sms", object{"version": 4}), "sms", "field")

	s.exec(`UPDATE audience_snapshots SET reference_time = reference_time - interval '15 minutes'`)
	approval = change("version", 4)
	approval["channels"] = []string{"email"}
	approval["messages"] = object{"email": at(c, "channels", 1, "message")}
	s.refuse(409, "snapshot_expired", "POST", s.path+"/approve", approval)
}

func TestStaleAnswersAndRetry(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	s.create(cartBrief)
	s.waitForStatus("needs_input")
	s.refuse(409, "stale_answers", "POST", s.path+"/answers", object{"version": 1, "clarification_id": "other", "answers": []any{}})

	s.exec(`UPDATE llm_generations SET error = '{"code":"timeout"}'`)
	s.exec(`UPDATE campaigns SET status = 'analysis_failed'`)
	c := s.must(200, "GET", s.path, nil)
	s.want(c, "map[code:timeout]", "error")
	c = s.must(202, "POST", s.path+"/analyze", object{"version": 1})
	s.want(c, 2, "version")
	s.want(c, nil, "error")
	s.waitForStatus("needs_input")
}

func TestFailedText(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	s.inReview()
	s.exec(`UPDATE campaign_contents SET status = 'failed', subject = NULL, body = NULL,
		last_error = '{"code":"invalid_output","problems":[{"code":"offer_mismatch","field":"sms.body","meta":{"found":[50]}}]}' WHERE channel = 'sms'`)
	c := s.must(200, "GET", s.path, nil)
	s.want(c, "failed", "channels", 0, "status")
	s.want(c, "map[code:invalid_output meta:map[problems:[map[code:offer_mismatch field:sms.body meta:map[found:[50]]]]]]", "channels", 0, "error")
	s.want(c, nil, "channels", 0, "message")
	s.want(c, "[]", "channels", 0, "previews")
}

func TestInternalError(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	s.create(cartBrief)
	s.waitForStatus("needs_input")
	s.exec(`ALTER TABLE campaign_contents RENAME TO away`)
	answer := s.refuse(500, "internal_error", "GET", s.path, nil)
	if len(answer) != 1 {
		t.Errorf("the answer says more than the code: %v", answer)
	}
	if !strings.Contains(s.logs.String(), "campaign_contents") {
		t.Error("the cause is not in the logs")
	}
}

// The browser closes the tab right after the click. The request must not be stopped
// between the commit and the start of the call it stored.
func TestClientLeavesDuringAChange(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.inReview()
	ctx := context.Background()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT FROM campaigns FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	requestCtx, leave := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(requestCtx, "POST", s.url+s.path+"/content/sms", strings.NewReader(fmt.Sprintf(`{"version":%v}`, c["version"])))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	testdb.WaitFor(t, "the request to wait for the lock", func() bool {
		var waiting int
		err := s.db.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		return err == nil && waiting == 1
	})
	leave()
	<-gone
	time.Sleep(50 * time.Millisecond) // the server needs a moment to notice it
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s.waitFor("the change", func(c object) bool { return at(c, "version") == 3.0 && at(c, "channels", 0, "status") == "ready" })
}

type event struct {
	name string
	data object
}

// events opens the stream and returns its events. The channel is closed at the end.
func (s *test) events() (<-chan event, *http.Response) {
	s.t.Helper()
	resp, err := http.Get(s.url + s.path + "/events")
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { resp.Body.Close() })
	events := make(chan event, 100)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(io.TeeReader(resp.Body, &s.seen))
		scanner.Buffer(nil, 1<<20)
		var e event
		for scanner.Scan() {
			switch line := scanner.Text(); {
			case strings.HasPrefix(line, ":"):
				events <- event{name: "keepalive"}
			case strings.HasPrefix(line, "event: "):
				e.name = line[len("event: "):]
			case strings.HasPrefix(line, "data: "):
				if err := json.Unmarshal(jsontext.Value(line[len("data: "):]), &e.data); err != nil {
					s.t.Errorf("%v in %s", err, line)
				}
			case line == "" && e.name != "": // a blank line alone means nothing
				events <- e
				e = event{}
			}
		}
	}()
	return events, resp
}

func (s *test) next(events <-chan event) event {
	s.t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			return event{name: "end"}
		}
		return e
	case <-time.After(10 * time.Second):
		s.t.Fatal("no event")
		return event{}
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	c := s.inReview()
	events, resp := s.events()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("X-Accel-Buffering") != "no" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("got %d %v", resp.StatusCode, resp.Header)
	}
	e := s.next(events)
	first := e.data["read_at"].(string)
	if first <= c["read_at"].(string) {
		t.Errorf("read_at %s is not after %s", first, c["read_at"])
	}
	delete(e.data, "read_at")
	delete(c, "read_at")
	if e.name != "state" || fmt.Sprint(e.data) != fmt.Sprint(c) {
		t.Errorf("got %s with %v, want the same as GET", e.name, e.data)
	}
	s.must(200, "POST", s.path+"/approve", s.approval(c))
	if e = s.next(events); e.name != "state" || e.data["status"] != "sending" {
		t.Errorf("approved: got %s %v", e.name, e.data["status"])
	}
	s.exec(`UPDATE messages SET status = 'sent' WHERE channel = 'sms'`)
	if e = s.next(events); e.name != "delivery" || at(e.data, "delivery", 0, "counts", "sent") != 2.0 || e.data["version"] != 3.0 || e.data["read_at"].(string) <= first || len(e.data) != 3 {
		t.Errorf("sent: got %s %v", e.name, e.data)
	}
	s.exec(`WITH done AS (UPDATE messages SET status = 'sent') UPDATE campaigns SET status = 'completed'`)
	if e = s.next(events); e.name != "state" || e.data["status"] != "completed" || at(e.data, "delivery", 1, "counts", "sent") != 3.0 {
		t.Errorf("completed: got %s %v", e.name, e.data["status"])
	}
	if e = s.next(events); e.name != "end" {
		t.Errorf("got %s after the end", e.name)
	}
	// A page that is opened later gets the final state and nothing else.
	events, _ = s.events()
	if names := []string{s.next(events).name, s.next(events).name}; !slices.Equal(names, []string{"state", "end"}) {
		t.Errorf("a finished campaign: got %q", names)
	}
}

// The weekend example is for Ankara and İzmir. A preview for İstanbul would show a text
// that nobody gets.
func TestPreviewsFollowTheAudience(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	s.exec(`UPDATE customers SET city = CASE WHEN id = 1 THEN 'Ankara' ELSE 'Bursa' END`)
	s.exec(`INSERT INTO customer_events (customer_id, type, amount, occurred_at)
		SELECT n, 'purchase', 100, now() - interval '1 day' FROM generate_series(1, 2) n`)
	s.create(llm.Examples()[1].Brief)
	c := s.waitFor("both texts", func(c object) bool {
		return at(c, "channels", 0, "status") == "ready" && at(c, "channels", 1, "status") == "ready"
	})
	cities := func(c object, want ...string) {
		t.Helper()
		for i, city := range want {
			s.want(c, city, "channels", 0, "previews", i, "customer", "city")
			if body := at(c, "channels", 0, "previews", i, "message", "body").(string); !strings.Contains(body, city) {
				t.Errorf("%q does not contain %s", body, city)
			}
		}
	}
	cities(c, "Ankara", "İzmir", "Ankara")

	// The same text for another audience, and for one without a city.
	c = s.must(200, "PATCH", s.path, object{"version": c["version"], "rule": object{"scope": "SEGMENT",
		"conditions": []object{{"type": "city", "in": []string{"Bursa"}}}}})
	cities(c, "Bursa", "Bursa", "Bursa")
	c = s.must(200, "PATCH", s.path, object{"version": c["version"], "rule": object{"scope": "ALL_CUSTOMERS", "conditions": []object{}}})
	cities(c, "İstanbul", "Van", "Afyonkarahisar")
}

func TestEventsKeepTheConnectionOpen(t *testing.T) {
	t.Parallel()
	s := newTest(t)
	s.api.keepalive = 20 * time.Millisecond
	s.inReview()
	events, _ := s.events()
	// Reading the campaign can take longer than 20 milliseconds, and the connection is
	// kept open during that time, too.
	e := s.next(events)
	for start := time.Now(); e.name == "keepalive" && time.Since(start) < 10*time.Second; {
		e = s.next(events)
	}
	if e.name != "state" {
		t.Errorf("got %s", e.name)
	}
	for range 3 {
		if e := s.next(events); e.name != "keepalive" {
			t.Errorf("got %s", e.name)
		}
	}
	// The shutdown cannot wait for a browser that never leaves.
	s.service.Stop()
	for e := s.next(events); e.name != "end"; e = s.next(events) {
		if e.name != "keepalive" {
			t.Errorf("got %s", e.name)
		}
	}
}
