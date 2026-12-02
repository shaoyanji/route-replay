package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/internal/score"
)

func sample() score.Leaderboard {
	return score.Leaderboard{
		Dataset: "test",
		Intents: 2,
		Ranked: []score.Metrics{
			{Strategy: "good", Score: 82.5, FillRate: 1.0, SurplusBps: 60, LatencyMsP50: 400, MeanFeeBps: 25, MeanGasUnits: 300_000},
			{Strategy: "bad", Score: 0, FillRate: 1.0, MinOutViolations: 2, ShortfallBps: 50},
		},
	}
}

func TestMarkdownHasLeaderboardTable(t *testing.T) {
	md := Markdown(sample())
	if !strings.Contains(md, "## Leaderboard") {
		t.Error("missing leaderboard section")
	}
	if !strings.Contains(md, "| # | Strategy |") {
		t.Error("missing table header")
	}
	if !strings.Contains(md, "good") || !strings.Contains(md, "bad") {
		t.Error("missing strategy rows")
	}
}

func TestMarkdownFlagsDisqualified(t *testing.T) {
	md := Markdown(sample())
	if !strings.Contains(md, "## Disqualified") {
		t.Error("a MinOut violation must produce a Disqualified section")
	}
	if !strings.Contains(md, "2 violation(s)") {
		t.Error("violation count missing")
	}
}

func TestMarkdownOmitsDisqualifiedWhenClean(t *testing.T) {
	lb := score.Leaderboard{
		Dataset: "t",
		Ranked:  []score.Metrics{{Strategy: "clean", Score: 90, FillRate: 1}},
	}
	if strings.Contains(Markdown(lb), "## Disqualified") {
		t.Error("no violations, so no Disqualified section")
	}
}

func TestMarkdownFlagsErrors(t *testing.T) {
	lb := score.Leaderboard{
		Dataset: "t",
		Ranked:  []score.Metrics{{Strategy: "flaky", Score: 40, Errored: 3}},
	}
	md := Markdown(lb)
	if !strings.Contains(md, "## Errors") {
		t.Error("missing Errors section")
	}
}

func TestMarkdownDocumentsTheFormula(t *testing.T) {
	md := Markdown(sample())
	if !strings.Contains(md, "How the score is computed") {
		t.Error("the report must state how the score is computed")
	}
	if !strings.Contains(md, "40 × fill rate") {
		t.Error("formula detail missing")
	}
}

func TestJSONRoundTrips(t *testing.T) {
	b, err := JSON(sample())
	if err != nil {
		t.Fatal(err)
	}
	var parsed score.Leaderboard
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Dataset != "test" || len(parsed.Ranked) != 2 {
		t.Errorf("round trip lost data: %+v", parsed)
	}
}
