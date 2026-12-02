"use client";

// The contract has no "list my submissions" endpoint, so the UI remembers the
// submissions made from this browser. Run status always comes from
// GET /v1/runs/{id}; only the submission metadata is stored here.

import { useSyncExternalStore } from "react";
import { isMock } from "./api";
import { mockRunId } from "./mock/adapter";

export interface StoredSubmission {
  id: string;
  run_id: string;
  name: string;
  dataset_id: string;
  source: string;
  submitted_at: string;
}

const KEY = "rr.submissions";
const MAX = 50;
const listeners = new Set<() => void>();

const HOUR = 3600_000;
const seed = (hoursAgo: number, name: string, dataset: string, source: string, o: "ok" | "nondeterministic" | "violates"): StoredSubmission => {
  const t = Date.parse("2026-12-01T12:00:00Z") - hoursAgo * HOUR;
  return {
    id: `sub_seed_${name}_${hoursAgo}`,
    run_id: mockRunId({ t, n: name, d: dataset, o }),
    name,
    dataset_id: dataset,
    source,
    submitted_at: new Date(t).toISOString(),
  };
};

// Shown in mock mode only, so the dashboard has history before you submit anything.
const MOCK_SEED: StoredSubmission[] = [
  seed(3, "kestrel", "univ3-weth-usdc-2026-w48", "github.com/kestrel-labs/router @ 9c41e0b", "ok"),
  seed(27, "kestrel-split-hop", "across-usdc-eth-arb-2026-w48", "pasted Go source (4.1 KB)", "nondeterministic"),
  seed(51, "kestrel-tight-slippage", "univ3-weth-usdc-2026-w47", "github.com/kestrel-labs/router @ 2be7f13", "violates"),
  seed(76, "kestrel", "univ3-weth-usdc-2026-w47", "github.com/kestrel-labs/router @ 51aa03d", "ok"),
];

let cache: { raw: string | null; list: StoredSubmission[] } | null = null;

function read(): StoredSubmission[] {
  let raw: string | null = null;
  try {
    raw = window.localStorage.getItem(KEY);
  } catch {
    raw = null;
  }
  if (cache && cache.raw === raw) return cache.list;
  let stored: StoredSubmission[] = [];
  try {
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    if (Array.isArray(parsed)) stored = parsed as StoredSubmission[];
  } catch {
    stored = [];
  }
  const list = (isMock ? [...stored, ...MOCK_SEED] : stored).sort((a, b) => b.submitted_at.localeCompare(a.submitted_at));
  cache = { raw, list };
  return list;
}

export function rememberSubmission(s: StoredSubmission) {
  const own = read().filter((x) => !x.id.startsWith("sub_seed_") && x.id !== s.id);
  try {
    window.localStorage.setItem(KEY, JSON.stringify([s, ...own].slice(0, MAX)));
  } catch {
    // storage full or disabled; the run still exists server-side
  }
  listeners.forEach((l) => l());
}

function subscribe(cb: () => void) {
  listeners.add(cb);
  const onStorage = (e: StorageEvent) => e.key === KEY && cb();
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(cb);
    window.removeEventListener("storage", onStorage);
  };
}

/** null while hydrating (the server cannot see localStorage). */
export function useSubmissions(): StoredSubmission[] | null {
  return useSyncExternalStore(subscribe, read, () => null);
}

export function findSubmission(runId: string): StoredSubmission | undefined {
  return read().find((s) => s.run_id === runId);
}
