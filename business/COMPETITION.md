# Competitive Landscape

`route-replay` competes less with a single direct SaaS rival and more with **four existing ways teams measure routing today**. Below is a fair assessment of each: what they do well, where they stop, and where `route-replay` differs—including where competitors are currently ahead of `route-replay` v0.0.1.

---

## 1. In-House Benchmarks (Aggregator & Solver Internal Rigs)

- **Examples:** Private shadow-quoting harnesses and historical backtesters maintained internally by large aggregators (1inch, 0x, ParaSwap, Odos, LI.FI) and market-making solvers (Wintermute, PropellerHeads, etc.).
- **What they do well:** Deeply tailored to the team's own language stack, private inventory, RPC infrastructure, and live order flow. They can model proprietary constraints (inventory rebalancing, CEX hedge latency, custom gas pricing) that no generic benchmark captures.
- **Where they stop:**
  - **Zero external credibility.** A benchmark run inside a team's private repo cannot be independently verified by a wallet integrator, a chain foundation, or a user.
  - **Duplicated maintenance.** Every smaller router or solver team rebuilds the same dataset-ingestion, validation, and regression-diffing plumbing from scratch.
- **What `route-replay` does differently:** Provides a shared, open-source contract (`Strategy`, JSON Schema, printed formula) and reproducible scorecards that work both privately in CI and publicly on a neutral leaderboard.
- **Where in-house rigs are stronger today:** They already run against real production order flow, real venue state, and internal execution simulators—capabilities `route-replay` does not have until v0.1.0–v0.2.0.

---

## 2. DEX Aggregator Dashboards & Meta-Aggregators

- **Examples:**
  - **Dune Analytics community & protocol dashboards** (e.g., `cowprotocol/solver-info`, `sixdegree/dex-aggregators-comparision`, `hsuanting/intent-based-dex-solver-wars`, checked 2026-12-02).
  - **Orderflow.art** (Flashbots, methodology live since Nov 2023, checked 2026-12-02): tracks landed Ethereum retail trade volume and liquidity impact via Dune materialized views (`dune.flashbots.result_overall_of` and `result_overall_lq`).
  - **DeFiLlama LlamaSwap** (`swap.defillama.com`, launched Jan 4, 2023; updated coverage Jul 2026): a meta-aggregator that queries live quotes across multiple aggregators (1inch, CoW Swap, Matcha, etc.), ranks them net of estimated gas, and monetizes via optional aggregator referral/positive-slippage revenue share.
- **What they do well:**
  - Dune and Orderflow.art measure **actual landed on-chain transactions**—real money, real MEV, real market share.
  - LlamaSwap gives end users an immediate, live price comparison at execution time with zero extra user fee.
- **Where they stop:**
  - **Post-hoc, not pre-merge.** Dune and Orderflow.art only see trades *after* a router ships to production. They cannot gate a pull request.
  - **Confounded by traffic mix.** Comparing two aggregators on landed on-chain volume compares *different* sets of intents (different pairs, sizes, and volatility windows), not the same intent replayed identically.
  - **Live-quote meta-aggregators are not reproducible benchmarks.** LlamaSwap compares live quotes at one point in time; it does not produce a fixed-dataset, versioned, reproducible scorecard, and its referral revenue share creates a structural business relationship with some aggregators (even though DeFiLlama states it includes non-sharing aggregators).
- **What `route-replay` does differently:** Holds the intent dataset constant across every strategy, runs deterministically before deployment, and explicitly refuses to operate a router or take order-flow referral fees.

---

## 3. Routing & Solver Competitions

- **Examples:**
  - **CoW Protocol batch auction solver competition** (`docs.cow.fi`, checked 2026-12-02): bonded solvers compete per batch auction to maximize surplus and earn COW token rewards; ranked on Dune by gas per trade, batches, and volume.
  - **Intent / solver marketplaces:** UniswapX, 1inch Fusion, Across relayer network, and the Open Intents Framework (OIF) / LI.FI Intent Marketplace (`docs.li.fi`, `docs.openintents.xyz`, checked 2026-12-02).
- **What they do well:** Provide the ultimate ground truth—live economic competition with real capital at risk, real settlement, and real slashing/bonding incentives.
- **Where they stop:**
  - **Protocol-specific.** CoW's solver competition only measures CoW batch auctions under CoW's objective function; Across only measures Across fills. Results do not generalize across protocols or chains.
  - **Live production is an expensive test environment.** Testing a new routing algorithm by deploying a bonded solver into live auctions risks real capital loss, reverts, and slashing.
  - **Relative ranking.** Auction winners depend on who else bid in that block, making it harder to isolate whether *your* code improved or a competitor went offline.
- **What `route-replay` does differently:** Gives solver teams an offline, deterministic pre-flight simulator with intent-relative scoring (so your score does not shift when competitors change) before risking bonded capital in live auctions.

---

## 4. Existing Analytics & Simulation Vendors

- **Examples:**
  - **ClearTrace (`cleartracedata.com/scorecard`, Edition 3 published September 8, 2026):** Publishes periodic, third-party, SHA-256-hashed DEX aggregator execution scorecards on Ethereum covering quote accuracy, execution slippage, and revert rates over 7-day on-chain windows. Explicitly neutral (operates no router, takes no order flow) and positioned around EU MiCA Article 78 best-execution obligations.
  - **Tenderly (`tenderly.co/pricing`, checked 2026-12-02):** Developer infrastructure platform offering Virtual TestNets (multichain mainnet forks with native bridging, historical replay from any past block, simulation API for CI/CD, gas profiler, and Node RPC). Custom enterprise/usage-based pricing.
- **What they do well:**
  - **ClearTrace** is the closest philosophical peer on neutrality: hashed snapshots, published methodology, explicit post-publication errata, and real production execution measurements on Ethereum.
  - **Tenderly** already owns the hard low-level EVM simulation and multichain fork infrastructure that `route-replay` plans to build on top of Anvil in v0.2.0.
- **Where they stop:**
  - **ClearTrace** is an external *observational* rating of live production aggregators on Ethereum (sampling live endpoints and landed transactions). It is not an open-source replay harness you run locally against a custom strategy branch in CI before merging a PR. (Notably, Edition 3's own errata notes that OpenOcean's endpoint began returning bot challenges to ClearTrace's live sampler—a structural fragility of black-box live endpoint sampling that deterministic local/fork replay avoids.)
  - **Tenderly** is a general-purpose EVM simulation primitive, not a swap-routing benchmark. It simulates transactions, but it does not define swap-intent schemas, compute routing surplus/`MinOut` disqualification, rank strategies, or host a routing leaderboard. (In fact, Tenderly or Alchemy is a potential *infrastructure backend* for `route-replay`, not strictly a zero-sum competitor.)
- **What `route-replay` does differently:** Combines an open-source, developer-first CI regression tool (`diff --fail-on-regression`) with a deterministic, intent-level scoring standard.

---

## Summary Comparison

| Dimension | In-House Rigs | Dune / Orderflow.art / LlamaSwap | Solver Competitions (CoW / OIF) | ClearTrace | Tenderly | **route-replay** |
| --- | --- | --- | --- | --- | --- | --- |
| **Same fixed intents across routers** | Only internally | No (landed traffic mix) | Only within one protocol | Live sampling window | N/A (general sim) | **Yes** |
| **Pre-merge CI regression gate** | Yes (bespoke) | No (post-hoc / live) | No (live auctions) | No (periodic rating) | Primitive only | **Yes (`diff`)** |
| **Neutral / externally verifiable** | No | Partially (LlamaSwap takes rev-share) | Protocol-specific | **Yes** (hashed editions) | Infrastructure | **Yes** (MIT + signed) |
| **Real on-chain / fork execution today** | Usually yes | **Yes** (landed) | **Yes** (live) | **Yes** (live) | **Yes** (forks) | **Not yet** (v0.2.0 roadmap) |
| **Multi-chain cross-chain focus** | Varies | Partial | Partial (OIF/Across) | Ethereum (Ed. 3) | **Yes** | **Target** (v0.1.0–v0.2.0) |
