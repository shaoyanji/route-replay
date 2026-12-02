package diff

import (
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/internal/score"
)

// lb builds a leaderboard from name→score pairs, ranked as given.
func lb(dataset string, intents int, entries ...score.Metrics) score.Leaderboard {
	return score.Leaderboard{Dataset: dataset, Intents: intents, Ranked: entries}
}

func m(name string, s float64) score.Metrics {
	return score.Metrics{Strategy: name, Score: s, Intents: 8, Filled: 8}
}

func TestCompareImprovement(t *testing.T) {
	base := lb("d", 8, m("a", 60), m("b", 50))
	head := lb("d", 8, m("a", 70), m("b", 50))

	r := Compare(base, head)
	if len(r.Changes) != 2 {
		t.Fatalf("want 2 changes, got %d", len(r.Changes))
	}
	if r.Changes[0].Status != StatusImproved {
		t.Errorf("a: want improved, got %s", r.Changes[0].Status)
	}
	if r.Changes[0].Delta != 10 {
		t.Errorf("a: want delta 10, got %v", r.Changes[0].Delta)
	}
	if r.Changes[1].Status != StatusUnchanged {
		t.Errorf("b: want unchanged, got %s", r.Changes[1].Status)
	}
	if r.HasRegressions() {
		t.Error("want no regressions")
	}
}

func TestCompareRegression(t *testing.T) {
	base := lb("d", 8, m("a", 70))
	head := lb("d", 8, m("a", 55))

	r := Compare(base, head)
	if !r.HasRegressions() {
		t.Fatal("want a regression")
	}
	if r.Regressions[0].Status != StatusRegressed {
		t.Errorf("want regressed, got %s", r.Regressions[0].Status)
	}
	if r.Regressions[0].Delta != -15 {
		t.Errorf("want delta -15, got %v", r.Regressions[0].Delta)
	}
}

func TestCompareNewDisqualificationIsRegression(t *testing.T) {
	base := lb("d", 8, m("a", 90))
	bad := m("a", 0)
	bad.MinOutViolations = 3
	head := lb("d", 8, bad)

	r := Compare(base, head)
	if len(r.Regressions) != 1 {
		t.Fatalf("want 1 regression, got %d", len(r.Regressions))
	}
	if r.Regressions[0].Status != StatusDisqualified {
		t.Errorf("want disqualified, got %s", r.Regressions[0].Status)
	}
	if r.Regressions[0].HeadViolations != 3 {
		t.Errorf("want 3 head violations, got %d", r.Regressions[0].HeadViolations)
	}
}

func TestCompareReinstated(t *testing.T) {
	bad := m("a", 0)
	bad.MinOutViolations = 2
	base := lb("d", 8, bad)
	head := lb("d", 8, m("a", 64))

	r := Compare(base, head)
	if r.Changes[0].Status != StatusReinstated {
		t.Errorf("want reinstated, got %s", r.Changes[0].Status)
	}
	if r.HasRegressions() {
		t.Error("reinstatement is not a regression")
	}
}

func TestCompareAddedAndRemoved(t *testing.T) {
	base := lb("d", 8, m("old", 40))
	head := lb("d", 8, m("fresh", 40))

	r := Compare(base, head)
	byName := map[string]Change{}
	for _, c := range r.Changes {
		byName[c.Strategy] = c
	}
	if byName["fresh"].Status != StatusNew {
		t.Errorf("fresh: want new, got %s", byName["fresh"].Status)
	}
	if byName["old"].Status != StatusRemoved {
		t.Errorf("old: want removed, got %s", byName["old"].Status)
	}
	if len(r.Regressions) != 1 || r.Regressions[0].Strategy != "old" {
		t.Errorf("a removed strategy is a regression, got %+v", r.Regressions)
	}
}

func TestCompareWithinEpsilonIsUnchanged(t *testing.T) {
	base := lb("d", 8, m("a", 60.00))
	head := lb("d", 8, m("a", 60.004))

	r := Compare(base, head)
	if r.Changes[0].Status != StatusUnchanged {
		t.Errorf("want unchanged, got %s (delta %v)", r.Changes[0].Status, r.Changes[0].Delta)
	}
}

func TestCompareDeterministicOrder(t *testing.T) {
	base := lb("d", 8, m("z", 10), m("a", 20), m("m", 30))
	head := lb("d", 8, m("z", 10), m("a", 20), m("m", 30))

	r := Compare(base, head)
	var got []string
	for _, c := range r.Changes {
		got = append(got, c.Strategy)
	}
	want := []string{"a", "m", "z"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order: want %v, got %v", want, got)
		}
	}
}

func TestCompareRankMovement(t *testing.T) {
	base := lb("d", 8, m("a", 70), m("b", 60))
	head := lb("d", 8, m("b", 80), m("a", 70))

	r := Compare(base, head)
	byName := map[string]Change{}
	for _, c := range r.Changes {
		byName[c.Strategy] = c
	}
	if byName["a"].BaseRank != 1 || byName["a"].HeadRank != 2 {
		t.Errorf("a ranks: want 1→2, got %d→%d", byName["a"].BaseRank, byName["a"].HeadRank)
	}
	if byName["b"].BaseRank != 2 || byName["b"].HeadRank != 1 {
		t.Errorf("b ranks: want 2→1, got %d→%d", byName["b"].BaseRank, byName["b"].HeadRank)
	}
}

func TestMarkdownReportsRegressions(t *testing.T) {
	base := lb("base-ds", 8, m("a", 70))
	head := lb("head-ds", 8, m("a", 55))

	md := Compare(base, head).Markdown()
	for _, want := range []string{
		"# Route replay diff",
		"base: `base-ds`",
		"head: `head-ds`",
		"**1 regression(s).**",
		"## Regressions",
		"**a** — regressed, -15.00 points",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n%s", want, md)
		}
	}
}

func TestMarkdownCleanDiff(t *testing.T) {
	base := lb("d", 8, m("a", 60))
	head := lb("d", 8, m("a", 61))

	md := Compare(base, head).Markdown()
	if !strings.Contains(md, "No regressions.") {
		t.Errorf("want clean diff message\n%s", md)
	}
	if strings.Contains(md, "## Regressions") {
		t.Error("clean diff should not have a regressions section")
	}
}
