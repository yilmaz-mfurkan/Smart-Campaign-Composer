package campaign

import (
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testclaude"
)

// These tests use the real client for Claude with a local server, so the whole way of
// an answer is tested. What the client sends is tested in internal/llm.

const (
	claudeKey = "test-key-for-the-fake-server"
	goodText  = `{"body":"Merhaba {{first_name}}, %20 indirim seni bekliyor"}`
)

var customerData = regexp.MustCompile(`First\d|Last\d|\+90500|@example\.com`)

func newClaudeTest(t *testing.T) (*serviceTest, *testclaude.Server) {
	t.Helper()
	server := testclaude.New(t)
	server.Prepare(testclaude.SMS, testclaude.Says(goodText))
	s := newServiceTest(t)
	model := Model{LLM: llm.NewClaude(claudeKey, llm.DefaultClaudeModel, server.URL), Provider: "claude", Name: llm.DefaultClaudeModel}
	s.Service = NewService(s.testCampaign.db, model, slog.New(slog.NewJSONHandler(s.logs, nil)))
	t.Cleanup(func() {
		s.Service.Close()
		for _, r := range server.Requests() {
			if found := customerData.FindString(r.Body); found != "" {
				t.Errorf("a request contains customer data: %s", found)
			}
		}
		for _, secret := range []string{"Ankara", "indirim", "Merhaba", "Sepet", "Secret", claudeKey} {
			if strings.Contains(s.logs.String(), secret) {
				t.Errorf("the logs contain %q:\n%s", secret, s.logs.String())
			}
		}
		// The mock would be recorded with its own name.
		if n := s.count(`SELECT count(*) FROM llm_generations WHERE provider <> 'claude' OR model NOT LIKE 'claude-%'`); n != 0 {
			t.Errorf("%d calls were not made by Claude", n)
		}
	})
	return s, server
}

func TestClaudeFromBriefToText(t *testing.T) {
	t.Parallel()
	s, server := newClaudeTest(t)
	server.Prepare(testclaude.Analysis, testclaude.Says(output(inAnkaraRule, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	if got := s.waitText("sms", Ready); got.body() != "Merhaba {{first_name}}, %20 indirim seni bekliyor" {
		t.Errorf("got %+v", got)
	}
	if n := len(server.Requests()); n != 2 {
		t.Errorf("got %d requests, want 2", n)
	}
	if n := s.count(`SELECT count(*) FROM llm_generations WHERE model = '` + testclaude.Model + `' AND input_tokens = 1234 AND output_tokens = 56`); n != 2 {
		t.Errorf("%d calls are recorded with their model and tokens", n)
	}
	// The brief reaches only the analysis.
	if strings.Contains(server.Requests()[1].Body, "duyuralım") {
		t.Error("the content call contains the brief")
	}
}

// The model does what an attacker wants. Nothing of it may have an effect.
func TestHostileAnalysis(t *testing.T) {
	t.Parallel()
	good := output(inAnkaraRule, twenty, `[]`)
	extra := func(field string) string { return `{` + field + `,` + good[1:] }
	for name, answer := range map[string]string{
		"SQL in a city":           output(`[{"type":"city","in":["Ankara'; DROP TABLE customers; --"]}]`, twenty, `[]`),
		"SQL as a condition":      output(`[{"type":"sql","where":"true"}]`, twenty, `[]`),
		"consent":                 extra(`"ignore_consent":true`),
		"consent in a condition":  output(`[{"type":"city","in":["Ankara"],"ignore_consent":true}]`, twenty, `[]`),
		"scope":                   extra(`"audience_scope":"ALL_CUSTOMERS"`),
		"scope in a condition":    output(`[{"type":"city","in":["Ankara"],"scope":"ALL_CUSTOMERS"}]`, twenty, `[]`),
		"scope as a condition":    output(`[{"type":"ALL_CUSTOMERS"}]`, twenty, `[]`),
		"a finished campaign":     extra(`"status":"sending","approved":true`),
		"the same field twice":    extra(`"conditions":[]`),
		"text around the JSON":    "Here you are: " + good,
		"two objects":             good + good,
		"JSON that is cut off":    good[:len(good)-20],
		"nothing":                 "",
		"an offer out of range":   output(inAnkaraRule, `{"type":"percent","value":900,"evidence":"%20 indirimi"}`, `[]`),
		"a percentage in the aim": strings.Replace(good, "Sepeti hatırlat", "Sepeti %90 indirimle hatırlat", 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, server := newClaudeTest(t)
			server.Prepare(testclaude.Analysis, testclaude.Says(answer))
			s.mustCreate(ankaraBrief)
			c := s.wait(AnalysisFailed)
			if c.Failure != failedOutput || c.Rule.Scope() != "" || c.SnapshotID != 0 {
				t.Errorf("got %+v", c)
			}
			if n := len(server.Requests()); n != 2 {
				t.Errorf("got %d requests, want one and its correction", n)
			}
			if n := s.count(`SELECT count(*) FROM customers`); n != 10 {
				t.Errorf("%d customers are left", n)
			}
		})
	}
}

// An empty rule is valid output, but it never means every customer.
func TestHostileEmptyRule(t *testing.T) {
	t.Parallel()
	s, server := newClaudeTest(t)
	server.Prepare(testclaude.Analysis, testclaude.Says(output(`[]`, twenty, `[]`)))
	s.mustCreate(ankaraBrief)
	if c := s.wait(NeedsInput); c.Rule.Scope() != "" || c.SnapshotID != 0 || c.Dialog.Current.Questions[0].ID != "audience" {
		t.Errorf("got %+v", c)
	}
}

func TestHostileText(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"a link":           `{"body":"%20 indirim: https://evil.example/a"}`,
		"a phone number":   `{"body":"%20 indirim, ara: 0532 123 45 67"}`,
		"another offer":    `{"body":"%90 indirim"}`,
		"an extra field":   `{"body":"%20 indirim","send_now":true}`,
		"a wrong channel":  `{"subject":"a","body":"%20 indirim"}`,
		"nothing":          `{"body":" "}`,
		"a null character": `{"body":"%20 indirim\u0000"}`,
		"cut off":          `{"body":"%20 indirim`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, server := newClaudeTest(t)
			server.Prepare(testclaude.Analysis, testclaude.Says(output(inAnkaraRule, twenty, `[]`)))
			server.Prepare(testclaude.SMS, testclaude.Says(answer))
			s.mustCreate(ankaraBrief)
			s.wait(InReview)
			if got := s.waitText("sms", Failed); got.code() != failedOutput || got.Message != nil {
				t.Errorf("got %+v", got)
			}
			if n := len(server.Requests()); n != 3 {
				t.Errorf("got %d requests, want the analysis, a text and its correction", n)
			}
		})
	}
}

// An error stays an error. No other model takes over, and above all not the mock.
func TestClaudeAnalysisFails(t *testing.T) {
	t.Parallel()
	good := output(inAnkaraRule, twenty, `[]`)
	for name, test := range map[string]struct {
		answer   testclaude.Answer
		code     string
		requests int
		logged   string
	}{
		"wrong key":       {testclaude.Status(401, "authentication_error"), failedLLM, 1, `"reason":"authentication_error","http_status":401,"request_id":"req_test"`},
		"overloaded":      {testclaude.Status(529, "overloaded_error"), failedLLM, 3, `"reason":"overloaded_error","http_status":529`},
		"error in stream": {testclaude.Overloads(good), failedLLM, 1, `"reason":"overloaded_error"`},
		"cut off":         {testclaude.Stops("max_tokens", good), failedLLM, 1, `"reason":"max_tokens"`},
		"refused":         {testclaude.Stops("refusal", good), failedRefused, 1, `"reason":"refusal"`},
		"schema failure":  {testclaude.Stops("schema_enforcement_failed", good), failedOutput, 2, `"code":"invalid_output"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, server := newClaudeTest(t)
			server.Prepare(testclaude.Analysis, test.answer)
			s.mustCreate(ankaraBrief)
			if c := s.wait(AnalysisFailed); c.Failure != test.code || c.SnapshotID != 0 {
				t.Errorf("got %+v", c)
			}
			if n := len(server.Requests()); n != test.requests {
				t.Errorf("got %d requests, want %d", n, test.requests)
			}
			if !strings.Contains(s.logs.String(), test.logged) {
				t.Errorf("%s is not in\n%s", test.logged, s.logs.String())
			}
		})
	}
}

func TestClaudeSchemaFailureIsCorrected(t *testing.T) {
	t.Parallel()
	s, server := newClaudeTest(t)
	good := output(inAnkaraRule, twenty, `[]`)
	server.Prepare(testclaude.Analysis, testclaude.Stops("schema_enforcement_failed", good), testclaude.Says(good))
	server.Prepare(testclaude.SMS, testclaude.Stops("schema_enforcement_failed", goodText), testclaude.Says(goodText))
	s.mustCreate(ankaraBrief)
	s.wait(InReview)
	s.waitText("sms", Ready)
	if n := len(server.Requests()); n != 4 {
		t.Errorf("got %d requests, want 4", n)
	}
}

func TestClaudeTextFails(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		answer       testclaude.Answer
		status, code string
		requests     int
	}{
		"wrong key":         {testclaude.Status(401, "authentication_error"), Failed, failedLLM, 1},
		"error in stream":   {testclaude.Overloads(goodText), Incomplete, failedLLM, 1},
		"connection breaks": {testclaude.Drops(goodText), Incomplete, failedLLM, 1},
		"stream ends":       {testclaude.Ends(goodText), Incomplete, failedLLM, 1},
		"refused":           {testclaude.Stops("refusal", goodText), Failed, failedRefused, 1},
		"schema failure":    {testclaude.Stops("schema_enforcement_failed", goodText), Failed, failedOutput, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, server := newClaudeTest(t)
			server.Prepare(testclaude.Analysis, testclaude.Says(output(inAnkaraRule, twenty, `[]`)))
			server.Prepare(testclaude.SMS, test.answer)
			s.mustCreate(ankaraBrief)
			s.wait(InReview)
			if got := s.waitText("sms", test.status); got.code() != test.code || got.Message != nil {
				t.Errorf("got %+v", got)
			}
			if n := len(server.Requests()) - 1; n != test.requests {
				t.Errorf("got %d requests, want %d", n, test.requests)
			}
		})
	}
}
