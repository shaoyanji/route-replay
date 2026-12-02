# Business Plan: route-replay

## Thesis

Cross-chain swap routing is moving from static venue integrations to competitive intent-and-solver networks, yet router teams still have no neutral, reproducible way to answer two basic questions: **how does our router compare to others on the same historical flow**, and **did this PR make routing worse?**

`route-replay` turns a deterministic, open-source Go replay harness into a paid verification and CI-gating product for routing teams, solver networks, and chain foundations. The open-source CLI and public leaderboard create the standard; hosted private datasets, fork-verified simulation (v0.2.0), signed scorecards, and CI regression gating generate recurring revenue.

---

## Who Has This Problem

Five distinct groups lose money or credibility when routing quality cannot be measured neutrally:

1. **DEX and bridge aggregator router teams** (e.g. teams building multi-hop and cross-chain quoting engines). Every routing heuristic change risks silent regressions in fill rate, surplus, or `MinOut` reverts across long-tail pairs.
2. **Solvers and market makers** competing in intent auctions (CoW Protocol, UniswapX, 1inch Fusion, Across, Open Intents Framework). A solver that quotes below `MinOut` reverts on chain and burns gas; a solver that under-quotes surplus loses order flow.
3. **Solver network operators and intent protocols** deciding which solvers to onboard, bond, or route order flow to, and how to weight fill rate versus surplus versus latency.
4. **Chain foundations and L2 ecosystems running routing incentive or grant programs.** Foundations allocate grants and liquidity incentives to aggregators and bridges without an independent benchmark to verify whether funded routers actually improved execution.
5. **Teams entering routing competitions and hackathons.** Competitors need a shared, tamper-evident yardstick before and during evaluation rather than arguing over ad-hoc judging scripts.

*Assumption to validate:* How many distinct organizations across these five segments have a dedicated routing engineering team with budget authority for developer tooling? We do not have a verified census; our working estimate is 150–400 active teams globally, which is a narrow B2B niche (see "The Strongest Argument Against This").

---

## What They Do Today

In practice, teams rely on one of four brittle approaches:

- **Bespoke internal replay scripts.** Mature aggregators and market makers maintain private backtesters tied to their own schemas and RPC snapshots. They work internally, but their numbers are non-portable: no external partner, grant committee, or user can verify a self-reported benchmark.
- **Spreadsheets and one-off notebooks.** Smaller router teams sample 20–50 live quotes manually or via a Python notebook before a release, copy numbers into a Google Sheet or Notion doc, and eyeball whether the new version looks better.
- **Post-hoc on-chain dashboards.** Teams check Dune dashboards after deploying to production. By the time a regression shows up in realized on-chain volume or revert rate, users have already suffered failed swaps.
- **Nothing.** Early-stage routers and hackathon entries ship on unit tests and manual spot checks against a handful of pairs.

---

## The Wedge

The wedge is **a neutral, reproducible scorecard anyone can submit to**:

- **Fixed inputs.** Historical intents are stored in a versioned, schema-validated JSON dataset (`schema/dataset.schema.json`) with exact decimal-string amounts (`big.Int`, no float drift) and deterministic timestamp-then-ID ordering.
- **Independent metrics.** Fill rate (40), surplus over `MinOut` (30), p50 latency (15), mean fee (10), and mean gas (5) are each computed solely against the intent, never relative to other submissions. Your score does not shift because someone else joined the board.
- **Hard correctness gate.** Any quote below `MinOut` zeroes the composite score because that route reverts on chain. Correctness cannot be traded off against surplus.
- **CI regression mode already ships in v0.0.1.** `routereplay diff --base base.json --head head.json --fail-on-regression` exits non-zero on score drops, missing strategies, or new `MinOut` violations.

The product does not ask a team to rip out its router or trust a black-box SaaS on day one. A developer runs `routereplay demo` in 10 seconds, implements one Go method (`Quote(Intent) (Quote, error)`), and gets an auditable score.

---

## Why Now

Four verifiable shifts between 2024 and 2026 make neutral routing measurement timely:

1. **Cross-chain intents are standardizing.** Uniswap Labs and Across proposed ERC-7683 for cross-chain intents on April 11, 2024 (Uniswap Labs blog, 2024-04-11). Uniswap integrated Across for in-app bridging across 9 EVM chains on October 23, 2024 (Across blog, 2024-10-23). Across reported $11.6B in bridged volume in 2024—nearly 4× its 2023 volume—and $19.34B in total cross-bridge monthly volume in early 2025 (Across blog, 2025-02-24). The Open Intents Framework (OIF), led by the Ethereum Foundation with LI.FI's intent/solver marketplace as its foundation, now provides open-source aggregator and solver tooling (LI.FI docs, checked 2026-12-02). More standardized intents mean more routers competing on identical inputs.
2. **Solver competition is concentrated and contested.** Dune data compiled in `@hsuanting`'s "Intent-based DEX: Solver Wars" dashboard tracks ~$96B in annual CoW Protocol volume alongside 1inch Fusion and UniswapX, with private market-making solvers (such as Wintermute's Rizzolver) competing directly against meta-aggregator solvers (Dune, checked 2026-12-02). When routing becomes an adversarial auction, pre-deployment regression testing matters.
3. **Best-execution evidentiary pressure is live in Europe.** Under the EU Markets in Crypto-Assets Regulation (Regulation (EU) 2023/1114), Article 78 requires crypto-asset service providers (CASPs) executing client orders to take all necessary steps to obtain the best possible result and demonstrate compliance on request, with record-keeping under Article 68. MiCA applied from December 30, 2024, and the national transitional window closed at the latest on July 1, 2026 (cited in ClearTrace DEX Aggregator Execution Scorecard, Edition 3, 2026-09-08).
4. **Independent execution scorecards are emerging as a category.** Third-party neutral scorecards such as ClearTrace (Edition 3 published September 8, 2026) already publish SHA-256-hashed snapshots of live Ethereum DEX aggregator execution. That validates demand for neutral measurement—while leaving deterministic historical replay and pre-merge CI gating unaddressed.

---

## The Moat Over Time

Open-source Go code alone is not a moat; any competent team can fork an MIT-licensed CLI. Defensibility has to compound in three layers:

1. **Dataset provenance.** Curated, version-hashed historical intent datasets across chains, market regimes (high volatility, bridge congestion, illiquid long-tail pairs), and verified block heights—with documented query provenance (`v0.1.0`) and fork-verified ground truth (`v0.2.0`). Building and maintaining clean, multi-chain, non-biased historical datasets is tedious work teams prefer to buy rather than replicate.
2. **A public leaderboard that becomes the reference.** If wallets, chain foundations, and grant committees cite `route-replay` scorecards when evaluating routers, submitting to the board shifts from optional to expected. Network effects accrue to the reference benchmark, not to a fork of the CLI.
3. **Embedding as the CI gate.** Once a router team commits baseline scorecards and wires `routereplay diff --fail-on-regression` into every pull request—running against private production-intent datasets on hosted fork infrastructure—switching costs are operational, not contractual.

---

## What Must Be True for This to Be a Business

For `route-replay` to reach a sustainable, high-margin software business (not just a respected OSS tool), **all five** of the following must hold:

1. **v0.2.0 fork replay ships and works reliably.** Today (`v0.0.1`), `Quote` returns self-reported gas, latency, and output without on-chain execution. No paying team will trust a leaderboard or CI gate that cannot catch quotes that revert or suffer unmodeled price impact on a real fork.
2. **Teams will pay for hosted private datasets + fork CI rather than self-hosting the MIT binary.** The paid value must lie in managed archive-RPC fork execution, curated multi-chain datasets, signed/auditable scorecards, and per-intent regression tooling—not in gating the core CLI.
3. **At least 2–3 credible router teams or solver networks submit publicly within 6 months.** Without recognizable names on the public leaderboard, the "neutral reference" claim stays theoretical.
4. **Contract sizes justify a niche B2B market.** Because the universe of serious routing teams is small, the business needs $490/mo Team plans plus $2,500+/mo Enterprise contracts (foundations, solver networks, CASPs needing audit packs)—not $19/mo developer subscriptions.
5. **Neutrality is never compromised.** Taking revenue share from a router, operating a proprietary router, or accepting payment to alter weights destroys the entire value proposition (already explicitly out of scope in `ROADMAP.md`).

---

## The Strongest Argument Against This

A skeptical investor or founder should seriously consider five reasons this could fail as a company:

1. **The addressable buyer pool may be too small for a venture-scale business.** There are thousands of DeFi apps, but only a few dozen serious DEX/bridge aggregators, solver teams, and chain foundations that actually write routing code. Even at 20% penetration of 250 target organizations (`[ASSUMPTION — validate]`) paying an average of $1,000/month, ARR is $600k—a viable bootstrapped or small-team business, not a venture-backed company—unless it expands into broader best-execution compliance (CASPs/wallets under MiCA) or general-purpose DeFi simulation.
2. **Market leaders have an asymmetric incentive to ignore a third-party leaderboard.** The #1 aggregator or solver already has distribution and brand. Joining a neutral leaderboard carries downside risk (losing a slot or exposing a weakness on a specific pair) and limited upside. Only challengers and grant-seeking teams eagerly submit; a leaderboard without the top three incumbents is easy to dismiss.
3. **The MIT-licensed harness cannibalizes the Team tier.** Sophisticated market makers and aggregator engineers already run their own archive nodes and CI clusters. If they can run `routereplay` locally for free and never want their proprietary router binary or private order flow touching a third-party server, they will take the OSS tool and pay $0.
4. **v0.0.1 is far from production reality.** As `docs/scoring.md` candidly admits, v0.0.1 does not model price impact, MEV/ordering, or real fork execution, and only supports a Go `Strategy` interface (whereas many routers are written in Rust, TypeScript, or Python and exposed over HTTP/gRPC). Closing the gap to multi-language, fork-verified cross-chain replay is a substantial engineering lift, especially for cross-chain finality and bridge state.
5. **Scoring weights will be contested and gamed.** Any fixed composite formula (40/30/15/10/5 with fixed saturation caps) invites Goodhart's Law: routers can overfit to the public dataset and the 100 bps / 2000 ms saturation points while performing worse on live flow. Rotating held-out private datasets mitigates overfitting, but adds operational cost and reduces public verifiability.

**Bottom line:** This is a credible **bootstrapped or seed-stage niche infrastructure business** if it nails fork-verified CI gating and wins chain foundations / solver networks as Enterprise buyers. It should *not* raise venture capital on a "every DeFi user needs this" narrative until at least 10 organizations pay for private replay and fork CI.
