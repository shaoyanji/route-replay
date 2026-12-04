package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/datasets"
	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/sourceref"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

// internal logs err with the request id and answers a generic 500, so
// database details never reach the client.
func (s *server) internal(w http.ResponseWriter, r *http.Request, op string, err error) {
	s.log.ErrorContext(r.Context(), op, slog.String("request_id", requestIDFrom(r.Context())), slog.String("error", err.Error()))
	writeError(w, r, http.StatusInternalServerError, "internal", "internal error")
}

func (s *server) notFoundOr500(w http.ResponseWriter, r *http.Request, op, what string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "not_found", what+" not found")
		return
	}
	s.internal(w, r, op, err)
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		s.log.WarnContext(r.Context(), "readiness check failed", slog.String("error", err.Error()))
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *server) listDatasets(w http.ResponseWriter, r *http.Request) {
	ds, err := s.store.ListDatasets(r.Context(), principalFrom(r.Context()).OrgID)
	if err != nil {
		s.internal(w, r, "list datasets", err)
		return
	}
	out := make([]datasetJSON, 0, len(ds))
	for _, d := range ds {
		out = append(out, toDatasetJSON(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"datasets": out})
}

func (s *server) getDataset(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	d, err := s.store.GetDataset(r.Context(), p.OrgID, r.PathValue("id"))
	if err != nil {
		s.notFoundOr500(w, r, "get dataset", "dataset", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset": toDatasetDetailJSON(d, p.OrgID)})
}

// createDataset accepts the dataset JSON as the request body. ?public=true
// publishes it (and its leaderboard) to every org.
func (s *server) createDataset(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	plan := billing.MustLookup(p.PlanID)
	raw, err := io.ReadAll(io.LimitReader(r.Body, plan.MaxDatasetBytes+1))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
			return
		}
		writeError(w, r, http.StatusBadRequest, "invalid_request", "could not read request body")
		return
	}
	if err := billing.CheckDatasetSize(plan, int64(len(raw))); err != nil {
		writeError(w, r, http.StatusRequestEntityTooLarge, "dataset_too_large", err.Error())
		return
	}
	parsed, err := datasets.Parse(raw)
	if err != nil {
		var ve *datasets.ValidationError
		if errors.As(err, &ve) {
			writeError(w, r, http.StatusUnprocessableEntity, "invalid_dataset", ve.Error())
			return
		}
		s.internal(w, r, "parse dataset", err)
		return
	}
	d, err := s.store.CreateDataset(r.Context(), store.NewDataset{OrgID: p.OrgID, UserID: p.UserID,
		IsPublic: r.URL.Query().Get("public") == "true", Parsed: parsed})
	var dup *store.DuplicateDatasetError
	if errors.As(err, &dup) {
		writeJSON(w, http.StatusConflict, errorBody{Error: errorJSON{Code: "duplicate_dataset",
			Message:   "a dataset with sha256 " + dup.SHA256 + " already exists",
			RequestID: requestIDFrom(r.Context()), ExistingID: dup.ExistingID}})
		return
	}
	if err != nil {
		s.internal(w, r, "create dataset", err)
		return
	}
	w.Header().Set("Location", "/v1/datasets/"+d.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"dataset": toDatasetDetailJSON(d, p.OrgID)})
}

func (s *server) getLeaderboard(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	d, err := s.store.GetDataset(r.Context(), p.OrgID, r.PathValue("dataset_id"))
	if err != nil {
		s.notFoundOr500(w, r, "leaderboard dataset", "dataset", err)
		return
	}
	entries, err := s.store.LeaderboardEntries(r.Context(), p.OrgID, d.ID)
	if err != nil {
		s.internal(w, r, "leaderboard", err)
		return
	}
	ranked := leaderboard.Rank(entries)
	out := make([]rankedJSON, 0, len(ranked))
	for _, e := range ranked {
		out = append(out, toRankedJSON(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dataset": map[string]any{"id": d.ID, "name": d.Name, "intent_count": d.IntentCount},
		"formula": leaderboard.Formula,
		"ranked":  out,
	})
}

func (s *server) getStrategy(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	st, err := s.store.GetStrategy(r.Context(), p.OrgID, r.PathValue("id"))
	if err != nil {
		s.notFoundOr500(w, r, "get strategy", "strategy", err)
		return
	}
	hist, err := s.store.StrategyHistory(r.Context(), p.OrgID, st.ID)
	if err != nil {
		s.internal(w, r, "strategy history", err)
		return
	}
	out := make([]historyJSON, 0, len(hist))
	for _, h := range hist {
		out = append(out, historyJSON{RunID: h.RunID, DatasetID: h.DatasetID, DatasetName: h.DatasetName,
			HarnessVersion: h.HarnessVersion, scorecardJSON: toScorecardJSON(h.Scorecard)})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"strategy": strategyJSON{ID: st.ID, Name: st.Name, SourceRef: st.SourceRef, IsPublic: st.IsPublic, CreatedAt: st.CreatedAt},
		"history":  out,
	})
}

type submissionRequest struct {
	DatasetID  string           `json:"dataset_id"`
	StrategyID string           `json:"strategy_id,omitempty"`
	Strategy   *strategyRequest `json:"strategy,omitempty"`
}

type strategyRequest struct {
	Name     string        `json:"name"`
	IsPublic bool          `json:"is_public"`
	Source   sourceRequest `json:"source"`
}

// sourceRequest is one of: {kind:"builtin",name}, {kind:"git",repo,commit,dir?}
// or {kind:"upload",content} with content the base64 of one Go file.
type sourceRequest struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	Repo    string `json:"repo,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Content string `json:"content,omitempty"`
}

const maxStrategyName = 64

func validStrategyName(n string) bool {
	if n == "" || len(n) > maxStrategyName {
		return false
	}
	for _, c := range n {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func (sr sourceRequest) resolve() (sourceref.Ref, []byte, error) {
	switch sr.Kind {
	case "builtin":
		ref, err := sourceref.NewBuiltin(sr.Name)
		return ref, nil, err
	case "git":
		ref, err := sourceref.NewGit(sr.Repo, sr.Commit, sr.Dir)
		return ref, nil, err
	case "upload":
		src, err := base64.StdEncoding.DecodeString(sr.Content)
		if err != nil {
			return sourceref.Ref{}, nil, fmt.Errorf("%w: upload content is not valid base64", sourceref.ErrInvalid)
		}
		if err := sourceref.ValidateGoSource(src); err != nil {
			return sourceref.Ref{}, nil, err
		}
		return sourceref.Ref{Kind: sourceref.Upload, SHA256: sourceref.HashUpload(src)}, src, nil
	default:
		return sourceref.Ref{}, nil, fmt.Errorf("%w: source.kind must be builtin, git or upload", sourceref.ErrInvalid)
	}
}

func (s *server) createSubmission(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "" && mt != "application/json" {
		writeError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "send application/json")
		return
	}
	var req submissionRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "malformed JSON body: "+jsonErr(err))
		return
	}
	if req.DatasetID == "" {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "dataset_id is required")
		return
	}
	if (req.StrategyID == "") == (req.Strategy == nil) {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "set exactly one of strategy_id and strategy")
		return
	}
	in := store.SubmitInput{OrgID: p.OrgID, UserID: p.UserID, DatasetID: req.DatasetID, StrategyID: req.StrategyID}
	if req.Strategy != nil {
		if !validStrategyName(req.Strategy.Name) {
			writeError(w, r, http.StatusBadRequest, "invalid_request", "strategy.name must be 1-64 characters of [A-Za-z0-9._-]")
			return
		}
		ref, upload, err := req.Strategy.Source.resolve()
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "invalid_source", err.Error())
			return
		}
		in.Strategy = &store.NewStrategy{Name: req.Strategy.Name, Ref: ref, IsPublic: req.Strategy.IsPublic, Upload: upload}
	}
	in.Plan, in.Period, _ = s.planAndPeriod(r, p.OrgID, p.PlanID)
	sub, err := s.store.Submit(r.Context(), in)
	switch {
	case err == nil:
	case errors.Is(err, billing.ErrQuotaExceeded):
		writeError(w, r, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	case errors.Is(err, store.ErrStrategyConflict):
		writeError(w, r, http.StatusConflict, "strategy_conflict", "a strategy with this name is already registered with a different source; choose a new name")
		return
	case errors.Is(err, store.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "dataset or strategy not found")
		return
	default:
		s.internal(w, r, "submit", err)
		return
	}
	w.Header().Set("Location", "/v1/runs/"+sub.RunID)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": sub.ID, "status": sub.Status, "run_id": sub.RunID})
}

func jsonErr(err error) string {
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return strings.TrimPrefix(msg, "json: ")
}

func (s *server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), principalFrom(r.Context()).OrgID, r.PathValue("id"))
	if err != nil {
		s.notFoundOr500(w, r, "get run", "run", err)
		return
	}
	out := runJSON{ID: run.ID, Status: run.Status}
	if run.Status == store.StatusFailed {
		out.Error = run.Error
	}
	if run.Scorecard != nil {
		sc := toScorecardJSON(*run.Scorecard)
		out.Scorecard = &sc
	}
	writeJSON(w, http.StatusOK, out)
}

// planAndPeriod resolves the org's effective plan and current billing
// period. A subscription lookup failure degrades to the org's stored plan
// and a calendar month rather than failing the request.
func (s *server) planAndPeriod(r *http.Request, orgID, planID string) (billing.Plan, billing.Period, error) {
	plan := billing.MustLookup(planID)
	sub, err := s.store.CurrentSubscription(r.Context(), orgID)
	if err != nil {
		s.log.WarnContext(r.Context(), "subscription lookup failed", slog.String("request_id", requestIDFrom(r.Context())), slog.String("error", err.Error()))
		return plan, billing.CalendarMonth(s.now()), err
	}
	if sub == nil {
		return plan, billing.CalendarMonth(s.now()), nil
	}
	return plan, billing.CurrentPeriod(s.now(), sub.CurrentPeriodStart, sub.CurrentPeriodEnd), nil
}

func (s *server) getMe(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	plan, period, _ := s.planAndPeriod(r, p.OrgID, p.PlanID)
	used, err := s.store.RunsUsed(r.Context(), p.OrgID, period)
	if err != nil {
		s.internal(w, r, "runs used", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"org":   map[string]string{"id": p.OrgID, "name": p.OrgName, "plan": plan.ID},
		"user":  map[string]string{"id": p.UserID, "email": p.UserEmail},
		"quota": map[string]any{"runs_used": used, "runs_limit": plan.RunsPerPeriod, "period_end": period.End},
	})
}

func (s *server) getUsage(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	plan, period, _ := s.planAndPeriod(r, p.OrgID, p.PlanID)
	used, err := s.store.RunsUsed(r.Context(), p.OrgID, period)
	if err != nil {
		s.internal(w, r, "runs used", err)
		return
	}
	events, err := s.store.UsageInPeriod(r.Context(), p.OrgID, period)
	if err != nil {
		s.internal(w, r, "usage", err)
		return
	}
	metered := make([]map[string]any, 0, len(events))
	for _, e := range events {
		metered = append(metered, map[string]any{"kind": e.Kind, "quantity": e.Quantity})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"plan": map[string]any{"id": plan.ID, "name": plan.DisplayName, "runs_limit": plan.RunsPerPeriod,
			"max_dataset_bytes": plan.MaxDatasetBytes, "rate_limit_rps": plan.RateLimitRPS, "rate_limit_burst": plan.RateLimitBurst},
		"period":         map[string]time.Time{"start": period.Start, "end": period.End},
		"runs_used":      used,
		"runs_limit":     plan.RunsPerPeriod,
		"runs_remaining": max(plan.RunsPerPeriod-used, 0),
		"metered":        metered,
	})
}

const maxWebhookBytes = 1 << 20

// stripeWebhook verifies the Stripe signature, then applies subscription
// lifecycle events. Other event types are acknowledged and ignored so Stripe
// stops retrying them.
func (s *server) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.stripe.WebhookEnabled() {
		writeError(w, r, http.StatusServiceUnavailable, "stripe_disabled", "Stripe webhooks are not configured")
		return
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBytes+1))
	if err != nil || len(payload) > maxWebhookBytes {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "could not read webhook body")
		return
	}
	if err := billing.VerifySignature(payload, r.Header.Get("Stripe-Signature"), s.stripe.WebhookSecret, s.now(), billing.DefaultSigTolerance); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_signature", "signature verification failed")
		return
	}
	var ev billing.Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "malformed event")
		return
	}
	if !billing.IsSubscriptionEvent(ev.Type) {
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
		return
	}
	u, err := s.stripe.ParseSubscriptionEvent(ev)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_event", err.Error())
		return
	}
	applied, err := s.store.ApplySubscriptionUpdate(r.Context(), u)
	if errors.Is(err, store.ErrNotFound) {
		// Not ours (or not yet linked). 200 so Stripe does not retry forever.
		s.log.WarnContext(r.Context(), "stripe event for unknown org", slog.String("request_id", requestIDFrom(r.Context())), slog.String("event_id", ev.ID))
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
		return
	}
	if err != nil {
		s.internal(w, r, "apply subscription", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": applied})
}
