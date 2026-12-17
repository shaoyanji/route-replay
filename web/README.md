# route-replay web

The marketing site and web app for route-replay: landing page, leaderboards, strategy history, submit flow, dashboard, docs and pricing.

Next.js 16 (App Router), React 19, TypeScript strict, Tailwind CSS 4. No component library.

## Dev loop

Use Node.js 22.18 or newer.

```sh
cd web
npm ci
npm run dev        # http://localhost:3000, fixture-backed mock API
npm run lint
npm run typecheck
npm test           # score formula regression tests (node --test)
npm run build      # Node server build (next start)
npm run build:static   # static export to out/
```

The docs pages and landing-page examples are read from `../README.md` and `../docs/*.md` at build time, so run commands from `web/` inside a full checkout.

## Mock vs live API

`lib/api.ts` defines the web app's adapter interface. It uses these endpoints:

```
GET  /v1/datasets
GET  /v1/leaderboards/{dataset_id}
POST /v1/submissions
GET  /v1/runs/{id}
GET  /v1/me
```

| `NEXT_PUBLIC_API_BASE` | Adapter | Behaviour |
| --- | --- | --- |
| unset (default) | `lib/mock/adapter.ts` | Pages use local fixtures and simulated submissions; no backend is needed. |
| set | live `fetch` adapter | Requests go to `${NEXT_PUBLIC_API_BASE}/v1/...` with `credentials: "include"`, but no bearer token. |

The live adapter is **not compatible with the bundled Go API as-is**. The API requires an `Authorization: Bearer …` API key, even for dataset and leaderboard reads. The submission payloads also differ: the adapter sends top-level `name` and `source`, while the Go API expects a nested `strategy` (or an existing `strategy_id`) and uses different source fields. See the [OpenAPI contract](../services/api/openapi.yaml).

Leave `NEXT_PUBLIC_API_BASE` unset for the working local web setup. To try the Go API directly, follow the [seeded local stack guide](../deploy/README.md). A live web integration needs a compatible backend or gateway that handles authentication and translates the request shapes. Never put an API key in a `NEXT_PUBLIC_*` variable.

`NEXT_PUBLIC_LOGIN_URL` only sets the live-mode sign-in redirect from `/dashboard`, with a `return_to` parameter; it does not configure authentication for the Go API. Both public variables are inlined at build time, so rebuild after changing them.

### What the mock does

- **Datasets and leaderboards**: `sample-8` is the real output of `routereplay run --dataset testdata/intents.json` (split 77.13, greedy 67.75, naive 59.05, flaky 48.19, slippage 0.00). The other datasets are synthetic but are scored with the same formula (`lib/score.ts`), which `lib/score.test.ts` checks against the five demo scores.
- **Submissions**: accepted locally and given a run id. The run is `queued` for 2.5 s, `running` until 7 s, then terminal. The mock does not run submitted code: pasted source flagged by its determinism heuristic (for example, a call to `time.Now`) fails; a strategy name containing `slippage` or `below-min` is scored with a MinOut violation (disqualified); everything else succeeds with a deterministic pseudo-score.
- **Session**: `/v1/me` is gated by a localStorage flag set by "Sign in as demo org". No credentials.
- **Recent submissions** on the dashboard are kept in localStorage in both modes, because the contract has no list-submissions endpoint.

## Rendering

- `/`, `/docs/*`, `/pricing` are fully static.
- `/leaderboards`, `/leaderboards/[datasetId]` and `/strategies/[id]` render their data on the server. In mock mode these pages are prerendered, with `generateStaticParams` supplying the detail page paths and a 60 s revalidation interval under `next start`. The live adapter instead uses uncached fetches (`cache: "no-store"`).
- `/submit` and `/dashboard` render a static shell and do their work in the browser.

`npm run build:static` sets `STATIC_EXPORT=1` (`output: "export"`). Leave the API base unset for the fixture-backed export: leaderboard data is frozen at build time, while the mock submission and session flows run in the browser.

## Layout

```
app/          routes
components/   UI (tables, formula panel, scorecard, chart, pricing)
lib/api.ts    typed contract + adapter switch
lib/mock/     fixtures and mock adapter
lib/score.ts  TypeScript port of internal/score.Composite
lib/pricing.ts  every price and limit on the site
```
