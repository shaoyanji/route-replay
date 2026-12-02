package strategies

import (
	"testing"

	"github.com/shaoyanji/route-replay/internal/router"
)

var (
	usdc = router.Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth = router.Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}
)

func intent(id string) router.Intent {
	return router.Intent{
		ID:        id,
		Timestamp: 1764000000,
		TokenIn:   usdc,
		TokenOut:  weth,
		AmountIn:  router.Amount{Token: usdc, Units: "1000000000"},
		MinOut:    router.Amount{Token: weth, Units: "400000000000000"},
		Chain:     "ethereum",
	}
}

func TestNaiveQuotesExactlyMinOut(t *testing.T) {
	q, err := Naive{}.Quote(intent("a"))
	if err != nil {
		t.Fatal(err)
	}
	if q.AmountOut.Units != "400000000000000" {
		t.Errorf("out = %s, want the MinOut", q.AmountOut.Units)
	}
	if !q.Filled {
		t.Error("naive should fill")
	}
}

func TestGreedyBeatsMinOut(t *testing.T) {
	q, err := Greedy{SurplusBps: 100}.Quote(intent("a"))
	if err != nil {
		t.Fatal(err)
	}
	if q.AmountOut.Units != "404000000000000" {
		t.Errorf("out = %s, want 1%% above MinOut", q.AmountOut.Units)
	}
}

func TestSplitQuotesMoreThanGreedy(t *testing.T) {
	g, _ := Greedy{SurplusBps: 25}.Quote(intent("a"))
	s, _ := Split{SurplusBps: 60}.Quote(intent("a"))
	if s.AmountOut.Units <= g.AmountOut.Units {
		t.Error("split should quote more than greedy at these settings")
	}
	if s.GasUnits <= g.GasUnits {
		t.Error("split should cost more gas than greedy")
	}
}

func TestSlippageQuotesBelowMinOut(t *testing.T) {
	q, err := Slippage{}.Quote(intent("a"))
	if err != nil {
		t.Fatal(err)
	}
	if q.AmountOut.Units >= "400000000000000" {
		t.Errorf("out = %s, expected below MinOut", q.AmountOut.Units)
	}
}

func TestFlakyIsDeterministic(t *testing.T) {
	f := Flaky{FailEvery: 3}
	// Same intent id must give the same outcome every time.
	var firstErr bool
	for i := 0; i < 5; i++ {
		_, err := f.Quote(intent("i-003"))
		if i == 0 {
			firstErr = err != nil
			continue
		}
		if (err != nil) != firstErr {
			t.Fatal("flaky strategy is not deterministic on intent id")
		}
	}
}

func TestAllStrategiesHaveNames(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All() {
		if s.Name() == "" {
			t.Error("strategy has an empty name")
		}
		if seen[s.Name()] {
			t.Errorf("duplicate strategy name %q", s.Name())
		}
		seen[s.Name()] = true
	}
}

func TestAllStrategiesQuoteWithoutError(t *testing.T) {
	for _, s := range All() {
		if _, err := s.Quote(intent("i-001")); err != nil {
			t.Errorf("%s: %v", s.Name(), err)
		}
	}
}

func TestApplyBps(t *testing.T) {
	// Handled indirectly, but pin the rounding: 100 * 1.005 = 100.5 → 100.
	q, _ := Greedy{SurplusBps: 50}.Quote(router.Intent{
		ID:       "x",
		TokenIn:  usdc,
		TokenOut: weth,
		AmountIn: router.Amount{Token: usdc, Units: "1"},
		MinOut:   router.Amount{Token: weth, Units: "100"},
	})
	if q.AmountOut.Units != "100" {
		t.Errorf("out = %s, want 100 (rounds down)", q.AmountOut.Units)
	}
}
