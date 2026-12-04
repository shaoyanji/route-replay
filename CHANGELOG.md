# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- SaaS backend in new top-level directories; the harness packages, CLI,
  formula and `pkg/routereplay` are unchanged.
- `db/`: Postgres schema (orgs, users, memberships, hashed API keys, plans,
  subscriptions, content-addressed datasets, strategies, submissions, runs as
  a leased queue, scorecards, usage events, Stripe event log) with an embedded
  migrator and `make migrate`. A check constraint makes a scorecard with any
  MinOut violation and a non-zero score unstorable.
- `services/api`: `/v1` HTTP API (datasets, leaderboards, strategies,
  submissions, runs, me, usage, Stripe webhook) with bearer API-key auth,
  per-key rate limiting, plan quotas and dataset-size limits, JSON request
  logs with request ids, health/readiness probes and graceful shutdown.
  Contract in `services/api/openapi.yaml`.
- `services/worker`: N-wide, idempotent queue worker that builds submitted
  strategies offline, runs them in a resource-limited subprocess, and scores
  them with `internal/score`; `--dry-run` and `--once` modes. Strategies run
  as a dedicated uid per slot (no write access to the harness or build
  cache), stdout is capped, and git sources are limited to allowed hosts
  that resolve to public addresses.
- Billing: free/team/enterprise plans, Stripe subscription sync and usage
  metering that no-op when Stripe is not configured.
- `deploy/` and `docker-compose.yml`: multi-stage images and a seeded local
  stack against `testdata/intents.json`.
- Unit tests, plus Postgres integration tests behind `-tags integration`.

## [0.0.1] — 2026-12-02

The first working harness. Fixed inputs, fixed formula, reproducible scores.

### Added

- Deterministic dataset loading with validation: duplicate ids, self-swaps,
  non-integer amounts and mismatched `amount_in` tokens are all rejected.
- Replay driver that sorts intents by `(timestamp, id)`, so replay order does
  not depend on how the dataset file was written.
- Five metrics: fill rate, surplus/shortfall in bps, p50 and p95 latency, mean
  fee, mean gas.
- Composite score in `[0, 100]` with the formula printed in every report.
- Hard disqualification on any quote below the intent's MinOut, reported in its
  own section so it cannot be missed.
- Markdown and JSON reports, plus a JSON reader so scorecards can be compared.
- Regression mode: `routereplay diff --base --head --fail-on-regression`, with a
  markdown and JSON diff. A new MinOut violation counts as a regression even if
  the score went up.
- Stable public API in `pkg/routereplay` for third-party submissions.
- Five reference strategies (`naive`, `greedy`, `split`, `flaky`, `slippage`)
  and a runnable example submission in `examples/custom-router`.
- JSON Schema (2020-12) for the dataset format.
- `routereplay version` with build metadata stamped via `-ldflags`.
- Benchmarks for replay and scoring.
- 77 tests across router, replay, score, diff, strategies, report, version, CLI
  and the public API.

### Notes

- Gas is the strategy's own estimate, not a measured value. v0.2.0 replaces it
  with gas measured on a fork.
- Price impact is not modelled, so an oversized quote is not penalised yet.

[Unreleased]: https://github.com/shaoyanji/route-replay/compare/v0.0.1...HEAD
[0.0.1]: https://github.com/shaoyanji/route-replay/releases/tag/v0.0.1
