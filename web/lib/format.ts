import type { Timestamp } from "./api";

export function toDate(t: Timestamp): Date {
  return typeof t === "number" ? new Date(t * 1000) : new Date(t);
}

const dateFmt = new Intl.DateTimeFormat("en-GB", { day: "2-digit", month: "short", year: "numeric", timeZone: "UTC" });
const dateTimeFmt = new Intl.DateTimeFormat("en-GB", {
  day: "2-digit",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: "UTC",
  hour12: false,
});

export const fmtDate = (t: Timestamp) => dateFmt.format(toDate(t));
export const fmtDateTime = (t: Timestamp) => `${dateTimeFmt.format(toDate(t))} UTC`;
export const fmtScore = (n: number) => n.toFixed(2);
export const fmtPct = (r: number) => `${(r * 100).toFixed(1)}%`;
export const fmtBps = (n: number) => `${n.toFixed(1)} bps`;
export const fmtSignedBps = (n: number) => `${n >= 0 ? "+" : "−"}${Math.abs(n).toFixed(1)} bps`;
export const fmtMs = (n: number) => `${Math.round(n)} ms`;
export const fmtGas = (n: number) => Math.round(n).toLocaleString("en-US");
export const fmtInt = (n: number) => n.toLocaleString("en-US");
export const shortHash = (h: string) => (h.length > 12 ? `${h.slice(0, 12)}…` : h);
