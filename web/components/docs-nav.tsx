"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { DOCS } from "@/lib/docs-nav";


export function DocsNav() {
  const pathname = usePathname().replace(/\/$/, "") || "/";
  return (
    <nav aria-label="Docs" className="md:sticky md:top-20 md:self-start">
      <ul className="relative flex gap-1 overflow-x-auto border-b border-line pb-3 text-sm md:flex-col md:border-0 md:pb-0">
        {DOCS.map((d) => (
          <li key={d.href} className="shrink-0">
            <Link
              href={d.href}
              aria-current={pathname === d.href ? "page" : undefined}
              className="block rounded-md px-2.5 py-1.5 text-muted hover:text-fg aria-[current=page]:bg-sunken aria-[current=page]:font-medium aria-[current=page]:text-fg"
            >
              {d.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
