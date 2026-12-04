// A TypeScript port of internal/score.Composite. docs/scoring.md is the source
// of truth; score.test.ts checks these constants against it and the demo
// scores against the Go harness output.

export const WEIGHTS = {
  fill: 40,
  surplus: 30,
  latency: 15,
  fee: 10,
  gas: 5,
} as const;

export const SATURATION = {
  surplusBps: 100,
  latencyMs: 2000,
  feeBps: 100,
  gasUnits: 500_000,
} as const;

// The formula exactly as `routereplay run` prints it in the markdown report.
export const PRINTED_FORMULA = [
  "40 × fill rate",
  "30 × surplus over MinOut, saturating at 100 bps",
  "15 × p50 latency, saturating at 2000 ms (lower is better)",
  "10 × mean fee, saturating at 100 bps (lower is better)",
  " 5 × mean gas, saturating at 500k units (lower is better)",
  " 0 if any quote falls below the intent's MinOut",
].join("\n");

export interface CompositeInput {
  intents: number;
  filled: number;
  fill_rate: number;
  min_out_violations: number;
  surplus_bps: number;
  latency_ms_p50: number;
  mean_fee_bps: number;
  mean_gas_units: number;
}

export function saturate(x: number, limit: number): number {
  if (limit <= 0) return 0;
  const v = x / limit;
  if (v < 0) return 0;
  if (v > 1) return 1;
  return v;
}

export function composite(m: CompositeInput): number {
  if (m.min_out_violations > 0 || m.intents === 0 || m.filled === 0) return 0;

  const fill = WEIGHTS.fill * m.fill_rate;
  const surplus = WEIGHTS.surplus * saturate(m.surplus_bps, SATURATION.surplusBps);
  const quality =
    m.fill_rate *
    (WEIGHTS.latency * (1 - saturate(m.latency_ms_p50, SATURATION.latencyMs)) +
      WEIGHTS.fee * (1 - saturate(m.mean_fee_bps, SATURATION.feeBps)) +
      WEIGHTS.gas * (1 - saturate(m.mean_gas_units, SATURATION.gasUnits)));

  const total = Math.min(fill + surplus + quality, 100);
  return Math.round(total * 100) / 100;
}
