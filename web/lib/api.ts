// Typed client for the route-replay API. The shapes below mirror the shared
// contract exactly; do not add fields the backend does not send.
//
// NEXT_PUBLIC_API_BASE set   -> live adapter, talks to `${base}/v1/...`
// NEXT_PUBLIC_API_BASE unset -> mock adapter, served from lib/mock fixtures

import { ApiError } from "./errors";
import { mockAdapter } from "./mock/adapter";

export { ApiError };

/** Unix seconds (as in the dataset file) or an RFC 3339 string. */
export type Timestamp = number | string;

export interface Dataset {
  id: string;
  name: string;
  chain: string;
  intent_count: number;
  window_from: Timestamp;
  window_to: Timestamp;
  sha256: string;
  created_at: Timestamp;
}

export interface LeaderboardEntry {
  rank: number;
  strategy: string;
  score: number;
  fill_rate: number;
  surplus_bps: number;
  latency_p50: number;
  mean_fee_bps: number;
  mean_gas_units: number;
  min_out_violations: number;
  shortfall_bps: number;
  run_id: string;
  scored_at: Timestamp;
}

export interface Leaderboard {
  dataset: Pick<Dataset, "id" | "name" | "intent_count">;
  formula: string;
  ranked: LeaderboardEntry[];
}

/** One strategy's scorecard, as emitted by `routereplay run --json` (score.Metrics). */
export interface Scorecard {
  strategy: string;
  intents: number;
  filled: number;
  errored: number;
  fill_rate: number;
  min_out_violations: number;
  surplus_bps: number;
  shortfall_bps: number;
  latency_ms_p50: number;
  latency_ms_p95: number;
  mean_gas_units: number;
  mean_fee_bps: number;
  score: number;
}

export type RunStatus = "queued" | "running" | "succeeded" | "failed";

export interface Run {
  id: string;
  status: RunStatus;
  error?: string;
  scorecard?: Scorecard;
}

export type SubmissionSource =
  | { kind: "git"; git_url: string; commit: string }
  | { kind: "inline"; go_source: string };

export interface SubmissionRequest {
  name: string;
  dataset_id: string;
  source: SubmissionSource;
}

export interface Submission {
  id: string;
  status: RunStatus;
  run_id: string;
}

export interface Me {
  org: { id: string; name: string };
  user: { id: string; email: string };
  quota: { runs_used: number; runs_limit: number; period_end: Timestamp };
}

export interface ApiAdapter {
  listDatasets(): Promise<{ datasets: Dataset[] }>;
  getLeaderboard(datasetId: string): Promise<Leaderboard>;
  createSubmission(req: SubmissionRequest): Promise<Submission>;
  getRun(id: string): Promise<Run>;
  getMe(): Promise<Me>;
}

const TERMINAL: ReadonlySet<RunStatus> = new Set(["succeeded", "failed"]);
export const isTerminal = (s: RunStatus) => TERMINAL.has(s);

export function liveAdapter(base: string): ApiAdapter {
  const root = base.replace(/\/+$/, "");

  async function request<T>(path: string, init?: RequestInit): Promise<T> {
    let res: Response;
    try {
      res = await fetch(`${root}${path}`, {
        ...init,
        credentials: "include",
        cache: "no-store",
        headers: { accept: "application/json", ...(init?.body ? { "content-type": "application/json" } : {}), ...init?.headers },
      });
    } catch (err) {
      throw new ApiError(`Could not reach ${root}: ${err instanceof Error ? err.message : String(err)}`, 0);
    }
    if (!res.ok) {
      let message = `${res.status} ${res.statusText}`.trim();
      try {
        const body: unknown = await res.json();
        if (body && typeof body === "object" && "error" in body && typeof body.error === "string") {
          message = body.error;
        }
      } catch {
        // non-JSON error body; keep the status line
      }
      throw new ApiError(message, res.status);
    }
    return (await res.json()) as T;
  }

  const seg = encodeURIComponent;
  return {
    listDatasets: () => request("/v1/datasets"),
    getLeaderboard: (id) => request(`/v1/leaderboards/${seg(id)}`),
    createSubmission: (req) => request("/v1/submissions", { method: "POST", body: JSON.stringify(req) }),
    getRun: (id) => request(`/v1/runs/${seg(id)}`),
    getMe: () => request("/v1/me"),
  };
}

export const API_BASE = process.env.NEXT_PUBLIC_API_BASE?.trim() || "";
export const isMock = API_BASE === "";

export const api: ApiAdapter = isMock ? mockAdapter : liveAdapter(API_BASE);

export type Result<T> = { ok: true; data: T } | { ok: false; error: ApiError };

/** For server components: turn a thrown ApiError into a value so pages can render an error state. */
export async function attempt<T>(fn: () => Promise<T>): Promise<Result<T>> {
  try {
    return { ok: true, data: await fn() };
  } catch (err) {
    const error = err instanceof ApiError ? err : new ApiError(err instanceof Error ? err.message : String(err), 0);
    return { ok: false, error };
  }
}
