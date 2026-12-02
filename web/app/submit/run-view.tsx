"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ScorecardView } from "@/components/scorecard";
import { StatusBadge } from "@/components/status-badge";
import { Button, ButtonLink, Notice, Skeleton, cx } from "@/components/ui";
import { api, ApiError, isTerminal, type Run, type RunStatus } from "@/lib/api";
import { fmtDateTime } from "@/lib/format";
import { useSubmissions } from "@/lib/submissions";

const POLL_MS = 1500;
const MAX_BACKOFF_MS = 15000;
const MAX_FAILURES = 6;

type PollState =
  | { kind: "loading" }
  | { kind: "ok"; run: Run; failures: number; lastError?: string }
  | { kind: "not-found" }
  | { kind: "gave-up"; run?: Run; message: string };

const STEPS: { status: RunStatus; label: string }[] = [
  { status: "queued", label: "Queued" },
  { status: "running", label: "Building, checking determinism, replaying" },
  { status: "succeeded", label: "Scored" },
];

export function RunView({ runId }: { runId: string }) {
  const [state, setState] = useState<PollState>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const submissions = useSubmissions();
  const meta = submissions?.find((s) => s.run_id === runId);

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let failures = 0;
    let last: Run | undefined;

    const tick = async () => {
      try {
        const run = await api.getRun(runId);
        if (cancelled) return;
        failures = 0;
        last = run;
        setState({ kind: "ok", run, failures: 0 });
        if (!isTerminal(run.status)) timer = setTimeout(tick, POLL_MS);
      } catch (err) {
        if (cancelled) return;
        const e = err instanceof ApiError ? err : new ApiError(String(err), 0);
        if (e.notFound) return setState({ kind: "not-found" });
        failures += 1;
        if (failures >= MAX_FAILURES) return setState({ kind: "gave-up", run: last, message: e.message });
        setState(last ? { kind: "ok", run: last, failures, lastError: e.message } : { kind: "loading" });
        timer = setTimeout(tick, Math.min(MAX_BACKOFF_MS, POLL_MS * 2 ** failures));
      }
    };
    tick();
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
    };
  }, [runId, attempt]);

  const header = (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0 space-y-1">
        <p className="font-mono text-xs uppercase tracking-wider text-faint">Run</p>
        <p className="break-all font-mono text-sm">{runId}</p>
        {meta && (
          <p className="text-sm text-muted">
            <span className="font-mono text-fg">{meta.name}</span> on{" "}
            <Link href={`/leaderboards/${encodeURIComponent(meta.dataset_id)}`} className="underline underline-offset-4">
              {meta.dataset_id}
            </Link>{" "}
            · {meta.source} · submitted {fmtDateTime(meta.submitted_at)}
          </p>
        )}
      </div>
      <ButtonLink href="/submit" variant="secondary">
        New submission
      </ButtonLink>
    </div>
  );

  if (state.kind === "not-found") {
    return (
      <div className="space-y-6">
        {header}
        <Notice tone="error" title="No run with this id" action={<ButtonLink href="/submit">Submit a router</ButtonLink>}>
          The id may be mistyped, or the run may belong to another organisation.
        </Notice>
      </div>
    );
  }

  if (state.kind === "gave-up") {
    return (
      <div className="space-y-6">
        {header}
        <Notice tone="error" title="Lost contact with the API" action={<Button variant="secondary" onClick={() => { setState({ kind: "loading" }); setAttempt((a) => a + 1); }}>Resume polling</Button>}>
          {state.message}. The run itself is unaffected; it keeps going on the server.
        </Notice>
      </div>
    );
  }

  if (state.kind === "loading") {
    return (
      <div className="space-y-6" aria-busy="true">
        {header}
        <span className="sr-only" role="status">Loading run status…</span>
        <Skeleton className="h-40 w-full" />
      </div>
    );
  }

  const { run } = state;
  const currentIdx = run.status === "failed" ? 1 : STEPS.findIndex((s) => s.status === run.status);

  return (
    <div className="space-y-8">
      {header}

      <section aria-labelledby="progress" className="rounded-lg border border-line bg-surface p-5">
        <div className="flex items-center justify-between gap-4">
          <h2 id="progress" className="font-semibold">
            Status
          </h2>
          <span role="status" aria-live="polite">
            <StatusBadge status={run.status} disqualified={run.scorecard ? run.scorecard.min_out_violations > 0 : false} />
          </span>
        </div>
        <ol className="mt-5 grid gap-3 sm:grid-cols-3">
          {STEPS.map((s, i) => {
            const failedHere = run.status === "failed" && i === currentIdx;
            const done = i < currentIdx || run.status === "succeeded";
            const active = i === currentIdx && !isTerminal(run.status);
            return (
              <li key={s.status} aria-current={active ? "step" : undefined} className="space-y-2">
                <div className={cx("h-1 rounded-full", failedHere ? "bg-bad" : done ? "bg-fg" : active ? "bg-warn motion-safe:animate-pulse" : "bg-line")} />
                <p className={cx("text-sm", failedHere ? "text-bad" : done || active ? "text-fg" : "text-faint")}>
                  {failedHere ? "Failed during build or replay" : s.label}
                </p>
              </li>
            );
          })}
        </ol>
        {state.lastError && (
          <p className="mt-4 text-sm text-warn">
            Status check failed ({state.lastError}). Retrying, attempt {state.failures + 1} of {MAX_FAILURES}.
          </p>
        )}
      </section>

      {run.status === "failed" && (
        <Notice tone="error" title="The run failed and was not scored" action={<ButtonLink href="/submit">Fix and resubmit</ButtonLink>}>
          <p className="font-mono text-xs leading-relaxed">{run.error ?? "No error message was returned."}</p>
          <p className="mt-2">Failed runs do not appear on the leaderboard.</p>
        </Notice>
      )}

      {run.status === "succeeded" &&
        (run.scorecard ? (
          <section aria-labelledby="result" className="space-y-4">
            <h2 id="result" className="font-semibold">
              Scorecard
            </h2>
            <ScorecardView card={run.scorecard} />
            {meta && (
              <ButtonLink href={`/leaderboards/${encodeURIComponent(meta.dataset_id)}`} variant="secondary">
                See where it ranks
              </ButtonLink>
            )}
          </section>
        ) : (
          <Notice tone="warn" title="Scored, but no scorecard was returned">
            The run finished without a scorecard payload. Check the leaderboard, or contact support with the run id.
          </Notice>
        ))}
    </div>
  );
}
