package campaign

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
)

const (
	maxBrief = 2000

	// analysisLimit is the time for all calls of one analysis.
	analysisLimit = 2 * time.Minute
	// storeLimit is the time to store a result. It starts after the calls, so a
	// result that arrives in the last second is not lost.
	storeLimit = 5 * time.Second
	// stuckAfter is longer than both, so a run that can still end is left alone.
	stuckAfter = 3 * time.Minute
	checkEvery = 30 * time.Second
)

// Why an analysis failed. The text of an error is neither stored nor logged,
// because it could contain a part of the brief.
const (
	failedLLM         = "llm_error"
	failedRefused     = "refused" // the model does not want to answer this input
	failedOutput      = "invalid_output"
	failedTimeout     = "timeout"
	failedInterrupted = "interrupted"
	failedInternal    = "internal_error"
)

// Providers of the LLM. The mock needs a confirmation of what it understood.
const (
	Claude = "claude"
	Mock   = "mock"
)

// Model is the LLM and what to record about it.
type Model struct {
	llm.LLM
	Provider string // Claude or Mock
	Name     string
}

// Service changes campaigns and runs their analyses. An analysis belongs to this
// process and not to a request.
type Service struct {
	db    *pgxpool.Pool
	model Model
	log   *slog.Logger
	limit time.Duration
	every time.Duration
	// refresh is how often the delivery of a watched campaign is read.
	refresh time.Duration

	ctx     context.Context // ends all calls
	stop    context.CancelFunc
	running sync.WaitGroup
	cancels sync.Map // generation ID of a text to its context.CancelFunc

	reading  chan struct{} // full while View decides which state it sees
	watchers watchers
}

// NewService returns a service. Call Start before the first request.
func NewService(db *pgxpool.Pool, model Model, log *slog.Logger) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{db: db, model: model, log: log, limit: analysisLimit, every: checkEvery, refresh: refreshEvery, ctx: ctx, stop: stop,
		reading: make(chan struct{}, 1), watchers: watchers{campaigns: map[string]*watched{}}}
}

// Start marks what an earlier process has left behind, and keeps looking for
// analyses that never ended. Nothing is started again: that could repeat a crash,
// and it would be a paid call nobody asked for.
func (s *Service) Start(ctx context.Context) error {
	if err := s.failStuck(ctx, 0, failedInterrupted); err != nil {
		return err
	}
	s.running.Go(func() {
		ticker := time.NewTicker(s.every)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
			}
			if err := s.failStuck(s.ctx, stuckAfter, failedTimeout); err != nil && s.ctx.Err() == nil {
				s.log.Error("cannot look for stuck calls", "error", err)
			}
		}
	})
	return nil
}

// Stop ends all calls and all watching. Requests can still be running.
func (s *Service) Stop() { s.stop() }

// Close also waits until the end of the calls is stored. No request may be running.
func (s *Service) Close() {
	s.stop()
	s.running.Wait()
}

// Create stores a brief and starts its analysis.
func (s *Service) Create(ctx context.Context, brief string) (campaignID string, err error) {
	if err := checkBrief(brief); err != nil {
		return "", err
	}
	var analysisID string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO campaigns (brief, status) VALUES ($1, $2) RETURNING id`, brief, Analyzing).Scan(&campaignID)
		if err != nil {
			return fmt.Errorf("create campaign: %w", err)
		}
		c, err := lock(ctx, tx, campaignID)
		if err != nil {
			return err
		}
		analysisID, err = s.begin(ctx, c)
		return err
	})
	if err != nil {
		return "", err
	}
	s.run(campaignID, analysisID)
	return campaignID, nil
}

func checkBrief(brief string) error {
	problem := content.Problem{Field: "brief"}
	switch {
	case strings.TrimSpace(brief) == "":
		problem.Code = "missing_value"
	case content.Length(brief) > maxBrief:
		problem.Code, problem.Meta = "too_long", map[string]any{"limit": maxBrief}
	case strings.ContainsFunc(brief, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }):
		problem.Code = "control_character"
	default:
		return nil
	}
	return InvalidInput{problem}
}

// Retry analyzes the brief again after a failure. Earlier answers are kept.
func (s *Service) Retry(ctx context.Context, campaignID string, version int) error {
	var analysisID string
	err := s.change(ctx, campaignID, func(c *locked) (err error) {
		if err := c.check(version, AnalysisFailed); err != nil {
			return err
		}
		c.Version++
		analysisID, err = s.begin(ctx, c)
		return err
	})
	if err != nil {
		return err
	}
	s.run(campaignID, analysisID)
	return nil
}

// Answer takes the answers to the current questions. They lead to the review, or
// to another analysis if one of them is an own text.
func (s *Service) Answer(ctx context.Context, campaignID string, version int, submission Submission) error {
	analysisID := ""
	err := s.change(ctx, campaignID, func(c *locked) error {
		if err := c.check(version, NeedsInput); err != nil {
			return err
		}
		now, err := c.now(ctx)
		if err != nil {
			return fmt.Errorf("answer: %w", err)
		}
		r, err := c.Dialog.Answer(c.Brief, submission, now) // also compares the analysis ID
		if err != nil {
			return err
		}
		c.Version++
		if r != nil {
			return s.enterReview(ctx, c, r)
		}
		analysisID, err = s.begin(ctx, c)
		return err
	})
	if err != nil {
		return err
	}
	if analysisID != "" {
		s.run(campaignID, analysisID)
	}
	return nil
}

// change runs f with the locked campaign. An error of f undoes everything. Calls of
// the LLM start and end only after the commit.
func (s *Service) change(ctx context.Context, campaignID string, f func(c *locked) error) error {
	var c *locked
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) (err error) {
		if c, err = lock(ctx, tx, campaignID); err != nil {
			return err
		}
		return f(c)
	})
	if err != nil {
		return err
	}
	for _, id := range c.stop {
		if cancel, ok := s.cancels.Load(id); ok {
			cancel.(context.CancelFunc)()
		}
	}
	for _, w := range c.start {
		s.running.Go(func() { s.write(w) })
	}
	s.notify(campaignID)
	return nil
}

// begin makes a new analysis the current one. From then on, the result of every
// earlier analysis is discarded.
func (s *Service) begin(ctx context.Context, c *locked) (analysisID string, err error) {
	if analysisID, err = s.newGeneration(ctx, c, "analysis"); err != nil {
		return "", err
	}
	c.Status, c.AnalysisID = Analyzing, analysisID
	return analysisID, c.save(ctx)
}

// newGeneration stores that a call is about to start. The kind is "analysis" or a
// channel.
func (s *Service) newGeneration(ctx context.Context, c *locked, kind string) (id string, err error) {
	err = c.tx.QueryRow(ctx, `
		INSERT INTO llm_generations (campaign_id, kind, provider, model, status, started_at)
		VALUES ($1, $2, $3, $4, 'running', clock_timestamp()) RETURNING id`,
		c.ID, kind, s.model.Provider, s.model.Name).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("begin generation: %w", err)
	}
	return id, nil
}

func (s *Service) run(campaignID, analysisID string) {
	s.running.Go(func() { s.analyze(campaignID, analysisID) })
}

// Failure says why a call has no usable result. It is stored with the generation.
type Failure struct {
	Code     string            `json:"code"`
	Problems []content.Problem `json:"problems,omitzero"` // the model can correct these

	broken bool // a part of the answer had already arrived
}

// errOutdated means that a newer analysis or the marketer was faster.
var errOutdated = errors.New("the generation is not the current one")

// analyze calls the LLM and stores the result. No connection is in use during a
// call.
func (s *Service) analyze(campaignID, analysisID string) {
	log := s.log.With("campaign_id", campaignID)
	ctx, cancel := context.WithTimeout(s.ctx, s.limit)
	defer cancel()

	// The dialog can only change together with the ID of the analysis.
	c, err := Load(ctx, s.db, campaignID)
	if err != nil {
		s.fail(ctx, log, campaignID, analysisID, ended(ctx, failedInternal))
		return
	}
	in := c.Dialog.AnalysisInput(c.Brief)
	result, output, failed := s.call(ctx, log, analysisID, in)

	// One corrective call in total. It is a new generation, so the first one could
	// not overwrite its result either.
	if failed != nil && failed.Problems != nil {
		var corrected *llm.Analysis
		in.Previous, in.Problems = output, failed.Problems
		if analysisID, err = s.replace(ctx, campaignID, analysisID); err == nil {
			corrected, _, failed = s.call(ctx, log, analysisID, in)
			if corrected != nil {
				result = corrected
			}
		}
	}
	if err == nil && result != nil {
		// With an offer that is still not proven, the marketer is asked about it.
		err = s.store(ctx, campaignID, analysisID, *result)
	}
	switch {
	case errors.Is(err, errOutdated):
		log.Info("analysis discarded, it is not the current one", "analysis_id", analysisID)
	case err != nil:
		log.Error("cannot store the analysis", "analysis_id", analysisID, "error", err)
		s.fail(ctx, log, campaignID, analysisID, failedInternal)
	case result == nil:
		s.fail(ctx, log, campaignID, analysisID, failed.Code)
	}
}

// ended returns the reason why the context ended, or the other code if it did not.
func ended(ctx context.Context, other string) string {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return failedTimeout
	case context.Canceled:
		return failedInterrupted
	}
	return other
}

// callFailure says what the error of a call means for the campaign. The log explains
// it to us, because the marketer can do nothing about a wrong key.
func callFailure(ctx context.Context, log *slog.Logger, generationID string, err error) *Failure {
	if ctx.Err() != nil {
		return &Failure{Code: ended(ctx, failedLLM)}
	}
	// The model did not keep to its schema. Like every invalid output, this deserves
	// the corrective call.
	var invalid llm.InvalidOutput
	if errors.As(err, &invalid) {
		return &Failure{Code: failedOutput, Problems: invalid}
	}
	var call *llm.CallError
	if !errors.As(err, &call) {
		return &Failure{Code: failedLLM}
	}
	log.Warn("the LLM gave no answer", "generation_id", generationID, "reason", call.Reason, "http_status", call.Status, "request_id", call.RequestID)
	if call.Refused() {
		return &Failure{Code: failedRefused}
	}
	return &Failure{Code: failedLLM}
}

// call makes one call and records it. An analysis whose offer is not proven comes
// with a failure and with a result, which is usable if the correction fails.
func (s *Service) call(ctx context.Context, log *slog.Logger, analysisID string, in llm.AnalysisInput) (result *llm.Analysis, output []byte, failed *Failure) {
	start := time.Now()
	reply, err := s.model.Analyze(ctx, in)
	took := time.Since(start)
	if err != nil {
		failed = callFailure(ctx, log, analysisID, err)
	} else if a, err := llm.ParseAnalysis(reply.JSON, in); err != nil {
		failed = &Failure{Code: failedOutput}
		var invalid llm.InvalidOutput
		if errors.As(err, &invalid) {
			failed.Problems = invalid
		}
	} else {
		result = &a
		if a.Offer.Status == llm.OfferUnproven {
			failed = &Failure{Code: failedOutput, Problems: []content.Problem{{Code: "offer_unproven", Field: "intent.offer.evidence"}}}
		}
	}

	status, code := "succeeded", ""
	if failed != nil {
		status, code = "failed", failed.Code
	}
	log.Info("analysis call ended", "analysis_id", analysisID, "status", status, "code", code, "ms", took.Milliseconds(),
		"input_tokens", reply.InputTokens, "output_tokens", reply.OutputTokens)
	if err := s.record(ctx, analysisID, status, failed, reply, took, 0); err != nil {
		// The result is still good.
		log.Error("cannot record the analysis", "analysis_id", analysisID, "error", err)
	}
	return result, reply.JSON, failed
}

// record stores what a call cost, also if its result comes too late. The reason of
// an earlier failure stays, because the marketer has already seen it.
func (s *Service) record(ctx context.Context, generationID, status string, failed *Failure, reply llm.Reply, took, firstText time.Duration) error {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	var reason []byte
	if failed != nil {
		var err error
		if reason, err = json.Marshal(failed); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(ctx, `
		UPDATE llm_generations
		SET status = CASE status WHEN 'running' THEN $2 ELSE status END, error = coalesce(error, $3),
		    model = coalesce(nullif($4, ''), model), input_tokens = $5, output_tokens = $6, total_ms = $7,
		    first_text_ms = CASE WHEN $8 THEN $9::integer END
		WHERE id = $1`,
		generationID, status, reason, reply.Model, reply.InputTokens, reply.OutputTokens, took.Milliseconds(),
		firstText > 0, firstText.Milliseconds())
	return err
}

// afterwards is for storing something after a call. The time limit of the call or a
// shutdown must not prevent it.
func afterwards(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), storeLimit)
}

// replace starts the generation of the corrective call.
func (s *Service) replace(ctx context.Context, campaignID, analysisID string) (newID string, err error) {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	err = s.change(ctx, campaignID, func(c *locked) error {
		if !c.waitsFor(analysisID) {
			return errOutdated
		}
		newID, err = s.begin(ctx, c)
		return err
	})
	if err != nil {
		return analysisID, err
	}
	return newID, nil
}

// waitsFor says whether the result of this analysis may be stored.
func (c *locked) waitsFor(analysisID string) bool {
	return c.Status == Analyzing && c.AnalysisID == analysisID
}

// store takes the campaign to the questions or to the review.
func (s *Service) store(ctx context.Context, campaignID, analysisID string, a llm.Analysis) error {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	c, err := Load(ctx, s.db, campaignID)
	if err != nil {
		return err
	}
	dialog := c.Dialog
	r, err := dialog.Receive(c.Brief, analysisID, a, s.model.Provider == Mock && !llm.IsExample(c.Brief))
	if err != nil {
		return err
	}
	if r == nil {
		// Before the lock, because it is the slow part.
		if dialog.Current.Counts, err = CountCombinations(ctx, s.db, *dialog.Current); err != nil {
			return err
		}
	}
	return s.change(ctx, campaignID, func(c *locked) error {
		if !c.waitsFor(analysisID) {
			return errOutdated
		}
		// The dialog is the one from above: it only changes together with the ID.
		c.Dialog = dialog
		if r != nil {
			return s.enterReview(ctx, c, r)
		}
		c.Status = NeedsInput
		return c.save(ctx)
	})
}

// fail ends an analysis without a result. If even that is not possible, failStuck
// does it later.
func (s *Service) fail(ctx context.Context, log *slog.Logger, campaignID, analysisID, code string) {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	err := s.change(ctx, campaignID, func(c *locked) error {
		if !c.waitsFor(analysisID) {
			return errOutdated
		}
		c.Status = AnalysisFailed
		if err := c.save(ctx); err != nil {
			return err
		}
		_, err := c.tx.Exec(ctx, `
			UPDATE llm_generations SET status = 'failed', error = coalesce(error, jsonb_build_object('code', $2::text))
			WHERE id = $1`, analysisID, code)
		return err
	})
	switch {
	case errors.Is(err, errOutdated):
		log.Info("analysis discarded, it is not the current one", "analysis_id", analysisID)
	case err != nil:
		log.Error("cannot store that the analysis failed", "analysis_id", analysisID, "error", err)
	default:
		log.Warn("analysis failed", "analysis_id", analysisID, "code", code)
	}
}

// failStuck ends calls that started longer ago than age. A campaign that is locked is
// left for the next time, so it cannot block the others.
func (s *Service) failStuck(ctx context.Context, age time.Duration, code string) error {
	analyses, err := s.changedIDs(ctx, `
		WITH stuck AS (
			SELECT c.id, g.id AS analysis_id
			FROM campaigns c JOIN llm_generations g ON g.id = c.current_analysis_id
			WHERE c.status = 'analyzing' AND g.started_at <= clock_timestamp() - make_interval(secs => $1)
			FOR UPDATE OF c SKIP LOCKED
		), failed AS (
			UPDATE llm_generations g
			SET status = 'failed', error = coalesce(g.error, jsonb_build_object('code', $2::text))
			FROM stuck WHERE g.id = stuck.analysis_id
		)
		UPDATE campaigns c SET status = 'analysis_failed' FROM stuck WHERE c.id = stuck.id RETURNING c.id`, age.Seconds(), code)
	if err != nil {
		return fmt.Errorf("fail stuck analyses: %w", err)
	}
	// A text can end between the search and the lock. The update then sees its new
	// row, which has no generation any more, and leaves it alone.
	texts, err := s.changedIDs(ctx, `
		WITH stuck AS (
			SELECT g.id
			FROM campaigns c
			JOIN campaign_contents t ON t.campaign_id = c.id AND t.status = 'generating'
			JOIN llm_generations g ON g.id = t.current_generation_id
			WHERE c.status = 'review' AND g.started_at <= clock_timestamp() - make_interval(secs => $1)
			FOR UPDATE OF c SKIP LOCKED
		), failed AS (
			UPDATE llm_generations g
			SET status = 'failed', error = coalesce(g.error, jsonb_build_object('code', $2::text))
			FROM stuck WHERE g.id = stuck.id
		)
		UPDATE campaign_contents t
		SET status = CASE WHEN t.body IS NULL THEN 'incomplete' ELSE 'ready' END,
		    current_generation_id = NULL, last_error = jsonb_build_object('code', $2::text)
		FROM stuck WHERE t.current_generation_id = stuck.id AND t.status = 'generating' RETURNING t.campaign_id`, age.Seconds(), code)
	if err != nil {
		return fmt.Errorf("fail stuck texts: %w", err)
	}
	changed := slices.Concat(analyses, texts)
	for _, id := range changed {
		s.notify(id)
	}
	if n := len(changed); n > 0 {
		s.log.Warn("calls did not end", "count", n, "code", code)
	}
	return nil
}

// changedIDs runs a statement that returns the IDs of the campaigns it changed.
func (s *Service) changedIDs(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
