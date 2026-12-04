// Package billing owns plan definitions, quota rules, billing periods and the
// Stripe integration (webhook verification, subscription mapping and usage
// reporting).
//
// Everything here is pure policy or a thin HTTP client. The API asks billing
// "may this org do this?" and the store records what happened; keeping the
// rules out of both means a plan change is a diff to one file with its own
// tests, and Stripe can be swapped or disabled without touching either.
package billing

import (
	"errors"
	"fmt"
	"time"
)

// Plan is a billing tier and the limits that come with it.
type Plan struct {
	// ID is the stable identifier stored in organizations.plan_id.
	ID string `json:"id"`
	// DisplayName is the human-readable name.
	DisplayName string `json:"name"`
	// RunsPerPeriod is how many runs an org may create per billing period.
	RunsPerPeriod int `json:"runs_limit"`
	// MaxDatasetBytes is the largest dataset upload accepted.
	MaxDatasetBytes int64 `json:"max_dataset_bytes"`
	// RateLimitRPS is the sustained request rate allowed per API key.
	RateLimitRPS int `json:"rate_limit_rps"`
	// RateLimitBurst is the token bucket size per API key.
	RateLimitBurst int `json:"rate_limit_burst"`
}

// Plan identifiers.
const (
	PlanFree       = "free"
	PlanTeam       = "team"
	PlanEnterprise = "enterprise"
)

// plans mirrors the rows inserted by db/migrations/0001_init.up.sql. The
// integration suite fails if the two drift.
var plans = []Plan{
	{ID: PlanFree, DisplayName: "Free", RunsPerPeriod: 50, MaxDatasetBytes: 1 << 20, RateLimitRPS: 5, RateLimitBurst: 10},
	{ID: PlanTeam, DisplayName: "Team", RunsPerPeriod: 2000, MaxDatasetBytes: 25 << 20, RateLimitRPS: 20, RateLimitBurst: 40},
	{ID: PlanEnterprise, DisplayName: "Enterprise", RunsPerPeriod: 100_000, MaxDatasetBytes: 256 << 20, RateLimitRPS: 100, RateLimitBurst: 200},
}

// Plans returns every plan, cheapest first.
func Plans() []Plan {
	out := make([]Plan, len(plans))
	copy(out, plans)
	return out
}

// Lookup returns the plan with the given id.
func Lookup(id string) (Plan, bool) {
	for _, p := range plans {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

// MustLookup returns the plan with the given id, falling back to the free
// plan for an unknown id. An org whose plan row is somehow unrecognised gets
// the most restrictive limits, never the most generous.
func MustLookup(id string) Plan {
	if p, ok := Lookup(id); ok {
		return p
	}
	p, _ := Lookup(PlanFree)
	return p
}

// ErrQuotaExceeded is the sentinel wrapped by QuotaError.
var ErrQuotaExceeded = errors.New("billing: quota exceeded")

// QuotaError reports which limit was hit. It unwraps to ErrQuotaExceeded.
type QuotaError struct {
	Plan  string
	What  string
	Limit int64
	Used  int64
}

// Error implements error.
func (e *QuotaError) Error() string {
	return fmt.Sprintf("%s plan allows %d %s; %d used", e.Plan, e.Limit, e.What, e.Used)
}

// Unwrap lets errors.Is match ErrQuotaExceeded.
func (e *QuotaError) Unwrap() error { return ErrQuotaExceeded }

// CheckRunQuota reports whether an org that has already created used runs this
// period may create one more.
func CheckRunQuota(p Plan, used int) error {
	if used < 0 {
		used = 0
	}
	if used >= p.RunsPerPeriod {
		return &QuotaError{Plan: p.ID, What: "runs per period", Limit: int64(p.RunsPerPeriod), Used: int64(used)}
	}
	return nil
}

// CheckDatasetSize reports whether a dataset of n bytes fits the plan.
func CheckDatasetSize(p Plan, n int64) error {
	if n > p.MaxDatasetBytes {
		return &QuotaError{Plan: p.ID, What: "bytes per dataset", Limit: p.MaxDatasetBytes, Used: n}
	}
	return nil
}

// Period is a half-open billing window [Start, End).
type Period struct {
	Start time.Time
	End   time.Time
}

// Contains reports whether t falls in the period.
func (p Period) Contains(t time.Time) bool { return !t.Before(p.Start) && t.Before(p.End) }

// CalendarMonth returns the UTC calendar month containing now. It is the
// period for orgs with no paid subscription.
func CalendarMonth(now time.Time) Period {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return Period{Start: start, End: start.AddDate(0, 1, 0)}
}

// CurrentPeriod picks the billing window for an org: the subscription's own
// period when it has a live one that contains now, otherwise the calendar
// month.
func CurrentPeriod(now time.Time, subStart, subEnd *time.Time) Period {
	if subStart != nil && subEnd != nil && subEnd.After(*subStart) {
		p := Period{Start: subStart.UTC(), End: subEnd.UTC()}
		if p.Contains(now) {
			return p
		}
	}
	return CalendarMonth(now)
}
