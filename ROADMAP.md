# Roadmap

## v0.0.1 — current

The neutral harness. Fixed inputs, fixed formula, reproducible scores.

- [x] deterministic dataset loading with validation
- [x] replay driver with sorted, reproducible intent order
- [x] five metrics: fill rate, surplus/shortfall bps, latency percentiles, fee, gas
- [x] composite score in [0, 100] with a printed formula
- [x] hard disqualification on any MinOut violation
- [x] markdown and JSON reports
- [x] five reference strategies as baselines
- [x] CLI: run, validate, demo, version, and a `Strategy` interface for submissions
- [x] JSON Schema for the dataset format
- [x] stable public API in `pkg/routereplay` for third-party submissions
- [x] regression mode: `diff --fail-on-regression`, with a JSON diff
- [x] a runnable example submission in `examples/custom-router`
- [x] benchmarks for replay and scoring

## v0.1.0 — real venues

- [ ] venue adapters: Uniswap v3, Curve, a generic bridge interface
- [ ] a router that actually computes a route from live pool state
- [ ] dataset provenance: a `source` block naming the block range and the query
- [ ] `routereplay inspect --dataset x.json` for per-intent breakdowns

## v0.2.0 — fork replay

- [ ] replay against an Anvil fork at the intent's block height
- [ ] execute the route and compare the simulated output to the quote
- [ ] catch routers that quote well but revert in practice
- [ ] gas measured, not estimated
- [ ] price impact modelled, so an oversized quote stops looking free

## v0.3.0 — hosted leaderboard

- [ ] a static site that renders the leaderboard from the JSON report
- [ ] a submission flow: PR a strategy, CI runs the harness, the score posts to the PR
- [ ] signed scorecards so a published score can be verified against its dataset
- [ ] dataset versioning: a score names the exact dataset hash it was computed on

## v0.4.0 — regression mode, hardened

- [ ] per-intent diff, not just per-strategy: flag the exact intents that got worse
- [ ] a reusable GitHub Action wrapping `diff --fail-on-regression`
- [ ] a baseline file convention so a repo can commit its last known good scorecard

## Explicitly out of scope

- Being a router. This harness measures; it does not route.
- Custody or execution. It replays history and simulates; it never sends a transaction.
- A single "best" router. The point is a neutral measurement, not a winner the author picked.
