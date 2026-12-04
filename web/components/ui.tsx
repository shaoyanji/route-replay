import Link from "next/link";
import type { ComponentProps, ReactNode } from "react";

export function cx(...parts: Array<string | false | null | undefined>) {
  return parts.filter(Boolean).join(" ");
}

export function Container({ className, ...props }: ComponentProps<"div">) {
  return <div className={cx("mx-auto w-full max-w-6xl px-4 sm:px-6", className)} {...props} />;
}

export function PageHeader({ eyebrow, title, children, actions }: { eyebrow?: ReactNode; title: ReactNode; children?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="flex flex-col gap-4 border-b border-line pb-8 pt-10 sm:flex-row sm:items-end sm:justify-between sm:pt-14">
      <div className="max-w-3xl space-y-3">
        {eyebrow && <p className="font-mono text-xs uppercase tracking-wider text-faint">{eyebrow}</p>}
        <h1 className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">{title}</h1>
        {children && <div className="text-pretty text-muted">{children}</div>}
      </div>
      {actions && <div className="flex shrink-0 gap-2">{actions}</div>}
    </div>
  );
}

const buttonBase =
  "inline-flex items-center justify-center gap-2 rounded-md px-3.5 h-9 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50";
const variants = {
  primary: "bg-fg text-bg hover:bg-fg/85",
  secondary: "border border-line-strong bg-surface text-fg hover:border-fg/40",
  ghost: "text-muted hover:text-fg",
};
export type ButtonVariant = keyof typeof variants;

export function Button({ variant = "primary", className, ...props }: ComponentProps<"button"> & { variant?: ButtonVariant }) {
  return <button className={cx(buttonBase, variants[variant], className)} {...props} />;
}

export function ButtonLink({ variant = "primary", className, href, ...props }: ComponentProps<typeof Link> & { variant?: ButtonVariant }) {
  return <Link href={href} className={cx(buttonBase, variants[variant], className)} {...props} />;
}

export function Card({ className, ...props }: ComponentProps<"section">) {
  return <section className={cx("rounded-lg border border-line bg-surface", className)} {...props} />;
}

export function Notice({ tone = "neutral", title, children, action }: { tone?: "neutral" | "error" | "warn"; title: ReactNode; children?: ReactNode; action?: ReactNode }) {
  const tones = {
    neutral: "border-line bg-surface",
    error: "border-bad-line bg-bad-bg",
    warn: "border-warn/40 bg-warn-bg",
  };
  return (
    <div role={tone === "error" ? "alert" : undefined} className={cx("rounded-lg border p-5", tones[tone])}>
      <p className={cx("font-medium", tone === "error" && "text-bad", tone === "warn" && "text-warn")}>{title}</p>
      {children && <div className="mt-1.5 text-sm text-muted">{children}</div>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}

export function EmptyState({ title, children, action }: { title: ReactNode; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="rounded-lg border border-dashed border-line-strong px-6 py-12 text-center">
      <p className="font-medium">{title}</p>
      {children && <div className="mx-auto mt-2 max-w-md text-sm text-muted">{children}</div>}
      {action && <div className="mt-5 flex justify-center">{action}</div>}
    </div>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cx("animate-pulse rounded bg-line/70", className)} />;
}

export function Stat({ label, value, hint }: { label: ReactNode; value: ReactNode; hint?: ReactNode }) {
  return (
    <div className="space-y-1">
      <dt className="text-xs uppercase tracking-wider text-faint">{label}</dt>
      <dd className="num font-mono text-lg">{value}</dd>
      {hint && <dd className="text-xs text-muted">{hint}</dd>}
    </div>
  );
}

export function SectionHeading({ id, eyebrow, title, children }: { id?: string; eyebrow?: string; title: ReactNode; children?: ReactNode }) {
  return (
    <div className="max-w-3xl space-y-3">
      {eyebrow && <p className="font-mono text-xs uppercase tracking-wider text-faint">{eyebrow}</p>}
      <h2 id={id} className="text-2xl font-semibold tracking-tight text-balance sm:text-3xl">
        {title}
      </h2>
      {children && <div className="text-pretty text-muted">{children}</div>}
    </div>
  );
}
