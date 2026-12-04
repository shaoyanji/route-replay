// Package store is the Postgres data-access layer shared by the API and the
// worker.
//
// Every SQL statement the platform runs lives here. Handlers and the worker
// speak in domain types (Dataset, Run, Scorecard) and never see a query, which
// keeps tenancy rules in one reviewable place: any method that reads tenant
// data takes the caller's org id and applies the visibility rule in SQL, so a
// handler cannot forget to scope a query.
//
// Visibility, in one paragraph: an org sees its own datasets and strategies
// plus everything marked public; runs and usage are private to the org that
// created them; leaderboards show the latest scorecard of every strategy the
// viewer can see on a dataset the viewer can see.
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sentinel errors. Callers match them with errors.Is.
var (
	// ErrNotFound means the row does not exist or is not visible to the caller.
	// The two are deliberately indistinguishable.
	ErrNotFound = errors.New("store: not found")
	// ErrUnauthorized means an API key is unknown, revoked or does not match.
	ErrUnauthorized = errors.New("store: unauthorized")
	// ErrStrategyConflict means the org already has a strategy with this name
	// pointing at different source.
	ErrStrategyConflict = errors.New("store: strategy name already registered with a different source")
	// ErrLeaseLost means a worker tried to finish a run it no longer holds.
	ErrLeaseLost = errors.New("store: run lease lost")
)

// DuplicateDatasetError is returned when a dataset with the same content hash
// is already visible to the caller (its own org's, or a public one).
// ExistingID is that dataset. Other orgs' private datasets never conflict.
type DuplicateDatasetError struct {
	SHA256     string
	ExistingID string
}

// Error implements error.
func (e *DuplicateDatasetError) Error() string {
	return "store: a dataset with content sha256 " + e.SHA256 + " already exists"
}

// Store wraps a pgx pool.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store over pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Ping checks the database is reachable; it backs the readiness probe.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.pool.Ping(ctx); err != nil {
		return fmt.Errorf("store: ping: %w", err)
	}
	return nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ValidID reports whether s is a UUID. Methods return ErrNotFound for
// malformed ids rather than letting Postgres raise a cast error.
func ValidID(s string) bool { return uuidRe.MatchString(s) }

func notFoundIfNoRows(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("store: %s: %w", what, err)
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}

func ptrTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
