import Link from "next/link";
import { formatPrice, TIERS } from "@/lib/pricing";
import { cx } from "./ui";

export function PricingCards({ headingLevel = "h3" }: { headingLevel?: "h2" | "h3" }) {
  const H = headingLevel;
  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
      {TIERS.map((t) => {
        const featured = t.id === "team";
        return (
          <section
            key={t.id}
            aria-labelledby={`tier-${t.id}`}
            className={cx("flex flex-col rounded-lg border bg-surface p-6", featured ? "border-fg" : "border-line")}
          >
            <div className="flex items-baseline justify-between">
              <H id={`tier-${t.id}`} className="font-semibold">
                {t.name}
              </H>
              {featured && <span className="font-mono text-xs uppercase tracking-wider text-muted">Most teams</span>}
            </div>
            <p className="mt-4">
              <span className="num font-mono text-3xl font-semibold tracking-tight">{formatPrice(t)}</span>{" "}
              <span className="text-sm text-muted">{t.priceNote}</span>
            </p>
            <p className="mt-3 text-sm text-muted">{t.summary}</p>
            <ul className="mt-5 flex-1 space-y-2 text-sm">
              {t.highlights.map((h) => (
                <li key={h} className="flex gap-2">
                  <span aria-hidden="true" className="mt-[0.55em] h-1 w-2 shrink-0 bg-fg" />
                  {h}
                </li>
              ))}
            </ul>
            <Link
              href={t.cta.href}
              className={cx(
                "mt-6 inline-flex h-9 items-center justify-center rounded-md text-sm font-medium",
                featured ? "bg-fg text-bg hover:bg-fg/85" : "border border-line-strong hover:border-fg/40",
              )}
            >
              {t.cta.label}
            </Link>
          </section>
        );
      })}
    </div>
  );
}
