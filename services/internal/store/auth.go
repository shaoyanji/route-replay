package store

import (
	"context"
	"fmt"

	"github.com/shaoyanji/route-replay/services/internal/apikey"
)

// Principal is the authenticated caller: an API key, the org it belongs to and
// the user who owns it.
type Principal struct {
	KeyID     string
	OrgID     string
	OrgName   string
	OrgSlug   string
	PlanID    string
	UserID    string
	UserEmail string
}

// Authenticate resolves a parsed API key to a Principal. Unknown, revoked and
// mismatched keys all return ErrUnauthorized, and the hash comparison is
// constant-time, so the response does not reveal which case applied. A key
// whose user has left the org stops working because the membership join fails.
func (s *Store) Authenticate(ctx context.Context, k apikey.Key) (Principal, error) {
	var p Principal
	var hash []byte
	var revoked bool
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, k.key_hash, k.revoked_at IS NOT NULL,
		       o.id, o.name, o.slug, o.plan_id, u.id, u.email
		FROM api_keys k
		JOIN organizations o ON o.id = k.org_id
		JOIN users u ON u.id = k.user_id
		JOIN memberships m ON m.org_id = k.org_id AND m.user_id = k.user_id
		WHERE k.prefix = $1`, k.Prefix).
		Scan(&p.KeyID, &hash, &revoked, &p.OrgID, &p.OrgName, &p.OrgSlug, &p.PlanID, &p.UserID, &p.UserEmail)
	if err != nil {
		if err := notFoundIfNoRows(err, "authenticate"); err == ErrNotFound {
			return Principal{}, ErrUnauthorized
		} else {
			return Principal{}, err
		}
	}
	if !k.Matches(hash) || revoked {
		return Principal{}, ErrUnauthorized
	}
	// Best effort, and throttled to one write per key per minute.
	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, p.KeyID)
	return p, nil
}

// CreateAPIKey stores a key for a user in an org. Only the prefix, the last
// four characters and the hash are written.
func (s *Store) CreateAPIKey(ctx context.Context, orgID, userID, name string, k apikey.Key) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO api_keys (org_id, user_id, name, prefix, key_hash, last4)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (prefix) DO UPDATE SET name = api_keys.name
		RETURNING id`, orgID, userID, name, k.Prefix, k.Hash(), k.Last4()).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: create api key: %w", err)
	}
	return id, nil
}

// RevokeAPIKey marks a key revoked. It is scoped to the org.
func (s *Store) RevokeAPIKey(ctx context.Context, orgID, keyID string) error {
	if !ValidID(keyID) {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND org_id = $2 AND revoked_at IS NULL`, keyID, orgID)
	if err != nil {
		return fmt.Errorf("store: revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// EnsureOrg returns the id of the org with slug, creating it if needed.
func (s *Store) EnsureOrg(ctx context.Context, slug, name, planID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO organizations (slug, name, plan_id) VALUES ($1, $2, $3)
		ON CONFLICT (slug) DO UPDATE SET slug = EXCLUDED.slug
		RETURNING id`, slug, name, planID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: ensure org %s: %w", slug, err)
	}
	return id, nil
}

// EnsureUser returns the id of the user with email, creating it if needed.
func (s *Store) EnsureUser(ctx context.Context, email string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(email) = lower($1)`, email).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err := notFoundIfNoRows(err, "find user"); err != ErrNotFound {
		return "", err
	}
	err = s.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id)
	if isUniqueViolation(err) {
		return s.EnsureUser(ctx, email)
	}
	if err != nil {
		return "", fmt.Errorf("store: create user: %w", err)
	}
	return id, nil
}

// EnsureMembership adds user to org with role if not already a member.
func (s *Store) EnsureMembership(ctx context.Context, orgID, userID, role string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO memberships (org_id, user_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (org_id, user_id) DO NOTHING`, orgID, userID, role)
	if err != nil {
		return fmt.Errorf("store: ensure membership: %w", err)
	}
	return nil
}
