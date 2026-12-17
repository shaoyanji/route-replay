# route-replay

**Score cross-chain routes on history, not vibes.**

[![ci](https://github.com/shaoyanji/route-replay/actions/workflows/ci.yml/badge.svg)](https://github.com/shaoyanji/route-replay/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/shaoyanji/route-replay.svg)](https://pkg.go.dev/github.com/shaoyanji/route-replay/pkg/routereplay)
[![Go 1.23.4+](https://img.shields.io/badge/go-1.23.4%2B-00ADD8.svg)](https://go.dev/dl/)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A neutral harness that replays historical swap intents through any routing strategy and scores it on fill rate, realised surplus, latency, fee and gas. Publish the leaderboard, and any team can submit a router to the same measurement.

The demo report starts with:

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

The full derivation, including why each weight is what it is and what the saturation points are calibrated against, is in [docs/scoring.md](docs/scoring.md).

## Install

Requires Go 1.23.4 or newer.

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

# score only the strategies you care about
routereplay run --dataset testdata/intents.json --strategy naive,split

# check a dataset is well formed before you run it
routereplay validate --dataset testdata/intents.json

# compare two scorecards and fail on a regression
routereplay diff --base last-week.json --head now.json --fail-on-regression

# see it work
routereplay demo

# build metadata
routereplay version
```

`run` writes the markdown report to stdout unless `--out` is given, and always
prints a one-line scorecard per strategy to stderr so a CI log is readable
without opening the report.

## Regression mode

A leaderboard answers "who is best right now". A diff answers the question a
router team actually asks before shipping: **did my change make anything
worse**.

```sh
routereplay run --dataset testdata/intents.json --json base.json
# ... change your router ...
routereplay run --dataset testdata/intents.json --json head.json
routereplay diff --base base.json --head head.json --fail-on-regression
```

Excerpt from a diff with one regression:

```
# Route replay diff

base: `sample: 8 intents across three pairs` (8 intents)
head: `sample: 8 intents across three pairs` (8 intents)

**1 regression(s).**

| Strategy | Status | Base | Head | Delta | Rank |
| --- | --- | --- | --- | --- | --- |
| split | regressed | 77.13 | 71.40 | -5.73 | 1 |
```

A change counts as a regression when the composite score drops, when a strategy
disappears, or when it goes from no MinOut violations to at least one — even
if its other numbers improved. Score differences are rounded to two decimal
places. `--fail-on-regression` exits 1 when the diff finds a regression.

## Submitting a router

Import the stable public API and implement one method:

```go
package myrouter

import "github.com/shaoyanji/route-replay/pkg/routereplay"

type MyRouter struct{}

func (MyRouter) Name() string { return "my-router" }

func (MyRouter) Quote(i routereplay.Intent) (routereplay.Quote, error) {
    // Your routing logic here. Return the amount you would deliver.
    return routereplay.Quote{
        IntentID:  i.ID,
        AmountOut: routereplay.Amount{Token: i.TokenOut, Units: "..."},
        Venues:    []string{"pool-a", "pool-b"},
        GasUnits:  250_000,
        LatencyMs: 350,
        FeeBps:    20,
        Filled:    true,
    }, nil
}
```

Then score it:

```go
d, _ := routereplay.Load("testdata/intents.json")
results := routereplay.Run(d, MyRouter{})
m := routereplay.Compute("my-router", results)
fmt.Println(m.String())
```

A complete, runnable submission lives in [examples/custom-router](examples/custom-router/main.go):

```sh
go run ./examples/custom-router
```

Two rules for reproducible results; the CLI does not enforce them:

1. **`Quote` must be deterministic on the intent.** No wall clock, no randomness, no dependence on call order. If your router needs state, derive it from the intent.
2. **`Quote` must not mutate shared state.** The harness runs strategies in sequence over one dataset; a router that carries state between calls produces a score nobody can reproduce.

## Dataset format

```json
{
  "name": "example: one USDC/WETH intent",
  "description": "A small synthetic dataset for testing the harness.",
  "chain": "ethereum",
  "from": 1764000000,
  "to": 1764000060,
  "intents": [
    {
      "id": "i-001",
      "timestamp": 1764000000,
      "trader": "0xTrader",
      "token_in":  { "symbol": "USDC", "address": "0xA0b8", "chain": "ethereum", "decimals": 6 },
      "token_out": { "symbol": "WETH", "address": "0xC02a", "chain": "ethereum", "decimals": 18 },
      "amount_in": { "token": { "symbol": "USDC", "address": "0xA0b8", "chain": "ethereum", "decimals": 6 }, "units": "1000000000" },
      "min_out":   { "token": { "symbol": "WETH", "address": "0xC02a", "chain": "ethereum", "decimals": 18 }, "units": "400000000000000" },
      "chain": "ethereum"
    }
  ]
}
```

Amounts are decimal **strings** in the token's smallest unit, never floats. Large integers such as 1,000,000,000,000,000,001 wei can lose precision when parsed as floats.

`validate` rejects empty datasets, duplicate or missing intent ids, self-swaps, and an `amount_in` with a non-integer value or a token that does not match `token_in`. The machine-readable schema is [schema/dataset.schema.json](schema/dataset.schema.json) (JSON Schema 2020-12), so an editor can check the JSON structure as you write it. See [dataset provenance](docs/datasets.md) for how to describe the source and time window.

## Reference strategies

`internal/strategies` ships five, so the harness has something to score out of the box and a new submission has a baseline to beat:

| Strategy | What it does | Score on the demo |
| --- | --- | --- |
| `naive` | quotes exactly MinOut, no optimisation. The floor. | 59.05 |
| `greedy` | adds a fixed surplus, better latency, higher fee. | 67.75 |
| `split` | routes through two venues plus a bridge, best surplus, most gas. | 77.13 |
| `flaky` | errors on every Nth intent, so the error path is exercised. | 48.19 |
| `slippage` | quotes 50 bps below MinOut, so the disqualification path is visible. | 0.00 |

They are deliberately simple. A reference implementation that was clever would make the harness look like it was built to flatter its author.

## Architecture

```
cmd/routereplay/     CLI: run, diff, demo, validate, version
internal/router/     Token, Amount, Intent, Quote, Strategy — the contract
internal/replay/     dataset loading, validation, deterministic replay driver
internal/score/      five metrics, composite formula, leaderboard ranking
internal/diff/       two scorecards in, regressions out
internal/report/     markdown and JSON rendering, JSON parsing
internal/strategies/ five reference routers
internal/version/    build metadata stamped with -ldflags
pkg/routereplay/     stable public API (re-exports the above)
schema/              JSON Schema for the dataset format
examples/            a runnable third-party submission
```

The dependency direction is one-way: `cmd` → `internal` → `router`. `score`
depends on `replay` only for the `Result` type, and `report` depends on `score`
only for `Leaderboard`. Nothing in `internal/` imports `cmd`. That is what makes
the scoring engine usable as a library.

## Library use

```go
import (
    "github.com/shaoyanji/route-replay/pkg/routereplay"
)

d, _ := routereplay.Load("testdata/intents.json")
results := routereplay.Run(d, MyRouter{})
m := routereplay.Compute("my-router", results)
fmt.Println(m.String())
```

`pkg/routereplay` is the stable surface. Everything under `internal/` may change
between minor versions.

## SaaS platform

A multi-tenant backend runs the same harness as a service: orgs upload
datasets, submit strategies (git commit or a single Go file), and get
leaderboards scored by the unchanged formula above.

- [`db/`](db/) — Postgres schema and migrations (`make migrate`)
- [`services/api/`](services/api/) — authenticated HTTP API; contract in [`openapi.yaml`](services/api/openapi.yaml)
- [`services/worker/`](services/worker/) — queue worker that sandboxes and scores submissions
- [`deploy/`](deploy/README.md) — `docker compose up` for a seeded local stack

## Web app

The leaderboard site, submit flow and docs live in [`web/`](web/README.md) (Next.js). `cd web && npm ci && npm run dev` runs it against fixture data.

## Development

```sh
make test      # go test ./...
make race      # go test -race ./...
make cover     # coverage summary per package
make bench     # benchmarks
make vet       # go vet ./...
make fmt       # gofmt -l -w .
make build     # binary in ./bin/routereplay
make demo      # the built-in fixture
make all       # vet, test, build
```

## Status: v0.0.1

Working today:

- deterministic dataset loading with validation, plus a JSON Schema
- replay driver with sorted, reproducible intent order
- five metrics: fill rate, surplus/shortfall bps, latency percentiles, fee, gas
- composite score in [0, 100] with a printed formula
- hard disqualification on any MinOut violation
- markdown and JSON reports, and a JSON reader so scorecards can be compared
- regression mode: `diff` with `--fail-on-regression` for a CI gate
- stable public API in `pkg/routereplay` for third-party submissions
- five reference strategies, plus a runnable example submission
- tests across the harness, CLI, public API and backend services

Not in v0.0.1 (see [ROADMAP.md](ROADMAP.md)):

- live on-chain replay against a fork
- real venue adapters (Uniswap, Curve, bridges)
- a hosted leaderboard anyone can submit to

## License

MIT — see [LICENSE](LICENSE).
