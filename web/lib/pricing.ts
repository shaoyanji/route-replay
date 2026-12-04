// Every number on /pricing and the landing page comes from here.

export type TierId = "free" | "team" | "enterprise";

export interface Tier {
  id: TierId;
  name: string;
  /** Monthly price in USD; null means "talk to us". */
  priceUsd: number | null;
  priceNote: string;
  /** Scored runs per month; null means unmetered. */
  runsPerMonth: number | null;
  summary: string;
  highlights: string[];
  cta: { label: string; href: string };
}

export const TIERS: Tier[] = [
  {
    id: "free",
    name: "Free",
    priceUsd: 0,
    priceNote: "forever",
    runsPerMonth: 20,
    summary: "Submit to the public leaderboard and get the same scorecard everyone else gets.",
    highlights: ["Public leaderboards", "20 scored runs / month", "Markdown + JSON scorecards", "Community support"],
    cta: { label: "Submit a router", href: "/submit" },
  },
  {
    id: "team",
    name: "Team",
    priceUsd: 490,
    priceNote: "per org / month",
    runsPerMonth: 500,
    summary: "Score against your own order flow and block regressions before they ship.",
    highlights: [
      "Private datasets",
      "500 scored runs / month",
      "CI regression gate (diff --fail-on-regression)",
      "10 seats",
      "Email support, 1 business day",
    ],
    cta: { label: "Start a Team trial", href: "/dashboard" },
  },
  {
    id: "enterprise",
    name: "Enterprise",
    priceUsd: null,
    priceNote: "annual contract",
    runsPerMonth: null,
    summary: "Run the harness inside your own perimeter, on flow that never leaves it.",
    highlights: ["Self-hosted deployment", "Unmetered runs", "SSO (SAML / OIDC)", "99.9% uptime SLA", "Named support engineer"],
    cta: { label: "Contact sales", href: "mailto:sales@route-replay.dev" },
  },
];

export type Cell = boolean | string;

export interface FeatureRow {
  feature: string;
  values: Record<TierId, Cell>;
}

export interface FeatureGroup {
  group: string;
  rows: FeatureRow[];
}

const runs = (id: TierId) => {
  const n = TIERS.find((t) => t.id === id)?.runsPerMonth ?? null;
  return n === null ? "Unmetered" : `${n.toLocaleString("en-US")} / month`;
};

export const FEATURES: FeatureGroup[] = [
  {
    group: "Scoring",
    rows: [
      { feature: "Scored runs", values: { free: runs("free"), team: runs("team"), enterprise: runs("enterprise") } },
      { feature: "Public leaderboards", values: { free: true, team: true, enterprise: true } },
      { feature: "Same formula, printed on every scorecard", values: { free: true, team: true, enterprise: true } },
      { feature: "MinOut hard-zero disqualification", values: { free: true, team: true, enterprise: true } },
      { feature: "Private datasets", values: { free: false, team: "Up to 25", enterprise: "Unlimited" } },
      { feature: "Dataset retention", values: { free: "Public only", team: "12 months", enterprise: "You decide" } },
    ],
  },
  {
    group: "Workflow",
    rows: [
      { feature: "Submit from git URL + commit", values: { free: true, team: true, enterprise: true } },
      { feature: "Submit pasted Go source", values: { free: true, team: true, enterprise: true } },
      { feature: "CI regression gate", values: { free: false, team: true, enterprise: true } },
      { feature: "Scorecard diff history", values: { free: "30 days", team: "12 months", enterprise: "Unlimited" } },
      { feature: "Seats", values: { free: "1", team: "10", enterprise: "Unlimited" } },
    ],
  },
  {
    group: "Operations",
    rows: [
      { feature: "Hosting", values: { free: "Hosted", team: "Hosted", enterprise: "Self-hosted or dedicated" } },
      { feature: "SSO (SAML / OIDC)", values: { free: false, team: false, enterprise: true } },
      { feature: "Uptime SLA", values: { free: false, team: false, enterprise: "99.9%" } },
      { feature: "Support", values: { free: "GitHub issues", team: "Email, 1 business day", enterprise: "Named engineer" } },
    ],
  },
];

export function formatPrice(t: Tier): string {
  if (t.priceUsd === null) return "Custom";
  if (t.priceUsd === 0) return "$0";
  return `$${t.priceUsd.toLocaleString("en-US")}`;
}

/** /v1/me has no plan field, so the plan is inferred from the quota limit. */
export function tierForRunsLimit(limit: number): Tier | undefined {
  return TIERS.find((t) => t.runsPerMonth === limit);
}
