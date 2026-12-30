// Package testclaude is a local server that answers like the Claude API. No test may
// send a request to the real one.
package testclaude

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Kinds of a request. The server recognizes them by their schema.
const (
	Analysis = "analysis"
	SMS      = "sms"
	Email    = "email"
)

// Model is the name of the model in every answer. It differs from the requested one,
// so that a test can see which one is recorded.
const Model = "claude-from-the-answer"

// models accept our requests: adaptive thinking, an effort and a schema.
var models = []string{"claude-haiku-5-5", "claude-sonnet-5-6", "claude-opus-5-6"}

// Usage of every complete answer.
const (
	InputTokens  = 1234
	OutputTokens = 56
)

// Request is what the server received.
type Request struct {
	Kind   string
	Header http.Header
	Body   string
	Fields struct {
		Model     string
		MaxTokens int `json:"max_tokens"`
		Stream    bool
		System    []struct{ Text string }
		Messages  []struct {
			Role    string
			Content []struct{ Type, Text string }
		}
		OutputConfig struct {
			Effort string
			Format struct {
				Type   string
				Schema jsontext.Value
			}
		} `json:"output_config"`
	}
}

// User is the text of the only message.
func (r Request) User() string { return r.Fields.Messages[0].Content[0].Text }

// Server answers with prepared answers.
type Server struct {
	URL string

	t        testing.TB
	mu       sync.Mutex
	answers  map[string][]Answer
	requests []Request
}

// Answer writes one HTTP response.
type Answer func(w http.ResponseWriter, r *http.Request)

// New starts a server that ends with the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{t: t, answers: map[string][]Answer{}}
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Prepare sets the next answers to requests of a kind. The last one is repeated.
func (s *Server) Prepare(kind string, answers ...Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[kind] = answers
}

// Requests returns what the server received so far, oldest first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// ServeHTTP checks a request against the documented rules of the API.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	in := Request{Header: r.Header.Clone(), Body: string(body)}
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		s.refuse(w, fmt.Sprintf("%s %s", r.Method, r.URL.Path))
		return
	}
	if err := json.Unmarshal(body, &in.Fields, json.MatchCaseInsensitiveNames(true)); err != nil {
		s.refuse(w, err.Error())
		return
	}
	if reason := in.check(); reason != "" {
		s.refuse(w, reason)
		return
	}
	switch schema := string(in.Fields.OutputConfig.Format.Schema); {
	case strings.Contains(schema, `"questions"`):
		in.Kind = Analysis
	case strings.Contains(schema, `"subject"`):
		in.Kind = Email
	default:
		in.Kind = SMS
	}

	s.mu.Lock()
	s.requests = append(s.requests, in)
	answers := s.answers[in.Kind]
	if len(answers) > 1 {
		s.answers[in.Kind] = answers[1:]
	}
	s.mu.Unlock()
	if len(answers) == 0 {
		s.refuse(w, "no answer is prepared for "+in.Kind)
		return
	}
	answers[0](w, r)
}

// refuse fails the test, because the real API would not accept the request.
func (s *Server) refuse(w http.ResponseWriter, reason string) {
	s.t.Errorf("the API would refuse the request: %s", reason)
	Status(http.StatusBadRequest, "invalid_request_error")(w, nil)
}

func (r Request) check() string {
	f := r.Fields
	var all map[string]jsontext.Value
	_ = json.Unmarshal([]byte(r.Body), &all)
	for name := range all {
		// Every model rejects some of the others, such as sampling parameters or disabled
		// thinking. We need none of them.
		if !slices.Contains([]string{"model", "max_tokens", "stream", "system", "messages", "output_config"}, name) {
			return "unexpected parameter " + name
		}
	}
	switch {
	case r.Header.Get("anthropic-version") == "":
		return "no anthropic-version"
	case !slices.Contains(models, f.Model):
		return "unknown model " + f.Model
	case f.MaxTokens < 1 || f.MaxTokens > 128_000:
		return "max_tokens out of range"
	case len(f.Messages) != 1 || f.Messages[0].Role != "user" || len(f.Messages[0].Content) != 1 || len(f.System) != 1:
		return "want a system prompt and one message of the user"
	case !slices.Contains([]string{"low", "medium", "high", "xhigh", "max"}, f.OutputConfig.Effort):
		return "unknown effort"
	case f.OutputConfig.Format.Type != "json_schema":
		return "no schema"
	}
	return CheckSchema(f.OutputConfig.Format.Schema)
}

// CheckSchema returns what the API does not support in a schema.
// https://platform.claude.com/docs/en/build-with-claude/structured-outputs/schema-rules
func CheckSchema(data []byte) string {
	var schema map[string]jsontext.Value
	if err := json.Unmarshal(data, &schema); err != nil {
		return "a schema is no object"
	}
	each := func(value jsontext.Value) (problem string) {
		var list []jsontext.Value
		var named map[string]jsontext.Value
		if json.Unmarshal(value, &list) != nil && json.Unmarshal(value, &named) == nil {
			for _, v := range named {
				list = append(list, v)
			}
		}
		for _, v := range list {
			if problem = CheckSchema(v); problem != "" {
				return problem
			}
		}
		return ""
	}
	for name, value := range schema {
		problem := ""
		switch name {
		case "$ref", "description", "enum", "const", "required", "type", "additionalProperties":
		case "minItems":
			if string(value) != "0" && string(value) != "1" {
				problem = "minItems " + string(value)
			}
		case "items":
			problem = CheckSchema(value)
		case "properties", "$defs", "anyOf":
			problem = each(value)
		default:
			problem = "keyword " + name
		}
		if problem != "" {
			return problem
		}
	}
	if schema["anyOf"] != nil && (schema["type"] != nil || schema["properties"] != nil) {
		return "anyOf next to type"
	}
	if string(schema["type"]) != `"object"` {
		return ""
	}
	if string(schema["additionalProperties"]) != "false" {
		return "an object without additionalProperties: false"
	}
	var properties map[string]jsontext.Value
	var required []string
	_ = json.Unmarshal(schema["properties"], &properties)
	_ = json.Unmarshal(schema["required"], &required)
	for name := range properties {
		if !slices.Contains(required, name) {
			return "the optional property " + name + ", which can be left out silently"
		}
	}
	if len(required) != len(properties) {
		return "a required property that does not exist"
	}
	return ""
}

// Status is an error before the stream starts. The SDK tries some of them again.
func Status(code int, kind string) Answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "0")
		w.Header().Set("Request-Id", "req_test")
		w.WriteHeader(code)
		// The real messages can quote the request, so this one does it, too.
		fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":"Sepet Secret %s"},"request_id":"req_test"}`, kind, kind)
	}
}

// Says is a complete answer.
func Says(text string) Answer { return Stops("end_turn", text) }

// Stops is an answer that ends for another reason. The text can be incomplete.
func Stops(reason, text string) Answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		send := begin(w, text)
		details := "null"
		if reason == "refusal" {
			details = `{"type":"refusal","category":"cyber","explanation":"Sepet Secret"}`
		}
		send("content_block_stop", `{"type":"content_block_stop","index":1}`)
		send("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_sequence":null,"stop_details":%s},"usage":{"output_tokens":%d}}`, reason, details, OutputTokens))
		send("message_stop", `{"type":"message_stop"}`)
	}
}

// Overloads is an answer with an error in the middle of the stream.
func Overloads(text string) Answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		begin(w, text)("error", `{"type":"error","error":{"type":"overloaded_error","message":"Sepet Secret"}}`)
	}
}

// Ends is a stream that ends in the middle without an error.
func Ends(text string) Answer {
	return func(w http.ResponseWriter, _ *http.Request) { begin(w, text) }
}

// Drops is a connection that breaks in the middle of the stream.
func Drops(text string) Answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		begin(w, text)
		panic(http.ErrAbortHandler)
	}
}

// Hangs sends the beginning of an answer and then nothing, until the client leaves.
func Hangs(text string) Answer {
	return func(w http.ResponseWriter, r *http.Request) {
		begin(w, text)
		<-r.Context().Done()
	}
}

// begin sends everything up to the text, in small pieces. Like the real model, it
// thinks first, and the thinking is empty.
func begin(w http.ResponseWriter, text string) (send func(event, data string)) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Request-Id", "req_test")
	send = func(event, data string) {
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		_ = http.NewResponseController(w).Flush()
	}
	send("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"msg_test","type":"message","role":"assistant","model":%q,"content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":%d,"output_tokens":1}}}`, Model, InputTokens))
	send("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
	send("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"abc"}}`)
	send("content_block_stop", `{"type":"content_block_stop","index":0}`)
	send("ping", `{"type":"ping"}`)
	send("content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
	for piece := range slices.Chunk([]rune(text), 40) {
		encoded, err := json.Marshal(string(piece))
		if err != nil {
			panic(err)
		}
		send("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":%s}}`, encoded))
	}
	return send
}
