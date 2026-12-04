// Package server is the route-replay HTTP API: routing, middleware and the
// handlers that translate between the published JSON contract
// (services/api/openapi.yaml) and the store.
//
// The boundary is that this package owns HTTP concerns only — status codes,
// request decoding, response shapes, auth and rate limiting. Persistence and
// tenancy rules live in services/internal/store, plan rules in
// services/internal/billing, and scoring is never done here at all: the API
// only reads scorecards the worker wrote with internal/score.
package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/shaoyanji/route-replay/services/api/internal/ratelimit"
	"github.com/shaoyanji/route-replay/services/internal/apikey"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

// Store is the persistence the API needs. *store.Store implements it; tests
// substitute fakes.
type Store interface {
	Ping(ctx context.Context) error
	Authenticate(ctx context.Context, k apikey.Key) (store.Principal, error)
	ListDatasets(ctx context.Context, orgID string) ([]store.Dataset, error)
	GetDataset(ctx context.Context, orgID, id string) (store.Dataset, error)
	CreateDataset(ctx context.Context, in store.NewDataset) (store.Dataset, error)
	LeaderboardEntries(ctx context.Context, orgID, datasetID string) ([]leaderboard.Entry, error)
	GetStrategy(ctx context.Context, orgID, id string) (store.Strategy, error)
	StrategyHistory(ctx context.Context, orgID, strategyID string) ([]store.HistoryEntry, error)
	Submit(ctx context.Context, in store.SubmitInput) (store.Submission, error)
	GetRun(ctx context.Context, orgID, id string) (store.Run, error)
	CurrentSubscription(ctx context.Context, orgID string) (*store.Subscription, error)
	RunsUsed(ctx context.Context, orgID string, p billing.Period) (int, error)
	UsageInPeriod(ctx context.Context, orgID string, p billing.Period) ([]store.UsageCount, error)
	ApplySubscriptionUpdate(ctx context.Context, u billing.SubscriptionUpdate) (bool, error)
}

// Config configures the API handler.
type Config struct {
	// Store is required.
	Store Store
	// Logger receives one structured line per request; nil discards.
	Logger *slog.Logger
	// Stripe configures webhook verification. The zero value disables the
	// webhook endpoint (it answers 503).
	Stripe billing.StripeConfig
	// Now is the clock for billing periods and webhook tolerance; nil means
	// time.Now. It never reaches scoring.
	Now func() time.Time
	// Limiter is the per-key rate limiter; nil means a fresh in-process one.
	Limiter *ratelimit.Limiter
	// MaxBodyBytes caps any request body. Dataset uploads are further capped
	// by the caller's plan. Zero means 256 MiB, the largest plan's limit.
	MaxBodyBytes int64
}

type server struct {
	store   Store
	log     *slog.Logger
	stripe  billing.StripeConfig
	now     func() time.Time
	limiter *ratelimit.Limiter
	maxBody int64
}

// New returns the API's root handler, including /healthz and /readyz.
func New(cfg Config) http.Handler {
	s := &server{store: cfg.Store, log: cfg.Logger, stripe: cfg.Stripe, now: cfg.Now, limiter: cfg.Limiter, maxBody: cfg.MaxBodyBytes}
	if s.log == nil {
		s.log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.limiter == nil {
		s.limiter = ratelimit.New(nil)
	}
	if s.maxBody <= 0 {
		s.maxBody = 256 << 20
	}

	authed := func(h http.HandlerFunc) http.Handler { return s.authenticate(s.rateLimit(h)) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.Handle("GET /v1/datasets", authed(s.listDatasets))
	mux.Handle("POST /v1/datasets", authed(s.createDataset))
	mux.Handle("GET /v1/datasets/{id}", authed(s.getDataset))
	mux.Handle("GET /v1/leaderboards/{dataset_id}", authed(s.getLeaderboard))
	mux.Handle("GET /v1/strategies/{id}", authed(s.getStrategy))
	mux.Handle("POST /v1/submissions", authed(s.createSubmission))
	mux.Handle("GET /v1/runs/{id}", authed(s.getRun))
	mux.Handle("GET /v1/me", authed(s.getMe))
	mux.Handle("GET /v1/me/usage", authed(s.getUsage))
	mux.HandleFunc("POST /v1/webhooks/stripe", s.stripeWebhook)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "not_found", "no such route")
	})
	return s.requestID(s.accessLog(s.recoverer(s.limitBody(mux))))
}
