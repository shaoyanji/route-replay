# Metrics & Instrumentation

## North-Star Metric

**Weekly Active CI-Gated Organizations (WACO):** the count of distinct organizations that execute at least one `routereplay diff --fail-on-regression` run against a non-demo dataset (≥100 intents) in CI during a rolling 7-day window.

### Why This Metric (and Not Stars or Total Runs)

- **GitHub stars** measure curiosity, not utility. A launch post can produce 300 stars and zero active users.
- **Total replay runs** are easily distorted by one noisy cron job or one local benchmark loop.
- **Public leaderboard submissions** are episodic (a team submits once per quarter).
- **WACO** captures the exact behavior that precedes revenue: a routing team trusting `route-replay` enough to put it in the critical path of shipping code. When a team gates PRs with `diff --fail-on-regression` every week, the next friction they hit—private datasets, fork-verified execution, and signed scorecards—is directly behind the Team ($490/mo) paywall.

### Query (Hosted Control Plane / Managed GitHub Action)

Event emitted on every hosted or Action-wrapped run (`replay_run_completed`):
```json
{
  "event": "replay_run_completed",
  "ts": "2026-12-02T14:22:01Z",
  "org_id": "org_01j...",
  "repo_id": "repo_01j...",
  "command": "diff",
  "fail_on_regression": true,
  "is_ci": true,
  "dataset_hash": "sha256:...",
  "is_demo_dataset": false,
  "intent_count": 1000,
  "mode": "fork",
  "exit_code": 0
}
```

SQL query for WACO:
```sql
SELECT
  date_trunc('week', ts) AS week,
  COUNT(DISTINCT org_id) AS waco
FROM telemetry.replay_run_completed
WHERE command = 'diff'
  AND fail_on_regression = TRUE
  AND is_ci = TRUE
  AND is_demo_dataset = FALSE
  AND intent_count >= 100
  AND ts >= NOW() - INTERVAL '12 weeks'
GROUP BY 1
ORDER BY 1 DESC;
```

*Measurement caveat:* Local runs of the MIT CLI are intentionally telemetry-free (adding phone-home telemetry to an open-source Go binary violates developer trust). WACO therefore measures the hosted runner and the official GitHub Action (`v0.4.0`), supplemented by opt-in self-hosted Enterprise heartbeats.

---

## Funnel: Repo Star to Paid Org

Every conversion rate below is an **unvalidated working hypothesis** (`[ASSUMPTION — validate]`) to be replaced with observed cohorts after Phase 2–4 launch.

| Stage | Definition | Measurement Event / Source | Target Conversion `[ASSUMPTION — validate]` |
| --- | --- | --- | --- |
| **1. Star / Visit** | Developer stars `shaoyanji/route-replay` or clones repo | GitHub API (`stargazers_count`, traffic clones) | Baseline (100%) |
| **2. Local Activation** | Installs binary / imports `pkg/routereplay` | Go module proxy downloads / GitHub release binary downloads | ~25% of stars |
| **3. External Submission** | Opens a PR submitting a non-reference `Strategy` to the public leaderboard OR runs the GitHub Action on a real repo | GitHub PR event with label `leaderboard-submission` OR first `replay_run_completed` (`is_demo_dataset = false`) | ~10% of installs (~2.5% of stars) |
| **4. Weekly CI Habit (WACO)** | Runs `diff --fail-on-regression` in CI in ≥2 consecutive weeks | `replay_run_completed` cohort query | ~40% of Stage 3 (~1.0% of stars) |
| **5. Paid Conversion (Team / Enterprise)** | Upgrades to Team ($490/mo) or signs Enterprise ($2,500/mo) | Stripe `customer.subscription.created` / signed annual order form | ~30% of WACO (~0.3% of stars) |

*Implication for GTM:* At 0.3% star-to-paid conversion, reaching the first 20 paying organizations purely via passive GitHub stars would require ~6,700 stars—unrealistic for a narrow routing-infra niche. That is why `GTM.md` ranks direct engineer outreach and chain foundations above broad social launches: direct outreach enters the funnel at Stage 3.

---

## Three Leading Indicators to Watch Weekly

These three indicators move 2–6 weeks *before* MRR or WACO changes.

### 1. External Leaderboard Submissions & Methodology PRs/Issues (Weekly)

- **Why it matters:** Measures whether real router teams take the benchmark seriously enough to submit code or argue with the formula. Silence is the earliest warning that the wedge is not landing.
- **How to measure (GitHub GraphQL / REST API):**
  ```sh
  gh api search/issues \
    -f q="repo:shaoyanji/route-replay is:pr label:leaderboard-submission created:>=$(date -d '7 days ago' +%Y-%m-%d)" \
    --jq '.total_count'
  ```
  Track alongside weekly distinct external authors commenting on `docs/scoring.md` issues.

### 2. Regressions Caught in CI (`exit_code = 1` on `diff --fail-on-regression`)

- **Why it matters:** A CI gate that always passes gets deleted during the next CI speed-up sprint. A CI gate that catches a real `MinOut` violation or surplus drop before merge creates immediate renewal and upgrade proof.
- **How to measure (SQL on `replay_run_completed`):**
  ```sql
  SELECT
    date_trunc('week', ts) AS week,
    COUNT(*) AS regressions_caught,
    COUNT(DISTINCT org_id) AS orgs_saved,
    SUM(CASE WHEN new_min_out_violations > 0 THEN 1 ELSE 0 END) AS min_out_catches
  FROM telemetry.replay_run_completed
  WHERE command = 'diff'
    AND fail_on_regression = TRUE
    AND is_ci = TRUE
    AND is_demo_dataset = FALSE
    AND exit_code = 1
    AND ts >= NOW() - INTERVAL '8 weeks'
  GROUP BY 1
  ORDER BY 1 DESC;
  ```

### 3. Hosted Fork-Run Quota Utilization & RPC Cost per Run (Weekly)

- **Why it matters:** Two-sided leading indicator—high quota utilization (>70% of the 50 included Team fork runs) predicts upgrades or overage expansion, while rising RPC CU per run warns of margin erosion before the AWS/Alchemy invoice arrives (see `PRICING.md`).
- **How to measure (SQL on `replay_run_completed`):**
  ```sql
  SELECT
    org_id,
    COUNT(*) FILTER (WHERE mode = 'fork') AS fork_runs_mtd,
    ROUND(AVG(rpc_cu_used) FILTER (WHERE mode = 'fork')) AS avg_rpc_cu_per_run,
    ROUND(SUM(estimated_cogs_usd), 2) AS total_cogs_usd_mtd
  FROM telemetry.replay_run_completed
  WHERE ts >= date_trunc('month', NOW())
  GROUP BY org_id
  ORDER BY fork_runs_mtd DESC;
  ```
