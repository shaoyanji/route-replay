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
- [x] CLI: run, validate, demo, and a `router.Strategy` interface for submissions

## v0.1.0 — real venues

- [ ] venue adapters: Uniswap v3, Curve, a generic bridge interface
- [ ] a router that actually computes a route from live pool state
- [ ] move `internal/` to `pkg/` for external import
- [ ] JSON Schema for the dataset format

## v0.2.0 — fork replay

- [ ] replay against an Anvil fork at the intent's block height
- [ ] execute the route and compare the simulated output to the quote
- [ ] catch routers that quote well but revert in practice
- [ ] gas measured, not estimated

## v0.3.0 — hosted leaderboard

- [ ] a static site that renders the leaderboard from the JSON report
- [ ] a submission flow: PR a strategy, CI runs the harness, the score posts to the PR
- [ ] signed scorecards so a published score can be verified against its dataset
- [ ] dataset versioning: a score names the exact dataset hash it was computed on

## v0.4.0 — regression mode

- [ ] `routereplay diff --base last-week.json --head now.json`
- [ ] flag any intent where the new router does worse
- [ ] a GitHub Action that runs the diff on every PR to your router

## Explicitly out of scope

- Being a router. This harness measures; it does not route.
- Custody or execution. It replays history and simulates; it never sends a transaction.
- A single "best" router. The point is a neutral measurement, not a winner the author picked.
