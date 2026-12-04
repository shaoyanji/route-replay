import Link from "next/link";

export function FormulaPanel({ formula, id = "formula" }: { formula: string; id?: string }) {
  return (
    <section aria-labelledby={id} className="rounded-lg border border-line bg-surface">
      <div className="border-b border-line px-5 py-4">
        <h2 id={id} className="font-semibold">
          How the score is computed
        </h2>
        <p className="mt-1 text-sm text-muted">Printed verbatim from the run. Every term is measured against the intent, never against other submissions.</p>
      </div>
      <pre tabIndex={0} className="relative overflow-x-auto bg-sunken px-5 py-4 font-mono text-[0.8125rem] leading-relaxed">
        <code>{formula}</code>
      </pre>
      <div className="space-y-2 px-5 py-4 text-sm text-muted">
        <p>
          Latency, fee and gas are multiplied by fill rate: being fast and cheap on trades you never filled is not a quality. Each term saturates, so no
          single dimension can be gamed past its limit.
        </p>
        <p>
          <Link href="/docs/scoring" className="text-accent underline underline-offset-4">
            Full derivation of every weight and saturation point →
          </Link>
        </p>
      </div>
    </section>
  );
}
