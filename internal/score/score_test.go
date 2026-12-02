package score

import (
	"math/big"
	"testing"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/router"
)

var (
	usdc = router.Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth = router.Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}
)

func intent(id string, minOut string) router.Intent {
	return router.Intent{
		ID:        id,
		Timestamp: 1764000000,
		TokenIn:   usdc,
		TokenOut:  weth,
		AmountIn:  router.Amount{Token: usdc, Units: "1000000000"},
		MinOut:    router.Amount{Token: weth, Units: minOut},
	}
}

func result(in router.Intent, out string, filled bool, latency uint64, gas uint64, fee uint32) replay.Result {
	return replay.Result{
		Intent: in,
		Quote: router.Quote{
			IntentID:  in.ID,
			AmountOut: router.Amount{Token: in.TokenOut, Units: out},
			Filled:    filled,
			LatencyMs: latency,
			GasUnits:  gas,
			FeeBps:    fee,
		},
	}
}

func TestFillRate(t *testing.T) {
	rs := []replay.Result{
		result(intent("a", "100"), "100", true, 100, 1000, 10),
		result(intent("b", "100"), "0", false, 0, 0, 0),
	}
	m := Compute("s", rs)
	if m.Filled != 1 || m.Intents != 2 {
		t.Fatalf("filled=%d intents=%d", m.Filled, m.Intents)
	}
	if m.FillRate != 0.5 {
		t.Errorf("fill rate = %v, want 0.5", m.FillRate)
	}
}

func TestSurplusBps(t *testing.T) {
	// Quote 1% above MinOut → 100 bps.
	rs := []replay.Result{result(intent("a", "1000000"), "1010000", true, 100, 1000, 10)}
	m := Compute("s", rs)
	if m.SurplusBps < 99.9 || m.SurplusBps > 100.1 {
		t.Errorf("surplus = %v, want ~100", m.SurplusBps)
	}
	if m.MinOutViolations != 0 {
		t.Errorf("unexpected violations: %d", m.MinOutViolations)
	}
}

func TestMinOutViolationZeroesScore(t *testing.T) {
	rs := []replay.Result{result(intent("a", "1000000"), "990000", true, 100, 1000, 10)}
	m := Compute("s", rs)
	if m.MinOutViolations != 1 {
		t.Fatalf("violations = %d, want 1", m.MinOutViolations)
	}
	if m.Score != 0 {
		t.Errorf("score = %v, want 0 for a violating strategy", m.Score)
	}
	if m.ShortfallBps < 99.9 || m.ShortfallBps > 100.1 {
		t.Errorf("shortfall = %v, want ~100", m.ShortfallBps)
	}
}

func TestErrorsCounted(t *testing.T) {
	rs := []replay.Result{
		{Intent: intent("a", "100"), Error: "boom"},
		result(intent("b", "100"), "100", true, 100, 1000, 10),
	}
	m := Compute("s", rs)
	if m.Errored != 1 {
		t.Errorf("errored = %d, want 1", m.Errored)
	}
	if m.Filled != 1 {
		t.Errorf("filled = %d, want 1", m.Filled)
	}
}

func TestLatencyPercentiles(t *testing.T) {
	var rs []replay.Result
	for i := 1; i <= 100; i++ {
		rs = append(rs, result(intent(string(rune('a'+i%26))+string(rune('a'+i/26)), "100"), "100", true, uint64(i*10), 1000, 10))
	}
	m := Compute("s", rs)
	if m.LatencyMsP50 != 500 {
		t.Errorf("p50 = %d, want 500", m.LatencyMsP50)
	}
	if m.LatencyMsP95 != 950 {
		t.Errorf("p95 = %d, want 950", m.LatencyMsP95)
	}
}

func TestCompositePerfectScore(t *testing.T) {
	// Fill everything, huge surplus, instant, free, no gas.
	rs := []replay.Result{result(intent("a", "1000000"), "2000000", true, 0, 0, 0)}
	m := Compute("s", rs)
	if m.Score < 99.9 {
		t.Errorf("score = %v, want ~100 for a perfect strategy", m.Score)
	}
}

func TestCompositeFloor(t *testing.T) {
	// Fill nothing.
	rs := []replay.Result{result(intent("a", "1000000"), "0", false, 0, 0, 0)}
	m := Compute("s", rs)
	if m.Score != 0 {
		t.Errorf("score = %v, want 0", m.Score)
	}
}

func TestCompositeSaturates(t *testing.T) {
	// Surplus far beyond the 100 bps cap should not exceed the 30-point band.
	rs := []replay.Result{result(intent("a", "1000000"), "5000000", true, 0, 0, 0)}
	m := Compute("s", rs)
	if m.Score > 100 {
		t.Errorf("score = %v, must never exceed 100", m.Score)
	}
}

func TestEmptyResults(t *testing.T) {
	m := Compute("s", nil)
	if m.Intents != 0 || m.Score != 0 {
		t.Errorf("got %+v", m)
	}
}

func TestLeaderboardRanksByScore(t *testing.T) {
	good := []replay.Result{result(intent("a", "1000000"), "1100000", true, 100, 100_000, 10)}
	bad := []replay.Result{result(intent("a", "1000000"), "1000000", true, 1500, 400_000, 80)}
	lb := BuildLeaderboard("d", map[string][]replay.Result{"good": good, "bad": bad})
	if lb.Ranked[0].Strategy != "good" {
		t.Errorf("ranked[0] = %s, want good", lb.Ranked[0].Strategy)
	}
	if lb.Rank("good") != 1 {
		t.Errorf("rank = %d, want 1", lb.Rank("good"))
	}
	if lb.Rank("missing") != 0 {
		t.Errorf("rank of missing = %d, want 0", lb.Rank("missing"))
	}
}

func TestBpsBetween(t *testing.T) {
	a := big.NewInt(101)
	b := big.NewInt(100)
	if got := bpsBetween(a, b); got < 99.9 || got > 100.1 {
		t.Errorf("bpsBetween = %v, want ~100", got)
	}
	if got := bpsBetween(big.NewInt(5), big.NewInt(0)); got != 0 {
		t.Errorf("bpsBetween with zero base = %v, want 0", got)
	}
}
