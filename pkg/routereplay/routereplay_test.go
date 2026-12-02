package routereplay_test

import (
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

// floorRouter quotes exactly MinOut. It is the simplest possible submission and
// proves the public API is enough to score a router from outside the module.
type floorRouter struct{}

func (floorRouter) Name() string { return "floor" }

func (floorRouter) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	return routereplay.Quote{
		IntentID:  i.ID,
		AmountOut: i.MinOut,
		Venues:    []string{"direct"},
		GasUnits:  100_000,
		LatencyMs: 200,
		FeeBps:    10,
		Filled:    true,
	}, nil
}

func TestPublicAPIScoresARouter(t *testing.T) {
	d, err := routereplay.Load("../../testdata/intents.json")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	results := routereplay.Run(d, floorRouter{})
	if len(results) != len(d.Intents) {
		t.Fatalf("want %d results, got %d", len(d.Intents), len(results))
	}

	m := routereplay.Compute("floor", results)
	if m.Filled != len(d.Intents) {
		t.Errorf("want %d filled, got %d", len(d.Intents), m.Filled)
	}
	if m.MinOutViolations != 0 {
		t.Errorf("floor quotes exactly MinOut, so no violations; got %d", m.MinOutViolations)
	}
	if m.Score <= 0 || m.Score > 100 {
		t.Errorf("score out of range: %v", m.Score)
	}
	if !strings.Contains(m.String(), "floor") {
		t.Errorf("scorecard line missing strategy name: %s", m.String())
	}
}

func TestPublicAPILeaderboardAndReport(t *testing.T) {
	d, err := routereplay.Load("../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}

	all := map[string][]routereplay.Result{"floor": routereplay.Run(d, floorRouter{})}
	for _, s := range routereplay.ReferenceStrategies() {
		all[s.Name()] = routereplay.Run(d, s)
	}

	lb := routereplay.BuildLeaderboard(d.Name, all)
	if len(lb.Ranked) != len(all) {
		t.Fatalf("want %d ranked, got %d", len(all), len(lb.Ranked))
	}
	if lb.Rank("floor") == 0 {
		t.Error("floor should appear in the leaderboard")
	}

	md := routereplay.Markdown(lb)
	if !strings.Contains(md, "floor") {
		t.Error("markdown report missing the submitted router")
	}

	b, err := routereplay.JSON(lb)
	if err != nil {
		t.Fatal(err)
	}
	back, err := routereplay.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Ranked) != len(lb.Ranked) {
		t.Errorf("round trip lost rows: %d vs %d", len(back.Ranked), len(lb.Ranked))
	}
}

func TestPublicAPIFuncAdapter(t *testing.T) {
	d, err := routereplay.Load("../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}

	// A plain function is enough; no struct required.
	s := routereplay.Func{
		StrategyName: "inline",
		Fn:           floorRouter{}.Quote,
	}
	results := routereplay.Run(d, s)
	if len(results) != len(d.Intents) {
		t.Fatalf("want %d results, got %d", len(d.Intents), len(results))
	}
	if results[0].Error != "" {
		t.Errorf("unexpected error: %s", results[0].Error)
	}
}

func TestPublicAPICompositeIsBounded(t *testing.T) {
	perfect := routereplay.Metrics{
		Intents: 10, Filled: 10, FillRate: 1,
		SurplusBps: 500, LatencyMsP50: 0, MeanFeeBps: 0, MeanGasUnits: 0,
	}
	if got := routereplay.Composite(perfect); got != 100 {
		t.Errorf("perfect metrics should score 100, got %v", got)
	}

	disqualified := perfect
	disqualified.MinOutViolations = 1
	if got := routereplay.Composite(disqualified); got != 0 {
		t.Errorf("a MinOut violation must zero the score, got %v", got)
	}
}
