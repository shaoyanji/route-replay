// Package seed populates a fresh database with a working demo: a reference
// org that owns the public sample dataset and the five reference strategies,
// a demo org on the team plan with a known API key, and one queued baseline
// run per reference strategy so the leaderboard fills in as soon as a worker
// starts.
//
// Seeding is idempotent so `docker compose up` can run it on every start.
package seed

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/shaoyanji/route-replay/services/internal/apikey"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/datasets"
	"github.com/shaoyanji/route-replay/services/internal/sourceref"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

// DefaultDemoKey is the demo org's API key when DEMO_API_KEY is unset. It is
// for local development only and is printed in deploy/README.md.
const DefaultDemoKey = "rr_demokey1_localdevelopmentonlynotasecret00"

// Options configures Run.
type Options struct {
	// DatasetPath is the dataset to publish.
	DatasetPath string
	// DemoKey is the demo org's API key; empty means DefaultDemoKey.
	DemoKey string
}

// Result reports what Run created or found.
type Result struct {
	ReferenceOrgID  string
	DemoOrgID       string
	DatasetID       string
	RunsEnqueued    int
	DemoKeyRedacted string
}

// Run seeds the database.
func Run(ctx context.Context, st *store.Store, o Options) (Result, error) {
	var res Result
	keyStr := o.DemoKey
	if keyStr == "" {
		keyStr = DefaultDemoKey
	}
	key, err := apikey.Parse(keyStr)
	if err != nil {
		return res, fmt.Errorf("seed: DEMO_API_KEY: %w", err)
	}
	res.DemoKeyRedacted = key.Redacted()

	if res.ReferenceOrgID, err = st.EnsureOrg(ctx, "route-replay", "route-replay reference", "enterprise"); err != nil {
		return res, err
	}
	if res.DemoOrgID, err = st.EnsureOrg(ctx, "demo", "Demo Org", "team"); err != nil {
		return res, err
	}
	userID, err := st.EnsureUser(ctx, "demo@example.com")
	if err != nil {
		return res, err
	}
	if err := st.EnsureMembership(ctx, res.DemoOrgID, userID, "owner"); err != nil {
		return res, err
	}
	if _, err := st.CreateAPIKey(ctx, res.DemoOrgID, userID, "demo", key); err != nil {
		return res, err
	}

	raw, err := os.ReadFile(o.DatasetPath)
	if err != nil {
		return res, fmt.Errorf("seed: read dataset: %w", err)
	}
	parsed, err := datasets.Parse(raw)
	if err != nil {
		return res, fmt.Errorf("seed: %w", err)
	}
	d, err := st.CreateDataset(ctx, store.NewDataset{OrgID: res.ReferenceOrgID, IsPublic: true, Parsed: parsed})
	var dup *store.DuplicateDatasetError
	switch {
	case errors.As(err, &dup):
		if d, err = st.DatasetBySHA(ctx, res.ReferenceOrgID, parsed.SHA256); err != nil {
			return res, err
		}
	case err != nil:
		return res, err
	}
	res.DatasetID = d.ID

	plan := billing.MustLookup("enterprise")
	for _, name := range sourceref.BuiltinNames() {
		ref, err := sourceref.NewBuiltin(name)
		if err != nil {
			return res, err
		}
		in := store.SubmitInput{OrgID: res.ReferenceOrgID, DatasetID: d.ID, Plan: plan, Period: billing.CalendarMonth(time.Now())}
		st2, err := st.StrategyByName(ctx, res.ReferenceOrgID, name)
		switch {
		case err == nil:
			done, err := st.HasSubmission(ctx, d.ID, st2.ID)
			if err != nil {
				return res, err
			}
			if done {
				continue
			}
			in.StrategyID = st2.ID
		case errors.Is(err, store.ErrNotFound):
			in.Strategy = &store.NewStrategy{Name: name, Ref: ref, IsPublic: true}
		default:
			return res, err
		}
		if _, err := st.Submit(ctx, in); err != nil {
			return res, fmt.Errorf("seed: enqueue %s: %w", name, err)
		}
		res.RunsEnqueued++
	}
	return res, nil
}
