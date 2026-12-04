"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { StatusBadge } from "@/components/status-badge";
import { Button, ButtonLink, Card, EmptyState, Notice, PageHeader, Skeleton, cx } from "@/components/ui";
import { api, isMock, isTerminal, type Me, type Run } from "@/lib/api";
import { fmtDate, fmtDateTime, fmtInt, fmtScore } from "@/lib/format";
import { tierForRunsLimit } from "@/lib/pricing";
import { useSession } from "@/lib/session";
import { useSubmissions, type StoredSubmission } from "@/lib/submissions";

export function Dashboard() {
  const { session, signIn, signOut, refresh, loginUrl } = useSession();

  if (session.status === "loading") {
    return (
      <div aria-busy="true" className="space-y-6 py-14">
        <span className="sr-only" role="status">Loading your session…</span>
        <Skeleton className="h-9 w-1/2" />
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          <Skeleton className="h-36" />
          <Skeleton className="h-36 md:col-span-2" />
        </div>
        <Skeleton className="h-64" />
      </div>
    );
  }

  if (session.status === "error") {
    return (
      <div className="py-14">
        <Notice tone="error" title="Could not load your account" action={<Button variant="secondary" onClick={refresh}>Try again</Button>}>
          {session.error.message}
        </Notice>
      </div>
    );
  }

  if (session.status === "signed-out") {
    return (
      <div className="mx-auto max-w-md py-20">
        <Card className="p-6">
          <h1 className="text-xl font-semibold">Sign in to see your dashboard</h1>
          <p className="mt-2 text-sm text-muted">Your plan, quota, and every run your organisation has submitted. Public leaderboards never need an account.</p>
          <div className="mt-6 flex flex-wrap gap-3">
            {isMock ? (
              <Button onClick={signIn}>Sign in as demo org</Button>
            ) : loginUrl ? (
              <Button onClick={signIn}>Sign in</Button>
            ) : (
              <p className="text-sm text-muted">Sign-in is handled by the API host. Set NEXT_PUBLIC_LOGIN_URL to link to it from here.</p>
            )}
            <ButtonLink href="/leaderboards" variant="secondary">
              Browse leaderboards
            </ButtonLink>
          </div>
          {isMock && <p className="mt-4 font-mono text-xs text-faint">Mock session: no credentials, stored in localStorage.</p>}
        </Card>
      </div>
    );
  }

  return <SignedIn me={session.me} onSignOut={signOut} />;
}

function SignedIn({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  const submissions = useSubmissions();
  const tier = tierForRunsLimit(me.quota.runs_limit);
  const pct = me.quota.runs_limit > 0 ? Math.min(100, (me.quota.runs_used / me.quota.runs_limit) * 100) : 0;
  const tone = pct >= 90 ? "bg-bad" : pct >= 75 ? "bg-warn" : "bg-fg";

  return (
    <>
      <PageHeader
        eyebrow={me.org.id}
        title={me.org.name}
        actions={
          <>
            <ButtonLink href="/submit">Submit a router</ButtonLink>
            <Button variant="ghost" onClick={onSignOut}>
              Sign out
            </Button>
          </>
        }
      >
        <p>Signed in as {me.user.email}</p>
      </PageHeader>

      <div className="space-y-10 py-8">
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          <Card aria-labelledby="plan" className="p-5">
            <h2 id="plan" className="text-xs uppercase tracking-wider text-faint">
              Plan
            </h2>
            <p className="mt-2 text-2xl font-semibold">{tier?.name ?? "Custom"}</p>
            <p className="mt-1 text-sm text-muted">{tier ? tier.summary : "A plan outside the published tiers."}</p>
            <Link href="/pricing" className="mt-3 inline-block text-sm text-accent underline underline-offset-4">
              Compare plans
            </Link>
          </Card>
          <Card aria-labelledby="quota" className="p-5 md:col-span-2">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h2 id="quota" className="text-xs uppercase tracking-wider text-faint">
                Runs this period
              </h2>
              <p className="text-sm text-muted">resets {fmtDate(me.quota.period_end)}</p>
            </div>
            <p className="num mt-2 font-mono text-2xl font-semibold">
              {fmtInt(me.quota.runs_used)} <span className="text-base font-normal text-muted">/ {fmtInt(me.quota.runs_limit)}</span>
            </p>
            <div
              role="meter"
              aria-label="Runs used"
              aria-valuemin={0}
              aria-valuemax={me.quota.runs_limit}
              aria-valuenow={me.quota.runs_used}
              aria-valuetext={`${fmtInt(me.quota.runs_used)} of ${fmtInt(me.quota.runs_limit)} runs used`}
              className="mt-4 h-2 overflow-hidden rounded-full bg-line"
            >
              <div className={cx("h-full rounded-full", tone)} style={{ width: `${pct}%` }} />
            </div>
            <p className="mt-2 text-sm text-muted">
              {me.quota.runs_used >= me.quota.runs_limit
                ? "Quota exhausted. New submissions are rejected until the period resets."
                : `${fmtInt(me.quota.runs_limit - me.quota.runs_used)} runs left.`}
            </p>
          </Card>
        </div>

        <RecentRuns submissions={submissions} />
        <RecentSubmissions submissions={submissions} />
      </div>
    </>
  );
}

const RUN_POLL_MS = 2000;

type RunCell = { state: "loading" } | { state: "ok"; run: Run } | { state: "error"; message: string };

function RecentRuns({ submissions }: { submissions: StoredSubmission[] | null }) {
  const recent = submissions?.slice(0, 5) ?? null;
  const [runs, setRuns] = useState<Record<string, RunCell>>({});
  const key = recent?.map((s) => s.run_id).join(",") ?? "";

  useEffect(() => {
    if (!key) return;
    let cancelled = false;
    const timers = new Set<ReturnType<typeof setTimeout>>();
    const poll = (id: string) => {
      api.getRun(id).then(
        (run) => {
          if (cancelled) return;
          setRuns((r) => ({ ...r, [id]: { state: "ok", run } }));
          if (!isTerminal(run.status)) {
            const t = setTimeout(() => {
              timers.delete(t);
              poll(id);
            }, RUN_POLL_MS);
            timers.add(t);
          }
        },
        (e: unknown) => !cancelled && setRuns((r) => ({ ...r, [id]: { state: "error", message: e instanceof Error ? e.message : String(e) } })),
      );
    };
    key.split(",").forEach(poll);
    return () => {
      cancelled = true;
      timers.forEach(clearTimeout);
    };
  }, [key]);

  return (
    <section aria-labelledby="recent-runs" className="space-y-3">
      <h2 id="recent-runs" className="font-semibold">
        Recent runs
      </h2>
      {recent === null ? (
        <Skeleton className="h-48 w-full" />
      ) : recent.length === 0 ? (
        <EmptyState title="No runs yet" action={<ButtonLink href="/submit">Submit a router</ButtonLink>}>
          Runs you submit from this browser show up here with their live status.
        </EmptyState>
      ) : (
        <div role="region" aria-label="Recent runs" tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
          <table className="w-full min-w-[640px] text-sm">
            <caption className="sr-only">Five most recent runs</caption>
            <thead>
              <tr className="border-b border-line text-left text-xs uppercase tracking-wider text-faint">
                <th scope="col" className="px-4 py-2.5 font-medium">Strategy</th>
                <th scope="col" className="px-4 py-2.5 font-medium">Dataset</th>
                <th scope="col" className="px-4 py-2.5 font-medium">Status</th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">Score</th>
                <th scope="col" className="px-4 py-2.5 font-medium"><span className="sr-only">Open</span></th>
              </tr>
            </thead>
            <tbody>
              {recent.map((s) => {
                const cell = runs[s.run_id] ?? { state: "loading" };
                const card = cell.state === "ok" ? cell.run.scorecard : undefined;
                const dq = card ? card.min_out_violations > 0 : false;
                return (
                  <tr key={s.run_id} className="border-b border-line last:border-0">
                    <th scope="row" className="px-4 py-2.5 text-left font-mono font-medium">{s.name}</th>
                    <td className="px-4 py-2.5 font-mono text-xs text-muted">{s.dataset_id}</td>
                    <td className="px-4 py-2.5">
                      {cell.state === "loading" ? (
                        <Skeleton className="h-5 w-20" />
                      ) : cell.state === "error" ? (
                        <span className="text-xs text-bad">{cell.message}</span>
                      ) : (
                        <StatusBadge status={cell.run.status} disqualified={dq} />
                      )}
                    </td>
                    <td className={cx("num px-4 py-2.5 text-right font-mono", dq && "text-bad")}>{card ? fmtScore(card.score) : "—"}</td>
                    <td className="px-4 py-2.5 text-right">
                      <Link href={`/submit?run=${encodeURIComponent(s.run_id)}`} className="text-accent underline underline-offset-4">
                        Open
                      </Link>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function RecentSubmissions({ submissions }: { submissions: StoredSubmission[] | null }) {
  return (
    <section aria-labelledby="recent-subs" className="space-y-3">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="recent-subs" className="font-semibold">
          Recent submissions
        </h2>
        <p className="text-xs text-faint">Submissions made from this browser{isMock ? ", plus demo history" : ""}.</p>
      </div>
      {submissions === null ? (
        <Skeleton className="h-40 w-full" />
      ) : submissions.length === 0 ? (
        <EmptyState title="Nothing submitted from this browser">Submit a router and it appears here with the exact source it was built from.</EmptyState>
      ) : (
        <ul className="divide-y divide-line rounded-lg border border-line bg-surface">
          {submissions.slice(0, 10).map((s) => (
            <li key={s.id} className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 px-4 py-3 text-sm">
              <span className="min-w-0">
                <span className="font-mono font-medium">{s.name}</span>
                <span className="ml-2 break-all font-mono text-xs text-muted">{s.source}</span>
              </span>
              <span className="text-xs text-faint">
                {s.dataset_id} · {fmtDateTime(s.submitted_at)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
