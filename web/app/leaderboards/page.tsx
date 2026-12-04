import type { Metadata } from "next";
import Link from "next/link";
import { Container, EmptyState, Notice, PageHeader } from "@/components/ui";
import { api, attempt } from "@/lib/api";
import { fmtDate, fmtInt, shortHash } from "@/lib/format";

export const metadata: Metadata = { title: "Leaderboards" };
export const revalidate = 60;

export default async function LeaderboardsPage() {
  const res = await attempt(() => api.listDatasets());
  return (
    <Container>
      <PageHeader eyebrow="Leaderboards" title="One leaderboard per dataset.">
        <p>
          A score means nothing without the flow it was measured on. Each dataset is a fixed set of historical intents, pinned by its SHA-256, and every
          strategy on its board was replayed against exactly those intents.
        </p>
      </PageHeader>
      <div className="py-8">
        {!res.ok ? (
          <Notice tone="error" title="Could not load datasets">
            <p>{res.error.message}</p>
            <p className="mt-1">The page will retry on the next request. If the API is down, the CLI still works offline.</p>
          </Notice>
        ) : res.data.datasets.length === 0 ? (
          <EmptyState title="No datasets published yet">
            Once a dataset is published its leaderboard appears here. Until then, run the harness locally against <code className="font-mono">testdata/intents.json</code>.
          </EmptyState>
        ) : (
          <ul className="divide-y divide-line overflow-hidden rounded-lg border border-line bg-surface">
            {res.data.datasets.map((d) => (
              <li key={d.id}>
                <Link href={`/leaderboards/${encodeURIComponent(d.id)}`} className="group grid gap-2 px-5 py-4 hover:bg-sunken/60 sm:grid-cols-[1fr_auto] sm:items-center">
                  <div className="min-w-0">
                    <p className="truncate font-medium group-hover:underline group-hover:underline-offset-4">{d.name}</p>
                    <p className="mt-0.5 font-mono text-xs text-faint">
                      {d.id} · sha256 {shortHash(d.sha256)}
                    </p>
                  </div>
                  <dl className="num flex flex-wrap gap-x-6 gap-y-1 font-mono text-xs text-muted sm:justify-end">
                    <div className="flex gap-1.5"><dt className="text-faint">chain</dt><dd>{d.chain}</dd></div>
                    <div className="flex gap-1.5"><dt className="text-faint">intents</dt><dd>{fmtInt(d.intent_count)}</dd></div>
                    <div className="flex gap-1.5"><dt className="text-faint">window</dt><dd>{fmtDate(d.window_from)} – {fmtDate(d.window_to)}</dd></div>
                  </dl>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Container>
  );
}
