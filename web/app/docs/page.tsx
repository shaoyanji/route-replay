import type { Metadata } from "next";
import Link from "next/link";
import { DOCS } from "@/lib/docs-nav";

export const metadata: Metadata = { title: "Docs" };

const BLURBS: Record<string, string> = {
  "/docs/scoring": "The five metrics, the composite, why each weight is what it is, and why a MinOut violation is a hard zero.",
  "/docs/datasets": "The JSON format for intents, why amounts are strings, what validate rejects, and how to record provenance.",
  "/docs/submitting": "Implement Name() and Quote(), the two determinism rules, and how to submit by git commit or pasted source.",
};

export default function DocsIndex() {
  return (
    <div className="space-y-8">
      <div className="space-y-3">
        <p className="font-mono text-xs uppercase tracking-wider text-faint">Docs</p>
        <h1 className="text-3xl font-semibold tracking-tight">Read the rules before you argue with the ranking.</h1>
        <p className="text-muted">These pages are rendered from the markdown in the repository at build time. If the site and the repo disagree, the repo wins.</p>
      </div>
      <ul className="grid gap-3">
        {DOCS.slice(1).map((d) => (
          <li key={d.href}>
            <Link href={d.href} className="block rounded-lg border border-line bg-surface p-5 hover:border-line-strong">
              <p className="font-medium">{d.label} →</p>
              <p className="mt-1 text-sm text-muted">{BLURBS[d.href]}</p>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
