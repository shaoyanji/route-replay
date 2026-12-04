import type { SubmissionRequest } from "./api";

export const REFERENCE_STRATEGIES = ["naive", "greedy", "split", "flaky", "slippage"];
export const MAX_SOURCE_BYTES = 256 * 1024;

/** Patterns that make Quote depend on something other than the intent. Shared by the form warning and the mock run outcome. */
export function determinismHazards(src: string): string[] {
  const out: string[] = [];
  if (/"time"/.test(src) || /\btime\.Now\(/.test(src))
    out.push("This file uses the time package. Quote must not depend on the wall clock, or the determinism check will fail the run.");
  if (/"(math\/rand(\/v2)?|crypto\/rand)"/.test(src) || /\brand\./.test(src))
    out.push("This file uses a random source. Quote must return the same output for the same intent every time.");
  return out;
}

export interface SubmitForm {
  name: string;
  dataset_id: string;
  kind: "git" | "inline";
  git_url: string;
  commit: string;
  go_source: string;
}

export type FieldErrors = Partial<Record<keyof SubmitForm, string>>;

export function validate(f: SubmitForm): { errors: FieldErrors; warnings: string[]; request?: SubmissionRequest } {
  const errors: FieldErrors = {};
  const warnings: string[] = [];
  const name = f.name.trim();

  if (!name) errors.name = "Give the strategy a name. It is how the leaderboard refers to it.";
  else if (!/^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$/.test(name))
    errors.name = "Use 1–40 lowercase letters, digits or hyphens, starting and ending with a letter or digit.";
  else if (REFERENCE_STRATEGIES.includes(name)) errors.name = `"${name}" is a reference strategy. Pick a name of your own.`;

  if (!f.dataset_id) errors.dataset_id = "Choose the dataset to replay against.";

  if (f.kind === "git") {
    const url = f.git_url.trim();
    if (!url) errors.git_url = "Paste the repository URL.";
    else if (!/^(https:\/\/[^\s/]+\.[^\s/]+\/\S+|git@[^\s:]+:\S+)$/.test(url))
      errors.git_url = "Use an https:// clone URL or git@host:org/repo form.";
    const commit = f.commit.trim().toLowerCase();
    if (!commit) errors.commit = "Paste the full commit SHA.";
    else if (/^[0-9a-f]{7,39}$/.test(commit)) errors.commit = "Use the full 40-character SHA. Short SHAs can become ambiguous, and a score must name exact code.";
    else if (!/^[0-9a-f]{40}$/.test(commit)) errors.commit = "A commit SHA is 40 hex characters. Branch and tag names move, so they are not accepted.";
  } else {
    const src = f.go_source;
    const bytes = new TextEncoder().encode(src).length;
    if (!src.trim()) errors.go_source = "Paste the Go file that defines your strategy.";
    else if (bytes > MAX_SOURCE_BYTES) errors.go_source = `Source is ${(bytes / 1024).toFixed(0)} KB; the limit is ${MAX_SOURCE_BYTES / 1024} KB. Submit by git URL instead.`;
    else if (!/^\s*package\s+\w+/m.test(src)) errors.go_source = "Missing a package clause (e.g. `package myrouter`).";
    else if (!/func\s*\([^)]*\)\s*Name\(\)\s*string/.test(src)) errors.go_source = "No `Name() string` method found. A strategy needs Name and Quote.";
    else if (!/func\s*\([^)]*\)\s*Quote\(/.test(src)) errors.go_source = "No `Quote(...)` method found. A strategy needs Name and Quote.";
    else warnings.push(...determinismHazards(src));
  }

  if (Object.keys(errors).length > 0) return { errors, warnings };
  return {
    errors,
    warnings,
    request: {
      name,
      dataset_id: f.dataset_id,
      source: f.kind === "git" ? { kind: "git", git_url: f.git_url.trim(), commit: f.commit.trim().toLowerCase() } : { kind: "inline", go_source: f.go_source },
    },
  };
}
