// Package routereplay is the stable public API for scoring a routing strategy
// against historical intents.
//
// Everything the harness does internally lives in internal/ and may change
// between minor versions. This package is the surface a submission should
// import: it re-exports the types and functions you need, and nothing else.
//
//	import "github.com/shaoyanji/route-replay/pkg/routereplay"
//
//	d, err := routereplay.Load("testdata/intents.json")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	results := routereplay.Run(d, MyRouter{})
//	m := routereplay.Compute("my-router", results)
//	fmt.Println(m.String())
package routereplay

import (
	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/report"
	"github.com/shaoyanji/route-replay/internal/router"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

// Core types.
type (
	// Token is an asset identifier. Address is the identity, Symbol is for humans.
	Token = router.Token
	// Amount is an integer amount of a token in its smallest unit, held as a
	// decimal string so it survives JSON without float loss.
	Amount = router.Amount
	// Intent is one historical trade to replay.
	Intent = router.Intent
	// Quote is a router's answer for one intent.
	Quote = router.Quote
	// Strategy is what a submission implements.
	Strategy = router.Strategy
	// Func adapts a plain function to Strategy.
	Func = router.Func

	// Dataset is a set of intents plus provenance metadata.
	Dataset = replay.Dataset
	// Result is one intent's outcome in a replay.
	Result = replay.Result

	// Metrics is one strategy's scorecard.
	Metrics = score.Metrics
	// Leaderboard is a ranked set of scorecards.
	Leaderboard = score.Leaderboard
)

// Dataset loading and replay.
var (
	// Load reads and validates a dataset file.
	Load = replay.Load
	// Run drives a strategy over a dataset in deterministic order.
	Run = replay.Run
)

// Scoring.
var (
	// Compute builds a scorecard from one strategy's results.
	Compute = score.Compute
	// Composite folds metrics into a score in [0, 100].
	Composite = score.Composite
	// BuildLeaderboard scores several strategies and ranks them.
	BuildLeaderboard = score.BuildLeaderboard
)

// Reporting.
var (
	// Markdown renders a leaderboard as a report.
	Markdown = report.Markdown
	// JSON renders a leaderboard as indented JSON.
	JSON = report.JSON
	// Parse reads a leaderboard back from JSON.
	Parse = report.Parse
)

// ReferenceStrategies returns the five built-in baselines, in a stable order.
func ReferenceStrategies() []Strategy { return strategies.All() }
