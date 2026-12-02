// Fixture-backed implementation of ApiAdapter. Runs are stateless: the run id
// encodes when it was created and what was submitted, so polling survives a
// page reload and the same id always resolves to the same scorecard.

import type { ApiAdapter, Run, RunStatus, Scorecard, SubmissionRequest } from "../api";
import { ApiError } from "../errors";
import { composite } from "../score";
import { determinismHazards } from "../validate";
import { DATASETS, hash, LEADERBOARDS, MOCK_ME } from "./fixtures";

export const MOCK_SESSION_KEY = "rr.mock.signed-in";

const QUEUED_MS = 2500;
const RUNNING_MS = 7000;

const isBrowser = typeof window !== "undefined";

function delay<T>(value: T): Promise<T> {
  if (!isBrowser) return Promise.resolve(value);
  return new Promise((r) => setTimeout(() => r(value), 250 + Math.random() * 300));
}

type Outcome = "ok" | "nondeterministic" | "violates";

interface RunToken {
  t: number;
  n: string;
  d: string;
  o: Outcome;
}

const b64 = {
  enc: (s: string) => btoa(String.fromCharCode(...new TextEncoder().encode(s))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, ""),
  dec: (s: string) => new TextDecoder().decode(Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0))),
};

export function mockRunId(tok: RunToken): string {
  return `run_mock_${b64.enc(JSON.stringify(tok))}`;
}

function parseRunId(id: string): RunToken | null {
  if (!id.startsWith("run_mock_")) return null;
  try {
    const tok = JSON.parse(b64.dec(id.slice("run_mock_".length))) as RunToken;
    return typeof tok.t === "number" && typeof tok.n === "string" && typeof tok.d === "string" ? tok : null;
  } catch {
    return null;
  }
}

function outcomeFor(req: SubmissionRequest): Outcome {
  if (req.source.kind === "inline" && determinismHazards(req.source.go_source).length > 0) return "nondeterministic";
  if (/slippage|below-min/i.test(req.name)) return "violates";
  return "ok";
}

function scorecardFor(tok: RunToken): Scorecard {
  const intents = DATASETS.find((d) => d.id === tok.d)?.intent_count ?? 8;
  const h = hash(`${tok.n}/${tok.d}`);
  const r = (shift: number, mod: number) => ((h >>> shift) % mod) / mod;
  const fill_rate = Math.round((0.9 + r(0, 101) * 0.1) * 1000) / 1000;
  const filled = Math.round(intents * fill_rate);
  const violations = tok.o === "violates" ? Math.max(1, Math.round(intents * 0.04)) : 0;
  const m = {
    strategy: tok.n,
    intents,
    filled,
    errored: intents - filled,
    fill_rate: filled / intents,
    min_out_violations: violations,
    surplus_bps: Math.round((12 + r(4, 97) * 58) * 10) / 10,
    shortfall_bps: violations ? 18.6 : 0,
    latency_ms_p50: Math.round(260 + r(8, 89) * 900),
    latency_ms_p95: 0,
    mean_gas_units: Math.round(140000 + r(12, 83) * 300000),
    mean_fee_bps: Math.round((10 + r(16, 79) * 35) * 10) / 10,
    score: 0,
  };
  m.latency_ms_p95 = Math.round(m.latency_ms_p50 * 2.4);
  m.score = composite(m);
  return m;
}

export const mockAdapter: ApiAdapter = {
  async listDatasets() {
    return delay({ datasets: DATASETS });
  },

  async getLeaderboard(id) {
    const lb = Object.hasOwn(LEADERBOARDS, id) ? LEADERBOARDS[id] : undefined;
    if (!lb) throw new ApiError(`dataset ${id} not found`, 404);
    return delay(lb);
  },

  async createSubmission(req) {
    if (!DATASETS.some((d) => d.id === req.dataset_id)) throw new ApiError(`dataset ${req.dataset_id} not found`, 422);
    const tok: RunToken = { t: Date.now(), n: req.name, d: req.dataset_id, o: outcomeFor(req) };
    const run_id = mockRunId(tok);
    return delay({ id: `sub_${hash(run_id).toString(36)}`, status: "queued" as RunStatus, run_id });
  },

  async getRun(id) {
    const tok = parseRunId(id);
    if (!tok) throw new ApiError(`run ${id} not found`, 404);
    const age = Date.now() - tok.t;
    let run: Run;
    if (age < QUEUED_MS) run = { id, status: "queued" };
    else if (age < RUNNING_MS) run = { id, status: "running" };
    else if (tok.o === "nondeterministic")
      run = {
        id,
        status: "failed",
        error:
          "determinism check failed: two replays of intent i-003 returned different amount_out. Quote must be a pure function of the intent: no wall clock, no randomness, no call-order state.",
      };
    else run = { id, status: "succeeded", scorecard: scorecardFor(tok) };
    return delay(run);
  },

  async getMe() {
    const signedIn = isBrowser && window.localStorage.getItem(MOCK_SESSION_KEY) === "1";
    if (!signedIn) throw new ApiError("not signed in", 401);
    return delay(MOCK_ME);
  },
};
