package campaign

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Status of the text of a channel.
const (
	Empty      = "empty"
	Generating = "generating"
	Ready      = "ready"
	Incomplete = "incomplete" // interrupted, and there is no earlier text
	Failed     = "failed"     // the same for any other failure
)

// Text is the text of one channel, whether the channel is selected or not.
type Text struct {
	Channel      string
	Status       string
	Message      *content.Message // nil: there is none
	Basis        Basis            // what the message was written for
	GenerationID string           // only while Generating
	Failure      *Failure         // why the last generation failed
}

// exists says whether there is a text at all. One with only spaces is none.
func (t *Text) exists() bool {
	return t.Message != nil && hasText(ChannelContent{Channel: t.Channel, Message: *t.Message})
}

// Changes returns what is different from the rule and the intent the text was
// written for. Without a text, nothing is.
func (t *Text) Changes(current Basis) []string {
	if !t.exists() {
		return nil
	}
	return t.Basis.changes(current)
}

// end goes back to what was there before the generation.
func (t *Text) end(without string, f *Failure) {
	t.Status, t.GenerationID, t.Failure = without, "", f
	if t.Message != nil {
		t.Status = Ready
	}
}

func readTexts(ctx context.Context, db queryer, campaignID string) ([]Text, error) {
	texts := []Text{{Channel: content.SMS, Status: Empty}, {Channel: content.Email, Status: Empty}}
	rows, err := db.Query(ctx, `
		SELECT channel, status, subject, body, coalesce(current_generation_id::text, ''), based_on_rule, based_on_intent, last_error
		FROM campaign_contents WHERE campaign_id = $1`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("read texts: %w", err)
	}
	var read Text
	var subject, body *string
	var rule, intent, failed []byte
	_, err = pgx.ForEachRow(rows, []any{&read.Channel, &read.Status, &subject, &body, &read.GenerationID, &rule, &intent, &failed}, func() (err error) {
		t := read
		if body != nil {
			t.Message = &content.Message{Body: *body}
			if subject != nil {
				t.Message.Subject = *subject
			}
			if t.Basis.Rule, err = segment.ParseJSON(rule); err != nil {
				return err
			}
			if t.Basis.Intent, _, err = content.ParseIntent(intent); err != nil {
				return err
			}
		}
		if failed != nil {
			t.Failure = &Failure{}
			if err := json.Unmarshal(failed, t.Failure); err != nil {
				return err
			}
		}
		texts[slices.Index(allChannels, t.Channel)] = t
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read texts: %w", err)
	}
	return texts, nil
}

// text returns the text of a channel, or nil if there is no such channel.
func (c *Campaign) text(channel string) *Text {
	if i := slices.Index(allChannels, channel); i >= 0 {
		return &c.Texts[i]
	}
	return nil
}

func (c *locked) saveText(ctx context.Context, t *Text) error {
	var subject, body *string
	var rule, intent, failed []byte
	var err error
	if t.Message != nil {
		body = &t.Message.Body
		if t.Channel == content.Email {
			subject = &t.Message.Subject
		}
		if rule, err = t.Basis.Rule.JSON(); err != nil {
			return fmt.Errorf("save text: %w", err)
		}
		if intent, err = t.Basis.Intent.JSON(); err != nil {
			return fmt.Errorf("save text: %w", err)
		}
	}
	if t.Failure != nil {
		if failed, err = json.Marshal(t.Failure); err != nil {
			return fmt.Errorf("save text: %w", err)
		}
	}
	_, err = c.tx.Exec(ctx, `
		INSERT INTO campaign_contents
			(campaign_id, channel, status, subject, body, current_generation_id, based_on_rule, based_on_intent, last_error)
		VALUES ($1, $2, $3, $4, $5, nullif($6, '')::uuid, $7, $8, $9)
		ON CONFLICT (campaign_id, channel) DO UPDATE
		SET status = excluded.status, subject = excluded.subject, body = excluded.body,
		    current_generation_id = excluded.current_generation_id, based_on_rule = excluded.based_on_rule,
		    based_on_intent = excluded.based_on_intent, last_error = excluded.last_error`,
		c.ID, t.Channel, t.Status, subject, body, t.GenerationID, rule, intent, failed)
	if err != nil {
		return fmt.Errorf("save text: %w", err)
	}
	return nil
}

// writing is one generation of a text, with everything it needs from its start.
type writing struct {
	campaignID   string
	channel      string
	generationID string
	basis        Basis
	snapshotID   int64
	shorten      *content.Message // nil: write a new text
}

// Generate writes a new text for a channel, or shortens the current one. An earlier
// generation of the channel is cancelled.
func (s *Service) Generate(ctx context.Context, campaignID string, version int, channel string, shorten bool) error {
	return s.change(ctx, campaignID, func(c *locked) error {
		t := c.text(channel)
		if t == nil {
			return ErrNotFound
		}
		if err := c.check(version, InReview); err != nil {
			return err
		}
		if !slices.Contains(c.Channels, channel) {
			return ErrNotSelected
		}
		if shorten && !t.exists() {
			return InvalidInput{{Code: "missing_value", Field: channel}}
		}
		c.Version++
		if err := s.beginText(ctx, c, t, shorten); err != nil {
			return err
		}
		return c.save(ctx)
	})
}

// Keep says that a text also fits the current rule and intent.
func (s *Service) Keep(ctx context.Context, campaignID string, version int, channel string) error {
	return s.change(ctx, campaignID, func(c *locked) error {
		t := c.text(channel)
		if t == nil {
			return ErrNotFound
		}
		if err := c.check(version, InReview); err != nil {
			return err
		}
		if t.Status == Generating {
			return ErrGenerating
		}
		if !t.exists() {
			return InvalidInput{{Code: "missing_value", Field: channel}}
		}
		t.Basis = Basis{c.Rule, c.Intent}
		if err := c.saveText(ctx, t); err != nil {
			return err
		}
		c.Version++
		return c.save(ctx)
	})
}

// beginText starts a generation once the transaction is committed. From then on, the
// result of every earlier generation of the channel is discarded.
func (s *Service) beginText(ctx context.Context, c *locked, t *Text, shorten bool) error {
	id, err := s.newGeneration(ctx, c, t.Channel)
	if err != nil {
		return err
	}
	w := writing{campaignID: c.ID, channel: t.Channel, generationID: id, basis: Basis{c.Rule, c.Intent}, snapshotID: c.SnapshotID}
	if shorten {
		w.shorten = t.Message
	}
	c.stopText(t)
	t.Status, t.GenerationID = Generating, id
	c.start = append(c.start, w)
	return c.saveText(ctx, t)
}

// stopText ends the running generation of a channel, if there is one. What was
// there before stays.
func (c *locked) stopText(t *Text) {
	if t.Status == Generating {
		c.stop = append(c.stop, t.GenerationID)
		t.end(Empty, nil)
	}
	t.Failure = nil
}

// write calls the LLM and stores the text. No connection is in use during a call.
func (s *Service) write(w writing) {
	log := s.log.With("campaign_id", w.campaignID, "channel", w.channel)
	ctx, cancel := context.WithTimeout(s.ctx, s.limit)
	defer cancel()
	first := w.generationID
	s.cancels.Store(first, cancel)
	defer s.cancels.Delete(first)

	var result *content.Message
	// After the function to cancel is known: whoever replaced this generation before
	// that could not cancel it, but is visible in the database.
	in, err := s.prepare(ctx, w)
	failed := &Failure{Code: ended(ctx, failedInternal)}
	if err == nil {
		var wrong content.Message
		result, wrong, failed = s.callWriter(ctx, log, w, in)

		// One corrective call in total, as a generation of its own.
		if failed != nil && failed.Problems != nil {
			var next string
			if next, err = s.replaceText(ctx, w); err == nil {
				w.generationID = next
				s.cancels.Store(next, cancel)
				defer s.cancels.Delete(next)
				in.Current, in.Problems = wrong, slices.Concat(failed.Problems, in.Problems)
				var corrected *content.Message
				corrected, _, failed = s.callWriter(ctx, log, w, in)
				if corrected != nil {
					result = corrected
				}
			}
		}
	}
	if err == nil && result != nil {
		err = s.finishText(ctx, w, func(c *locked, t *Text) {
			*t = Text{Channel: w.channel, Status: Ready, Message: result, Basis: w.basis}
		})
	} else if err == nil || !errors.Is(err, errOutdated) {
		if err != nil {
			log.Error("cannot write a text", "generation_id", w.generationID, "error", err)
			failed = &Failure{Code: ended(ctx, failedInternal)}
		}
		s.failText(ctx, log, w, failed)
		return
	}
	switch {
	case errors.Is(err, errOutdated):
		log.Info("text discarded, its generation is not the current one", "generation_id", w.generationID)
	case err != nil:
		log.Error("cannot store a text", "generation_id", w.generationID, "error", err)
		s.failText(ctx, log, w, &Failure{Code: failedInternal})
	}
}

// prepare collects what the LLM gets. Only the longest value of each variable
// leaves the database, never a customer.
func (s *Service) prepare(ctx context.Context, w writing) (in llm.WriteInput, err error) {
	var current bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM campaign_contents WHERE campaign_id = $1 AND current_generation_id = $2)`,
		w.campaignID, w.generationID).Scan(&current)
	if err != nil {
		return in, fmt.Errorf("prepare text: %w", err)
	}
	if !current {
		return in, errOutdated
	}
	in = llm.WriteInput{Channel: w.channel, Rule: w.basis.Rule, Intent: w.basis.Intent}
	var fields []content.Field
	if w.shorten != nil {
		in.Current = *w.shorten
		fields = content.Fields(w.channel, in.Current)
	}
	longest := make([]int, len(fields))
	err = eachRecipient(ctx, s.db, w.snapshotID, w.channel, func(r recipient) error {
		grow := func(n *int, text string) { *n = max(*n, content.Length(content.Personalize(text, r.Customer))) }
		grow(&in.Longest.FirstName, "{{first_name}}")
		grow(&in.Longest.LastName, "{{last_name}}")
		grow(&in.Longest.City, "{{city}}")
		for i, f := range fields {
			grow(&longest[i], f.Text)
		}
		return nil
	})
	if err != nil {
		return in, fmt.Errorf("prepare text: %w", err)
	}
	for i, f := range fields {
		// The marketer can also want a text shorter that is within the limit. That is
		// about the body.
		if n := longest[i]; n > f.Limit || strings.HasSuffix(f.Name, ".body") && in.Problems == nil {
			in.Problems = append(in.Problems, content.Problem{Code: "content_too_long", Field: f.Name, Meta: map[string]any{"limit": f.Limit, "longest": n}})
		}
	}
	return in, nil
}

// recipient is a member of a snapshot who agreed to a channel.
type recipient struct {
	ID      int64
	Address string // the current one
	content.Customer
}

// eachRecipient calls f for everybody who would get a message in a channel.
func eachRecipient(ctx context.Context, db queryer, snapshotID int64, channel string, f func(recipient) error) error {
	rows, err := db.Query(ctx, `
		SELECT c.id, CASE $2 WHEN 'sms' THEN c.phone ELSE c.email END, m.first_name, m.last_name, m.city
		FROM snapshot_members m JOIN customers c ON c.id = m.customer_id
		WHERE m.snapshot_id = $1 AND CASE $2 WHEN 'sms' THEN m.sms_consent ELSE m.email_consent END`, snapshotID, channel)
	if err != nil {
		return fmt.Errorf("read recipients: %w", err)
	}
	var r recipient
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.Address, &r.FirstName, &r.LastName, &r.City}, func() error { return f(r) })
	if err != nil {
		return fmt.Errorf("read recipients: %w", err)
	}
	return nil
}

// callWriter makes one call and records it. The result is nil if the text must not
// be stored. A text that is only not as good as it could be comes with a failure and
// with a result, which is used if the correction fails.
func (s *Service) callWriter(ctx context.Context, log *slog.Logger, w writing, in llm.WriteInput) (result *content.Message, wrong content.Message, failed *Failure) {
	start := time.Now()
	var firstText time.Duration // 0: nothing arrived
	reply, err := s.model.Write(ctx, in, func(string) {
		if firstText == 0 {
			firstText = time.Since(start)
		}
	})
	took := time.Since(start)
	if err != nil {
		failed = callFailure(ctx, log, w.generationID, err)
		failed.broken = failed.Code == failedLLM && firstText > 0
	} else if m, err := llm.ParseText(w.channel, reply.JSON); err != nil {
		failed = &Failure{Code: failedOutput}
		var invalid llm.InvalidOutput
		if errors.As(err, &invalid) {
			failed.Problems = invalid
		}
	} else {
		problems, usable := checkWritten(w.channel, m, w.basis.Intent.OfferPercent)
		if problems != nil {
			wrong, failed = m, &Failure{Code: failedOutput, Problems: problems}
		}
		if usable {
			result = &m
		}
	}

	status, code := "succeeded", ""
	if failed != nil {
		status, code = "failed", failed.Code
	}
	log.Info("content call ended", "generation_id", w.generationID, "status", status, "code", code, "ms", took.Milliseconds(),
		"first_text_ms", firstText.Milliseconds(), "input_tokens", reply.InputTokens, "output_tokens", reply.OutputTokens)
	if err := s.record(ctx, w.generationID, status, failed, reply, took, firstText); err != nil {
		log.Error("cannot record the content call", "generation_id", w.generationID, "error", err)
	}
	return result, wrong, failed
}

// checkWritten returns what the LLM should correct, and whether the text can be
// used if it does not. Nobody should ever see a wrong offer, a link or a phone
// number that the marketer did not write. The other problems are visible in the
// review and easy to correct there.
//
// A text that is too long is not in the list. The LLM knew the limit and would
// probably miss it again, so the marketer decides.
func checkWritten(channel string, m content.Message, percent int) (problems []content.Problem, usable bool) {
	usable = true
	for _, p := range slices.Concat(content.CheckText(channel, m), content.CheckGenerated(channel, m, percent)) {
		problems = append(problems, p)
		switch p.Code {
		case content.OfferMissing, "unknown_variable", "subject_not_one_line":
		default:
			usable = false
		}
	}
	return problems, usable
}

// waitsForText says whether the result of this generation may be stored.
func (c *locked) waitsForText(w writing) bool {
	t := c.text(w.channel)
	return c.Status == InReview && t.Status == Generating && t.GenerationID == w.generationID
}

// finishText changes the text of a generation, but only if it is still the current one.
func (s *Service) finishText(ctx context.Context, w writing, f func(c *locked, t *Text)) error {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	return s.change(ctx, w.campaignID, func(c *locked) error {
		if !c.waitsForText(w) {
			return errOutdated
		}
		t := c.text(w.channel)
		f(c, t)
		return c.saveText(ctx, t)
	})
}

// replaceText starts the generation of the corrective call.
func (s *Service) replaceText(ctx context.Context, w writing) (newID string, err error) {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	err = s.change(ctx, w.campaignID, func(c *locked) error {
		if !c.waitsForText(w) {
			return errOutdated
		}
		if newID, err = s.newGeneration(ctx, c, w.channel); err != nil {
			return err
		}
		t := c.text(w.channel)
		t.GenerationID = newID
		return c.saveText(ctx, t)
	})
	return newID, err
}

// failText ends a generation without a new text. If even that is not possible,
// failStuck does it later.
func (s *Service) failText(ctx context.Context, log *slog.Logger, w writing, failed *Failure) {
	without := Failed
	if failed.broken || failed.Code == failedTimeout || failed.Code == failedInterrupted {
		without = Incomplete
	}
	err := s.finishText(ctx, w, func(_ *locked, t *Text) { t.end(without, failed) })
	switch {
	case errors.Is(err, errOutdated):
		log.Info("text discarded, its generation is not the current one", "generation_id", w.generationID)
	case err != nil:
		log.Error("cannot store that a text failed", "generation_id", w.generationID, "error", err)
	default:
		log.Warn("text failed", "generation_id", w.generationID, "code", failed.Code)
	}
}
