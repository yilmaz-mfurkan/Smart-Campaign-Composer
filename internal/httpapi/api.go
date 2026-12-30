// Package httpapi is the HTTP API of the campaigns. It only translates: every rule
// about campaigns is in package campaign, and api/openapi.yaml is the contract.
package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
)

const (
	maxBody = 1 << 20
	// changeLimit is the time for one change, which can wait for a lock.
	changeLimit = 10 * time.Second
)

// API translates between HTTP and the campaign service.
type API struct {
	service   *campaign.Service
	llm       string
	log       *slog.Logger
	keepalive time.Duration
}

// New returns the API. llm is the name of the active LLM, for the UI.
func New(service *campaign.Service, llm string, log *slog.Logger) *API {
	return &API{service: service, llm: llm, log: log, keepalive: keepaliveEvery}
}

// versioned is a change of what was on the screen with this version.
type versioned struct {
	Version int `json:"version"`
}

func (v versioned) version() int { return v.Version }

type createRequest struct {
	Brief string `json:"brief"`
}

type editRequest struct {
	versioned
	Rule     jsontext.Value `json:"rule"`
	Intent   jsontext.Value `json:"intent"`
	Channels []string       `json:"channels"`
	Channel  string         `json:"channel"`
	Message  jsontext.Value `json:"message"`
}

type answersRequest struct {
	versioned
	campaign.Submission
}

type contentRequest struct {
	versioned
	Shorten bool `json:"shorten"`
}

type approvalRequest struct{ campaign.Approval }

func (r approvalRequest) version() int { return r.Version }

// AddRoutes registers the paths of the contract. The proxy removes its /api prefix.
func (a *API) AddRoutes(mux *http.ServeMux) {
	s := a.service
	mux.HandleFunc("GET /config", a.config)
	mux.HandleFunc("GET /campaigns", a.list)
	mux.HandleFunc("POST /campaigns", a.create)
	mux.HandleFunc("GET /campaigns/{id}", a.get)
	mux.HandleFunc("GET /campaigns/{id}/events", a.events)

	// 202 means that work of the LLM can follow in the background.
	mux.HandleFunc("PATCH /campaigns/{id}", change(a, http.StatusOK, func(ctx context.Context, id, _ string, in editRequest) error {
		return s.Edit(ctx, id, in.Version, campaign.Edit{Rule: in.Rule, Intent: in.Intent, Channels: in.Channels, Channel: in.Channel, Message: in.Message})
	}))
	mux.HandleFunc("POST /campaigns/{id}/analyze", change(a, http.StatusAccepted, func(ctx context.Context, id, _ string, in versioned) error {
		return s.Retry(ctx, id, in.Version)
	}))
	mux.HandleFunc("POST /campaigns/{id}/answers", change(a, http.StatusAccepted, func(ctx context.Context, id, _ string, in answersRequest) error {
		return s.Answer(ctx, id, in.Version, in.Submission)
	}))
	mux.HandleFunc("POST /campaigns/{id}/content/{channel}", change(a, http.StatusAccepted, func(ctx context.Context, id, channel string, in contentRequest) error {
		return s.Generate(ctx, id, in.Version, channel, in.Shorten)
	}))
	mux.HandleFunc("POST /campaigns/{id}/content/{channel}/keep", change(a, http.StatusOK, func(ctx context.Context, id, channel string, in versioned) error {
		return s.Keep(ctx, id, in.Version, channel)
	}))
	mux.HandleFunc("POST /campaigns/{id}/snapshot", change(a, http.StatusOK, func(ctx context.Context, id, _ string, in versioned) error {
		return s.Refresh(ctx, id, in.Version)
	}))
	mux.HandleFunc("POST /campaigns/{id}/approve", change(a, http.StatusOK, func(ctx context.Context, id, _ string, in approvalRequest) error {
		return s.Approve(ctx, id, in.Approval)
	}))
}

func (a *API) config(w http.ResponseWriter, r *http.Request) {
	c := configJSON{LLM: a.llm}
	for _, e := range llm.Examples() {
		c.Examples = append(c.Examples, exampleJSON{e.Title, e.Brief})
	}
	a.write(w, http.StatusOK, c)
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	list, err := a.service.List(r.Context())
	if err != nil {
		a.fail(w, r, "", "", err)
		return
	}
	out := []listItemJSON{}
	for _, c := range list {
		out = append(out, listItemJSON{c.ID, c.Title, c.Status, timestamp(c.CreatedAt), c.UnknownCount})
	}
	a.write(w, http.StatusOK, out)
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var in createRequest
	if !a.decode(w, r, &in) {
		return
	}
	ctx, cancel := untilDone(r)
	defer cancel()
	id, err := a.service.Create(ctx, in.Brief)
	if err != nil {
		a.fail(w, r, "", "", err)
		return
	}
	a.view(ctx, w, r, http.StatusAccepted, id)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := a.campaignID(w, r); ok {
		a.view(r.Context(), w, r, http.StatusOK, id)
	}
}

// change handles a request that changes a campaign. The answer is always the campaign
// after the change.
func change[T interface{ version() int }](a *API, status int, f func(ctx context.Context, id, channel string, in T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if !a.decode(w, r, &in) {
			return
		}
		if in.version() == 0 {
			a.fail(w, r, "", "", campaign.InvalidInput{{Code: "missing_value", Field: "version"}})
			return
		}
		id, ok := a.campaignID(w, r)
		if !ok {
			return
		}
		ctx, cancel := untilDone(r)
		defer cancel()
		channel := r.PathValue("channel")
		if err := f(ctx, id, channel, in); err != nil {
			if edit, ok := any(in).(editRequest); ok {
				channel = edit.Channel
			}
			a.fail(w, r, id, channel, err)
			return
		}
		a.view(ctx, w, r, status, id)
	}
}

// untilDone is a context that does not end when the browser closes the connection. A
// change could otherwise be stored without starting the call it is waiting for.
func untilDone(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), changeLimit)
}

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func (a *API) campaignID(w http.ResponseWriter, r *http.Request) (id string, ok bool) {
	if id = r.PathValue("id"); !uuid.MatchString(id) {
		a.fail(w, r, "", "", campaign.ErrNotFound)
		return "", false
	}
	return id, true
}

// decode reads a body strictly: exactly one value, no unknown fields and no field
// twice. The content type matters, because another website can make a browser send
// JSON here, but not with this type.
func (a *API) decode(w http.ResponseWriter, r *http.Request, into any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	err := errors.New("wrong content type")
	if mediaType == "application/json" {
		err = json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxBody), into, json.RejectUnknownMembers(true))
	}
	if err != nil {
		// The error can contain parts of the body, so it is neither sent nor logged.
		a.write(w, http.StatusBadRequest, errorJSON{problemJSON: problemJSON{Code: "invalid_json"}})
		return false
	}
	return true
}

func (a *API) view(ctx context.Context, w http.ResponseWriter, r *http.Request, status int, id string) {
	c, err := a.read(ctx, id)
	if err != nil {
		a.fail(w, r, "", "", err)
		return
	}
	a.write(w, status, c)
}

func (a *API) read(ctx context.Context, id string) (*campaignJSON, error) {
	v, err := a.service.View(ctx, id)
	if err != nil {
		return nil, err
	}
	return toCampaign(v)
}

// conflicts are the errors that mean "the screen is out of date" or "busy".
var conflicts = []struct {
	err  error
	code string
	// channel says that the error is about the channel of the request.
	channel bool
}{
	{campaign.ErrVersionConflict, "version_conflict", false},
	{campaign.ErrStaleAnswers, "stale_answers", false},
	{campaign.ErrWrongStatus, "wrong_status", false},
	{campaign.ErrApproved, "campaign_locked", false},
	{campaign.ErrAlreadyApproved, "already_approved", false},
	{campaign.ErrSnapshotExpired, "snapshot_expired", false},
	{campaign.ErrGenerating, "generation_in_progress", true},
	{campaign.ErrNotSelected, "channel_not_selected", true},
}

// fail answers with an error. With the ID of a campaign, everything that depends on
// its state also contains the current state.
func (a *API) fail(w http.ResponseWriter, r *http.Request, id, channel string, err error) {
	status, out := http.StatusInternalServerError, errorJSON{problemJSON: problemJSON{Code: "internal_error"}}
	withCampaign := false
	var invalid campaign.InvalidInput
	var mismatch campaign.Mismatch
	var blocked campaign.Blocked
	var unacknowledged campaign.Unacknowledged
	switch {
	case errors.Is(err, campaign.ErrNotFound):
		status, out.Code = http.StatusNotFound, "not_found"
	case errors.As(err, &invalid):
		status, out.Code, out.Problems = http.StatusUnprocessableEntity, "invalid_input", problems([]content.Problem(invalid))
	case errors.As(err, &blocked):
		status, out.Code, out.Problems = http.StatusUnprocessableEntity, "approval_blocked", problems([]content.Problem(blocked))
		withCampaign = true
	case errors.As(err, &unacknowledged):
		status, out.Code, out.Meta = http.StatusUnprocessableEntity, "acknowledgement_required", map[string]any{"required": unacknowledged.Required}
		withCampaign = true
	case errors.As(err, &mismatch):
		status, out.Code, out.Field = http.StatusConflict, "payload_mismatch", mismatch.Field
		withCampaign = true
	default:
		for _, c := range conflicts {
			if errors.Is(err, c.err) {
				status, out.Code, withCampaign = http.StatusConflict, c.code, true
				if c.channel {
					out.Field = channel
				}
			}
		}
	}
	if withCampaign {
		ctx, cancel := untilDone(r)
		defer cancel()
		current, readErr := a.read(ctx, id)
		if readErr != nil {
			err, status, out = readErr, http.StatusInternalServerError, errorJSON{problemJSON: problemJSON{Code: "internal_error"}}
		}
		out.Campaign = current
	}
	if status == http.StatusInternalServerError {
		if r.Context().Err() != nil {
			return // nobody waits for the answer, and that is probably the cause
		}
		a.log.Error("request failed", "method", r.Method, "route", r.Pattern, "campaign_id", id, "error", err)
	}
	a.write(w, status, out)
}

func (a *API) write(w http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		a.log.Error("cannot write an answer", "error", err)
		status, data = http.StatusInternalServerError, []byte(`{"code":"internal_error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data) // an error only means that the browser has left
}
