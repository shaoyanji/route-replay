package report

import (
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/internal/diff"
	"github.com/shaoyanji/route-replay/internal/score"
)

func TestParseRoundTrips(t *testing.T) {
	b, err := JSON(sample())
	if err != nil {
		t.Fatal(err)
	}
	lb, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if lb.Dataset != "test" {
		t.Errorf("dataset: want test, got %q", lb.Dataset)
	}
	if len(lb.Ranked) != 2 {
		t.Fatalf("want 2 ranked, got %d", len(lb.Ranked))
	}
	if lb.Ranked[1].MinOutViolations != 2 {
		t.Errorf("violations lost in round trip: %+v", lb.Ranked[1])
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse([]byte("not json")); err == nil {
		t.Fatal("want an error for malformed JSON")
	}
	if _, err := Parse([]byte(`{"dataset": 5}`)); err == nil {
		t.Fatal("want an error for a wrong field type")
	}
}

func TestJSONDiffRoundTrips(t *testing.T) {
	base := score.Leaderboard{Dataset: "b", Intents: 2, Ranked: []score.Metrics{{Strategy: "a", Score: 70}}}
	head := score.Leaderboard{Dataset: "h", Intents: 2, Ranked: []score.Metrics{{Strategy: "a", Score: 50}}}

	b, err := JSONDiff(diff.Compare(base, head))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"regressions"`) {
		t.Errorf("diff JSON missing regressions key:\n%s", b)
	}
	if !strings.Contains(string(b), `"regressed"`) {
		t.Errorf("diff JSON missing status:\n%s", b)
	}
}
