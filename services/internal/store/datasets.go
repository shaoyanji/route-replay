package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shaoyanji/route-replay/services/internal/datasets"
)

// Dataset is a stored dataset's metadata.
type Dataset struct {
	ID          string
	OrgID       string
	Name        string
	Description string
	Chain       string
	IntentCount int
	WindowFrom  *time.Time
	WindowTo    *time.Time
	SHA256      string
	SizeBytes   int64
	StorageURI  string
	IsPublic    bool
	CreatedAt   time.Time
}

const datasetCols = `d.id, d.org_id, d.name, d.description, d.chain, d.intent_count, d.window_from, d.window_to,
	d.content_sha256, d.size_bytes, d.storage_uri, d.is_public, d.created_at`

func scanDataset(row pgx.Row) (Dataset, error) {
	var d Dataset
	err := row.Scan(&d.ID, &d.OrgID, &d.Name, &d.Description, &d.Chain, &d.IntentCount, &d.WindowFrom, &d.WindowTo,
		&d.SHA256, &d.SizeBytes, &d.StorageURI, &d.IsPublic, &d.CreatedAt)
	d.WindowFrom, d.WindowTo = ptrTime(d.WindowFrom), ptrTime(d.WindowTo)
	d.CreatedAt = d.CreatedAt.UTC()
	return d, err
}

// MaxListedDatasets caps ListDatasets.
const MaxListedDatasets = 500

// ListDatasets returns the datasets visible to org, newest first.
func (s *Store) ListDatasets(ctx context.Context, orgID string) ([]Dataset, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+datasetCols+` FROM datasets d
		WHERE d.org_id = $1 OR d.is_public
		ORDER BY d.created_at DESC, d.id
		LIMIT $2`, orgID, MaxListedDatasets)
	if err != nil {
		return nil, fmt.Errorf("store: list datasets: %w", err)
	}
	defer rows.Close()
	out := []Dataset{}
	for rows.Next() {
		d, err := scanDataset(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan dataset: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list datasets: %w", err)
	}
	return out, nil
}

// GetDataset returns one dataset if org may see it.
func (s *Store) GetDataset(ctx context.Context, orgID, id string) (Dataset, error) {
	if !ValidID(id) {
		return Dataset{}, ErrNotFound
	}
	d, err := scanDataset(s.pool.QueryRow(ctx, `SELECT `+datasetCols+` FROM datasets d
		WHERE d.id = $1 AND (d.org_id = $2 OR d.is_public)`, id, orgID))
	if err != nil {
		return Dataset{}, notFoundIfNoRows(err, "get dataset")
	}
	return d, nil
}

// NewDataset is the input to CreateDataset.
type NewDataset struct {
	OrgID    string
	UserID   string
	IsPublic bool
	Parsed   *datasets.Parsed
}

// CreateDataset stores a parsed dataset and its canonical bytes. A dataset
// whose content hash already exists is rejected with *DuplicateDatasetError.
func (s *Store) CreateDataset(ctx context.Context, in NewDataset) (Dataset, error) {
	p := in.Parsed
	var out Dataset
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO blobs (sha256, content, size_bytes) VALUES ($1, $2, $3)
			ON CONFLICT (sha256) DO NOTHING`, p.SHA256, p.Canonical, len(p.Canonical)); err != nil {
			return fmt.Errorf("store: write dataset blob: %w", err)
		}
		// Only datasets the caller can already see count as duplicates, so
		// the answer never depends on another org's private uploads.
		visible := func() (*DuplicateDatasetError, error) {
			var id string
			err := tx.QueryRow(ctx, `SELECT id FROM datasets WHERE content_sha256 = $1 AND (org_id = $2 OR is_public)
				ORDER BY (org_id = $2) DESC, created_at, id LIMIT 1`, p.SHA256, in.OrgID).Scan(&id)
			if err != nil {
				return nil, err
			}
			return &DuplicateDatasetError{SHA256: p.SHA256, ExistingID: id}, nil
		}
		if dup, err := visible(); err == nil {
			return dup
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("store: check duplicate dataset: %w", err)
		}
		var userID *string
		if in.UserID != "" {
			userID = &in.UserID
		}
		d, err := scanDataset(tx.QueryRow(ctx, `
			INSERT INTO datasets AS d (org_id, name, description, content_sha256, intent_count, chain,
				window_from, window_to, size_bytes, storage_uri, is_public, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT DO NOTHING
			RETURNING `+datasetCols,
			in.OrgID, p.Dataset.Name, p.Dataset.Description, p.SHA256, len(p.Dataset.Intents), p.Dataset.Chain,
			p.WindowFrom, p.WindowTo, len(p.Canonical), datasets.StorageURI(p.SHA256), in.IsPublic, userID))
		if errors.Is(err, pgx.ErrNoRows) {
			// A concurrent upload of the same content won the race.
			dup, err := visible()
			if err != nil {
				return fmt.Errorf("store: dataset insert conflicted: %w", err)
			}
			return dup
		}
		if err != nil {
			return fmt.Errorf("store: insert dataset: %w", err)
		}
		out = d
		return nil
	})
	return out, err
}

// DatasetContent returns a dataset's canonical bytes by id, without a
// visibility check. It is for the worker, which acts on runs the API has
// already authorised.
func (s *Store) DatasetContent(ctx context.Context, id string) (Dataset, []byte, error) {
	if !ValidID(id) {
		return Dataset{}, nil, ErrNotFound
	}
	var content []byte
	var d Dataset
	err := s.pool.QueryRow(ctx, `SELECT `+datasetCols+`, b.content FROM datasets d
		JOIN blobs b ON b.sha256 = d.content_sha256 WHERE d.id = $1`, id).
		Scan(&d.ID, &d.OrgID, &d.Name, &d.Description, &d.Chain, &d.IntentCount, &d.WindowFrom, &d.WindowTo,
			&d.SHA256, &d.SizeBytes, &d.StorageURI, &d.IsPublic, &d.CreatedAt, &content)
	if err != nil {
		return Dataset{}, nil, notFoundIfNoRows(err, "load dataset content")
	}
	return d, content, nil
}

// Blob returns content-addressed bytes by hash.
func (s *Store) Blob(ctx context.Context, sha string) ([]byte, error) {
	var b []byte
	if err := s.pool.QueryRow(ctx, `SELECT content FROM blobs WHERE sha256 = $1`, sha).Scan(&b); err != nil {
		return nil, notFoundIfNoRows(err, "load blob")
	}
	return b, nil
}
