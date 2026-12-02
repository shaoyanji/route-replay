# route-replay

**Score cross-chain routes on history, not vibes.**

A neutral harness that replays historical swap intents through any routing strategy and scores it on fill rate, realised surplus, latency, fee and gas. Publish the leaderboard, and any team can submit a router to the same measurement.

```
$ routereplay demo

# Route replay: demo: 8 intents across three pairs

**8 intents**, 5 strategies scored.

## Leaderboard

| # | Strategy | Score | Fill | Surplus | p50 latency | Fee | Gas |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | split | 77.13 | 100.0% | +60.0 bps | 610 ms | 25.0 bps | 380000 |
| 2 | greedy | 67.75 | 100.0% | +25.0 bps | 420 ms | 45.0 bps | 210000 |
| 3 | naive | 59.05 | 100.0% | +0.0 bps | 900 ms | 30.0 bps | 120000 |
| 4 | flaky | 48.19 | 75.0% | +10.0 bps | 420 ms | 45.0 bps | 210000 |
| 5 | slippage | 0.00 | 100.0% | +0.0 bps | 300 ms | 20.0 bps | 150000 |

## Disqualified

These strategies quoted less than the intent's minimum output, which would revert on chain.

- **slippage** — 8 violation(s), mean shortfall 50.0 bps
```

## Why a neutral harness

Routing challenges are judged on measured performance, but every team measures itself. A router that wins on its own benchmark has proven nothing.

This harness fixes the inputs and the formula, so a score means the same thing for every submission:

- **The dataset is fixed.** Same intents, same order, every run. Replay order is sorted by timestamp then id, so it does not depend on how the file was written.
- **Every metric is defined against the intent, not against the other strategies.** Your score does not move because someone else submitted. That is the difference between a leaderboard you can optimise against and one you cannot.
- **The formula is printed in the report.** If you disagree with the ranking, you can see exactly which term to argue with.

## The score

```
40 × fill rate
30 × surplus over MinOut, saturating at 100 bps
15 × p50 latency, saturating at 2000 ms (lower is better)
10 × mean fee, saturating at 100 bps (lower is better)
 5 × mean gas, saturating at 500k units (lower is better)
 0 if any quote falls below the intent's MinOut
```

Two design choices worth defending:

**Quality bands scale with fill rate.** Being fast and cheap on trades you never filled is not a quality. A strategy that fills nothing scores zero, not thirty.

**A single MinOut violation hard-zeroes the score.** Quoting below the user's minimum means the route reverts on chain. That is a correctness failure, not a quality one, so it cannot be traded off against a good surplus. The report lists violators in their own section so it is impossible to miss.

## Install

Requires Go 1.21+.

```sh
go install github.com/shaoyanji/route-replay/cmd/routereplay@latest
```

Or from a clone:

```sh
git clone https://github.com/shaoyanji/route-replay
cd route-replay && make install
```

## Usage

```sh
# score every reference strategy against a dataset
routereplay run --dataset testdata/intents.json --out report.md --json report.json

# check a dataset is well formed before you run it
routereplay validate --dataset testdata/intents.json

# see it work
routereplay demo
```

## Submitting a router

Implement the `router.Strategy` interface and add it to the harness:

```go
package myrouter

import "github.com/shaoyanji/route-replay/internal/router"

type MyRouter struct{}

func (MyRouter) Name() string { return "my-router" }

func (MyRouter) Quote(i router.Intent) (router.Quote, error) {
    // Your routing logic here. Return the amount you would deliver.
    return router.Quote{
        IntentID:  i.ID,
        AmountOut: router.Amount{Token: i.TokenOut, Units: "..."},
        Venues:    []string{"pool-a", "pool-b"},
        GasUnits:  250_000,
        LatencyMs: 350,
        FeeBps:    20,
        Filled:    true,
    }, nil
}
```

Two rules, both enforced by how the harness works:

1. **`Quote` must be deterministic on the intent.** No wall clock, no randomness, no dependence on call order. If your router needs state, derive it from the intent.
2. **`Quote` must not mutate shared state.** The harness runs strategies in sequence over one dataset; a router that carries state between calls produces a score nobody can reproduce.

## Dataset format

```json
{
  "name": "sample: 8 intents across three pairs",
  "description": "A small synthetic dataset for testing the harness.",
  "chain": "ethereum",
  "from": 1764000000,
  "to": 1764000420,
  "intents": [
    {
      "id": "i-001",
      "timestamp": 1764000000,
      "trader": "0xTrader",
      "token_in":  { "symbol": "USDC", "address": "0xA0b8", "chain": "ethereum", "decimals": 6 },
      "token_out": { "symbol": "WETH", "address": "0xC02a", "chain": "ethereum", "decimals": 18 },
      "amount_in": { "token": { "...": "..." }, "units": "1000000000" },
      "min_out":   { "token": { "...": "..." }, "units": "400000000000000" },
      "chain": "ethereum"
    }
  ]
}
```

Amounts are decimal **strings** in the token's smallest unit, never floats. A 1e18-wei amount does not survive a JSON float round trip, and a harness that loses precision in its inputs cannot be trusted with its outputs.

`validate` rejects a dataset with duplicate intent ids, a self-swap, a non-integer amount, or an `amount_in` token that does not match `token_in`.

## Reference strategies

`internal/strategies` ships five, so the harness has something to score out of the box and a new submission has a baseline to beat:

| Strategy | What it does |
| --- | --- |
| `naive` | quotes exactly MinOut, no optimisation. The floor. |
| `greedy` | adds a fixed surplus, better latency, higher fee. |
| `split` | routes through two venues plus a bridge, best surplus, most gas. |
| `flaky` | errors on every Nth intent, so the error path is exercised. |
| `slippage` | quotes 50 bps below MinOut, so the disqualification path is visible. |

They are deliberately simple. A reference implementation that was clever would make the harness look like it was built to flatter its author.

## Library use

```go
import (
    "github.com/shaoyanji/route-replay/internal/replay"
    "github.com/shaoyanji/route-replay/internal/score"
)

d, _ := replay.Load("testdata/intents.json")
results := replay.Run(d, MyRouter{})
m := score.Compute("my-router", results)
fmt.Println(m.String())
```

> Note: `internal/` packages are importable only from within this module. v0.1.0 moves them to `pkg/` once the API settles.

## Status: v0.0.1

Working today:

- deterministic dataset loading with validation
- replay driver with sorted, reproducible intent order
- five metrics: fill rate, surplus/shortfall bps, latency percentiles, fee, gas
- composite score in [0, 100] with a printed formula
- hard disqualification on any MinOut violation
- markdown and JSON reports
- five reference strategies
- 44 tests across router, replay, score, strategies and report

Not in v0.0.1 (see [ROADMAP.md](ROADMAP.md)):

- live on-chain replay against a fork
- real venue adapters (Uniswap, Curve, bridges)
- a hosted leaderboard anyone can submit to
- regression mode: run your router against last week's flow before you ship

## Development

```sh
make test     # go test ./...
make vet      # go vet ./...
make build    # binary in ./bin/routereplay
make demo     # the built-in fixture
```

## License

MIT — see [LICENSE](LICENSE).
