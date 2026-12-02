// Package runner is the replay worker's control loop: claim a queued run,
// execute it in the sandbox, score it with internal/score, and record the
// result.
//
// Safety under N concurrent workers comes from the store, not from here: a
// claim is a leased row taken with FOR UPDATE SKIP LOCKED, completion is
// conditional on still holding the lease, and the scorecard and usage event
// are keyed by run id. A worker that crashes mid-run simply lets its lease
// expire and another worker re-runs the run; because replay is deterministic
// the re-run produces the identical scorecard.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/version"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/sourceref"
	"github.com/shaoyanji/route-replay/services/internal/store"
	"github.com/shaoyanji/route-replay/services/worker/internal/sandbox"
	"github.com/shaoyanji/route-replay/services/worker/protocol"
)

// Store is the persistence the worker needs. *store.Store implements it.
type Store interface {
	ClaimRun(ctx context.Context, owner string, lease time.Duration, maxAttempts int) (*store.ClaimedRun, error)
	PeekRun(ctx context.Context) (*store.ClaimedRun, error)
	ExtendLease(ctx context.Context, owner, runID string, lease time.Duration) error
	CompleteRun(ctx context.Context, owner, runID, harnessVersion string, sc store.Scorecard) error
	FailRun(ctx context.Context, owner, runID, harnessVersion, msg string, retryable bool, maxAttempts int) error
	ReapAbandoned(ctx context.Context, maxAttempts int) (int, error)
	DatasetContent(ctx context.Context, id string) (store.Dataset, []byte, error)
	Blob(ctx context.Context, sha string) ([]byte, error)
	UnreportedUsage(ctx context.Context, limit int) ([]store.PendingUsage, error)
	MarkUsageReported(ctx context.Context, id string) error
}

// Executor turns a dataset and a source reference into replay results.
type Executor struct {
	// Self is the worker binary used for sandbox-exec and builtin
	// strategies; empty means os.Executable.
	Self string
	// Limits bounds each sandboxed replay.
	Limits sandbox.Limits
	// Builder compiles upload and git sources.
	Builder sandbox.Builder
	// Git restricts where git sources may be fetched from.
	Git sandbox.GitPolicy
	// GitTimeout bounds fetching a git source.
	GitTimeout time.Duration
	// Blob loads uploaded strategy source by hash.
	Blob func(ctx context.Context, sha string) ([]byte, error)
}

// BuiltinArg is the worker subcommand that serves a reference strategy over
// the sandbox protocol.
const BuiltinArg = "builtin-quote"

// Results replays the canonical dataset raw through the strategy at ref in
// the sandbox and pairs the answers with d's intents.
func (e Executor) Results(ctx context.Context, d *replay.Dataset, raw []byte, ref sourceref.Ref) ([]replay.Result, error) {
	var argv []string
	switch ref.Kind {
	case sourceref.Builtin:
		self := e.Self
		argv = []string{self, BuiltinArg, ref.Name}
		if self == "" {
			argv[0] = "/proc/self/exe"
		}
	case sourceref.Upload:
		if e.Blob == nil {
			return nil, errors.New("runner: no blob loader for uploaded source")
		}
		src, err := e.Blob(ctx, ref.SHA256)
		if err != nil {
			return nil, fmt.Errorf("runner: load uploaded source: %w", err)
		}
		bin, err := e.Builder.Build(ctx, map[string][]byte{"strategy.go": src})
		if err != nil {
			return nil, err
		}
		argv = []string{bin}
	case sourceref.Git:
		files, err := sandbox.FetchGit(ctx, e.Git, ref.Repo, ref.Commit, ref.Dir, e.GitTimeout)
		if err != nil {
			return nil, err
		}
		bin, err := e.Builder.Build(ctx, files)
		if err != nil {
			return nil, err
		}
		argv = []string{bin}
	default:
		return nil, &sandbox.Failure{Reason: "unsupported source kind " + string(ref.Kind)}
	}
	out, err := sandbox.Exec(ctx, e.Self, e.Limits, argv, raw)
	if err != nil {
		return nil, err
	}
	var o protocol.Output
	if err := json.Unmarshal(out, &o); err != nil {
		return nil, &sandbox.Failure{Reason: "strategy wrote malformed output"}
	}
	res, err := protocol.Pair(d, o)
	if err != nil {
		return nil, &sandbox.Failure{Reason: err.Error()}
	}
	return res, nil
}

// Score replays and scores one strategy. name is the registered strategy
// name, which is what the scorecard carries.
func (e Executor) Score(ctx context.Context, raw []byte, sourceRef, name string) (score.Metrics, error) {
	ref, err := sourceref.Parse(sourceRef)
	if err != nil {
		return score.Metrics{}, &sandbox.Failure{Reason: err.Error()}
	}
	var d replay.Dataset
	if err := json.Unmarshal(raw, &d); err != nil {
		return score.Metrics{}, fmt.Errorf("runner: decode stored dataset: %w", err)
	}
	res, err := e.Results(ctx, &d, raw, ref)
	if err != nil {
		return score.Metrics{}, err
	}
	return score.Compute(name, res), nil
}

// Worker claims and executes runs.
type Worker struct {
	Store    Store
	Exec     Executor
	Log      *slog.Logger
	Owner    string
	Lease    time.Duration
	Attempts int
	Poll     time.Duration
	Reporter billing.UsageReporter
}

// HarnessVersion is stamped on every run.
func HarnessVersion() string { return version.String() }

// ProcessOne claims and executes at most one run. It reports whether it
// found one.
func (w *Worker) ProcessOne(ctx context.Context) (bool, error) {
	c, err := w.Store.ClaimRun(ctx, w.Owner, w.Lease, w.Attempts)
	if err != nil || c == nil {
		return false, err
	}
	log := w.Log.With(slog.String("run_id", c.RunID), slog.String("org_id", c.OrgID), slog.Int("attempt", c.Attempts))
	log.Info("run claimed", slog.String("strategy", c.StrategyName), slog.String("source_ref", c.SourceRef))

	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	go w.heartbeat(runCtx, stop, c.RunID, log)

	m, err := w.execute(runCtx, c)
	hv := HarnessVersion()
	switch {
	case err == nil:
		err = w.Store.CompleteRun(ctx, w.Owner, c.RunID, hv, store.Scorecard{DatasetID: c.DatasetID, StrategyID: c.StrategyID, Metrics: m})
		if err == nil {
			log.Info("run succeeded", slog.Float64("score", m.Score), slog.Int("min_out_violations", m.MinOutViolations))
		}
	case sandbox.IsFailure(err):
		log.Info("run failed", slog.String("reason", err.Error()))
		err = w.Store.FailRun(ctx, w.Owner, c.RunID, hv, err.Error(), false, w.Attempts)
	case ctx.Err() != nil:
		// Shutting down: leave the lease to expire so another worker retries.
		return true, nil
	case runCtx.Err() != nil:
		log.Warn("run abandoned: lease lost")
		return true, nil
	default:
		log.Warn("run errored; will retry", slog.String("error", err.Error()))
		err = w.Store.FailRun(ctx, w.Owner, c.RunID, hv, "platform error: "+err.Error(), true, w.Attempts)
	}
	if errors.Is(err, store.ErrLeaseLost) {
		log.Warn("lease lost before completion; another worker owns the run")
		return true, nil
	}
	return true, err
}

func (w *Worker) execute(ctx context.Context, c *store.ClaimedRun) (score.Metrics, error) {
	d, raw, err := w.Store.DatasetContent(ctx, c.DatasetID)
	if err != nil {
		return score.Metrics{}, fmt.Errorf("load dataset: %w", err)
	}
	if d.SHA256 != c.DatasetSHA256 {
		return score.Metrics{}, &sandbox.Failure{Reason: "dataset content changed since submission"}
	}
	return w.Exec.Score(ctx, raw, c.SourceRef, c.StrategyName)
}

func (w *Worker) heartbeat(ctx context.Context, cancel context.CancelFunc, runID string, log *slog.Logger) {
	t := time.NewTicker(w.Lease / 3)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			err := w.Store.ExtendLease(ctx, w.Owner, runID, w.Lease)
			if errors.Is(err, store.ErrLeaseLost) {
				cancel()
				return
			}
			if err != nil && ctx.Err() == nil {
				log.Warn("lease extension failed", slog.String("error", err.Error()))
			}
		}
	}
}

// Loop processes runs until ctx is cancelled.
func (w *Worker) Loop(ctx context.Context) error {
	lastReap := time.Time{}
	for ctx.Err() == nil {
		if time.Since(lastReap) > w.Lease {
			if n, err := w.Store.ReapAbandoned(ctx, w.Attempts); err != nil {
				w.Log.Warn("reap failed", slog.String("error", err.Error()))
			} else if n > 0 {
				w.Log.Info("reaped abandoned runs", slog.Int("count", n))
			}
			w.reportUsage(ctx)
			lastReap = time.Now()
		}
		found, err := w.ProcessOne(ctx)
		if err != nil && ctx.Err() == nil {
			w.Log.Error("process run", slog.String("error", err.Error()))
		}
		if found && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(w.Poll):
		}
	}
	return nil
}

// reportUsage pushes unreported usage events to the billing provider. With
// Stripe unconfigured it does nothing.
func (w *Worker) reportUsage(ctx context.Context) {
	if w.Reporter == nil || !w.Reporter.Enabled() {
		return
	}
	pending, err := w.Store.UnreportedUsage(ctx, 100)
	if err != nil {
		w.Log.Warn("load usage", slog.String("error", err.Error()))
		return
	}
	for _, p := range pending {
		err := w.Reporter.Report(ctx, billing.UsageRecord{IdempotencyKey: p.IdempotencyKey, CustomerID: p.CustomerID, Quantity: p.Quantity, OccurredAt: p.OccurredAt})
		if err != nil {
			w.Log.Warn("report usage", slog.String("usage_id", p.ID), slog.String("error", err.Error()))
			return
		}
		if err := w.Store.MarkUsageReported(ctx, p.ID); err != nil {
			w.Log.Warn("mark usage", slog.String("error", err.Error()))
			return
		}
	}
}
