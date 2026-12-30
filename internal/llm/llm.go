// Package llm turns a brief into a proposal for an audience and an intent, and an
// intent into text. Whatever a model returns is untrusted until this package has
// parsed it.
package llm

import (
	"context"
	"encoding/json/jsontext"
	"strings"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// LLM is Claude or the mock. Both return raw JSON, so both go through the same
// parsing.
type LLM interface {
	Analyze(ctx context.Context, in AnalysisInput) (Reply, error)
	// Write calls onChunk with each piece of the JSON as it arrives.
	Write(ctx context.Context, in WriteInput, onChunk func(piece string)) (Reply, error)
}

// Reply is the answer of a model.
type Reply struct {
	JSON         []byte
	Model        string
	InputTokens  int
	OutputTokens int
}

// AnalysisInput is everything the analysis call receives.
type AnalysisInput struct {
	Brief   string
	Answers []Answer // oldest first
	// Settled are the conditions the marketer has seen or chosen in earlier rounds.
	// The model should keep them, but the backend does not depend on that.
	Settled jsontext.Value

	// Only for the corrective call.
	Previous []byte
	Problems []content.Problem
}

// Answer is what the marketer answered to a question.
type Answer struct {
	Question string
	Text     string
	// Typed is false if the marketer chose an option. The LLM wrote its label, so
	// it must never count as evidence: the LLM could prove an offer to itself.
	Typed bool
}

// typed returns the answers in the words of the marketer.
func (in AnalysisInput) typed() (texts []string) {
	for _, a := range in.Answers {
		if a.Typed {
			texts = append(texts, a.Text)
		}
	}
	return texts
}

// WriteInput is everything the content call receives. It has no field for the
// brief, the evidence or a customer, so none of them can reach the model.
type WriteInput struct {
	Channel string
	Rule    segment.Rule
	Intent  content.Intent
	Longest LongestValues

	// Only for a corrective call or to shorten a text.
	Current  content.Message
	Problems []content.Problem
}

// LongestValues is the length of the longest value of each variable.
type LongestValues struct {
	FirstName, LastName, City int
}

// InvalidOutput lists everything that is wrong with the output of a model. It
// leads to one corrective call.
type InvalidOutput []content.Problem

// Error contains no values, because it may be logged.
func (e InvalidOutput) Error() string {
	var problems []string
	for _, p := range e {
		problems = append(problems, p.Code+" in "+p.Field)
	}
	return "invalid output: " + strings.Join(problems, ", ")
}
