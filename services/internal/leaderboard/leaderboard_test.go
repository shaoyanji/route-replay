package leaderboard

import (
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/report"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

func TestFormulaMatchesPrintedReport(t *testing.T) {
	md := report.Markdown(score.Leaderboard{Dataset: "x"})
	if !strings.Contains(md, "```\n"+Formula+"\n```") {
		t.Fatalf("Formula has drifted from internal/report.Markdown:\n%s", md)
	}
}

func TestRankMatchesHarnessLeaderboard(t *testing.T) {
	d, err := replay.Load("../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]replay.Result{}
	var entries []Entry
	for _, s := range strategies.All() {
		rs := replay.Run(d, s)
		all[s.Name()] = rs
		entries = append(entries, Entry{StrategyID: "id-" + s.Name(), Metrics: score.Compute(s.Name(), rs)})
	}
	want := score.BuildLeaderboard(d.Name, all)
	got := Rank(entries)
	if len(got) != len(want.Ranked) {
		t.Fatalf("len %d vs %d", len(got), len(want.Ranked))
	}
	for i := range got {
		if got[i].Metrics.Strategy != want.Ranked[i].Strategy || got[i].Rank != i+1 {
			t.Errorf("position %d: got %s (rank %d), harness has %s", i, got[i].Metrics.Strategy, got[i].Rank, want.Ranked[i].Strategy)
		}
	}
}

func TestRankBreaksTiesByName(t *testing.T) {
	in := []Entry{
		{StrategyID: "3", Metrics: score.Metrics{Strategy: "zeta", Score: 50}},
		{StrategyID: "1", Metrics: score.Metrics{Strategy: "alpha", Score: 50}},
		{StrategyID: "2", Metrics: score.Metrics{Strategy: "mid", Score: 70}},
		{StrategyID: "4", Metrics: score.Metrics{Strategy: "dq", Score: 0, MinOutViolations: 3}},
	}
	got := Rank(in)
	order := []string{got[0].Metrics.Strategy, got[1].Metrics.Strategy, got[2].Metrics.Strategy, got[3].Metrics.Strategy}
	if strings.Join(order, ",") != "mid,alpha,zeta,dq" {
		t.Fatalf("order = %v", order)
	}
	if in[0].Metrics.Strategy != "zeta" {
		t.Fatal("Rank mutated its input")
	}
}

func TestRankIsStableAcrossInputOrder(t *testing.T) {
	a := []Entry{
		{StrategyID: "a", Metrics: score.Metrics{Strategy: "same", Score: 10}},
		{StrategyID: "b", Metrics: score.Metrics{Strategy: "same", Score: 10}},
	}
	b := []Entry{a[1], a[0]}
	if Rank(a)[0].StrategyID != Rank(b)[0].StrategyID {
		t.Fatal("rank depends on input order for identical name and score")
	}
}

func TestRankEmpty(t *testing.T) {
	if got := Rank(nil); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
