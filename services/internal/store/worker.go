package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ClaimedRun is everything a worker needs to execute a run.
type ClaimedRun struct {
	RunID         string
	OrgID         string
	SubmissionID  string
	DatasetID     string
	DatasetSHA256 string
	StrategyID    string
	StrategyName  string
	SourceRef     string
	Attempts      int
}

const claimedCols = `r.id, r.org_id, r.submission_id, s.dataset_id, r.dataset_sha256, st.id, st.name, st.source_ref, r.attempts`

func scanClaimed(row pgx.Row) (*ClaimedRun, error) {
	var c ClaimedRun
	err := row.Scan(&c.RunID, &c.OrgID, &c.SubmissionID, &c.DatasetID, &c.DatasetSHA256, &c.StrategyID, &c.StrategyName, &c.SourceRef, &c.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: scan claimed run: %w", err)
	}
	return &c, nil
}

// ClaimRun takes the oldest claimable run and leases it to owner. A run is
// claimable when it is queued, or when it is running under a lease that has
// expired (its worker died) and it still has attempts left. FOR UPDATE SKIP
// LOCKED means N workers polling at once each get a different run. It returns
// nil, nil when there is nothing to do.
func (s *Store) ClaimRun(ctx context.Context, owner string, lease time.Duration, maxAttempts int) (*ClaimedRun, error) {
	var out *ClaimedRun
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		c, err := scanClaimed(tx.QueryRow(ctx, `
			WITH next AS (
				SELECT id FROM runs
				WHERE (status = 'queued' OR (status = 'running' AND lease_expires_at < now()))
				  AND attempts < $3
				ORDER BY created_at, id
				FOR UPDATE SKIP LOCKED
				LIMIT 1
			), claimed AS (
				UPDATE runs r SET status = 'running', attempts = r.attempts + 1, lease_owner = $1,
					lease_expires_at = now() + make_interval(secs => $2), started_at = COALESCE(r.started_at, now())
				FROM next WHERE r.id = next.id
				RETURNING r.*
			)
			SELECT `+claimedCols+` FROM claimed r
			JOIN submissions s ON s.id = r.submission_id
			JOIN strategies st ON st.id = s.strategy_id`, owner, lease.Seconds(), maxAttempts))
		if err != nil || c == nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE submissions SET status = 'running' WHERE id = $1`, c.SubmissionID); err != nil {
			return fmt.Errorf("store: mark submission running: %w", err)
		}
		out = c
		return nil
	})
	return out, err
}

// PeekRun returns the oldest queued run without claiming it, for dry runs.
func (s *Store) PeekRun(ctx context.Context) (*ClaimedRun, error) {
	return scanClaimed(s.pool.QueryRow(ctx, `SELECT `+claimedCols+` FROM runs r
		JOIN submissions s ON s.id = r.submission_id
		JOIN strategies st ON st.id = s.strategy_id
		WHERE r.status = 'queued' ORDER BY r.created_at, r.id LIMIT 1`))
}

// ReapAbandoned fails runs whose lease expired after their last attempt, so a
// run that keeps killing its worker does not sit in "running" forever.
func (s *Store) ReapAbandoned(ctx context.Context, maxAttempts int) (int, error) {
	var n int
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE runs SET status = 'failed', finished_at = now(), lease_owner = NULL,
			error = 'abandoned: worker lease expired on the final attempt'
			WHERE status = 'running' AND lease_expires_at < now() AND attempts >= $1
			RETURNING submission_id`, maxAttempts)
		if err != nil {
			return fmt.Errorf("store: reap runs: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("store: reap runs: %w", err)
		}
		n = len(ids)
		if n > 0 {
			if _, err := tx.Exec(ctx, `UPDATE submissions SET status = 'failed' WHERE id = ANY($1)`, ids); err != nil {
				return fmt.Errorf("store: reap submissions: %w", err)
			}
		}
		return nil
	})
	return n, err
}

// CompleteRun records a scorecard and finishes the run, idempotently. The run
// must still be leased to owner; otherwise ErrLeaseLost is returned and
// nothing is written, because another worker now owns the run. The scorecard
// insert and the usage event are both keyed (by run id and by idempotency
// key), so a retried completion cannot double-write either.
func (s *Store) CompleteRun(ctx context.Context, owner, runID, harnessVersion string, sc Scorecard) error {
	mj, err := metricsJSON(sc.Metrics)
	if err != nil {
		return err
	}
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		orgID, subID, err := finishRun(ctx, tx, owner, runID, harnessVersion, StatusSucceeded, "")
		if err != nil {
			return err
		}
		m := sc.Metrics
		if _, err := tx.Exec(ctx, `INSERT INTO scorecards (run_id, dataset_id, strategy_id, strategy, score, fill_rate,
			surplus_bps, shortfall_bps, latency_p50, latency_p95, mean_fee_bps, mean_gas_units, min_out_violations,
			intents, filled, errored, metrics_json)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
			ON CONFLICT (run_id) DO NOTHING`,
			runID, sc.DatasetID, sc.StrategyID, m.Strategy, m.Score, m.FillRate, m.SurplusBps, m.ShortfallBps,
			int64(m.LatencyMsP50), int64(m.LatencyMsP95), m.MeanFeeBps, m.MeanGasUnits, m.MinOutViolations,
			m.Intents, m.Filled, m.Errored, mj); err != nil {
			return fmt.Errorf("store: insert scorecard: %w", err)
		}
		return finishSubmissionAndMeter(ctx, tx, orgID, subID, runID, StatusSucceeded)
	})
}

// FailRun records a failed attempt. A retryable failure with attempts left
// puts the run back in the queue; anything else fails it for good and meters
// it, since the run consumed sandbox time.
func (s *Store) FailRun(ctx context.Context, owner, runID, harnessVersion, msg string, retryable bool, maxAttempts int) error {
	if len(msg) > 4000 {
		msg = msg[:4000]
	}
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		if retryable {
			tag, err := tx.Exec(ctx, `UPDATE runs SET status = 'queued', lease_owner = NULL, lease_expires_at = NULL, error = $3
				WHERE id = $1 AND status = 'running' AND lease_owner = $2 AND attempts < $4`, runID, owner, msg, maxAttempts)
			if err != nil {
				return fmt.Errorf("store: requeue run: %w", err)
			}
			if tag.RowsAffected() == 1 {
				return nil
			}
		}
		orgID, subID, err := finishRun(ctx, tx, owner, runID, harnessVersion, StatusFailed, msg)
		if err != nil {
			return err
		}
		return finishSubmissionAndMeter(ctx, tx, orgID, subID, runID, StatusFailed)
	})
}

func finishRun(ctx context.Context, tx pgx.Tx, owner, runID, harnessVersion, status, msg string) (orgID, subID string, err error) {
	var errText *string
	if msg != "" {
		errText = &msg
	}
	err = tx.QueryRow(ctx, `UPDATE runs SET status = $3, finished_at = now(), harness_version = $4, error = $5,
		lease_owner = NULL, lease_expires_at = NULL
		WHERE id = $1 AND status = 'running' AND lease_owner = $2
		RETURNING org_id, submission_id`, runID, owner, status, harnessVersion, errText).Scan(&orgID, &subID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrLeaseLost
	}
	if err != nil {
		return "", "", fmt.Errorf("store: finish run: %w", err)
	}
	return orgID, subID, nil
}

func finishSubmissionAndMeter(ctx context.Context, tx pgx.Tx, orgID, subID, runID, status string) error {
	if _, err := tx.Exec(ctx, `UPDATE submissions SET status = $2 WHERE id = $1`, subID, status); err != nil {
		return fmt.Errorf("store: update submission: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO usage_events (org_id, kind, quantity, run_id, idempotency_key)
		VALUES ($1, 'run', 1, $2, $3) ON CONFLICT (idempotency_key) DO NOTHING`, orgID, runID, "run:"+runID); err != nil {
		return fmt.Errorf("store: insert usage event: %w", err)
	}
	return nil
}

// PendingUsage is a usage event not yet sent to the billing provider.
type PendingUsage struct {
	ID             string
	IdempotencyKey string
	CustomerID     string
	Quantity       int64
	OccurredAt     time.Time
}

// UnreportedUsage returns up to limit usage events for orgs with a Stripe
// customer that have not been reported yet, oldest first.
func (s *Store) UnreportedUsage(ctx context.Context, limit int) ([]PendingUsage, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.idempotency_key, o.stripe_customer_id, u.quantity, u.occurred_at
		FROM usage_events u JOIN organizations o ON o.id = u.org_id
		WHERE u.reported_at IS NULL AND o.stripe_customer_id IS NOT NULL
		ORDER BY u.occurred_at, u.id LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: unreported usage: %w", err)
	}
	defer rows.Close()
	var out []PendingUsage
	for rows.Next() {
		var p PendingUsage
		if err := rows.Scan(&p.ID, &p.IdempotencyKey, &p.CustomerID, &p.Quantity, &p.OccurredAt); err != nil {
			return nil, fmt.Errorf("store: scan usage: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MarkUsageReported stamps a usage event as sent.
func (s *Store) MarkUsageReported(ctx context.Context, id string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE usage_events SET reported_at = now() WHERE id = $1 AND reported_at IS NULL`, id); err != nil {
		return fmt.Errorf("store: mark usage reported: %w", err)
	}
	return nil
}

// ExtendLease pushes a running run's lease out so a long run is not
// reclaimed by another worker. It returns ErrLeaseLost if owner no longer
// holds the run.
func (s *Store) ExtendLease(ctx context.Context, owner, runID string, lease time.Duration) error {
	tag, err := s.pool.Exec(ctx, `UPDATE runs SET lease_expires_at = now() + make_interval(secs => $3)
		WHERE id = $1 AND status = 'running' AND lease_owner = $2`, runID, owner, lease.Seconds())
	if err != nil {
		return fmt.Errorf("store: extend lease: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}
	return nil
}
