"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Button, Notice, Skeleton, cx } from "@/components/ui";
import { api, ApiError, type Dataset } from "@/lib/api";
import { fmtInt } from "@/lib/format";
import { rememberSubmission } from "@/lib/submissions";
import { validate, type FieldErrors, type SubmitForm as Form } from "@/lib/validate";

const EXAMPLE = `package myrouter

import "github.com/shaoyanji/route-replay/pkg/routereplay"

type MyRouter struct{}

func (MyRouter) Name() string { return "my-router" }

func (MyRouter) Quote(i routereplay.Intent) (routereplay.Quote, error) {
\t// ...
}
`;

type Datasets = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; datasets: Dataset[] };

const inputCls =
  "block w-full rounded-md border border-line-strong bg-surface px-3 py-2 text-sm placeholder:text-faint aria-[invalid=true]:border-bad focus-visible:outline-2";

export function SubmitForm({ initialDataset }: { initialDataset: string }) {
  const router = useRouter();
  const [form, setForm] = useState<Form>({ name: "", dataset_id: initialDataset, kind: "git", git_url: "", commit: "", go_source: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [touched, setTouched] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [datasets, setDatasets] = useState<Datasets>({ status: "loading" });
  const [nonce, setNonce] = useState(0);
  const summaryRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let cancelled = false;
    api.listDatasets().then(
      ({ datasets }) => {
        if (cancelled) return;
        setDatasets({ status: "ready", datasets });
        setForm((f) => (f.dataset_id || datasets.length === 0 ? f : { ...f, dataset_id: datasets[0].id }));
      },
      (e: unknown) => !cancelled && setDatasets({ status: "error", message: e instanceof Error ? e.message : String(e) }),
    );
    return () => {
      cancelled = true;
    };
  }, [nonce]);

  const result = validate(form);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => {
    const next = { ...form, [k]: v };
    setForm(next);
    if (touched) setErrors(validate(next).errors);
  };

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    setTouched(true);
    setSubmitError(null);
    const { errors, request } = validate(form);
    setErrors(errors);
    if (!request) {
      requestAnimationFrame(() => summaryRef.current?.focus());
      return;
    }
    setSubmitting(true);
    try {
      const sub = await api.createSubmission(request);
      rememberSubmission({
        id: sub.id,
        run_id: sub.run_id,
        name: request.name,
        dataset_id: request.dataset_id,
        source:
          request.source.kind === "git"
            ? `${request.source.git_url.replace(/^https:\/\/|\.git$/g, "")} @ ${request.source.commit.slice(0, 7)}`
            : `pasted Go source (${(new TextEncoder().encode(request.source.go_source).length / 1024).toFixed(1)} KB)`,
        submitted_at: new Date().toISOString(),
      });
      router.push(`/submit?run=${encodeURIComponent(sub.run_id)}`);
    } catch (err) {
      setSubmitError(err instanceof ApiError && err.unauthorized ? "You need to be signed in to submit. Sign in from the dashboard and try again." : err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  }

  const errorList = Object.entries(errors) as [keyof Form, string][];

  return (
    <div className="grid grid-cols-1 gap-10 lg:grid-cols-[minmax(0,1fr)_320px]">
      <form noValidate onSubmit={onSubmit} className="space-y-6" aria-describedby="submit-help">
        {errorList.length > 0 && (
          <div ref={summaryRef} tabIndex={-1} role="alert" className="rounded-lg border border-bad-line bg-bad-bg p-4 text-sm">
            <p className="font-medium text-bad">Fix {errorList.length === 1 ? "this" : `these ${errorList.length}`} before submitting:</p>
            <ul className="mt-2 list-disc space-y-1 pl-5">
              {errorList.map(([k, msg]) => (
                <li key={k}>
                  <a href={`#f-${k}`} className="underline underline-offset-2">
                    {msg}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        )}

        <Field id="name" label="Strategy name" error={errors.name} hint="Lowercase, digits and hyphens. Shown on the leaderboard.">
          {(p) => <input {...p} className={cx(inputCls, "font-mono")} autoComplete="off" spellCheck={false} placeholder="kestrel" value={form.name} onChange={(e) => set("name", e.target.value)} />}
        </Field>

        <Field id="dataset_id" label="Dataset" error={errors.dataset_id} hint="Each dataset has its own leaderboard.">
          {(p) =>
            datasets.status === "loading" ? (
              <Skeleton className="h-[38px] w-full" />
            ) : datasets.status === "error" ? (
              <Notice tone="error" title="Could not load datasets" action={<Button type="button" variant="secondary" onClick={() => { setDatasets({ status: "loading" }); setNonce((n) => n + 1); }}>Retry</Button>}>
                {datasets.message}
              </Notice>
            ) : datasets.datasets.length === 0 ? (
              <p className="text-sm text-muted">No datasets are published yet, so there is nothing to score against.</p>
            ) : (
              <select {...p} className={inputCls} value={form.dataset_id} onChange={(e) => set("dataset_id", e.target.value)}>
                <option value="" disabled>
                  Choose a dataset
                </option>
                {datasets.datasets.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name} ({fmtInt(d.intent_count)} intents)
                  </option>
                ))}
              </select>
            )
          }
        </Field>

        <fieldset className="space-y-3">
          <legend className="text-sm font-medium">Source</legend>
          <div className="inline-flex rounded-md border border-line-strong p-0.5">
            {(["git", "inline"] as const).map((k) => (
              <label key={k} className="relative cursor-pointer">
                <input type="radio" name="kind" value={k} checked={form.kind === k} onChange={() => set("kind", k)} className="peer sr-only" />
                <span className="block rounded px-3 py-1.5 text-sm text-muted peer-checked:bg-fg peer-checked:text-bg peer-focus-visible:outline-2 peer-focus-visible:outline-focus">
                  {k === "git" ? "Git URL + commit" : "Paste Go source"}
                </span>
              </label>
            ))}
          </div>
          {form.kind === "git" ? (
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field id="git_url" label="Repository URL" error={errors.git_url}>
                {(p) => <input {...p} type="url" inputMode="url" className={cx(inputCls, "font-mono")} placeholder="https://github.com/you/router.git" spellCheck={false} value={form.git_url} onChange={(e) => set("git_url", e.target.value)} />}
              </Field>
              <Field id="commit" label="Commit SHA" error={errors.commit} hint="Full 40-character SHA.">
                {(p) => <input {...p} className={cx(inputCls, "font-mono")} placeholder="9c41e0b7…" maxLength={40} spellCheck={false} autoComplete="off" value={form.commit} onChange={(e) => set("commit", e.target.value)} />}
              </Field>
            </div>
          ) : (
            <Field id="go_source" label="Go source" error={errors.go_source} hint="One file, up to 256 KB, implementing Name() and Quote().">
              {(p) => <textarea {...p} rows={14} className={cx(inputCls, "font-mono text-[0.8125rem] leading-relaxed")} placeholder={EXAMPLE} spellCheck={false} value={form.go_source} onChange={(e) => set("go_source", e.target.value)} />}
            </Field>
          )}
        </fieldset>

        {result.warnings.length > 0 && (
          <Notice tone="warn" title="Determinism warning">
            <ul className="list-disc space-y-1 pl-5">
              {result.warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
          </Notice>
        )}

        {submitError && (
          <Notice tone="error" title="The submission was not accepted">
            {submitError}
          </Notice>
        )}

        <div className="flex flex-wrap items-center gap-4">
          <Button type="submit" disabled={submitting || datasets.status !== "ready"} aria-disabled={submitting}>
            {submitting ? "Submitting…" : "Submit for scoring"}
          </Button>
          <p id="submit-help" className="text-sm text-muted">
            Uses one run from your monthly quota.
          </p>
        </div>
      </form>

      <aside className="space-y-4 text-sm text-muted lg:border-l lg:border-line lg:pl-8">
        <h2 className="font-semibold text-fg">What happens next</h2>
        <ol className="space-y-3">
          {[
            ["Queued", "Waiting for a replay worker."],
            ["Build + determinism check", "Your code is built and a sample of intents is replayed twice. Different output for the same intent fails the run."],
            ["Replay", "Every intent in the dataset, in timestamp order."],
            ["Scored", "The scorecard and the formula that produced it."],
          ].map(([t, d], i) => (
            <li key={t} className="flex gap-3">
              <span className="num font-mono text-faint">{i + 1}</span>
              <span>
                <span className="font-medium text-fg">{t}.</span> {d}
              </span>
            </li>
          ))}
        </ol>
        <p>
          New to the interface?{" "}
          <Link href="/docs/submitting" className="text-accent underline underline-offset-4">
            Read the submission rules
          </Link>
          .
        </p>
      </aside>
    </div>
  );
}

function Field({
  id,
  label,
  hint,
  error,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  children: (p: { id: string; name: string; "aria-invalid": boolean; "aria-describedby"?: string }) => ReactNode;
}) {
  const uid = useId();
  const hintId = hint && !error ? `${uid}-hint` : undefined;
  const errId = error ? `${uid}-err` : undefined;
  const fid = `f-${id}`;
  return (
    <div className="space-y-1.5">
      <label htmlFor={fid} className="block text-sm font-medium">
        {label}
      </label>
      {children({ id: fid, name: id, "aria-invalid": Boolean(error), "aria-describedby": [errId, hintId].filter(Boolean).join(" ") || undefined })}
      {error ? (
        <p id={errId} className="text-sm text-bad">
          {error}
        </p>
      ) : (
        hint && (
          <p id={hintId} className="text-xs text-faint">
            {hint}
          </p>
        )
      )}
    </div>
  );
}
