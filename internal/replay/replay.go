// Package replay loads historical intents and drives a strategy over them
// deterministically.
//
// Determinism is the contract. The same intents in the same order must produce
// the same score, every time, on every machine. That rules out map iteration in
// the hot path, wall-clock reads, and any concurrency that could reorder
// results. A leaderboard you cannot reproduce is not a leaderboard.
package replay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/shaoyanji/route-replay/internal/router"
)

// Dataset is a set of historical intents plus metadata describing where it
// came from, so a score can be traced back to its inputs.
type Dataset struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Chain       string          `json:"chain,omitempty"`
	From        int64           `json:"from,omitempty"` // unix seconds
	To          int64           `json:"to,omitempty"`
	Intents     []router.Intent `json:"intents"`
}

// Load reads a dataset from a JSON file.
func Load(path string) (*Dataset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d Dataset
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("replay: parse %s: %w", path, err)
	}
	if err := d.Validate(); err != nil {
		return nil, fmt.Errorf("replay: %s: %w", path, err)
	}
	return &d, nil
}

// Validate checks the dataset is usable: non-empty, unique ids, valid intents.
func (d *Dataset) Validate() error {
	if len(d.Intents) == 0 {
		return errors.New("dataset has no intents")
	}
	seen := make(map[string]bool, len(d.Intents))
	for i, in := range d.Intents {
		if err := in.Validate(); err != nil {
			return fmt.Errorf("intent %d: %w", i, err)
		}
		if seen[in.ID] {
			return fmt.Errorf("duplicate intent id %q", in.ID)
		}
		seen[in.ID] = true
	}
	return nil
}

// Sorted returns the intents ordered by timestamp then id, so replay order does
// not depend on how the file happened to be written.
func (d *Dataset) Sorted() []router.Intent {
	out := make([]router.Intent, len(d.Intents))
	copy(out, d.Intents)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Timestamp != out[j].Timestamp {
			return out[i].Timestamp < out[j].Timestamp
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Result is one intent's outcome in a replay.
type Result struct {
	Intent router.Intent `json:"intent"`
	Quote  router.Quote  `json:"quote"`
	// Error is set when the strategy returned an error rather than a quote.
	Error string `json:"error,omitempty"`
}

// Run drives a strategy over a dataset and returns one result per intent.
func Run(d *Dataset, s router.Strategy) []Result {
	intents := d.Sorted()
	results := make([]Result, 0, len(intents))
	for _, in := range intents {
		q, err := s.Quote(in)
		r := Result{Intent: in, Quote: q}
		if err != nil {
			r.Error = err.Error()
			r.Quote = router.Quote{IntentID: in.ID, Filled: false, Reason: err.Error()}
		}
		results = append(results, r)
	}
	return results
}
