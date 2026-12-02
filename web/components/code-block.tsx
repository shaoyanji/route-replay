"use client";

import { useState } from "react";
import { cx } from "./ui";

export function CodeBlock({ code, label, className, copy = true }: { code: string; label?: string; className?: string; copy?: boolean }) {
  const [copied, setCopied] = useState(false);
  return (
    <figure className={cx("overflow-hidden rounded-lg border border-line bg-sunken", className)}>
      {(label || copy) && (
        <figcaption className="flex h-9 items-center justify-between border-b border-line px-3 font-mono text-xs text-faint">
          <span>{label}</span>
          {copy && (
            <button
              type="button"
              className="rounded px-1.5 py-0.5 text-muted hover:text-fg"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(code);
                  setCopied(true);
                  setTimeout(() => setCopied(false), 1500);
                } catch {
                  setCopied(false);
                }
              }}
            >
              <span aria-live="polite">{copied ? "Copied" : "Copy"}</span>
            </button>
          )}
        </figcaption>
      )}
      <pre tabIndex={0} className="relative overflow-x-auto p-4 font-mono text-[0.8125rem] leading-relaxed">
        <code>{code}</code>
      </pre>
    </figure>
  );
}
