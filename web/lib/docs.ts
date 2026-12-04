import "server-only";
import { readFileSync } from "node:fs";
import path from "node:path";

// The docs pages render the repo's own markdown at build time, so the site
// cannot drift from docs/scoring.md or the README.
const REPO_ROOT = path.resolve(process.cwd(), "..");
export const REPO_URL = "https://github.com/shaoyanji/route-replay";

export function readRepoFile(rel: string): string {
  return readFileSync(path.join(REPO_ROOT, rel), "utf8");
}

/** The body of a `## Heading` section, up to the next heading of the same or higher level. */
export function section(markdown: string, heading: string): string {
  const lines = markdown.split("\n");
  const start = lines.findIndex((l) => /^#{1,6} /.test(l) && l.replace(/^#+ /, "").trim() === heading);
  if (start < 0) throw new Error(`section "${heading}" not found`);
  const level = lines[start].match(/^#+/)![0].length;
  let inFence = false;
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i++) {
    if (lines[i].startsWith("```")) inFence = !inFence;
    const m = !inFence && lines[i].match(/^(#+) /);
    if (m && m[1].length <= level) {
      end = i;
      break;
    }
  }
  return lines.slice(start + 1, end).join("\n").trim();
}

/** Fenced code blocks in order of appearance. */
export function codeBlocks(markdown: string): string[] {
  return [...markdown.matchAll(/```[^\n]*\n([\s\S]*?)```/g)].map((m) => m[1].replace(/\n$/, ""));
}

const INTERNAL: Record<string, string> = {
  "docs/scoring.md": "/docs/scoring",
  "docs/datasets.md": "/docs/datasets",
};

/** Resolve a link found in a repo markdown file to a site route or a GitHub URL. */
export function resolveRepoLink(href: string, fromFile: string): string {
  if (/^[a-z]+:/i.test(href) || href.startsWith("#")) return href;
  const [p, hash] = href.split("#");
  const rel = path.posix.normalize(path.posix.join(path.posix.dirname(fromFile), p));
  if (INTERNAL[rel]) return INTERNAL[rel] + (hash ? `#${hash}` : "");
  return `${REPO_URL}/blob/master/${rel}${hash ? `#${hash}` : ""}`;
}
