// Package report renders a leaderboard as markdown or JSON, and reads a
// leaderboard back from JSON so two runs can be compared.
package report

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shaoyanji/route-replay/internal/score"
)

// Markdown renders a leaderboard as a readable report.
func Markdown(lb score.Leaderboard) string {
	var b strings.Builder

	b.WriteString("# Route replay: " + lb.Dataset + "\n\n")
	fmt.Fprintf(&b, "**%d intents**, %d strategies scored.\n\n", lb.Intents, len(lb.Ranked))

	b.WriteString("## Leaderboard\n\n")
	b.WriteString("| # | Strategy | Score | Fill | Surplus | p50 latency | Fee | Gas |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for i, m := range lb.Ranked {
		fmt.Fprintf(&b, "| %d | %s | %.2f | %.1f%% | %+.1f bps | %d ms | %.1f bps | %.0f |\n",
			i+1, m.Strategy, m.Score, m.FillRate*100, m.SurplusBps, m.LatencyMsP50, m.MeanFeeBps, m.MeanGasUnits)
	}
	b.WriteString("\n")

	// Correctness first: a strategy that violated MinOut is disqualified, and
	// that has to be impossible to miss in the report.
	var violators []score.Metrics
	for _, m := range lb.Ranked {
		if m.MinOutViolations > 0 {
			violators = append(violators, m)
		}
	}
	if len(violators) > 0 {
		b.WriteString("## Disqualified\n\n")
		b.WriteString("These strategies quoted less than the intent's minimum output, which would revert on chain.\n\n")
		for _, m := range violators {
			fmt.Fprintf(&b, "- **%s** — %d violation(s), mean shortfall %.1f bps\n",
				m.Strategy, m.MinOutViolations, m.ShortfallBps)
		}
		b.WriteString("\n")
	}

	var errored []score.Metrics
	for _, m := range lb.Ranked {
		if m.Errored > 0 {
			errored = append(errored, m)
		}
	}
	if len(errored) > 0 {
		b.WriteString("## Errors\n\n")
		for _, m := range errored {
			fmt.Fprintf(&b, "- **%s** — %d intent(s) returned an error\n", m.Strategy, m.Errored)
		}
		b.WriteString("\n")
	}

	b.WriteString("## How the score is computed\n\n")
	b.WriteString("```\n")
	b.WriteString("40 × fill rate\n")
	b.WriteString("30 × surplus over MinOut, saturating at 100 bps\n")
	b.WriteString("15 × p50 latency, saturating at 2000 ms (lower is better)\n")
	b.WriteString("10 × mean fee, saturating at 100 bps (lower is better)\n")
	b.WriteString(" 5 × mean gas, saturating at 500k units (lower is better)\n")
	b.WriteString(" 0 if any quote falls below the intent's MinOut\n")
	b.WriteString("```\n\n")
	b.WriteString("Every metric is defined against the intent, not against the other strategies, ")
	b.WriteString("so a score means the same thing no matter who else submitted.\n")

	return b.String()
}

// JSON renders a leaderboard as indented JSON.
func JSON(lb score.Leaderboard) ([]byte, error) {
	return json.MarshalIndent(lb, "", "  ")
}

// Parse reads a leaderboard back from JSON, as written by JSON.
//
// This is what makes `routereplay diff` possible: a scorecard is a file you can
// keep, commit, and compare against next week's run.
func Parse(b []byte) (score.Leaderboard, error) {
	var lb score.Leaderboard
	if err := json.Unmarshal(b, &lb); err != nil {
		return score.Leaderboard{}, fmt.Errorf("report: parse leaderboard: %w", err)
	}
	return lb, nil
}
