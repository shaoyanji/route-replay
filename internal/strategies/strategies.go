// Package strategies ships reference routers.
//
// These exist so the harness has something to score out of the box, and so a
// new submission has a baseline to beat. They are deliberately simple: a
// reference implementation that is clever would make the harness look like it
// was built to flatter its author.
package strategies

import (
	"fmt"
	"math/big"

	"github.com/shaoyanji/route-replay/internal/router"
)

// Naive quotes exactly the minimum output with no surplus and no optimisation.
// It is the floor: any real router should beat it.
type Naive struct{}

// Name implements router.Strategy.
func (Naive) Name() string { return "naive" }

// Quote implements router.Strategy.
func (Naive) Quote(i router.Intent) (router.Quote, error) {
	return router.Quote{
		IntentID:  i.ID,
		AmountOut: i.MinOut,
		Venues:    []string{"direct"},
		GasUnits:  120_000,
		LatencyMs: 900,
		FeeBps:    30,
		Filled:    true,
	}, nil
}

// Greedy adds a fixed surplus over the minimum and reports better latency, but
// pays for it with a higher fee. Useful as a middle baseline.
type Greedy struct {
	// SurplusBps is how much better than MinOut to quote.
	SurplusBps int64
}

// Name implements router.Strategy.
func (g Greedy) Name() string { return "greedy" }

// Quote implements router.Strategy.
func (g Greedy) Quote(i router.Intent) (router.Quote, error) {
	minOut, err := i.MinOut.Big()
	if err != nil {
		return router.Quote{}, err
	}
	out := applyBps(minOut, g.SurplusBps)
	return router.Quote{
		IntentID:  i.ID,
		AmountOut: router.Amount{Token: i.TokenOut, Units: out.String()},
		Venues:    []string{"pool-a", "pool-b"},
		GasUnits:  210_000,
		LatencyMs: 420,
		FeeBps:    45,
		Filled:    true,
	}, nil
}

// Split routes through two venues and quotes a larger surplus, at the cost of
// more gas. This is the shape of a real aggregator.
type Split struct {
	SurplusBps int64
}

// Name implements router.Strategy.
func (s Split) Name() string { return "split" }

// Quote implements router.Strategy.
func (s Split) Quote(i router.Intent) (router.Quote, error) {
	minOut, err := i.MinOut.Big()
	if err != nil {
		return router.Quote{}, err
	}
	out := applyBps(minOut, s.SurplusBps)
	return router.Quote{
		IntentID:  i.ID,
		AmountOut: router.Amount{Token: i.TokenOut, Units: out.String()},
		Venues:    []string{"pool-a", "pool-b", "bridge-x"},
		GasUnits:  380_000,
		LatencyMs: 610,
		FeeBps:    25,
		Filled:    true,
	}, nil
}

// Flaky fills only the intents it recognises and errors on the rest, so the
// report has an error path to exercise.
type Flaky struct {
	// FailEvery errors on every Nth intent.
	FailEvery int
}

// Name implements router.Strategy.
func (f Flaky) Name() string { return "flaky" }

// Quote implements router.Strategy.
func (f Flaky) Quote(i router.Intent) (router.Quote, error) {
	n := f.FailEvery
	if n <= 0 {
		n = 3
	}
	// Deterministic on the intent id, never on call order.
	var sum int
	for _, c := range i.ID {
		sum += int(c)
	}
	if sum%n == 0 {
		return router.Quote{}, fmt.Errorf("no route found for %s", i.ID)
	}
	return Greedy{SurplusBps: 10}.Quote(i)
}

// Slippage quotes below MinOut on some intents, so the disqualification path is
// visible in the report. A router that does this would revert on chain.
type Slippage struct{}

// Name implements router.Strategy.
func (Slippage) Name() string { return "slippage" }

// Quote implements router.Strategy.
func (Slippage) Quote(i router.Intent) (router.Quote, error) {
	minOut, err := i.MinOut.Big()
	if err != nil {
		return router.Quote{}, err
	}
	// Undercut by 50 bps on every intent.
	out := applyBps(minOut, -50)
	return router.Quote{
		IntentID:  i.ID,
		AmountOut: router.Amount{Token: i.TokenOut, Units: out.String()},
		Venues:    []string{"pool-a"},
		GasUnits:  150_000,
		LatencyMs: 300,
		FeeBps:    20,
		Filled:    true,
	}, nil
}

// applyBps scales n by (10000+bps)/10000, rounding down.
func applyBps(n *big.Int, bps int64) *big.Int {
	num := new(big.Int).Mul(n, big.NewInt(10_000+bps))
	return num.Div(num, big.NewInt(10_000))
}

// All returns every reference strategy, in a stable order.
func All() []router.Strategy {
	return []router.Strategy{
		Naive{},
		Greedy{SurplusBps: 25},
		Split{SurplusBps: 60},
		Flaky{FailEvery: 3},
		Slippage{},
	}
}
