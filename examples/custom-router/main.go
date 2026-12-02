// Command custom-router is a worked example of submitting a router to the
// harness: implement Strategy, replay a dataset, print the scorecard.
//
// Run it from the repository root:
//
//	go run ./examples/custom-router
package main

import (
	"fmt"
	"log"
	"math/big"
	"os"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

// MidpointRouter quotes the midpoint between MinOut and a fixed ceiling: it
// takes half the headroom the user left on the table, and pays for it with a
// second venue and a little more gas.
//
// It is deterministic on the intent alone. No clock, no randomness, no state
// carried between calls, which is what makes its score reproducible.
type MidpointRouter struct {
	// HeadroomBps is how far above MinOut the router believes the market sits.
	HeadroomBps int64
}

// Name implements routereplay.Strategy.
func (MidpointRouter) Name() string { return "midpoint" }

// Quote implements routereplay.Strategy.
func (m MidpointRouter) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	minOut, err := i.MinOut.Big()
	if err != nil {
		return routereplay.Quote{}, err
	}

	// Take half the headroom, integer arithmetic only.
	headroom := new(big.Int).Mul(minOut, big.NewInt(m.HeadroomBps))
	headroom.Div(headroom, big.NewInt(10_000))
	headroom.Div(headroom, big.NewInt(2))
	out := new(big.Int).Add(minOut, headroom)

	return routereplay.Quote{
		IntentID:  i.ID,
		AmountOut: routereplay.Amount{Token: i.TokenOut, Units: out.String()},
		Venues:    []string{"pool-a", "pool-b"},
		GasUnits:  260_000,
		LatencyMs: 380,
		FeeBps:    22,
		Filled:    true,
	}, nil
}

func main() {
	path := "testdata/intents.json"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}

	d, err := routereplay.Load(path)
	if err != nil {
		log.Fatalf("load %s: %v", path, err)
	}

	results := routereplay.Run(d, MidpointRouter{HeadroomBps: 120})
	m := routereplay.Compute("midpoint", results)

	fmt.Println(m.String())
	fmt.Printf("\nscore %.2f over %d intents (%d filled, %d errored, %d MinOut violations)\n",
		m.Score, m.Intents, m.Filled, m.Errored, m.MinOutViolations)

	// Compare against the reference baselines on the same dataset.
	all := map[string][]routereplay.Result{"midpoint": results}
	for _, s := range routereplay.ReferenceStrategies() {
		all[s.Name()] = routereplay.Run(d, s)
	}
	lb := routereplay.BuildLeaderboard(d.Name, all)
	fmt.Printf("\nrank %d of %d\n", lb.Rank("midpoint"), len(lb.Ranked))
}
