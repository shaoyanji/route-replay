// Package datasets turns an uploaded dataset into the canonical, hashed form
// the platform stores and the worker replays.
//
// The boundary exists because dataset identity is a determinism question, not
// a storage one. Two uploads of the same intents must hash the same however the
// JSON was formatted or ordered, and the bytes the worker replays must be
// exactly the bytes that were hashed. Parse is the single place that defines
// both, and it validates with the harness's own loader (replay.Load) so the
// platform can never accept a dataset the CLI would reject.
package datasets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/shaoyanji/route-replay/internal/replay"
)

// ValidationError is a problem with the dataset itself, as opposed to a
// failure to process it. The API maps it to 400.
type ValidationError struct{ Reason string }

// Error implements error.
func (e *ValidationError) Error() string { return "invalid dataset: " + e.Reason }

// Parsed is a validated dataset in canonical form.
type Parsed struct {
	// Dataset is the validated dataset, with intents in replay order.
	Dataset *replay.Dataset
	// Canonical is the byte form that is hashed, stored and replayed.
	Canonical []byte
	// SHA256 is the lowercase hex SHA-256 of Canonical.
	SHA256 string
	// WindowFrom and WindowTo are the dataset's from/to, when set.
	WindowFrom *time.Time
	WindowTo   *time.Time
}

// StorageURI is where a dataset's canonical bytes live, keyed by hash.
func StorageURI(sha string) string { return "db://blobs/" + sha }

// Parse validates raw dataset JSON and returns its canonical form.
//
// Canonical form is encoding/json's rendering of replay.Dataset with intents
// sorted into replay order (timestamp, then id). Unknown fields are dropped and
// whitespace is normalised, so formatting never changes a dataset's identity;
// because Parse(Canonical) == Canonical, the worker can re-run Parse on the
// stored bytes and check the hash as an integrity test.
func Parse(raw []byte) (*Parsed, error) {
	d, err := load(raw)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(d.Name) == "" {
		return nil, &ValidationError{Reason: "name is required"}
	}
	if d.From != 0 && d.To != 0 && d.To < d.From {
		return nil, &ValidationError{Reason: "to is before from"}
	}
	d.Intents = d.Sorted()
	canon, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("datasets: canonicalise: %w", err)
	}
	sum := sha256.Sum256(canon)
	p := &Parsed{Dataset: d, Canonical: canon, SHA256: hex.EncodeToString(sum[:])}
	if d.From != 0 {
		t := time.Unix(d.From, 0).UTC()
		p.WindowFrom = &t
	}
	if d.To != 0 {
		t := time.Unix(d.To, 0).UTC()
		p.WindowTo = &t
	}
	return p, nil
}

// load runs the bytes through replay.Load, the same loader the CLI uses. It
// takes a path, so the upload goes through a private temp file.
func load(raw []byte) (*replay.Dataset, error) {
	f, err := os.CreateTemp("", "rr-dataset-*.json")
	if err != nil {
		return nil, fmt.Errorf("datasets: temp file: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return nil, fmt.Errorf("datasets: write temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("datasets: close temp file: %w", err)
	}
	d, err := replay.Load(name)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return nil, fmt.Errorf("datasets: read temp file: %w", err)
		}
		// replay.Load prefixes errors with the file path; strip the temp name
		// so the message the user sees is about their data, not our disk.
		msg := strings.ReplaceAll(err.Error(), name+": ", "")
		msg = strings.ReplaceAll(msg, name, "dataset")
		msg = strings.TrimPrefix(msg, "replay: ")
		return nil, &ValidationError{Reason: msg}
	}
	return d, nil
}
