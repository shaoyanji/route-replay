import Link from "next/link";
import { isMock } from "@/lib/api";
import { Wordmark } from "./site-header";

const REPO = "https://github.com/shaoyanji/route-replay";

export function SiteFooter() {
  return (
    <footer className="mt-24 border-t border-line">
      <div className="mx-auto grid max-w-6xl gap-8 px-4 py-10 text-sm sm:px-6 md:grid-cols-[1.5fr_1fr_1fr_1fr]">
        <div className="space-y-3">
          <Wordmark />
          <p className="max-w-xs text-muted">A neutral replay harness for cross-chain swap routing. MIT licensed.</p>
          {isMock && (
            <p className="inline-flex items-center gap-2 rounded border border-line px-2 py-1 font-mono text-xs text-muted">
              <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-warn" />
              Mock API: fixture data, NEXT_PUBLIC_API_BASE unset
            </p>
          )}
        </div>
        <FooterCol title="Product" links={[["/leaderboards", "Leaderboards"], ["/submit", "Submit a router"], ["/pricing", "Pricing"], ["/dashboard", "Dashboard"]]} />
        <FooterCol title="Docs" links={[["/docs/scoring", "How the score works"], ["/docs/datasets", "Dataset format"], ["/docs/submitting", "Submitting a router"]]} />
        <FooterCol title="Source" links={[[REPO, "GitHub"], [`${REPO}/blob/master/ROADMAP.md`, "Roadmap"], [`${REPO}/blob/master/SECURITY.md`, "Security"]]} />
      </div>
    </footer>
  );
}

function FooterCol({ title, links }: { title: string; links: [string, string][] }) {
  return (
    <div>
      <h2 className="mb-3 text-xs font-medium uppercase tracking-wider text-faint">{title}</h2>
      <ul className="space-y-2">
        {links.map(([href, label]) => (
          <li key={href}>
            {href.startsWith("http") ? (
              <a href={href} className="text-muted hover:text-fg">
                {label}
              </a>
            ) : (
              <Link href={href} className="text-muted hover:text-fg">
                {label}
              </Link>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
