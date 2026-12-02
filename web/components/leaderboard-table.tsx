"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import type { LeaderboardEntry } from "@/lib/api";
import { fmtBps, fmtGas, fmtMs, fmtPct, fmtScore, fmtSignedBps } from "@/lib/format";
import { cx } from "./ui";

type Key = "rank" | "strategy" | "score" | "fill_rate" | "surplus_bps" | "latency_p50" | "mean_fee_bps" | "mean_gas_units";
type Dir = "asc" | "desc";

interface Column {
  key: Key;
  label: string;
  /** Direction that puts the best value first. */
  best: Dir;
  numeric: boolean;
  hint?: string;
  render: (e: LeaderboardEntry) => string;
}

const COLUMNS: Column[] = [
  { key: "rank", label: "#", best: "asc", numeric: true, render: (e) => String(e.rank) },
  { key: "strategy", label: "Strategy", best: "asc", numeric: false, render: (e) => e.strategy },
  { key: "score", label: "Score", best: "desc", numeric: true, hint: "0–100", render: (e) => fmtScore(e.score) },
  { key: "fill_rate", label: "Fill", best: "desc", numeric: true, render: (e) => fmtPct(e.fill_rate) },
  { key: "surplus_bps", label: "Surplus", best: "desc", numeric: true, hint: "over MinOut", render: (e) => fmtSignedBps(e.surplus_bps) },
  { key: "latency_p50", label: "p50 latency", best: "asc", numeric: true, render: (e) => fmtMs(e.latency_p50) },
  { key: "mean_fee_bps", label: "Fee", best: "asc", numeric: true, render: (e) => fmtBps(e.mean_fee_bps) },
  { key: "mean_gas_units", label: "Gas", best: "asc", numeric: true, render: (e) => fmtGas(e.mean_gas_units) },
];

export function LeaderboardTable({ entries, caption, linkStrategies = true }: { entries: LeaderboardEntry[]; caption: string; linkStrategies?: boolean }) {
  const [sort, setSort] = useState<{ key: Key; dir: Dir }>({ key: "rank", dir: "asc" });

  const rows = useMemo(() => {
    const sorted = [...entries].sort((a, b) => {
      const av = a[sort.key];
      const bv = b[sort.key];
      const c = typeof av === "number" && typeof bv === "number" ? av - bv : String(av).localeCompare(String(bv));
      return c !== 0 ? c : a.rank - b.rank;
    });
    return sort.dir === "asc" ? sorted : sorted.reverse();
  }, [entries, sort]);

  const best = useMemo(() => {
    const out: Partial<Record<Key, number>> = {};
    if (entries.length < 2) return out;
    for (const c of COLUMNS) {
      if (!c.numeric || c.key === "rank") continue;
      const vals = entries.map((e) => e[c.key] as number);
      out[c.key] = c.best === "desc" ? Math.max(...vals) : Math.min(...vals);
    }
    return out;
  }, [entries]);

  const toggle = (c: Column) =>
    setSort((s) => (s.key === c.key ? { key: c.key, dir: s.dir === "asc" ? "desc" : "asc" } : { key: c.key, dir: c.best }));

  return (
    <div role="region" aria-label={caption} tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
      <table className="w-full min-w-[720px] border-collapse text-sm">
        <caption className="sr-only">{caption}. Column headers are buttons that sort the table.</caption>
        <thead>
          <tr className="border-b border-line text-left">
            {COLUMNS.map((c) => {
              const active = sort.key === c.key;
              return (
                <th
                  key={c.key}
                  scope="col"
                  aria-sort={active ? (sort.dir === "asc" ? "ascending" : "descending") : "none"}
                  className={cx("whitespace-nowrap px-3 py-2.5 font-medium first:pl-4 last:pr-4", c.numeric && c.key !== "rank" && "text-right")}
                >
                  <button
                    type="button"
                    onClick={() => toggle(c)}
                    className={cx(
                      "inline-flex items-center gap-1 rounded text-xs uppercase tracking-wider",
                      active ? "text-fg" : "text-faint hover:text-muted",
                      c.numeric && c.key !== "rank" && "flex-row-reverse",
                    )}
                  >
                    {c.label}
                    <span aria-hidden="true" className={cx("font-mono text-[0.65rem]", !active && "opacity-0")}>
                      {active && sort.dir === "asc" ? "▲" : "▼"}
                    </span>
                  </button>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {rows.map((e) => (
            <tr key={e.strategy} className="border-b border-line last:border-0 hover:bg-sunken/60">
              {COLUMNS.map((c) => {
                if (c.key === "strategy") {
                  return (
                    <th key={c.key} scope="row" className="px-3 py-2.5 text-left font-mono font-medium">
                      {linkStrategies ? (
                        <Link href={`/strategies/${encodeURIComponent(e.strategy)}`} className="underline-offset-4 hover:underline">
                          {e.strategy}
                        </Link>
                      ) : (
                        e.strategy
                      )}
                    </th>
                  );
                }
                const isBest = best[c.key] !== undefined && e[c.key] === best[c.key];
                return (
                  <td
                    key={c.key}
                    className={cx(
                      "num whitespace-nowrap px-3 py-2.5 font-mono first:pl-4 last:pr-4",
                      c.key === "rank" ? "text-faint" : "text-right",
                      c.key === "score" && "font-semibold",
                      isBest && c.key !== "score" && "text-good",
                    )}
                  >
                    {c.render(e)}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
