import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { composite, SATURATION, WEIGHTS } from "./score.ts";

const base = { intents: 8, filled: 8, fill_rate: 1, min_out_violations: 0 };

test("reproduces the demo leaderboard from the Go harness", () => {
  const cases: Array<[string, number, Parameters<typeof composite>[0]]> = [
    ["split", 77.13, { ...base, surplus_bps: 60, latency_ms_p50: 610, mean_fee_bps: 25, mean_gas_units: 380000 }],
    ["greedy", 67.75, { ...base, surplus_bps: 25, latency_ms_p50: 420, mean_fee_bps: 45, mean_gas_units: 210000 }],
    ["naive", 59.05, { ...base, surplus_bps: 0, latency_ms_p50: 900, mean_fee_bps: 30, mean_gas_units: 120000 }],
    ["flaky", 48.19, { ...base, filled: 6, fill_rate: 0.75, surplus_bps: 10, latency_ms_p50: 420, mean_fee_bps: 45, mean_gas_units: 210000 }],
    ["slippage", 0, { ...base, min_out_violations: 8, surplus_bps: 0, latency_ms_p50: 300, mean_fee_bps: 20, mean_gas_units: 150000 }],
  ];
  for (const [name, want, input] of cases) {
    assert.equal(composite(input), want, name);
  }
});

test("a strategy that fills nothing scores zero, not thirty", () => {
  assert.equal(
    composite({ ...base, filled: 0, fill_rate: 0, surplus_bps: 0, latency_ms_p50: 1, mean_fee_bps: 0, mean_gas_units: 0 }),
    0,
  );
});

test("weights and saturation points match docs/scoring.md", () => {
  const doc = readFileSync(fileURLToPath(new URL("../../docs/scoring.md", import.meta.url)), "utf8");
  const block = doc.split("## The composite")[1]?.split("```")[1] ?? "";
  assert.match(block, new RegExp(`${WEIGHTS.fill} × fill rate`));
  assert.match(block, new RegExp(`${WEIGHTS.surplus} × saturate\\(surplus_bps, ${SATURATION.surplusBps}\\)`));
  assert.match(block, new RegExp(`${WEIGHTS.latency} × \\(1 − saturate\\(p50_latency_ms, ${SATURATION.latencyMs}\\)\\)`));
  assert.match(block, new RegExp(`${WEIGHTS.fee} × \\(1 − saturate\\(mean_fee_bps, ${SATURATION.feeBps}\\)\\)`));
  assert.match(block, new RegExp(`${WEIGHTS.gas} × \\(1 − saturate\\(mean_gas_units, 500_000\\)\\)`));
  assert.equal(SATURATION.gasUnits, 500_000);
  assert.match(doc, /if any filled quote has amount_out < min_out: score = 0/);
});
