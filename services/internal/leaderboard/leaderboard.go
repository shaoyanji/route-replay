// Package leaderboard ranks stored scorecards and carries the formula string
// the API publishes next to every ranking.
//
// Ranking is kept out of SQL and out of the HTTP handler on purpose. The order
// must match the harness's own score.BuildLeaderboard exactly (score
// descending, then strategy name ascending) so that a leaderboard served by
// the platform and one printed by `routereplay run` never disagree. Putting the
// rule in a pure function makes that testable without a database.
package leaderboard

import (
	"sort"
	"time"

	"github.com/shaoyanji/route-replay/internal/score"
)

// Formula is the scoring formula exactly as `routereplay run` prints it in
// every report. A test pins it to internal/report's output so the two cannot
// drift.
const Formula = "40 × fill rate\n" +
	"30 × surplus over MinOut, saturating at 100 bps\n" +
	"15 × p50 latency, saturating at 2000 ms (lower is better)\n" +
	"10 × mean fee, saturating at 100 bps (lower is better)\n" +
	" 5 × mean gas, saturating at 500k units (lower is better)\n" +
	" 0 if any quote falls below the intent's MinOut"

// Entry is one strategy's latest scorecard on a dataset.
type Entry struct {
	RunID      string
	StrategyID string
	Metrics    score.Metrics
	ScoredAt   time.Time
}

// Ranked is an Entry with its 1-based position.
type Ranked struct {
	Rank int
	Entry
}

// Rank orders entries the way score.BuildLeaderboard does and numbers them.
// Positions are dense and unique, so tied scores get consecutive ranks in name
// order, exactly as in the printed report. The input is not modified.
func Rank(entries []Entry) []Ranked {
	sorted := make([]Entry, len(entries))
	copy(sorted, entries)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].Metrics, sorted[j].Metrics
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Strategy != b.Strategy {
			return a.Strategy < b.Strategy
		}
		return sorted[i].StrategyID < sorted[j].StrategyID
	})
	out := make([]Ranked, len(sorted))
	for i, e := range sorted {
		out[i] = Ranked{Rank: i + 1, Entry: e}
	}
	return out
}
