import type { Scorecard } from "@/lib/api";
import { fmtBps, fmtGas, fmtInt, fmtMs, fmtPct, fmtScore, fmtSignedBps } from "@/lib/format";
import { SATURATION, WEIGHTS, saturate } from "@/lib/score";
import { cx } from "./ui";

export function ScorecardView({ card }: { card: Scorecard }) {
  const dq = card.min_out_violations > 0;
  const terms = [
    { label: "Fill rate", weight: WEIGHTS.fill, pts: WEIGHTS.fill * card.fill_rate, value: fmtPct(card.fill_rate), detail: `${fmtInt(card.filled)} / ${fmtInt(card.intents)} filled, ${fmtInt(card.errored)} errored` },
    { label: "Surplus over MinOut", weight: WEIGHTS.surplus, pts: WEIGHTS.surplus * saturate(card.surplus_bps, SATURATION.surplusBps), value: fmtSignedBps(card.surplus_bps), detail: `saturates at ${SATURATION.surplusBps} bps` },
    { label: "p50 latency", weight: WEIGHTS.latency, pts: card.fill_rate * WEIGHTS.latency * (1 - saturate(card.latency_ms_p50, SATURATION.latencyMs)), value: fmtMs(card.latency_ms_p50), detail: `p95 ${fmtMs(card.latency_ms_p95)} · saturates at ${SATURATION.latencyMs} ms` },
    { label: "Mean fee", weight: WEIGHTS.fee, pts: card.fill_rate * WEIGHTS.fee * (1 - saturate(card.mean_fee_bps, SATURATION.feeBps)), value: fmtBps(card.mean_fee_bps), detail: `saturates at ${SATURATION.feeBps} bps` },
    { label: "Mean gas", weight: WEIGHTS.gas, pts: card.fill_rate * WEIGHTS.gas * (1 - saturate(card.mean_gas_units, SATURATION.gasUnits)), value: fmtGas(card.mean_gas_units), detail: "saturates at 500k units" },
  ];

  return (
    <div className="space-y-4">
      <div className={cx("rounded-lg border p-5", dq ? "border-2 border-bad bg-bad-bg" : "border-line bg-surface")}>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-sm text-muted">{card.strategy}</p>
            <p className={cx("num font-mono text-5xl font-semibold tracking-tight", dq && "text-bad")}>{fmtScore(card.score)}</p>
            <p className="text-sm text-muted">composite score, out of 100</p>
          </div>
          {dq && (
            <p role="alert" className="max-w-sm text-sm text-bad">
              <strong>Disqualified.</strong> {fmtInt(card.min_out_violations)} quote{card.min_out_violations === 1 ? "" : "s"} fell below MinOut (mean shortfall{" "}
              {fmtBps(card.shortfall_bps)}). Those routes revert on chain, so the score is zero regardless of the terms below.
            </p>
          )}
        </div>
      </div>
      <div role="region" aria-label="Score breakdown" tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
        <table className="w-full min-w-[560px] text-sm">
          <caption className="sr-only">How each term contributes to the score</caption>
          <thead>
            <tr className="border-b border-line text-left text-xs uppercase tracking-wider text-faint">
              <th scope="col" className="px-4 py-2.5 font-medium">Term</th>
              <th scope="col" className="px-3 py-2.5 text-right font-medium">Measured</th>
              <th scope="col" className="px-3 py-2.5 text-right font-medium">Points</th>
              <th scope="col" className="px-4 py-2.5 font-medium">Notes</th>
            </tr>
          </thead>
          <tbody>
            {terms.map((t) => (
              <tr key={t.label} className="border-b border-line last:border-0">
                <th scope="row" className="px-4 py-2.5 text-left font-medium">
                  {t.label}
                </th>
                <td className="num px-3 py-2.5 text-right font-mono">{t.value}</td>
                <td className={cx("num px-3 py-2.5 text-right font-mono", dq && "text-faint line-through")}>
                  {t.pts.toFixed(2)} <span className="text-faint">/ {t.weight}</span>
                </td>
                <td className="px-4 py-2.5 text-muted">{t.detail}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
