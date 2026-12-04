# Deploying route-replay (SaaS backend)

The SaaS backend is three processes over one Postgres:

| Component | Path | Role |
|---|---|---|
| Postgres 16 | — | System of record and the run queue (`runs` + `FOR UPDATE SKIP LOCKED`) |
| API | `services/api` | Authenticated HTTP API (`/v1`), Stripe webhook, `migrate` and `seed` subcommands |
| Worker | `services/worker` | Claims queued runs, builds and runs the strategy in a sandboxed subprocess, scores with `internal/score` |

Schema lives in `db/migrations`; the API contract in `services/api/openapi.yaml`.

## Quick start

```sh
docker compose up --build
```

This starts Postgres, runs migrations (`migrate`), seeds a demo org with the
committed `testdata/intents.json` and the five reference strategies (`seed`),
then starts the API on `:8080` and two worker replicas. Within a few seconds
the seeded runs are scored:

```sh
export RR_KEY=rr_demokey1_localdevelopmentonlynotasecret00   # demo key, local only
curl -s -H "Authorization: Bearer $RR_KEY" localhost:8080/v1/me
DS=$(curl -s -H "Authorization: Bearer $RR_KEY" localhost:8080/v1/datasets | jq -r '.datasets[0].id')
curl -s -H "Authorization: Bearer $RR_KEY" localhost:8080/v1/leaderboards/$DS | jq '.ranked[] | {rank, strategy, score}'
```

The leaderboard matches `routereplay run` on the same dataset (split 77.13,
greedy 67.75, naive 59.05, flaky 48.19, slippage 0 for its MinOut violations).

Submit your own strategy (one Go file in a non-main package that declares
`func New() routereplay.Strategy`):

```sh
curl -s -X POST -H "Authorization: Bearer $RR_KEY" -H 'Content-Type: application/json' \
  -d "{\"dataset_id\":\"$DS\",\"strategy\":{\"name\":\"mine\",\"source\":{\"kind\":\"upload\",\"content\":\"$(base64 -w0 mystrategy.go)\"}}}" \
  localhost:8080/v1/submissions
curl -s -H "Authorization: Bearer $RR_KEY" localhost:8080/v1/runs/<run_id>
```

Git sources are `{"kind":"git","repo":"https://…","commit":"<40-hex sha>","dir":"optional/pkg"}`.

### Compose knobs

| Variable | Default | Meaning |
|---|---|---|
| `API_PORT` | `8080` | Host port for the API |
| `API_BIND` | `127.0.0.1` | Host interface for the API. The demo key is public, so change `DEMO_API_KEY` before binding `0.0.0.0` |
| `POSTGRES_PORT` | `5432` | Host port for Postgres (always bound to 127.0.0.1) |
| `WORKER_REPLICAS` | `2` | Worker containers (each runs `--concurrency 2`) |
| `DEMO_API_KEY` | demo key above | Key the seed step installs for the demo org |
| `GO_IMAGE` | `golang:1.23-alpine` | Go base image, e.g. `mirror.gcr.io/library/golang:1.23-alpine` when Docker Hub rate-limits |
| `POSTGRES_IMAGE` | `postgres:16-alpine` | Postgres image |
| `STRIPE_*` | unset | See Billing below |

## Local dev loop (no containers for the services)

```sh
docker compose up -d postgres
export DATABASE_URL=postgres://routereplay:routereplay@localhost:5432/routereplay?sslmode=disable
make migrate                                   # or: go run ./services/api migrate up
go run ./services/api seed                     # idempotent
go run ./services/api serve                    # :8080 (ADDR to change)
go run ./services/worker                       # in another shell; --concurrency N
```

Useful worker modes:

```sh
go run ./services/worker --once                # process one run, then exit
go run ./services/worker --dry-run             # score the next queued run, write nothing
go run ./services/worker --dry-run --dataset testdata/intents.json --source builtin:split   # no database at all
```

Tests:

```sh
go test ./...                                   # fast; no database
DATABASE_URL=… go test -tags integration ./db/... ./services/...   # real Postgres; each test gets a fresh database
```

`make migrate-down` and `make migrate-status` exist too.

## Configuration

| Variable | Used by | Meaning |
|---|---|---|
| `DATABASE_URL` | api, worker | Postgres connection string |
| `ADDR` | api | Listen address (default `:8080`) |
| `LOG_LEVEL` | api, worker | `debug`, `info`, `warn`, `error` |
| `SEED_DATASET` | api seed | Dataset file to publish (default `testdata/intents.json`) |
| `HARNESS_SRC` | worker | Checkout of this module that submitted strategies are compiled against |
| `BUILD_CACHE_DIR` | worker | Built-strategy cache, keyed by source hash |
| `SANDBOX_UID_BASE`, `SANDBOX_GID` | worker | Worker must be root: strategies run as uids `base … base+concurrency-1`, gid `SANDBOX_GID` (default 65534). The image sets 61000; unset or 0 disables, and a root worker then refuses to start. The worker binary must be world-executable (not `go run`) |
| `GIT_ALLOWED_HOSTS` | worker | Hosts git sources may be fetched from (default github.com, gitlab.com, codeberg.org, bitbucket.org; `*` = any host with only public addresses) |
| `STRIPE_WEBHOOK_SECRET` | api | Enables `POST /v1/webhooks/stripe` (otherwise 503) |
| `STRIPE_PRICE_TEAM`, `STRIPE_PRICE_ENTERPRISE` | api | Stripe price ids that map to plans |
| `STRIPE_SECRET_KEY`, `STRIPE_METER_EVENT_NAME` | worker | Enables reporting run usage to a Stripe billing meter |

## Billing

Plans (free / team / enterprise) are defined in `services/internal/billing`
and mirrored into the `plans` table by the migration; an integration test
fails if the two drift. Run quotas are checked inside the submission
transaction with the org row locked (`SELECT … FOR UPDATE`), so they are
exact under concurrency. Dataset size is checked before parsing.

With no Stripe variables set everything still works: the webhook answers 503,
usage events are recorded in `usage_events` but not reported, and orgs keep
whatever plan the database says. With them set, subscription events update
`subscriptions` and the org's plan (idempotent by event id, ordered by event
time) and the worker reports each finished run to the meter.

## Sandbox limits

The worker runs each strategy as a separate process with `RLIMIT_CPU`,
`RLIMIT_AS`, `RLIMIT_NOFILE`, `RLIMIT_FSIZE`, `RLIMIT_NPROC`, a wall-clock
timeout, a capped stdout, a process group kill, an empty working directory
and a scrubbed environment. In the container image it also runs as a
dedicated uid per concurrent slot: it cannot write the harness checkout or
build caches (root-owned), cannot touch other runs, and everything left
running under that uid is killed before the uid is reused (run the container
with an init, e.g. `init: true`, so the killed orphans are reaped).

Git sources are fetched only from `GIT_ALLOWED_HOSTS`, over https on port 443,
and only if the host resolves to public addresses; git is pinned to the
checked address and does not follow redirects.

That bounds runaway and nosy code but is **not** full isolation: the process
still shares the worker's network and can read world-readable files. Before accepting untrusted public
submissions, run strategies under gVisor, nsjail or Firecracker (the
`sandbox.Exec` seam is where that goes) and drop network access.

## Operating notes

- Workers are stateless; scale them horizontally. Each claim is a lease
  renewed every lease/3; a crashed worker's run is reclaimed when the lease
  expires, and a late completion from it is rejected.
- Submission failures (build errors, timeouts, bad output) fail the run once.
  Platform failures retry up to `--max-attempts`.
- The per-key rate limiter is in-process; with N API replicas the effective
  limit is N× the plan's. Quotas are exact regardless.
- The API logs one JSON line per request with the request id, org and key id.
  It never logs API keys, query strings or Stripe signatures.
