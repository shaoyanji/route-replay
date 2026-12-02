import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Disqualified } from "@/components/disqualified";
import { FormulaPanel } from "@/components/formula-panel";
import { LeaderboardTable } from "@/components/leaderboard-table";
import { ButtonLink, Container, EmptyState, Notice, PageHeader } from "@/components/ui";
import { api, attempt } from "@/lib/api";
import { datasetIds } from "@/lib/data";
import { fmtDateTime, fmtInt, toDate } from "@/lib/format";

export const revalidate = 60;

export async function generateStaticParams() {
  return (await datasetIds()).map((datasetId) => ({ datasetId }));
}

export async function generateMetadata({ params }: PageProps<"/leaderboards/[datasetId]">): Promise<Metadata> {
  const { datasetId } = await params;
  return { title: `Leaderboard: ${decodeURIComponent(datasetId)}` };
}

export default async function LeaderboardPage({ params }: PageProps<"/leaderboards/[datasetId]">) {
  const id = decodeURIComponent((await params).datasetId);
  const res = await attempt(() => api.getLeaderboard(id));
  if (!res.ok && res.error.notFound) notFound();

  if (!res.ok) {
    return (
      <Container className="py-14">
        <Notice tone="error" title="Could not load this leaderboard" action={<ButtonLink href="/leaderboards" variant="secondary">All leaderboards</ButtonLink>}>
          {res.error.message}
        </Notice>
      </Container>
    );
  }

  const lb = res.data;
  const qualified = lb.ranked.filter((e) => e.min_out_violations === 0);
  const disqualified = lb.ranked.filter((e) => e.min_out_violations > 0);
  const lastScored = lb.ranked.reduce<number>((m, e) => Math.max(m, toDate(e.scored_at).getTime()), 0);

  return (
    <Container>
      <PageHeader
        eyebrow={
          <>
            <Link href="/leaderboards" className="hover:text-fg">
              Leaderboards
            </Link>{" "}
            / {lb.dataset.id}
          </>
        }
        title={lb.dataset.name}
        actions={<ButtonLink href={`/submit?dataset=${encodeURIComponent(lb.dataset.id)}`}>Submit to this board</ButtonLink>}
      >
        <p className="num font-mono text-sm">
          {fmtInt(lb.dataset.intent_count)} intents · {lb.ranked.length} strategies
          {lastScored > 0 && <> · last scored {fmtDateTime(new Date(lastScored).toISOString())}</>}
        </p>
      </PageHeader>

      <div className="space-y-8 py-8">
        {disqualified.length > 0 && (
          <p className="text-sm">
            <a href="#disqualified" className="font-medium text-bad underline underline-offset-4">
              {disqualified.length} disqualified {disqualified.length === 1 ? "strategy" : "strategies"} below the ranking ↓
            </a>
          </p>
        )}
        {lb.ranked.length === 0 ? (
          <EmptyState title="Nobody has been scored on this dataset yet" action={<ButtonLink href={`/submit?dataset=${encodeURIComponent(lb.dataset.id)}`}>Be the first</ButtonLink>}>
            The first submission sets the bar. The reference strategies are a good baseline to beat.
          </EmptyState>
        ) : qualified.length === 0 ? (
          <EmptyState title="Every strategy on this board is disqualified">No submission has stayed above MinOut on every intent yet.</EmptyState>
        ) : (
          <LeaderboardTable entries={qualified} caption={`Ranked strategies for ${lb.dataset.name}`} />
        )}
        <Disqualified entries={disqualified} />
        <FormulaPanel formula={lb.formula} />
      </div>
    </Container>
  );
}
