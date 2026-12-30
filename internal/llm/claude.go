package llm

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
)

// DefaultClaudeModel is used for both calls if no other model is set. It was chosen
// for its price and not measured. It thinks before every answer, and how much depends
// on the effort.
const DefaultClaudeModel = string(anthropic.ModelClaudeHaiku5_5)

const (
	analysisEffort = anthropic.OutputConfigEffortMedium
	contentEffort  = anthropic.OutputConfigEffortMedium

	// maxTokens includes the thinking. It limits what one call can cost, and is far
	// more than an answer needs.
	maxTokens = 16_000
	// maxRetries is for errors before an answer starts, such as 429 and 529. An
	// answer that breaks later is never requested again on its own.
	maxRetries = 2
)

// Claude is the real LLM. Every call costs money.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude returns a client that uses only this key and this model. The model must
// accept an effort and a schema. An empty baseURL is the real API. Tests use the address of a local server.
func NewClaude(key, model, baseURL string) *Claude {
	client := &http.Client{
		// A redirect would send the brief to another address. The API has no reason to
		// answer with one.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return newClaude(key, model, baseURL, client.Do)
}

type doer func(*http.Request) (*http.Response, error)

func (d doer) Do(r *http.Request) (*http.Response, error) { return d(r) }

func newClaude(key, model, baseURL string, do doer) *Claude {
	options := []option.RequestOption{
		// Otherwise the SDK also reads an address, headers and other credentials from the
		// environment and from files.
		option.WithoutEnvironmentDefaults(),
		option.WithoutOpenTelemetry(),
		option.WithAPIKey(key),
		option.WithHTTPClient(do),
		option.WithMaxRetries(maxRetries),
	}
	if baseURL != "" {
		options = append(options, option.WithBaseURL(baseURL))
	}
	return &Claude{client: anthropic.NewClient(options...), model: model}
}

// CallError says why a call has no answer. It never contains the message of the API,
// which can quote the request.
type CallError struct {
	Reason    string // one of our own words or a documented error type
	Status    int    // of the HTTP response, or 0
	RequestID string // for the support of Anthropic
}

func (e *CallError) Error() string {
	return fmt.Sprintf("claude: %s, status %d, request %q", e.Reason, e.Status, e.RequestID)
}

// Refused says whether the model did not want to answer. The same input would
// probably be refused again.
func (e *CallError) Refused() bool { return e.Reason == refusal }

const refusal = "refusal"

// Analyze asks for an analysis. The brief and the answers are data in the message of
// the user and never a part of the instructions.
func (c *Claude) Analyze(ctx context.Context, in AnalysisInput) (Reply, error) {
	type answer struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
		Typed    bool   `json:"typed_by_marketer"`
	}
	input := struct {
		Brief    string            `json:"brief"`
		Answers  []answer          `json:"answers,omitempty"`
		Settled  jsontext.Value    `json:"settled_conditions,omitzero"`
		Previous string            `json:"previous_output,omitzero"`
		Problems []content.Problem `json:"problems,omitempty"`
	}{Brief: in.Brief, Settled: in.Settled, Previous: string(in.Previous), Problems: in.Problems}
	for _, a := range in.Answers {
		input.Answers = append(input.Answers, answer{a.Question, a.Text, a.Typed})
	}
	return c.call(ctx, analysisPrompt, input, analysisSchema, analysisEffort, func(string) {})
}

// Write asks for the text of one channel.
func (c *Claude) Write(ctx context.Context, in WriteInput, onChunk func(piece string)) (Reply, error) {
	conditions, err := in.Rule.ConditionsJSON()
	if err != nil {
		return Reply{}, err
	}
	intent, err := in.Intent.JSON()
	if err != nil {
		return Reply{}, err
	}
	input := struct {
		Channel    string            `json:"channel"`
		Conditions jsontext.Value    `json:"conditions"`
		Intent     jsontext.Value    `json:"intent"`
		Longest    map[string]int    `json:"longest_values"`
		Current    jsontext.Value    `json:"current_text,omitzero"`
		Problems   []content.Problem `json:"problems,omitempty"`
	}{Channel: in.Channel, Conditions: conditions, Intent: intent, Problems: in.Problems, Longest: map[string]int{
		"{{first_name}}": in.Longest.FirstName, "{{last_name}}": in.Longest.LastName, "{{city}}": in.Longest.City,
	}}
	if in.Current != (content.Message{}) {
		if input.Current, err = in.Current.JSON(in.Channel); err != nil {
			return Reply{}, err
		}
	}
	return c.call(ctx, contentPrompt, input, textSchema(in.Channel), contentEffort, onChunk)
}

// call sends one request and reads the answer while it arrives.
func (c *Claude) call(ctx context.Context, prompt string, input any, schema map[string]any, effort anthropic.OutputConfigEffort, onText func(piece string)) (Reply, error) {
	data, err := json.Marshal(input, json.Deterministic(true))
	if err != nil {
		return Reply{}, err
	}
	stream := c.client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: maxTokens,
		System:    []anthropic.TextBlockParam{{Text: prompt}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(string(data)))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: effort,
			Format: anthropic.JSONOutputFormatParam{Schema: schema},
		},
	})
	defer stream.Close()

	var message anthropic.Message
	var output strings.Builder
	for stream.Next() {
		event := stream.Current()
		if err := message.Accumulate(event); err != nil {
			return c.usage(message), &CallError{Reason: "invalid_stream"}
		}
		// The thinking comes in other events.
		if event.Type == "content_block_delta" && event.Delta.Type == "text_delta" && event.Delta.Text != "" {
			output.WriteString(event.Delta.Text)
			onText(event.Delta.Text)
		}
	}
	reply := c.usage(message)
	if ctx.Err() != nil {
		return reply, ctx.Err()
	}
	if err := stream.Err(); err != nil {
		return reply, callError(err)
	}

	// Only a complete answer may be read. Every other one can look like valid JSON.
	switch message.StopReason {
	case anthropic.StopReasonEndTurn:
		reply.JSON = []byte(output.String())
		return reply, nil
	case anthropic.StopReasonSchemaEnforcementFailed:
		return reply, InvalidOutput{{Code: "invalid_json", Field: "output"}}
	case anthropic.StopReasonRefusal:
		return reply, &CallError{Reason: refusal}
	case anthropic.StopReasonMaxTokens, anthropic.StopReasonModelContextWindowExceeded:
		return reply, &CallError{Reason: string(message.StopReason)}
	case "":
		return reply, &CallError{Reason: "stream_ended"}
	default:
		return reply, &CallError{Reason: "unexpected_stop"}
	}
}

// usage returns the reply without its text. The tokens of a failed call are paid, too.
func (c *Claude) usage(m anthropic.Message) Reply {
	return Reply{Model: cmp.Or(string(m.Model), c.model), InputTokens: int(m.Usage.InputTokens), OutputTokens: int(m.Usage.OutputTokens)}
}

// errorTypes are the documented ones. Another one could be any text.
// https://platform.claude.com/docs/en/api/errors
var errorTypes = []string{
	"invalid_request_error", "authentication_error", "billing_error", "permission_error", "not_found_error",
	"request_too_large", "rate_limit_error", "api_error", "timeout_error", "overloaded_error",
}

func callError(err error) error {
	var failed *anthropic.Error
	if !errors.As(err, &failed) {
		return &CallError{Reason: "connection_error"}
	}
	reason := string(failed.Type())
	if !slices.Contains(errorTypes, reason) {
		reason = "http_error"
	}
	return &CallError{Reason: reason, Status: failed.StatusCode, RequestID: failed.RequestID}
}
