// Fixture data for the mock adapter. The `sample-8` dataset is the committed
// testdata/intents.json, and its leaderboard is the real output of
// `routereplay run --dataset testdata/intents.json`. Everything else is
// synthetic, generated through the same composite formula so every score on
// screen is consistent with docs/scoring.md.

import type { Dataset, Leaderboard, LeaderboardEntry, Me } from "../api";
import { composite, PRINTED_FORMULA } from "../score";

type Profile = Omit<LeaderboardEntry, "rank" | "score" | "run_id" | "scored_at">;

export function hash(s: string): number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

/** Deterministic value in [-1, 1] for a key. */
const jitter = (key: string) => (hash(key) % 2001) / 1000 - 1;

const hex = (seed: string, len: number) => {
  let out = "";
  let i = 0;
  while (out.length < len) out += hash(`${seed}:${i++}`).toString(16).padStart(8, "0");
  return out.slice(0, len);
};

const runId = (dataset: string, strategy: string) => `run_${hex(`${dataset}/${strategy}`, 20)}`;

function rank(dataset: Dataset, intents: number, rows: Array<Profile & { scored_at: number }>): Leaderboard {
  const scored = rows.map((r) => ({
    ...r,
    score: composite({
      intents,
      filled: r.fill_rate > 0 ? 1 : 0,
      fill_rate: r.fill_rate,
      min_out_violations: r.min_out_violations,
      surplus_bps: r.surplus_bps,
      latency_ms_p50: r.latency_p50,
      mean_fee_bps: r.mean_fee_bps,
      mean_gas_units: r.mean_gas_units,
    }),
  }));
  scored.sort((a, b) => (a.score !== b.score ? b.score - a.score : a.strategy.localeCompare(b.strategy)));
  return {
    dataset: { id: dataset.id, name: dataset.name, intent_count: dataset.intent_count },
    formula: PRINTED_FORMULA,
    ranked: scored.map((r, i) => ({
      rank: i + 1,
      ...r,
      run_id: runId(dataset.id, r.strategy),
      scored_at: new Date(r.scored_at * 1000).toISOString(),
    })),
  };
}

const sample: Dataset = {
  id: "sample-8",
  name: "sample: 8 intents across three pairs",
  chain: "ethereum",
  intent_count: 8,
  window_from: 1764000000,
  window_to: 1764000420,
  sha256: "fbedd0a33a77e24d72419558424ccd96820e135cb818b3b8a2c24b9d6f4f7900",
  created_at: "2026-11-02T09:00:00Z",
};

const sampleScoredAt = Date.parse("2026-11-02T09:04:00Z") / 1000;
const sampleBoard = rank(sample, 8, [
  { strategy: "split", fill_rate: 1, surplus_bps: 60, latency_p50: 610, mean_fee_bps: 25, mean_gas_units: 380000, min_out_violations: 0, shortfall_bps: 0, scored_at: sampleScoredAt },
  { strategy: "greedy", fill_rate: 1, surplus_bps: 25, latency_p50: 420, mean_fee_bps: 45, mean_gas_units: 210000, min_out_violations: 0, shortfall_bps: 0, scored_at: sampleScoredAt },
  { strategy: "naive", fill_rate: 1, surplus_bps: 0, latency_p50: 900, mean_fee_bps: 30, mean_gas_units: 120000, min_out_violations: 0, shortfall_bps: 0, scored_at: sampleScoredAt },
  { strategy: "flaky", fill_rate: 0.75, surplus_bps: 10, latency_p50: 420, mean_fee_bps: 45, mean_gas_units: 210000, min_out_violations: 0, shortfall_bps: 0, scored_at: sampleScoredAt },
  { strategy: "slippage", fill_rate: 1, surplus_bps: 0, latency_p50: 300, mean_fee_bps: 20, mean_gas_units: 150000, min_out_violations: 8, shortfall_bps: 50, scored_at: sampleScoredAt },
]);

interface Trend {
  base: Omit<Profile, "strategy" | "min_out_violations" | "shortfall_bps">;
  /** Per-week drift applied on top of base. */
  drift?: Partial<Record<"surplus_bps" | "latency_p50" | "mean_fee_bps", number>>;
  /** Week index -> violations / shortfall, for strategies that regressed. */
  violations?: Record<number, [number, number]>;
  alwaysViolates?: [number, number];
}

const PROFILES: Record<string, Trend> = {
  kestrel: { base: { fill_rate: 0.982, surplus_bps: 44, latency_p50: 410, mean_fee_bps: 18, mean_gas_units: 262000 }, drift: { surplus_bps: 4, latency_p50: -22 } },
  split: { base: { fill_rate: 0.991, surplus_bps: 52, latency_p50: 640, mean_fee_bps: 25, mean_gas_units: 380000 } },
  "basin-v2": { base: { fill_rate: 0.963, surplus_bps: 38, latency_p50: 300, mean_fee_bps: 12, mean_gas_units: 194000 }, drift: { surplus_bps: 1.5 } },
  lattice: { base: { fill_rate: 0.934, surplus_bps: 67, latency_p50: 1460, mean_fee_bps: 34, mean_gas_units: 468000 }, violations: { 2: [3, 12.4] } },
  greedy: { base: { fill_rate: 0.996, surplus_bps: 24, latency_p50: 430, mean_fee_bps: 45, mean_gas_units: 210000 } },
  naive: { base: { fill_rate: 1, surplus_bps: 0, latency_p50: 900, mean_fee_bps: 30, mean_gas_units: 120000 } },
  flaky: { base: { fill_rate: 0.75, surplus_bps: 9, latency_p50: 430, mean_fee_bps: 45, mean_gas_units: 210000 } },
  slippage: { base: { fill_rate: 1, surplus_bps: 0, latency_p50: 300, mean_fee_bps: 20, mean_gas_units: 150000 }, alwaysViolates: [41, 50] },
};

const round1 = (n: number) => Math.round(n * 10) / 10;

function weekRows(datasetId: string, week: number, scoredAt: number, names: string[]) {
  return names.map((strategy) => {
    const p = PROFILES[strategy];
    const j = (k: string) => jitter(`${datasetId}/${strategy}/${k}`);
    const v = p.alwaysViolates ?? p.violations?.[week];
    const fill = Math.min(1, Math.max(0, p.base.fill_rate + (p.base.fill_rate < 1 ? j("fill") * 0.008 : 0)));
    return {
      strategy,
      fill_rate: Math.round(fill * 1000) / 1000,
      surplus_bps: Math.max(0, round1(p.base.surplus_bps + (p.drift?.surplus_bps ?? 0) * week + (p.base.surplus_bps ? j("surplus") * 3 : 0))),
      latency_p50: Math.round(p.base.latency_p50 + (p.drift?.latency_p50 ?? 0) * week + j("latency") * 25),
      mean_fee_bps: round1(p.base.mean_fee_bps + (p.drift?.mean_fee_bps ?? 0) * week),
      mean_gas_units: Math.round(p.base.mean_gas_units + j("gas") * 6000),
      min_out_violations: v ? v[0] : 0,
      shortfall_bps: v ? v[1] : 0,
      scored_at: scoredAt + Math.round((j("t") + 1) * 3600 * 5),
    };
  });
}

const WEEKS = [
  { week: 45, from: "2026-11-03", to: "2026-11-09", intents: 4812 },
  { week: 46, from: "2026-11-10", to: "2026-11-16", intents: 5127 },
  { week: 47, from: "2026-11-17", to: "2026-11-23", intents: 4954 },
  { week: 48, from: "2026-11-24", to: "2026-11-30", intents: 5390 },
];

const DAY = 86400;
const secs = (d: string) => Date.parse(`${d}T00:00:00Z`) / 1000;

const weekly = WEEKS.map(({ week, from, to, intents }, i) => {
  const ds: Dataset = {
    id: `univ3-weth-usdc-2026-w${week}`,
    name: `uniswap-v3: WETH/USDC, ${from} to ${to}`,
    chain: "ethereum",
    intent_count: intents,
    window_from: secs(from),
    window_to: secs(to) + DAY - 1,
    sha256: hex(`sha/${week}`, 64),
    created_at: new Date((secs(to) + DAY + 3600 * 6) * 1000).toISOString(),
  };
  const scoredAt = secs(to) + DAY + 3600 * 8;
  return { ds, board: rank(ds, intents, weekRows(ds.id, i, scoredAt, Object.keys(PROFILES))) };
});

const bridge: Dataset = {
  id: "across-usdc-eth-arb-2026-w48",
  name: "across: USDC ethereum→arbitrum, 2026-11-24 to 2026-11-30",
  chain: "arbitrum",
  intent_count: 1206,
  window_from: secs("2026-11-24"),
  window_to: secs("2026-11-30") + DAY - 1,
  sha256: hex("sha/bridge", 64),
  created_at: "2026-12-01T07:30:00Z",
};
const bridgeBoard = rank(
  bridge,
  bridge.intent_count,
  weekRows(bridge.id, 3, secs("2026-12-01") + 3600 * 9, ["kestrel", "split", "basin-v2", "greedy", "naive", "slippage"]).map((r) =>
    r.strategy === "split" ? { ...r, latency_p50: r.latency_p50 + 820, mean_gas_units: r.mean_gas_units + 90000 } : r,
  ),
);

export const DATASETS: Dataset[] = [bridge, ...weekly.map((w) => w.ds).reverse(), sample];

export const LEADERBOARDS: Record<string, Leaderboard> = Object.fromEntries([
  [sample.id, sampleBoard],
  [bridge.id, bridgeBoard],
  ...weekly.map((w) => [w.ds.id, w.board] as const),
]);

export const SAMPLE_DATASET_ID = sample.id;

export const MOCK_ME: Me = {
  org: { id: "org_kestrel", name: "Kestrel Labs" },
  user: { id: "usr_7f3a", email: "routing@kestrel.example" },
  quota: { runs_used: 137, runs_limit: 500, period_end: "2026-12-31T23:59:59Z" },
};
