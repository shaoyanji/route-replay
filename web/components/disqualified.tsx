import Link from "next/link";
import type { LeaderboardEntry } from "@/lib/api";
import { fmtBps, fmtInt } from "@/lib/format";

export function Disqualified({ entries, id = "disqualified" }: { entries: LeaderboardEntry[]; id?: string }) {
  if (entries.length === 0) return null;
  return (
    <section aria-labelledby={id} className="overflow-hidden rounded-lg border-2 border-bad bg-bad-bg">
      <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-bad-line px-5 py-4">
        <h2 id={id} className="flex items-center gap-2 font-semibold text-bad">
          <svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8">
            <circle cx="8" cy="8" r="6.5" />
            <path d="M3.5 12.5l9-9" />
          </svg>
          Disqualified: {entries.length} {entries.length === 1 ? "strategy" : "strategies"} quoted below MinOut
        </h2>
        <p className="text-sm text-bad">Score forced to 0.00</p>
      </div>
      <p className="px-5 pt-4 text-sm">
        A quote below the intent&apos;s minimum output does not fill at a worse price. It reverts on chain, and the user pays gas for nothing. That is a correctness
        failure, so no amount of surplus buys the score back.
      </p>
      <ul className="divide-y divide-bad-line px-5 pb-2 pt-2">
        {entries.map((e) => (
          <li key={e.strategy} className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 py-3">
            <Link href={`/strategies/${encodeURIComponent(e.strategy)}`} className="font-mono font-semibold underline-offset-4 hover:underline">
              {e.strategy}
            </Link>
            <span className="num font-mono text-sm">
              {fmtInt(e.min_out_violations)} violation{e.min_out_violations === 1 ? "" : "s"} · mean shortfall {fmtBps(e.shortfall_bps)}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
