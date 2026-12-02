# route-replay web

The marketing site and web app for route-replay: landing page, leaderboards, strategy history, submit flow, dashboard, docs and pricing.

Next.js 16 (App Router), React 19, TypeScript strict, Tailwind CSS 4. No component library.

## Dev loop

```sh
cd web
npm ci
npm run dev        # http://localhost:3000, fixture-backed mock API
npm run lint
npm run typecheck
npm test           # score formula regression tests (node --test, Node >= 22.18)
npm run build      # Node server build (next start)
npm run build:static   # static export to out/
```

The docs pages and the formula on the landing page are read from `../README.md` and `../docs/*.md` at build time, so run commands from `web/` inside a full checkout.

## Mock vs live API

`lib/api.ts` is a typed client for the shared contract:

```
GET  /v1/datasets
GET  /v1/leaderboards/{dataset_id}
POST /v1/submissions
GET  /v1/runs/{id}
GET  /v1/me
```

| `NEXT_PUBLIC_API_BASE` | Adapter | Behaviour |
| --- | --- | --- |
| unset (default) | `lib/mock/adapter.ts` | Every page works offline against `lib/mock/fixtures.ts`. The footer shows "mock API". |
| `https://api.example.com` | live `fetch` adapter | Requests go to `${NEXT_PUBLIC_API_BASE}/v1/...` with `credentials: "include"`. |

`NEXT_PUBLIC_LOGIN_URL` (live mode only) is where "Sign in" on `/dashboard` sends the user; `return_to` is appended.

The variable is inlined at build time, so rebuild after changing it.

### What the mock does

- **Datasets and leaderboards**: `sample-8` is the real output of `routereplay run --dataset testdata/intents.json` (split 77.13, greedy 67.75, naive 59.05, flaky 48.19, slippage 0.00). The other datasets are synthetic but are scored with the same formula (`lib/score.ts`), which `lib/score.test.ts` checks against the five demo scores.
- **Submissions**: accepted locally and given a run id. The run is `queued` for 2.5 s, `running` until 7 s, then terminal. Outcome is decided by the input: pasted source using `time.Now(` or `rand.` fails the determinism check; a strategy name containing `slippage` or `below-min` is scored with a MinOut violation (disqualified); everything else succeeds with a deterministic pseudo-score.
- **Session**: `/v1/me` is gated by a localStorage flag set by "Sign in as demo org". No credentials.
- **Recent submissions** on the dashboard are kept in localStorage in both modes, because the contract has no list-submissions endpoint.

## Rendering

- `/`, `/docs/*`, `/pricing` are fully static.
- `/leaderboards`, `/leaderboards/[datasetId]`, `/strategies/[id]` are prerendered from `generateStaticParams` and revalidate every 60 s under `next start`.
- `/submit` and `/dashboard` render a static shell and do their work in the browser.

`npm run build:static` sets `STATIC_EXPORT=1` (`output: "export"`). Under export, leaderboard data is frozen at build time; use `next start` for anything that should follow the live API.

## Layout

```
app/          routes
components/   UI (tables, formula panel, scorecard, chart, pricing)
lib/api.ts    typed contract + adapter switch
lib/mock/     fixtures and mock adapter
lib/score.ts  TypeScript port of internal/score.Composite
lib/pricing.ts  every price and limit on the site
```
