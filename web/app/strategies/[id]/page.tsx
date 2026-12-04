import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ScoreHistoryChart } from "@/components/score-history";
import { StatusBadge } from "@/components/status-badge";
import { Container, Notice, PageHeader, Stat } from "@/components/ui";
import { loadAllAppearances, strategyIds } from "@/lib/data";
import { fmtBps, fmtDateTime, fmtGas, fmtMs, fmtPct, fmtScore, fmtSignedBps, toDate } from "@/lib/format";

export const revalidate = 60;

export async function generateStaticParams() {
  return (await strategyIds()).map((id) => ({ id }));
}

export async function generateMetadata({ params }: PageProps<"/strategies/[id]">): Promise<Metadata> {
  return { title: `Strategy: ${decodeURIComponent((await params).id)}` };
}

export default async function StrategyPage({ params }: PageProps<"/strategies/[id]">) {
  const id = decodeURIComponent((await params).id);
  const res = await loadAllAppearances();

  if (!res.ok) {
    return (
      <Container className="py-14">
        <Notice tone="error" title={`Could not load history for ${id}`}>
          {res.error.message}
        </Notice>
      </Container>
    );
  }

  const runs = res.data.filter((a) => a.strategy === id).sort((a, b) => toDate(b.scored_at).getTime() - toDate(a.scored_at).getTime());
  if (runs.length === 0) notFound();

  const clean = runs.filter((r) => r.min_out_violations === 0);
  const best = clean.reduce<(typeof runs)[number] | null>((b, r) => (!b || r.score > b.score ? r : b), null);
  const latest = runs[0];
  const dqCount = runs.length - clean.length;

  return (
    <Container>
      <PageHeader eyebrow="Strategy" title={<span className="font-mono">{id}</span>}>
        <p>
          Scored on {runs.length} {runs.length === 1 ? "dataset" : "datasets"}. Scores are comparable across datasets because every term saturates against a
          fixed limit, not against the field.
        </p>
      </PageHeader>

      <div className="space-y-8 py-8">
        <dl className="grid grid-cols-2 gap-6 rounded-lg border border-line bg-surface p-5 sm:grid-cols-4">
          <Stat label="Latest score" value={fmtScore(latest.score)} hint={latest.dataset.name} />
          <Stat label="Best clean score" value={best ? fmtScore(best.score) : "—"} hint={best ? best.dataset.name : "every run disqualified"} />
          <Stat label="Latest rank" value={`#${latest.rank}`} hint={`on ${latest.dataset.id}`} />
          <Stat label="Disqualified runs" value={dqCount} hint={dqCount ? "MinOut violations" : "never quoted below MinOut"} />
        </dl>

        <section aria-labelledby="history" className="space-y-3">
          <h2 id="history" className="font-semibold">
            Score history
          </h2>
          <ScoreHistoryChart points={runs} />
        </section>

        <section aria-labelledby="runs" className="space-y-3">
          <h2 id="runs" className="font-semibold">
            Runs
          </h2>
          <div role="region" aria-label="Runs" tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
            <table className="w-full min-w-[880px] text-sm">
              <caption className="sr-only">Every scored run of {id}, newest first</caption>
              <thead>
                <tr className="border-b border-line text-left text-xs uppercase tracking-wider text-faint">
                  {["Scored", "Dataset", "Rank", "Score", "Fill", "Surplus", "p50", "Fee", "Gas", ""].map((h, i) => (
                    <th key={i} scope="col" className={`px-3 py-2.5 font-medium first:pl-4 ${i >= 2 && i <= 8 ? "text-right" : ""}`}>
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="num font-mono">
                {runs.map((r) => {
                  const dq = r.min_out_violations > 0;
                  return (
                    <tr key={r.run_id} className={`border-b border-line last:border-0 ${dq ? "bg-bad-bg" : ""}`}>
                      <td className="whitespace-nowrap px-3 py-2.5 pl-4 text-muted">{fmtDateTime(r.scored_at)}</td>
                      <th scope="row" className="px-3 py-2.5 text-left font-sans font-normal">
                        <Link href={`/leaderboards/${encodeURIComponent(r.dataset.id)}`} className="underline-offset-4 hover:underline">
                          {r.dataset.name}
                        </Link>
                        <span className="block font-mono text-xs text-faint">{r.run_id}</span>
                      </th>
                      <td className="px-3 py-2.5 text-right text-muted">#{r.rank}</td>
                      <td className={`px-3 py-2.5 text-right font-semibold ${dq ? "text-bad" : ""}`}>{fmtScore(r.score)}</td>
                      <td className="px-3 py-2.5 text-right">{fmtPct(r.fill_rate)}</td>
                      <td className="px-3 py-2.5 text-right">{fmtSignedBps(r.surplus_bps)}</td>
                      <td className="px-3 py-2.5 text-right">{fmtMs(r.latency_p50)}</td>
                      <td className="px-3 py-2.5 text-right">{fmtBps(r.mean_fee_bps)}</td>
                      <td className="px-3 py-2.5 text-right">{fmtGas(r.mean_gas_units)}</td>
                      <td className="px-3 py-2.5 pr-4">
                        {dq ? (
                          <span title={`${r.min_out_violations} violations, mean shortfall ${fmtBps(r.shortfall_bps)}`}>
                            <StatusBadge status="succeeded" disqualified />
                          </span>
                        ) : null}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </Container>
  );
}
