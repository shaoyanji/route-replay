# Pricing & Unit Economics

## Positioning Principle

The open-source CLI and Go library (`MIT`) stay free forever. Paying customers do not pay for the scoring formula; they pay for:
1. **Hosted fork-replay infrastructure** (managed Anvil forks + archive RPC across chains, v0.2.0+),
2. **Private, versioned datasets** (their own historical order flow or curated multi-chain stress regimes),
3. **CI regression gating** (hosted GitHub Action, signed scorecards, per-intent diffs, historical retention), and
4. **Compliance and provenance artifacts** (tamper-evident audit bundles for foundations, solver networks, and CASPs).

---

## Tier Structure

| Feature | Free ($0/mo) | Team ($490/mo or $4,900/yr) | Enterprise ($2,500/mo, annual $30k/yr+) |
| --- | --- | --- | --- |
| **Target buyer** | Individual devs, hackathon teams, OSS contributors | Aggregator & solver engineering teams (3–15 engineers) | Large aggregators, market makers, solver networks, chain foundations, CASPs |
| **CLI & Go library (`pkg/routereplay`)** | Full MIT access (local runs unlimited) | Full MIT access | Full MIT access |
| **Public leaderboard submissions** | Unlimited PRs (up to 50 hosted verification runs/mo) | Included | Included |
| **Private datasets** | None | Up to 10 datasets (25 GB storage) | Unlimited datasets (250 GB included) + custom curation |
| **Included quote-replay runs / mo** | 50 (public only) | 500 | 5,000 |
| **Included fork-replay runs / mo (v0.2.0+)** | 0 (run locally with own RPC) | 50 (1,000-intent standard suite) | 300 (or unlimited via BYO archive RPC) |
| **Overage billing** | Hard cap | $0.10 / quote run; $2.50 / fork run (or prepaid packs) | Custom volume tiers or BYO RPC ($0.25 / compute-only fork run) |
| **CI gating (`diff --fail-on-regression`)** | Self-hosted only | Managed GitHub Action + PR comment bot + per-intent diff | Managed or self-hosted VPC runner (code never leaves customer infra) |
| **Scorecard retention & signing** | Public board only | 12 months, Ed25519-signed JSON scorecards | 36+ months, signed audit packs, dataset provenance certs |
| **Seats & access** | 1 | Up to 5 seats | Unlimited seats, SSO/SAML, RBAC |
| **Support & SLA** | GitHub Issues | Shared Slack channel, next-business-day response | Dedicated Slack, 99.9% hosted runner SLA, DPA |

### Why These Price Points

- **$0 Free** removes friction for the open-source wedge and public leaderboard. Hard-capping hosted verification at 50 public quote runs/month bounds abuse without hurting legitimate contributors.
- **$490/month Team** sits below typical enterprise procurement thresholds (can go on an engineering credit card) while reflecting that the buyer is a commercial routing team, not a hobbyist. One prevented `MinOut` revert incident or 1 day of saved senior-engineer time writing an internal Anvil replay script exceeds $490.
- **$2,500/month Enterprise** ($30k/year floor) is required to support custom dataset curation, VPC/self-hosted runner deployments (critical for proprietary market makers who refuse to upload router code), and foundation/CASP audit packs.

---

## Unit-Economics Model

There are **two distinct execution workloads** in `route-replay`, and their unit economics differ by roughly two orders of magnitude:
1. **Pure-Go quote replay (v0.0.1 / v0.1.0):** evaluates `Strategy.Quote` in memory without an EVM fork.
2. **Fork-based replay (v0.2.0+):** replays intents against historical Anvil forks backed by archive RPC to measure real gas, reverts, and price impact.

### Published Infrastructure Rates Used

| Component | Rate | Source & Date |
| --- | --- | --- |
| AWS Fargate (Linux/x86, `us-east-1`) — vCPU | $0.04048 / vCPU-hour | AWS Fargate list price (cited in ControlPlane worked model, Nov 2026) |
| AWS Fargate (Linux/x86, `us-east-1`) — Memory | $0.004445 / GB-hour | AWS Fargate list price (Nov 2026; 1-min minimum billing) |
| Amazon S3 Standard (`us-east-1`) — Storage | $0.023 / GB-month | AWS S3 list price (Nov 2026) |
| Amazon S3 Standard — Requests | $0.005 / 1,000 PUT; $0.0004 / 1,000 GET | AWS S3 list price (Nov 2026) |
| AWS NAT Gateway — Data processing | $0.045 / GB processed | AWS list price (Nov 2026) |
| GitHub Actions Linux 2-core (x64) *(comparison)* | $0.006 / minute | GitHub Actions runner pricing docs (checked Dec 2026) |
| Alchemy Pay-As-You-Go Archive RPC | $0.50 / 1M CU (≤300M CU); $0.45 / 1M CU (>300M CU) | Alchemy pricing page (checked Dec 2026) |

### Measured Inputs from This Repository

- `BenchmarkRun/intents=10000` (Intel Xeon, Go 1.23+, measured 2026-12-02): **11.51 ms** (~1.15 µs/intent) for an in-memory reference strategy.
- `BenchmarkCompute/results=10000` (measured 2026-12-02): **9.12 ms**.
- `testdata/intents.json`: **4,962 bytes** for 8 intents = **~620 bytes/intent** uncompressed JSON.

### Flagged Assumptions to Validate

Every non-measured input below is an assumption that must be benchmarked once real venue adapters (v0.1.0) and Anvil fork replay (v0.2.0) exist:

| Input | Assumed Value | Status |
| --- | --- | --- |
| Real customer router quote latency (pure-Go, 4-way concurrency, 10k intents) | 5 ms/intent → 12.5 s compute + 47.5 s container overhead = **60 s wall time** on 2 vCPU / 4 GB | `[ASSUMPTION — validate]` |
| Compressed artifact size per quote run (report JSON + markdown + per-intent log) | **0.5 MB** retained 12 months | `[ASSUMPTION — validate]` |
| Standard fork-replay CI suite size | **1,000 intents** across **200 distinct historical blocks** | `[ASSUMPTION — validate]` |
| Archive RPC calls per fork-replay run (base case, block-cached) | 200 blocks × 75 calls/block = **15,000 calls** at **26 CU/call** = **0.39M CU** | `[ASSUMPTION — validate]` |
| Archive RPC calls per fork-replay run (heavy case, 1,000 uncached blocks + traces) | 1,000 blocks × 100 calls × 40 CU = **4.0M CU** | `[ASSUMPTION — validate]` |
| Fork-replay compute duration (1,000 intents on 4 vCPU / 8 GB Fargate) | **15 minutes** (0.9 s/intent incl. RPC fetch) | `[ASSUMPTION — validate]` |
| Compressed artifact size per fork run | **10 MB** retained 12 months | `[ASSUMPTION — validate]` |
| Fixed allocated overhead per Team org (shared control plane, DB, Stripe 2.9%+$0.30 = $14.51, support) | **$35 / month** | `[ASSUMPTION — validate]` |
| Fixed allocated overhead per Enterprise org (dedicated support, dataset curation amortized, invoicing) | **$350 / month** | `[ASSUMPTION — validate]` |

---

### Cost Per Replay Run (Arithmetic)

#### Workload A: Pure-Go Quote Replay (10,000 intents, 1-minute Fargate task on 2 vCPU / 4 GB)

- **Compute (vCPU):** `2 × $0.04048 × (1 / 60) = $0.001349`
- **Compute (RAM):** `4 × $0.004445 × (1 / 60) = $0.000296`
- **Storage (0.5 MB × 12 mo):** `0.0005 GB × 12 × $0.023 = $0.000138`
- **S3 requests (1 PUT + 5 GET):** `$0.000005 + $0.000002 = $0.000007`
- **Raw variable cost:** **$0.0018 / run** (vs. **$0.0062 / run** on GitHub Actions 2-core Linux).
- **Conservative loaded cost (5× buffer for container pull retries, logs, egress):** **$0.01 / run**.

#### Workload B: Anvil Fork Replay (1,000 intents, 15-minute Fargate task on 4 vCPU / 8 GB)

**Base case (200 distinct blocks, state cached per block):**
- **Archive RPC:** `0.39M CU × $0.50 / 1M CU = $0.1950`
- **Compute (vCPU):** `4 × $0.04048 × (15 / 60) = $0.0405`
- **Compute (RAM):** `8 × $0.004445 × (15 / 60) = $0.0089`
- **Storage (10 MB × 12 mo):** `0.01 GB × 12 × $0.023 = $0.0028`
- **NAT / RPC egress (~0.2 GB):** `0.2 × $0.045 = $0.0090`
- **Total base-case cost:** **$0.2562 ≈ $0.26 / run**.

**Heavy case (1,000 uncached distinct blocks, trace-heavy, 4.0M CU, 30-min task):**
- **Archive RPC:** `4.0M CU × $0.50 / 1M CU = $2.0000`
- **Compute (vCPU + RAM, 30 min):** `$0.0810 + $0.0178 = $0.0988`
- **Storage + NAT (~0.5 GB):** `$0.0028 + $0.0225 = $0.0253`
- **Total heavy-case cost:** **$2.1241** — rounded with 20% retry buffer to **$2.60 / run**.

*Key takeaway from the arithmetic:* Archive RPC is **75%–90% of fork-replay COGS**. Compute and S3 storage are minor. Caching historical block state locally across runs on shared public datasets (and offering BYO Archive RPC on Enterprise) is the single highest-leverage margin optimization.

---

### Gross Margin & Unprofitable Run Volume by Tier

| Metric | Free ($0/mo) | Team ($490/mo) | Enterprise ($2,500/mo) |
| --- | --- | --- | --- |
| **Fixed allocated overhead / org / mo** | ~$0.10 (shared DB) | $35.00 | $350.00 |
| **Variable COGS at included cap (base-case fork)** | 50 quote × $0.01 = **$0.50** | 500 quote ($5.00) + 50 fork ($13.00) = **$18.00** | 5,000 quote ($50.00) + 300 fork ($78.00) = **$128.00** |
| **Total COGS at included cap (base case)** | $0.60 | $53.00 | $478.00 |
| **Gross Margin (base case)** | N/A (CAC) | **89.2%** | **80.9%** |
| **Total COGS at included cap (heavy-case fork @ $2.60)** | $0.60 | $35 + $5 + $130 = **$170.00** | $350 + $50 + $780 = **$1,180.00** |
| **Gross Margin (heavy case)** | N/A | **65.3%** | **52.8%** |
| **Unprofitable volume if uncapped — Quote runs ($0.01)** | Run 1 | `($490 − $35) / $0.01` = **45,500 runs/mo** | `($2,500 − $350) / $0.01` = **215,000 runs/mo** |
| **Unprofitable volume if uncapped — Base fork ($0.26)** | Run 1 | `($490 − $35) / $0.26` = **1,750 runs/mo** (~58/day) | `($2,500 − $350) / $0.26` = **8,269 runs/mo** (~275/day) |
| **Unprofitable volume if uncapped — Heavy fork ($2.60)** | Run 1 | `($490 − $35) / $2.60` = **175 runs/mo** (~6/day) | `($2,500 − $350) / $2.60` = **827 runs/mo** (~28/day) |
| **Unprofitable volume — Enterprise BYO RPC ($0.06/run)** | N/A | N/A | `($2,500 − $350) / $0.06` = **35,833 runs/mo** |

### Pricing Guardrails Derived from This Model

1. **Never offer "unlimited hosted fork runs" on Team.** A single active CI repo running 10 heavy fork runs/day (300/month) turns a $490/mo Team account cash-negative (`$35 + $780 = $815 COGS`). Hard-cap included fork runs at 50/month and bill overages at $2.50/run (which breaks even even on heavy runs and yields 90% margin on base runs).
2. **Require BYO Archive RPC for high-volume Enterprise.** Pushing RPC cost onto the customer's existing archive node (which market makers and aggregators already pay for) raises Enterprise gross margin above 85% regardless of CI volume.
3. **Cache block state aggressively on curated datasets.** When multiple customers replay the same curated historical dataset, serving state from a self-hosted shared state snapshot eliminates repeat Alchemy CU charges entirely.
