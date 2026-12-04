package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/sourceref"
)

// Run and submission statuses.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

// Strategy is a registered strategy.
type Strategy struct {
	ID        string
	OrgID     string
	Name      string
	SourceRef string
	IsPublic  bool
	CreatedAt time.Time
}

// Scorecard is a stored score for one run.
type Scorecard struct {
	RunID      string
	DatasetID  string
	StrategyID string
	Metrics    score.Metrics
	ScoredAt   time.Time
}

// HistoryEntry is a scorecard in a strategy's history, with the dataset and
// harness version it was produced against.
type HistoryEntry struct {
	Scorecard
	DatasetName    string
	HarnessVersion string
}

// Run is a run's status, plus its scorecard once it has succeeded.
type Run struct {
	ID             string
	SubmissionID   string
	OrgID          string
	Status         string
	Error          string
	HarnessVersion string
	DatasetSHA256  string
	CreatedAt      time.Time
	StartedAt      *time.Time
	FinishedAt     *time.Time
	Scorecard      *Scorecard
}

// Submission is the result of Submit.
type Submission struct {
	ID         string
	Status     string
	RunID      string
	StrategyID string
}

const scorecardCols = `sc.run_id, sc.dataset_id, sc.strategy_id, sc.strategy, sc.score, sc.fill_rate, sc.surplus_bps,
	sc.shortfall_bps, sc.latency_p50, sc.latency_p95, sc.mean_fee_bps, sc.mean_gas_units, sc.min_out_violations,
	sc.intents, sc.filled, sc.errored, sc.created_at`

func scorecardDest(sc *Scorecard) []any {
	m := &sc.Metrics
	return []any{&sc.RunID, &sc.DatasetID, &sc.StrategyID, &m.Strategy, &m.Score, &m.FillRate, &m.SurplusBps,
		&m.ShortfallBps, &m.LatencyMsP50, &m.LatencyMsP95, &m.MeanFeeBps, &m.MeanGasUnits, &m.MinOutViolations,
		&m.Intents, &m.Filled, &m.Errored, &sc.ScoredAt}
}

// GetStrategy returns a strategy if org may see it.
func (s *Store) GetStrategy(ctx context.Context, orgID, id string) (Strategy, error) {
	if !ValidID(id) {
		return Strategy{}, ErrNotFound
	}
	var st Strategy
	err := s.pool.QueryRow(ctx, `SELECT id, org_id, name, source_ref, is_public, created_at FROM strategies
		WHERE id = $1 AND (org_id = $2 OR is_public)`, id, orgID).
		Scan(&st.ID, &st.OrgID, &st.Name, &st.SourceRef, &st.IsPublic, &st.CreatedAt)
	if err != nil {
		return Strategy{}, notFoundIfNoRows(err, "get strategy")
	}
	st.CreatedAt = st.CreatedAt.UTC()
	return st, nil
}

// StrategyHistory returns every scorecard for a strategy on datasets org may
// see, newest first.
func (s *Store) StrategyHistory(ctx context.Context, orgID, strategyID string) ([]HistoryEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+scorecardCols+`, d.name, r.harness_version
		FROM scorecards sc
		JOIN runs r ON r.id = sc.run_id
		JOIN datasets d ON d.id = sc.dataset_id
		WHERE sc.strategy_id = $1 AND (d.org_id = $2 OR d.is_public)
		ORDER BY sc.created_at DESC, sc.run_id
		LIMIT 500`, strategyID, orgID)
	if err != nil {
		return nil, fmt.Errorf("store: strategy history: %w", err)
	}
	defer rows.Close()
	out := []HistoryEntry{}
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(append(scorecardDest(&h.Scorecard), &h.DatasetName, &h.HarnessVersion)...); err != nil {
			return nil, fmt.Errorf("store: scan history: %w", err)
		}
		h.ScoredAt = h.ScoredAt.UTC()
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: strategy history: %w", err)
	}
	return out, nil
}

// LeaderboardEntries returns the latest scorecard of each strategy visible to
// org on a dataset, unranked. Rank them with leaderboard.Rank.
func (s *Store) LeaderboardEntries(ctx context.Context, orgID, datasetID string) ([]leaderboard.Entry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT run_id, strategy_id, strategy, score, fill_rate, surplus_bps, shortfall_bps, latency_p50,
		       latency_p95, mean_fee_bps, mean_gas_units, min_out_violations, intents, filled, errored, created_at
		FROM (
			SELECT DISTINCT ON (sc.strategy_id) sc.*
			FROM scorecards sc
			JOIN strategies st ON st.id = sc.strategy_id
			WHERE sc.dataset_id = $1 AND (st.is_public OR st.org_id = $2)
			ORDER BY sc.strategy_id, sc.created_at DESC, sc.run_id DESC
		) latest
		ORDER BY score DESC, strategy ASC`, datasetID, orgID)
	if err != nil {
		return nil, fmt.Errorf("store: leaderboard: %w", err)
	}
	defer rows.Close()
	out := []leaderboard.Entry{}
	for rows.Next() {
		var e leaderboard.Entry
		m := &e.Metrics
		if err := rows.Scan(&e.RunID, &e.StrategyID, &m.Strategy, &m.Score, &m.FillRate, &m.SurplusBps, &m.ShortfallBps,
			&m.LatencyMsP50, &m.LatencyMsP95, &m.MeanFeeBps, &m.MeanGasUnits, &m.MinOutViolations, &m.Intents,
			&m.Filled, &m.Errored, &e.ScoredAt); err != nil {
			return nil, fmt.Errorf("store: scan leaderboard: %w", err)
		}
		e.ScoredAt = e.ScoredAt.UTC()
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: leaderboard: %w", err)
	}
	return out, nil
}

// NewStrategy registers a strategy as part of a submission.
type NewStrategy struct {
	Name     string
	Ref      sourceref.Ref
	IsPublic bool
	// Upload is the Go source for an upload ref; it is stored as a blob.
	Upload []byte
}

// SubmitInput is the input to Submit. Exactly one of StrategyID and Strategy
// is set.
type SubmitInput struct {
	OrgID      string
	UserID     string
	DatasetID  string
	StrategyID string
	Strategy   *NewStrategy
	Plan       billing.Plan
	Period     billing.Period
}

// Submit enforces the run quota, registers or reuses a strategy, and enqueues
// a run, all in one transaction. The org row is locked for the duration so
// concurrent submissions cannot both slip under the quota.
func (s *Store) Submit(ctx context.Context, in SubmitInput) (Submission, error) {
	if !ValidID(in.DatasetID) || (in.StrategyID != "" && !ValidID(in.StrategyID)) {
		return Submission{}, ErrNotFound
	}
	var out Submission
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, in.OrgID); err != nil {
			return fmt.Errorf("store: lock org: %w", err)
		}
		used, err := countRuns(ctx, tx, in.OrgID, in.Period)
		if err != nil {
			return err
		}
		if err := billing.CheckRunQuota(in.Plan, used); err != nil {
			return err
		}
		var sha string
		if err := tx.QueryRow(ctx, `SELECT content_sha256 FROM datasets WHERE id = $1 AND (org_id = $2 OR is_public)`,
			in.DatasetID, in.OrgID).Scan(&sha); err != nil {
			return notFoundIfNoRows(err, "submission dataset")
		}
		strategyID, err := resolveStrategy(ctx, tx, in)
		if err != nil {
			return err
		}
		var userID *string
		if in.UserID != "" {
			userID = &in.UserID
		}
		out.StrategyID = strategyID
		if err := tx.QueryRow(ctx, `INSERT INTO submissions (org_id, dataset_id, strategy_id, submitted_by)
			VALUES ($1, $2, $3, $4) RETURNING id, status`, in.OrgID, in.DatasetID, strategyID, userID).
			Scan(&out.ID, &out.Status); err != nil {
			return fmt.Errorf("store: insert submission: %w", err)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO runs (submission_id, org_id, dataset_sha256) VALUES ($1, $2, $3) RETURNING id`,
			out.ID, in.OrgID, sha).Scan(&out.RunID); err != nil {
			return fmt.Errorf("store: insert run: %w", err)
		}
		return nil
	})
	return out, err
}

func resolveStrategy(ctx context.Context, tx pgx.Tx, in SubmitInput) (string, error) {
	if in.StrategyID != "" {
		var id string
		err := tx.QueryRow(ctx, `SELECT id FROM strategies WHERE id = $1 AND org_id = $2`, in.StrategyID, in.OrgID).Scan(&id)
		return id, notFoundIfNoRowsOrNil(err, "submission strategy")
	}
	ns := in.Strategy
	if ns == nil {
		return "", errors.New("store: submit needs a strategy id or a new strategy")
	}
	ref := ns.Ref.String()
	if ns.Ref.Kind == sourceref.Upload {
		if _, err := tx.Exec(ctx, `INSERT INTO blobs (sha256, content, size_bytes) VALUES ($1, $2, $3)
			ON CONFLICT (sha256) DO NOTHING`, ns.Ref.SHA256, ns.Upload, len(ns.Upload)); err != nil {
			return "", fmt.Errorf("store: write strategy source: %w", err)
		}
	}
	var userID *string
	if in.UserID != "" {
		userID = &in.UserID
	}
	var id, existingRef string
	err := tx.QueryRow(ctx, `INSERT INTO strategies (org_id, name, source_ref, is_public, created_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (org_id, name) DO UPDATE SET name = strategies.name
		RETURNING id, source_ref`, in.OrgID, ns.Name, ref, ns.IsPublic, userID).Scan(&id, &existingRef)
	if err != nil {
		return "", fmt.Errorf("store: upsert strategy: %w", err)
	}
	if existingRef != ref {
		return "", ErrStrategyConflict
	}
	return id, nil
}

func notFoundIfNoRowsOrNil(err error, what string) error {
	if err == nil {
		return nil
	}
	return notFoundIfNoRows(err, what)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func countRuns(ctx context.Context, q querier, orgID string, p billing.Period) (int, error) {
	var n int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM runs WHERE org_id = $1 AND created_at >= $2 AND created_at < $3`,
		orgID, p.Start, p.End).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count runs: %w", err)
	}
	return n, nil
}

// RunsUsed is the number of runs org has created in the period; it is the
// number the run quota is enforced against.
func (s *Store) RunsUsed(ctx context.Context, orgID string, p billing.Period) (int, error) {
	return countRuns(ctx, s.pool, orgID, p)
}

// GetRun returns a run owned by org, with its scorecard if it has one.
func (s *Store) GetRun(ctx context.Context, orgID, id string) (Run, error) {
	if !ValidID(id) {
		return Run{}, ErrNotFound
	}
	var r Run
	var errText *string
	err := s.pool.QueryRow(ctx, `SELECT id, submission_id, org_id, status, error, harness_version, dataset_sha256,
		created_at, started_at, finished_at FROM runs WHERE id = $1 AND org_id = $2`, id, orgID).
		Scan(&r.ID, &r.SubmissionID, &r.OrgID, &r.Status, &errText, &r.HarnessVersion, &r.DatasetSHA256,
			&r.CreatedAt, &r.StartedAt, &r.FinishedAt)
	if err != nil {
		return Run{}, notFoundIfNoRows(err, "get run")
	}
	if errText != nil {
		r.Error = *errText
	}
	r.CreatedAt, r.StartedAt, r.FinishedAt = r.CreatedAt.UTC(), ptrTime(r.StartedAt), ptrTime(r.FinishedAt)
	if r.Status == StatusSucceeded {
		var sc Scorecard
		err := s.pool.QueryRow(ctx, `SELECT `+scorecardCols+` FROM scorecards sc WHERE sc.run_id = $1`, id).Scan(scorecardDest(&sc)...)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Run{}, fmt.Errorf("store: get scorecard: %w", err)
		}
		if err == nil {
			sc.ScoredAt = sc.ScoredAt.UTC()
			r.Scorecard = &sc
		}
	}
	return r, nil
}

func metricsJSON(m score.Metrics) ([]byte, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("store: encode metrics: %w", err)
	}
	return b, nil
}
