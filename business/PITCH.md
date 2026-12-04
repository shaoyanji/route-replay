# route-replay — One-Page Pitch

## Problem

Cross-chain swap routing is shifting to competitive intent-and-solver networks—ERC-7683 (proposed by Uniswap Labs and Across, April 2024), the Open Intents Framework, CoW Protocol, UniswapX, and 1inch Fusion. Yet every router and aggregator still benchmarks itself. Teams ship routing changes using bespoke internal scripts, ad-hoc spreadsheets, or post-hoc Dune dashboards that only reveal regressions after users hit reverted swaps on chain. Meanwhile, chain foundations funding routing grants and EU CASPs subject to MiCA Article 78 best-execution duties (transitional period closed July 2026) lack a neutral, reproducible record of routing quality.

## Insight

A routing benchmark is only useful if two conditions hold simultaneously:
1. **The inputs and formula are fixed and public.** Every router is scored on the exact same historical swap intents, in deterministic order, with exact integer math (`big.Int`) and metrics defined against the intent rather than against other submissions—so your score does not move when someone else joins the board.
2. **Correctness is a hard gate, not a weighted term.** Quoting below a user's `MinOut` reverts on chain; a single violation zeroes the score instead of being traded off against surplus.

Crucially, the same deterministic harness that powers a public leaderboard also powers **pre-merge CI regression gating**. Public credibility pulls teams in; private CI gating is what they pay for.

## Product

`route-replay` is an open-source Go replay harness (MIT, v0.0.1 live today with 77 passing tests) that replays historical swap intents through any routing strategy and outputs a composite score in `[0, 100]` across fill rate (40), surplus over `MinOut` (30), p50 latency (15), mean fee (10), and mean gas (5), with hard zeroing on `MinOut` violations.

What ships today (`v0.0.1`):
- Deterministic dataset loader, JSON Schema, and `big.Int` precision math.
- Stable Go API (`pkg/routereplay`) and 5 reference baseline strategies.
- `routereplay diff --base base.json --head head.json --fail-on-regression` for CI gating.

What the paid platform adds (`v0.1.0`–`v0.4.0`):
- Curated, provenance-signed multi-chain historical intent datasets (`v0.1.0`).
- **Anvil fork replay** at each intent's block height to verify real gas, reverts, and price impact rather than self-reported quotes (`v0.2.0`).
- Hosted public leaderboard with PR submissions and Ed25519-signed scorecards (`v0.3.0`).
- Managed GitHub Action with per-intent regression diffs and VPC/self-hosted runners for proprietary solvers (`v0.4.0`).

We explicitly do not build a router, custody funds, or take order-flow referral fees.

## Traction Plan (First 20 Customers)

1. **Open-source wedge (Months 1–2):** Release v0.0.1 + HTTP adapter (so Rust/TypeScript/Python routers submit without rewriting in Go), plus a public leaderboard on a provenance-tagged 1,000-intent Ethereum/L2 dataset.
2. **Direct engineer outreach (Months 2–4):** Target 40 active solver and aggregator teams (CoW, OIF, Across, DEX aggregators); offer to write their initial adapter PRs to seed the public board.
3. **Foundation anchor contracts (Months 3–6):** Partner with 2–3 L2 foundations or grant committees to use `route-replay` as the neutral evaluation harness for routing grants, pulling funded teams onto the platform.
4. **Convert CI habits to paid (Months 4–6):** Convert teams running `diff --fail-on-regression` weekly to hosted private datasets and fork-verified CI.

## Business Model

Open-core SaaS with usage guardrails tied to archive-RPC fork costs:
- **Free ($0/mo):** MIT CLI, unlimited local runs, public leaderboard submissions (capped at 50 hosted public quote runs/mo).
- **Team ($490/mo):** Up to 10 private datasets, 500 quote runs + 50 fork-replay runs/mo, managed CI Action, per-intent diffs, 12-month signed scorecard history. Projected gross margin: **89%** on base-case fork runs (`~$0.26/run`), protected by hard caps and $2.50/run overages.
- **Enterprise ($2,500/mo, $30k/yr+):** Self-hosted/VPC runner (proprietary router code never leaves customer infra), BYO archive RPC, custom dataset curation, foundation/MiCA audit packs, SSO, SLA. Projected gross margin: **81%+**.

This is a focused B2B infrastructure niche—not a consumer play. Twenty paying accounts (15 Team + 5 Enterprise) represent **$238k ARR**, enough to sustain a lean engineering team while validating whether best-execution compliance expands the market.

## Ask

We are **not** raising a large venture round ahead of fork-replay proof. Right now we are looking for:
1. **Design partners (5 routing or solver teams):** 30 minutes to critique the scoring formula (`docs/scoring.md`) and test v0.2.0 fork replay on a private intent sample.
2. **One chain foundation or grant committee** willing to co-publish the first multi-chain historical intent dataset as an open benchmark.
3. *(Optional, post-v0.2.0)* **Pre-seed / angel capital ($250k–$500k)** only after 5+ teams run `route-replay` weekly in CI, dedicated to archive-node infrastructure, multi-chain dataset provenance, and v0.2.0–v0.4.0 engineering.
