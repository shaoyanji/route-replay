import type { RunStatus } from "@/lib/api";
import { cx } from "./ui";

const STYLES: Record<RunStatus, { label: string; cls: string; dot: string }> = {
  queued: { label: "Queued", cls: "border-line-strong text-muted", dot: "bg-faint" },
  running: { label: "Running", cls: "border-warn/50 text-warn", dot: "bg-warn motion-safe:animate-pulse" },
  succeeded: { label: "Scored", cls: "border-good/40 text-good", dot: "bg-good" },
  failed: { label: "Failed", cls: "border-bad-line text-bad", dot: "bg-bad" },
};

export function StatusBadge({ status, disqualified }: { status: RunStatus; disqualified?: boolean }) {
  const s = disqualified ? { label: "Disqualified", cls: "border-bad-line text-bad bg-bad-bg", dot: "bg-bad" } : STYLES[status];
  return (
    <span className={cx("inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium", s.cls)}>
      <span aria-hidden="true" className={cx("h-1.5 w-1.5 rounded-full", s.dot)} />
      {s.label}
    </span>
  );
}
