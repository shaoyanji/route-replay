package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shaoyanji/route-replay/services/internal/billing"
)

// Subscription is an org's most recent subscription record.
type Subscription struct {
	PlanID             string
	Status             string
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
}

// CurrentSubscription returns the org's latest subscription, or nil if it has
// never had one.
func (s *Store) CurrentSubscription(ctx context.Context, orgID string) (*Subscription, error) {
	var sub Subscription
	err := s.pool.QueryRow(ctx, `SELECT plan_id, status, current_period_start, current_period_end
		FROM subscriptions WHERE org_id = $1 ORDER BY updated_at DESC, id LIMIT 1`, orgID).
		Scan(&sub.PlanID, &sub.Status, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: current subscription: %w", err)
	}
	return &sub, nil
}

// UsageCount is total metered quantity of one kind.
type UsageCount struct {
	Kind     string
	Quantity int64
}

// UsageInPeriod sums org's usage events by kind over the period.
func (s *Store) UsageInPeriod(ctx context.Context, orgID string, p billing.Period) ([]UsageCount, error) {
	rows, err := s.pool.Query(ctx, `SELECT kind, sum(quantity)::bigint FROM usage_events
		WHERE org_id = $1 AND occurred_at >= $2 AND occurred_at < $3 GROUP BY kind ORDER BY kind`, orgID, p.Start, p.End)
	if err != nil {
		return nil, fmt.Errorf("store: usage: %w", err)
	}
	defer rows.Close()
	out := []UsageCount{}
	for rows.Next() {
		var u UsageCount
		if err := rows.Scan(&u.Kind, &u.Quantity); err != nil {
			return nil, fmt.Errorf("store: scan usage: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ApplySubscriptionUpdate records a Stripe subscription event and moves the
// org to the event's plan. It reports false without changing anything when
// the event was already processed (Stripe retried it) or is older than the
// last event applied to the same subscription (Stripe delivered out of
// order). The org is found by metadata.org_id, falling back to the Stripe
// customer id; ErrNotFound means neither matched.
func (s *Store) ApplySubscriptionUpdate(ctx context.Context, u billing.SubscriptionUpdate) (bool, error) {
	applied := false
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO stripe_events (id, type) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, u.EventID, u.EventType)
		if err != nil {
			return fmt.Errorf("store: record stripe event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		var orgID string
		if ValidID(u.OrgID) {
			err = tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id = $1 FOR UPDATE`, u.OrgID).Scan(&orgID)
		} else {
			err = pgx.ErrNoRows
		}
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT id FROM organizations WHERE stripe_customer_id = $1 FOR UPDATE`, u.CustomerID).Scan(&orgID)
		}
		if err != nil {
			return notFoundIfNoRows(err, "find org for subscription")
		}
		var last *time.Time
		err = tx.QueryRow(ctx, `SELECT last_event_at FROM subscriptions WHERE stripe_subscription_id = $1 FOR UPDATE`, u.SubscriptionID).Scan(&last)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("store: load subscription: %w", err)
		}
		if last != nil && last.After(u.EventCreated) {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscriptions (org_id, plan_id, status, stripe_subscription_id, current_period_start,
				current_period_end, cancel_at_period_end, last_event_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (stripe_subscription_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, status = EXCLUDED.status,
				current_period_start = EXCLUDED.current_period_start, current_period_end = EXCLUDED.current_period_end,
				cancel_at_period_end = EXCLUDED.cancel_at_period_end, last_event_at = EXCLUDED.last_event_at,
				updated_at = now()`,
			orgID, u.PlanID, u.Status, u.SubscriptionID, u.PeriodStart, u.PeriodEnd, u.CancelAtPeriodEnd, u.EventCreated); err != nil {
			return fmt.Errorf("store: upsert subscription: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET plan_id = $2,
			stripe_customer_id = COALESCE(stripe_customer_id, $3) WHERE id = $1`, orgID, u.PlanID, u.CustomerID); err != nil {
			return fmt.Errorf("store: update org plan: %w", err)
		}
		applied = true
		return nil
	})
	return applied, err
}

// PlanRow is a row of the plans table.
type PlanRow = billing.Plan

// Plans returns the plans table, for checking it against billing.Plans.
func (s *Store) Plans(ctx context.Context) ([]PlanRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, display_name, runs_per_period, max_dataset_bytes, rate_limit_rps, rate_limit_burst
		FROM plans ORDER BY runs_per_period`)
	if err != nil {
		return nil, fmt.Errorf("store: plans: %w", err)
	}
	defer rows.Close()
	var out []PlanRow
	for rows.Next() {
		var p PlanRow
		if err := rows.Scan(&p.ID, &p.DisplayName, &p.RunsPerPeriod, &p.MaxDatasetBytes, &p.RateLimitRPS, &p.RateLimitBurst); err != nil {
			return nil, fmt.Errorf("store: scan plan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetOrgPlan changes an org's plan directly (seeding and admin use).
func (s *Store) SetOrgPlan(ctx context.Context, orgID, planID string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE organizations SET plan_id = $2 WHERE id = $1`, orgID, planID); err != nil {
		return fmt.Errorf("store: set org plan: %w", err)
	}
	return nil
}

// HasSubmission reports whether a strategy has ever been submitted against a
// dataset, so seeding can avoid enqueueing duplicates.
func (s *Store) HasSubmission(ctx context.Context, datasetID, strategyID string) (bool, error) {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM submissions WHERE dataset_id = $1 AND strategy_id = $2)`,
		datasetID, strategyID).Scan(&ok); err != nil {
		return false, fmt.Errorf("store: has submission: %w", err)
	}
	return ok, nil
}

// StrategyByName returns the org's strategy with name.
func (s *Store) StrategyByName(ctx context.Context, orgID, name string) (Strategy, error) {
	var st Strategy
	err := s.pool.QueryRow(ctx, `SELECT id, org_id, name, source_ref, is_public, created_at FROM strategies
		WHERE org_id = $1 AND name = $2`, orgID, name).Scan(&st.ID, &st.OrgID, &st.Name, &st.SourceRef, &st.IsPublic, &st.CreatedAt)
	if err != nil {
		return Strategy{}, notFoundIfNoRows(err, "strategy by name")
	}
	return st, nil
}

// DatasetBySHA returns an org's own dataset with a content hash (seeding use).
func (s *Store) DatasetBySHA(ctx context.Context, orgID, sha string) (Dataset, error) {
	d, err := scanDataset(s.pool.QueryRow(ctx, `SELECT `+datasetCols+` FROM datasets d WHERE d.org_id = $1 AND d.content_sha256 = $2`, orgID, sha))
	if err != nil {
		return Dataset{}, notFoundIfNoRows(err, "dataset by sha")
	}
	return d, nil
}
