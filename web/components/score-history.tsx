import type { StrategyAppearance } from "@/lib/data";
import { fmtDate, fmtScore, toDate } from "@/lib/format";

// Hand-rolled SVG: a score axis fixed to [0, 100] so the line never lies about scale.
export function ScoreHistoryChart({ points }: { points: StrategyAppearance[] }) {
  const W = 720;
  const H = 220;
  const pad = { l: 36, r: 16, t: 12, b: 28 };
  const sorted = [...points].sort((a, b) => toDate(a.scored_at).getTime() - toDate(b.scored_at).getTime());
  if (sorted.length === 0) return null;
  const t0 = toDate(sorted[0].scored_at).getTime();
  const t1 = toDate(sorted[sorted.length - 1].scored_at).getTime();
  const x = (t: number) => (t1 === t0 ? (W - pad.l - pad.r) / 2 + pad.l : pad.l + ((t - t0) / (t1 - t0)) * (W - pad.l - pad.r));
  const y = (s: number) => pad.t + (1 - s / 100) * (H - pad.t - pad.b);
  const pts = sorted.map((p) => ({ p, cx: x(toDate(p.scored_at).getTime()), cy: y(p.score), dq: p.min_out_violations > 0 }));
  const d = pts.map((q, i) => `${i ? "L" : "M"}${q.cx.toFixed(1)},${q.cy.toFixed(1)}`).join(" ");

  return (
    <figure className="rounded-lg border border-line bg-surface p-4">
      <svg viewBox={`0 0 ${W} ${H}`} className="h-auto w-full" role="img" aria-labelledby="history-title history-desc">
        <title id="history-title">Score history</title>
        <desc id="history-desc">
          {pts.map((q) => `${fmtDate(q.p.scored_at)}: ${fmtScore(q.p.score)}${q.dq ? " (disqualified)" : ""} on ${q.p.dataset.name}`).join("; ")}
        </desc>
        {[0, 25, 50, 75, 100].map((v) => (
          <g key={v}>
            <line x1={pad.l} x2={W - pad.r} y1={y(v)} y2={y(v)} stroke="var(--line)" strokeDasharray={v === 0 ? undefined : "2 4"} />
            <text x={pad.l - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="var(--faint)" fontFamily="var(--font-mono)">
              {v}
            </text>
          </g>
        ))}
        <path d={d} fill="none" stroke="var(--fg)" strokeWidth="1.5" />
        {pts.map((q) => (
          <g key={q.p.run_id}>
            <circle cx={q.cx} cy={q.cy} r={q.dq ? 5 : 3.5} fill={q.dq ? "var(--bad)" : "var(--surface)"} stroke={q.dq ? "var(--bad)" : "var(--fg)"} strokeWidth="1.5" />
          </g>
        ))}
        {[pts[0], pts[pts.length - 1]].filter((q, i, a) => i === 0 || q !== a[0]).map((q, i) => (
          <text key={i} x={q.cx} y={H - 8} textAnchor={i === 0 && pts.length > 1 ? "start" : "end"} fontSize="11" fill="var(--faint)" fontFamily="var(--font-mono)">
            {fmtDate(q.p.scored_at)}
          </text>
        ))}
      </svg>
      <figcaption className="mt-2 flex flex-wrap gap-4 text-xs text-muted">
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="h-2.5 w-2.5 rounded-full border-[1.5px] border-fg" /> scored run
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="h-2.5 w-2.5 rounded-full bg-bad" /> disqualified (MinOut violation, score 0)
        </span>
      </figcaption>
    </figure>
  );
}
