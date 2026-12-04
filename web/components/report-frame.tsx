import type { Leaderboard } from "@/lib/api";
import { fmtBps, fmtGas, fmtMs, fmtPct, fmtScore, fmtSignedBps } from "@/lib/format";
import { cx } from "./ui";

// A static, screenshot-style render of a routereplay report.
export function ReportFrame({ board, command }: { board: Leaderboard; command: string }) {
  const dq = board.ranked.filter((e) => e.min_out_violations > 0);
  return (
    <figure className="overflow-hidden rounded-xl border border-line-strong bg-surface shadow-[0_1px_0_var(--line),0_24px_48px_-24px_rgb(0_0_0/0.25)]">
      <div className="flex h-10 items-center gap-3 border-b border-line bg-sunken px-4">
        <span aria-hidden="true" className="flex gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-line-strong" />
          <span className="h-2.5 w-2.5 rounded-full bg-line-strong" />
          <span className="h-2.5 w-2.5 rounded-full bg-line-strong" />
        </span>
        <span className="truncate font-mono text-xs text-muted">{command}</span>
      </div>
      <div className="space-y-4 p-4 sm:p-5">
        <p className="font-mono text-xs text-muted">
          <span className="text-fg">{board.dataset.intent_count} intents</span>, {board.ranked.length} strategies scored · {board.dataset.name}
        </p>
        <div tabIndex={0} role="region" aria-label="Sample leaderboard" className="relative -mx-4 overflow-x-auto px-4 sm:-mx-5 sm:px-5">
          <table className="w-full min-w-[600px] font-mono text-[0.8125rem]">
            <caption className="sr-only">Leaderboard for {board.dataset.name}</caption>
            <thead>
              <tr className="border-b border-line text-left text-[0.7rem] uppercase tracking-wider text-faint">
                {["#", "Strategy", "Score", "Fill", "Surplus", "p50", "Fee", "Gas"].map((h, i) => (
                  <th key={h} scope="col" className={cx("py-2 pr-3 font-medium", i > 1 && "text-right")}>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="num">
              {board.ranked.map((e) => {
                const bad = e.min_out_violations > 0;
                return (
                  <tr key={e.strategy} className={cx("border-b border-line last:border-0", bad && "text-bad")}>
                    <td className="py-1.5 pr-3 text-faint">{e.rank}</td>
                    <th scope="row" className="py-1.5 pr-3 text-left font-medium">
                      {e.strategy}
                      {bad && <span className="ml-2 rounded-sm border border-bad-line px-1 text-[0.65rem] uppercase">DQ</span>}
                    </th>
                    <td className="py-1.5 pr-3 text-right font-semibold">{fmtScore(e.score)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtPct(e.fill_rate)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtSignedBps(e.surplus_bps)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtMs(e.latency_p50)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtBps(e.mean_fee_bps)}</td>
                    <td className="py-1.5 text-right">{fmtGas(e.mean_gas_units)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {dq.length > 0 && (
          <div className="rounded-md border border-bad-line bg-bad-bg px-3 py-2.5 font-mono text-xs text-bad">
            <p className="font-semibold uppercase tracking-wider">Disqualified</p>
            {dq.map((e) => (
              <p key={e.strategy} className="mt-1">
                {e.strategy}: {e.min_out_violations} violation(s), mean shortfall {fmtBps(e.shortfall_bps)}. Quoted below MinOut; reverts on chain.
              </p>
            ))}
          </div>
        )}
      </div>
    </figure>
  );
}
