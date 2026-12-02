"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { ThemeToggle } from "./theme";

const NAV = [
  { href: "/leaderboards", label: "Leaderboards" },
  { href: "/submit", label: "Submit" },
  { href: "/docs", label: "Docs" },
  { href: "/pricing", label: "Pricing" },
  { href: "/dashboard", label: "Dashboard" },
];

export function Wordmark() {
  return (
    <span className="inline-flex items-center gap-2 font-mono text-[0.95rem] font-semibold tracking-tight">
      <svg aria-hidden="true" viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.6">
        <rect x="1.5" y="1.5" width="17" height="17" rx="3" />
        <path d="M5 13.5h4.5V6.5H15M12.5 4l2.5 2.5L12.5 9" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
      route-replay
    </span>
  );
}

export function SiteHeader() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const isActive = (href: string) => pathname === href || pathname.startsWith(`${href}/`);

  const links = NAV.map((n) => (
    <Link
      key={n.href}
      href={n.href}
      aria-current={isActive(n.href) ? "page" : undefined}
      onClick={() => setOpen(false)}
      className="rounded-md px-2.5 py-1.5 text-sm text-muted hover:text-fg aria-[current=page]:text-fg aria-[current=page]:font-medium"
    >
      {n.label}
    </Link>
  ));

  return (
    <header className="sticky top-0 z-40 border-b border-line bg-bg/90 backdrop-blur supports-[backdrop-filter]:bg-bg/75">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-3 focus:rounded focus:bg-surface focus:px-3 focus:py-1.5 focus:text-sm">
        Skip to content
      </a>
      <div className="mx-auto flex h-14 max-w-6xl items-center gap-4 px-4 sm:px-6">
        <Link href="/" className="rounded-md" aria-label="route-replay home">
          <Wordmark />
        </Link>
        <nav aria-label="Primary" className="ml-auto hidden items-center gap-0.5 md:flex">
          {links}
        </nav>
        <div className="ml-auto flex items-center gap-2 md:ml-2">
          <ThemeToggle />
          <button
            type="button"
            className="inline-flex h-8 items-center rounded-md border border-line px-2.5 text-sm text-muted hover:text-fg md:hidden"
            aria-expanded={open}
            aria-controls="mobile-nav"
            onClick={() => setOpen((o) => !o)}
          >
            {open ? "Close" : "Menu"}
          </button>
        </div>
      </div>
      <nav id="mobile-nav" aria-label="Primary (mobile)" hidden={!open} className="border-t border-line px-2 py-2 md:hidden">
        <div className="flex flex-col">{links}</div>
      </nav>
    </header>
  );
}
