import type { Metadata } from "next";
import { PricingCards } from "@/components/pricing-cards";
import { Container, PageHeader } from "@/components/ui";
import { FEATURES, TIERS, type Cell } from "@/lib/pricing";

export const metadata: Metadata = { title: "Pricing" };

function CellView({ v }: { v: Cell }) {
  if (v === true) return <><span aria-hidden="true" className="font-mono">✓</span><span className="sr-only">Included</span></>;
  if (v === false) return <><span aria-hidden="true" className="text-faint">—</span><span className="sr-only">Not included</span></>;
  return <span>{v}</span>;
}

export default function PricingPage() {
  return (
    <Container>
      <PageHeader eyebrow="Pricing" title="Same harness, same formula, every tier.">
        <p>A free score and a paid score are the same number. Plans differ in whose flow you measure, how often, and where the harness runs.</p>
      </PageHeader>
      <div className="space-y-16 py-10">
        <PricingCards headingLevel="h2" />
        <section aria-labelledby="compare" className="space-y-4">
          <h2 id="compare" className="text-xl font-semibold tracking-tight">
            Compare plans
          </h2>
          <div role="region" aria-label="Plan comparison" tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
            <table className="w-full min-w-[640px] text-sm">
              <caption className="sr-only">Feature comparison across plans</caption>
              <thead>
                <tr className="border-b border-line text-left">
                  <th scope="col" className="w-2/5 px-4 py-3 font-medium text-muted">
                    Feature
                  </th>
                  {TIERS.map((t) => (
                    <th key={t.id} scope="col" className="px-4 py-3 font-semibold">
                      {t.name}
                    </th>
                  ))}
                </tr>
              </thead>
              {FEATURES.map((g) => (
                <tbody key={g.group}>
                  <tr className="border-b border-line bg-sunken">
                    <th scope="colgroup" colSpan={TIERS.length + 1} className="px-4 py-2 text-left text-xs font-medium uppercase tracking-wider text-faint">
                      {g.group}
                    </th>
                  </tr>
                  {g.rows.map((r) => (
                    <tr key={r.feature} className="border-b border-line">
                      <th scope="row" className="px-4 py-2.5 text-left font-normal">
                        {r.feature}
                      </th>
                      {TIERS.map((t) => (
                        <td key={t.id} className="px-4 py-2.5">
                          <CellView v={r.values[t.id]} />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              ))}
            </table>
          </div>
          <p className="text-sm text-muted">Prices in USD, excluding tax. A run is one strategy scored against one dataset.</p>
        </section>
      </div>
    </Container>
  );
}
