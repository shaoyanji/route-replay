# Go-to-Market Plan: First 20 Customers

## Launch Sequence

The sequence is designed to prove neutrality *before* asking anyone to pay. Selling a closed-source benchmark on day one fails because nobody trusts an opaque score.

1. **Phase 1 — Open-source the harness (Weeks 1–2, current v0.0.1 + language-agnostic HTTP adapter).**
   Publish `route-replay` publicly with `routereplay demo`, `docs/scoring.md`, and `routereplay diff --fail-on-regression`. Goal: developers verify the formula and run it locally in under 2 minutes.
2. **Phase 2 — Publish a public leaderboard with reference strategies and a real historical dataset (Weeks 3–6, v0.1.0 + v0.3.0 static board).**
   Ship the first curated, provenance-tagged historical dataset (e.g., 1,000 real Ethereum + Arbitrum + Base intents from a recent 7-day window, with block range and query published). Score the 5 reference strategies plus 2–3 public open-source routers (e.g., Uniswap v3 / Curve / OIF reference adapter) so the board has real baselines—never fake scores for third parties without documenting exact methodology.
3. **Phase 3 — Invite external submissions via PR (Weeks 6–12).**
   Open a GitHub PR submission workflow where any router team submits an adapter, CI runs the harness, and the signed scorecard posts directly to the PR. Target: 10+ submitted strategies from at least 5 distinct external teams, and 2–3 chain foundation or solver-competition organizers citing the leaderboard.
4. **Phase 4 — Convert active teams to paid private datasets and fork CI gating (Months 3–6, v0.2.0 + v0.4.0).**
   Once teams care about their score on the public dataset, they immediately ask two things: *"Can I run this on our own private order flow without publishing it?"* and *"Can we block PRs that regress on real fork execution?"* That is the Team ($490/mo) and Enterprise ($2,500/mo) conversion trigger.

---

## Ranked Acquisition Channels (First 20 Customers)

Ranked by expected conversion efficiency per founder hour, not raw reach.

### 1. Direct founder-to-engineer outreach to aggregator & solver teams (Target: 8–10 of first 20)
- **Why #1:** The buyer universe is small and identifiable on GitHub, Ethereum Magicians, CoW DAO forum, and OIF repositories. Mass marketing wastes time; 50 tailored technical messages reach a meaningful fraction of the entire market.
- **Specific first action:** Build a list of 40 routing/solver engineers who have committed code in the last 90 days to public solver repos (CoW Protocol solvers, Open Intents Framework adapters, Across relayers, DEX aggregator SDKs). Run `route-replay` locally on a small sample of public intents, then send the cold outreach message below offering to wire up a PR for their adapter on the public board.

### 2. Chain foundations & L2 grant/incentive committees (Target: 3–4 of first 20, Enterprise)
- **Why #2:** Foundations running cross-chain liquidity or routing grants (e.g., Arbitrum, Optimism, Base, Scroll, Linea, Starknet ecosystems) have budgets and a direct governance problem: verifying whether funded routers/bridges actually improved execution. One foundation adopting `route-replay` as its grant evaluation harness pulls 5–10 router teams onto the platform automatically.
- **Specific first action:** Identify 10 ecosystem grant leads or interop working-group leads (e.g., Ethereum Foundation interop / OIF contributors and L2 grants councils). Send a 1-page proposal offering to build one free, provenance-signed historical intent dataset for their chain's top 5 swap pairs.

### 3. Routing competitions, hackathons, and solver working groups (Target: 3–4 of first 20)
- **Why #3:** CoW DAO solver forums, Ethereum Magicians (ERC-7683 / ERC-7930 threads), CAKE Working Group, and ETHGlobal DeFi tracks concentrate the exact builders who need a neutral harness immediately.
- **Specific first action:** Post a technical write-up of the scoring formula and hard-zero `MinOut` disqualification rule in the Ethereum Magicians ERC-7683 / OIF discussion and CoW DAO forum, inviting critique of the saturation bounds (`docs/scoring.md`) rather than pitching a product.

### 4. GitHub / technical launch post (Hacker News, X/Twitter DeFi infra, Farcaster `/defi` & `/ethereum`) (Target: 2–3 of first 20)
- **Why #4:** Generates early stars, methodology critiques (which harden the formula), and inbound leads from smaller router teams not on the outreach list.
- **Specific first action:** Publish the launch post below alongside a clean GitHub release (`v0.0.1` or `v0.1.0`) and a live static leaderboard URL.

### 5. CASP / wallet best-execution compliance outreach (Target: 1–2 of first 20, Enterprise — Phase 4+)
- **Why #5:** EU MiCA Article 78 best-execution requirements (effective Dec 2024, transitional period closed Jul 1, 2026) create compliance demand, but sales cycles are longer and require v0.2.0 fork-verified execution + signed audit packs first. Do not lead with this in Month 1.
- **Specific first action:** Once v0.2.0 fork replay ships, reach out to 10 EU-licensed CASPs and wallet routing leads with a sample signed audit pack showing reproducible historical execution records.

---

## Ready-to-Send Launch Post

*Channel: X/Twitter thread or Farcaster `/ethereum` + GitHub Release / Show HN (adapt first line for Show HN: "Show HN: route-replay – deterministic replay harness for cross-chain swap routers").*

> Every DEX and bridge aggregator publishes its own benchmark showing it wins on price. A router that wins on its own benchmark has proven nothing.
>
> We open-sourced `route-replay` (MIT, Go): a neutral, deterministic replay harness that scores cross-chain routing strategies on fixed historical swap intents.
>
> How it works:
> - **Fixed dataset, fixed order.** Intents are sorted by timestamp then ID; all token amounts are decimal strings (`big.Int`), never floats.
> - **Intent-relative metrics.** Every metric—fill rate (40), surplus over `MinOut` (30), p50 latency (15), mean fee (10), mean gas (5)—is computed against the intent alone. Your score does not move when another router submits.
> - **Hard correctness gate.** Any quote below `MinOut` reverts on chain, so a single `MinOut` violation zeroes the score instead of being traded off against surplus.
> - **CI regression gating built in.** Run `routereplay diff --base base.json --head head.json --fail-on-regression` in CI to fail a PR when composite score drops or a new `MinOut` violation appears.
>
> What it does *not* do yet (v0.0.1): it scores quotes without executing on a fork, so gas is self-reported and price impact is not yet modeled. Fork replay against Anvil at each intent's block height is next (v0.2.0). We are explicitly not building a router—just the measurement layer.
>
> Try it locally in 10 seconds:
> ```
> go install github.com/shaoyanji/route-replay/cmd/routereplay@latest
> routereplay demo
> ```
>
> Repo and full scoring derivation (`docs/scoring.md`): https://github.com/shaoyanji/route-replay
>
> If you build a router or solver and disagree with the weights or saturation bounds (100 bps surplus, 2000 ms p50, 100 bps fee, 500k gas), open an issue—the formula is printed in every report specifically so you can argue with it.

---

## Ready-to-Send Cold Outreach Message

*Channel: Direct email, Telegram, or X DM to a routing/solver engineer.*

**Subject:** Regression CI + neutral replay benchmark for [Team Name]'s router

Hi [First Name],

Saw your work on [specific repo / PR / solver, e.g. `oif-aggregator` or CoW solver repo]. Quick question: how are you testing routing changes for regressions before shipping—do you replay historical intents in CI, or mostly check live metrics after deploy?

I built an open-source Go harness called `route-replay` (MIT) that replays a fixed JSON dataset of historical swap intents, scores each strategy on fill rate, surplus over `MinOut`, p50 latency, fee, and gas, and hard-zeroes any route that quotes below `MinOut` (since it reverts on chain). It also has a `diff --fail-on-regression` command designed to block PRs when a routing change degrades score or introduces a `MinOut` violation.

Right now it's v0.0.1 (deterministic quote replay; Anvil fork replay with real gas and price impact is next). We're putting together the first public reference leaderboard on a fixed 1,000-intent Ethereum/L2 dataset.

If you're open to it, I'd like to do two things:
1. Get 10 minutes of blunt feedback on whether our scoring weights and saturation points (`docs/scoring.md`) make sense for how [Team Name] evaluates routes.
2. Offer to write the initial adapter PR if you want to test it against your own internal intent sample (locally—no code or data leaves your machine).

Repo: https://github.com/shaoyanji/route-replay

Worth a quick look?

— Matt
