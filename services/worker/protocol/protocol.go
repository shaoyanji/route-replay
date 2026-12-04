// Package protocol is the wire format between the replay worker and the
// sandboxed strategy process it launches.
//
// The sandboxed process is a tiny program built from the submitted strategy
// plus this package: it reads the canonical dataset on stdin, replays it with
// the harness's own replay.Run, and writes one Output on stdout. Scoring is
// deliberately not done in the sandbox. The worker pairs the returned quotes
// with its own copy of the intents and calls internal/score itself, so a
// strategy cannot influence its score except through its quotes — the same
// guarantee the CLI gives.
//
// This package is not under internal/ because the generated sandbox program
// lives in a separate module and must be able to import it.
package protocol

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/router"
)

// MaxOutputBytes bounds what the worker reads back from a sandbox.
const MaxOutputBytes = 64 << 20

// Answer is one intent's outcome, in dataset order.
type Answer struct {
	Quote router.Quote `json:"quote"`
	Error string       `json:"error,omitempty"`
}

// Output is everything a sandboxed process reports.
type Output struct {
	// StrategyName is what the strategy calls itself. Informational only;
	// the leaderboard uses the registered name.
	StrategyName string   `json:"strategy_name"`
	Answers      []Answer `json:"answers"`
}

// Serve is the sandboxed program's whole body: read a dataset from in,
// replay s over it, write the Output to out.
func Serve(s router.Strategy, in io.Reader, out io.Writer) error {
	var d replay.Dataset
	if err := json.NewDecoder(in).Decode(&d); err != nil {
		return fmt.Errorf("protocol: read dataset: %w", err)
	}
	results := replay.Run(&d, s)
	o := Output{StrategyName: s.Name(), Answers: make([]Answer, len(results))}
	for i, r := range results {
		o.Answers[i] = Answer{Quote: r.Quote, Error: r.Error}
	}
	if err := json.NewEncoder(out).Encode(o); err != nil {
		return fmt.Errorf("protocol: write output: %w", err)
	}
	return nil
}

// Pair rebuilds replay results from a sandbox's answers using the worker's
// own sorted intents, so nothing the sandbox echoes back about an intent is
// trusted.
func Pair(d *replay.Dataset, o Output) ([]replay.Result, error) {
	intents := d.Sorted()
	if len(o.Answers) != len(intents) {
		return nil, fmt.Errorf("protocol: sandbox answered %d intents, dataset has %d", len(o.Answers), len(intents))
	}
	out := make([]replay.Result, len(intents))
	for i, in := range intents {
		out[i] = replay.Result{Intent: in, Quote: o.Answers[i].Quote, Error: o.Answers[i].Error}
	}
	return out, nil
}
