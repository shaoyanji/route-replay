// Package diff compares two scorecards and reports what moved.
//
// A leaderboard answers "who is best right now". A diff answers the question a
// router team actually asks before shipping: "did my change make anything
// worse". The two are different reports, and conflating them hides regressions
// behind an average that went up.
package diff

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/shaoyanji/route-replay/internal/score"
)

// Status classifies how a strategy moved between two scorecards.
type Status string

const (
	// StatusImproved means the composite score went up.
	StatusImproved Status = "improved"
	// StatusRegressed means the composite score went down.
	StatusRegressed Status = "regressed"
	// StatusUnchanged means the score moved by less than the noise floor.
	StatusUnchanged Status = "unchanged"
	// StatusNew means the strategy only appears in the head scorecard.
	StatusNew Status = "new"
	// StatusRemoved means the strategy only appears in the base scorecard.
	StatusRemoved Status = "removed"
	// StatusDisqualified means the head scorecard hard-zeroed a strategy that
	// was not disqualified before.
	StatusDisqualified Status = "disqualified"
	// StatusReinstated means a previously disqualified strategy now scores.
	StatusReinstated Status = "reinstated"
)

// epsilon is the score movement that counts as a real change. Scores are
// rounded to two decimals, so anything smaller is display noise.
const epsilon = 0.005

// Change is one strategy's movement between base and head.
type Change struct {
	Strategy string `json:"strategy"`
	Status   Status `json:"status"`

	BaseScore float64 `json:"base_score"`
	HeadScore float64 `json:"head_score"`
	Delta     float64 `json:"delta"`

	BaseRank int `json:"base_rank,omitempty"`
	HeadRank int `json:"head_rank,omitempty"`

	// BaseViolations and HeadViolations are MinOut violations on each side.
	BaseViolations int `json:"base_violations"`
	HeadViolations int `json:"head_violations"`
}

// Report is the result of comparing two scorecards.
type Report struct {
	BaseDataset string `json:"base_dataset"`
	HeadDataset string `json:"head_dataset"`

	BaseIntents int `json:"base_intents"`
	HeadIntents int `json:"head_intents"`

	Changes []Change `json:"changes"`

	// Regressions is the subset of Changes that got worse, including new
	// disqualifications. It is what a CI gate looks at.
	Regressions []Change `json:"regressions"`
}

// HasRegressions reports whether anything got worse.
func (r Report) HasRegressions() bool { return len(r.Regressions) > 0 }

// Compare diffs two leaderboards, keyed by strategy name.
//
// A strategy present only in head is "new", only in base is "removed". A
// strategy that gained a MinOut violation is "disqualified" and always counts
// as a regression, however much its other numbers improved: a route that
// reverts on chain is worse than one that does not, full stop.
func Compare(base, head score.Leaderboard) Report {
	r := Report{
		BaseDataset: base.Dataset,
		HeadDataset: head.Dataset,
		BaseIntents: base.Intents,
		HeadIntents: head.Intents,
	}

	baseBy := index(base)
	headBy := index(head)

	names := make([]string, 0, len(baseBy)+len(headBy))
	seen := make(map[string]bool, len(baseBy)+len(headBy))
	for _, m := range base.Ranked {
		if !seen[m.Strategy] {
			seen[m.Strategy] = true
			names = append(names, m.Strategy)
		}
	}
	for _, m := range head.Ranked {
		if !seen[m.Strategy] {
			seen[m.Strategy] = true
			names = append(names, m.Strategy)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		b, inBase := baseBy[name]
		h, inHead := headBy[name]
		c := Change{
			Strategy:       name,
			BaseScore:      b.Score,
			HeadScore:      h.Score,
			BaseRank:       base.Rank(name),
			HeadRank:       head.Rank(name),
			BaseViolations: b.MinOutViolations,
			HeadViolations: h.MinOutViolations,
		}
		c.Delta = round2(h.Score - b.Score)

		switch {
		case !inBase:
			c.Status = StatusNew
		case !inHead:
			c.Status = StatusRemoved
		case b.MinOutViolations == 0 && h.MinOutViolations > 0:
			c.Status = StatusDisqualified
		case b.MinOutViolations > 0 && h.MinOutViolations == 0:
			c.Status = StatusReinstated
		case c.Delta > epsilon:
			c.Status = StatusImproved
		case c.Delta < -epsilon:
			c.Status = StatusRegressed
		default:
			c.Status = StatusUnchanged
		}

		r.Changes = append(r.Changes, c)
		if isRegression(c) {
			r.Regressions = append(r.Regressions, c)
		}
	}

	return r
}

// isRegression reports whether a change should fail a gate.
func isRegression(c Change) bool {
	switch c.Status {
	case StatusRegressed, StatusDisqualified, StatusRemoved:
		return true
	}
	return false
}

// index maps strategy name to its scorecard.
func index(lb score.Leaderboard) map[string]score.Metrics {
	out := make(map[string]score.Metrics, len(lb.Ranked))
	for _, m := range lb.Ranked {
		out[m.Strategy] = m
	}
	return out
}

// Markdown renders the diff as a report.
func (r Report) Markdown() string {
	var b strings.Builder

	b.WriteString("# Route replay diff\n\n")
	fmt.Fprintf(&b, "base: `%s` (%d intents)\n", r.BaseDataset, r.BaseIntents)
	fmt.Fprintf(&b, "head: `%s` (%d intents)\n\n", r.HeadDataset, r.HeadIntents)

	if r.HasRegressions() {
		fmt.Fprintf(&b, "**%d regression(s).**\n\n", len(r.Regressions))
	} else {
		b.WriteString("No regressions.\n\n")
	}

	b.WriteString("| Strategy | Status | Base | Head | Delta | Rank |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, c := range r.Changes {
		fmt.Fprintf(&b, "| %s | %s | %.2f | %.2f | %+.2f | %s |\n",
			c.Strategy, c.Status, c.BaseScore, c.HeadScore, c.Delta, rankCell(c))
	}
	b.WriteString("\n")

	if r.HasRegressions() {
		b.WriteString("## Regressions\n\n")
		for _, c := range r.Regressions {
			fmt.Fprintf(&b, "- **%s** — %s, %+.2f points\n", c.Strategy, c.Status, c.Delta)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// rankCell renders the rank movement, or a dash when a side is absent.
func rankCell(c Change) string {
	if c.BaseRank == 0 || c.HeadRank == 0 {
		return "—"
	}
	if c.BaseRank == c.HeadRank {
		return fmt.Sprintf("%d", c.HeadRank)
	}
	return fmt.Sprintf("%d → %d", c.BaseRank, c.HeadRank)
}

// round2 rounds to two decimals, matching how scores are displayed.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
