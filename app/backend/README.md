# AssessmentLab API (Go, Phase 1–3)

Modular monolith API for all three AssessmentLab phases: internal back office,
candidate portal and exam engine, supervision/grading, coding submissions,
partitioned proctoring, analytics, exports, and the transactional outbox. One
binary hosts the modules `auth`, `users`, `divisions`, `candidates`, `questions`,
`media`, `groups`, `categories`, `portal`, `attempts`, `analytics`, `outbox`,
`workers`, `examrules`, and `audit` over PostgreSQL 16, `net/http` +
`gorilla/mux`, native SQL on `pgx`, goose migrations, Google OIDC PKCE, and
S3-compatible media storage. The isolated untrusted-code executor is a separate
Go module in `app/runner`.

## Status

**Phase 1 + Phase 2 + Phase 3 are implemented.** The binary serves the internal
back office, candidate portal/exam engine, supervision and grading, analytics,
CSV export, HRIS webhook, and outbox workers. `/healthz` and `/readyz` are live.
Media (`POST/GET /api/v1/media`) is implemented but registered only when
`CAP_MEDIA_ENABLED=true`; the documented default is off. Coding execution runs
in the separate `app/runner` service.

Registered route inventory: **78 active routes including `/healthz` and
`/readyz` with media disabled**. Setting `CAP_MEDIA_ENABLED=true` adds the two
media routes (80 total). The startup policy audit fails closed if any route
lacks an explicit access policy.

## Layout

```
cmd/api/                 server (default), migrate, seed
migrations/              goose SQL files + embedded FS
internal/config/         CAP_* loading, defaults, production checks, Secret
internal/platform/
  db/                    pgx pool, transactions, goose runner
  logging/               zap JSON + central redaction
  problem/               RFC 9457 writer + all 61 error codes
  middleware/            request ID, real IP, access log, recover, headers,
                         body limit, rate limit, same origin, auth/permission
  httpapi/               route registrar + fail-closed policy audit
  rbac/                  static 21-permission matrix
  httpx/                 strict JSON decode, list envelopes, path UUIDs
  validate/              explicit per-request validation helpers
  ids/ clock/ pii/ seed/ shared primitives
internal/auth/           OIDC PKCE, cap_oauth AES-GCM, JWT, refresh rotation
internal/users/          whitelist, invitations, role/status changes
internal/divisions/      master data
internal/candidates/     CRUD, masking, anonymization, group history port
internal/questions/      question bank, options, attachments, presign port
internal/media/          media_objects + S3 presign/upload/HeadBucket
internal/groups/         lifecycle matrix, members, reorder, publish snapshot
internal/audit/          append-only audit insert/list
internal/examrules/      canonical proctoring rules document + SHA-256 hash
internal/categories/     Phase 2 exam categories
internal/portal/         candidate Google OIDC, cap_portal cookie, dashboard, agreement
internal/attempts/       exam engine, answers, submit, heartbeat, proctoring,
                         code runs, supervision, grading, monitor
internal/analytics/      read-only aggregates, CSV export, HRIS trigger
internal/outbox/         transactional outbox + email/HRIS worker
internal/workers/        attempt sweeper + partition worker
../runner/               separate Go module: dind coding sandbox worker
```

Each module is `handler.go` (HTTP + validation) → `service.go` (rules,
transaction, row locks, audit) → `repository.go` (SQL constants on `pgx`).

## Local run

Prerequisites: Go **1.24.3+** (the module's `go` directive; `GOTOOLCHAIN=auto`
downloads it),
PostgreSQL 16 with `pg_trgm` (the migration creates the extension), and
optionally an S3-compatible endpoint for media/readiness.

```sh
cd app/backend

createdb assessmentlab   # or use the docker command below
export CAP_DATABASE_URL='postgres://cap_user:cap_password@localhost:5432/assessmentlab?sslmode=disable'
# Owner role for migrations only; optional, falls back to CAP_DATABASE_URL.
export CAP_MIGRATION_DATABASE_URL='postgres://cap_owner:change_me@localhost:5432/assessmentlab?sslmode=disable'
export CAP_JWT_SECRET="$(openssl rand -base64 32)"
export CAP_APP_PUBLIC_ORIGIN='http://localhost:5173'
export CAP_GOOGLE_CLIENT_ID='<client-id>'
export CAP_GOOGLE_CLIENT_SECRET='<client-secret>'
export CAP_S3_ENDPOINT='http://localhost:8333'
export CAP_S3_AUTO_CREATE_BUCKET=false  # true lets the API create the media bucket

go run ./cmd/api migrate   # goose up
go run ./cmd/api seed      # BACKEND, MOBILE, QA divisions (idempotent)
go run ./cmd/api           # HTTP server on CAP_HTTP_PORT (default 8080)
```

A disposable database without a local install:

```sh
docker run --rm -d --name cap-pg \
  -e POSTGRES_USER=cap_user -e POSTGRES_PASSWORD=cap_password \
  -e POSTGRES_DB=assessmentlab -p 55432:5432 postgres:16-alpine
```

`CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL` creates one `SUPER_ADMIN` in `INVITED` state
only when no Super Admin exists; it is idempotent and runs at server startup.
`CAP_MIGRATE_ON_START=true` runs migrations before bootstrap (production uses
the `migrate` Job instead). The `migrate` subcommand prefers
`CAP_MIGRATION_DATABASE_URL` (owner role, DDL) and falls back to
`CAP_DATABASE_URL`; seed, the HTTP server, and readiness always use
`CAP_DATABASE_URL` only.

## Environment

Environment variables are the only configuration source; `.env` is not read.
See `.env.example` for safe placeholders. Values marked *prod* are required and
must be **explicitly set** when `CAP_ENV=production` (a local default is not
accepted); `Secret` values print `[REDACTED]` in logs and JSON.

| Variable | Default | Notes |
| --- | --- | --- |
| `CAP_ENV` | `local` | `local`, `test`, `development`, `production` |
| `CAP_HTTP_PORT` | `8080` | 1–65535 |
| `CAP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CAP_DATABASE_URL` | local throwaway DSN | prod; runtime/seed/readiness role (no DDL) |
| `CAP_MIGRATION_DATABASE_URL` | empty | optional; owner DSN used only by `api migrate`, falls back to `CAP_DATABASE_URL` |
| `CAP_S3_ENDPOINT` | `http://localhost:8333` | prod |
| `CAP_S3_REGION` | `us-east-1` | SigV4 region |
| `CAP_S3_BUCKET` | `cap-media` | media bucket |
| `CAP_S3_ACCESS_KEY` | empty | prod |
| `CAP_S3_SECRET_KEY` | empty | prod |
| `CAP_S3_FORCE_PATH_STYLE` | `true` | Cloud Storage accepts it |
| `CAP_S3_PUBLIC_ORIGIN` | `http://localhost:8333` | CSP/presign origin |
| `CAP_S3_AUTO_CREATE_BUCKET` | `false` | when true, startup `HeadBucket` then `CreateBucket`; production creates out of band |
| `CAP_JWT_SECRET` | local development value | prod, minimum 32 bytes |
| `CAP_GOOGLE_CLIENT_ID` | empty | prod |
| `CAP_GOOGLE_CLIENT_SECRET` | empty | prod |
| `CAP_GOOGLE_REDIRECT_URL` | local callback | https in production |
| `CAP_OIDC_ISSUER` | `https://accounts.google.com` | |
| `CAP_PORTAL_GOOGLE_REDIRECT_URL` | local portal callback | https in production |
| `CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL` | empty | optional bootstrap |
| `CAP_TRUSTED_PROXY_CIDRS` | loopback + RFC1918 | CSV; XFF trusted only from these |
| `CAP_APP_PUBLIC_ORIGIN` | `http://localhost` | https in production; JWT `iss` and same-origin check |
| `CAP_MIGRATE_ON_START` | `false` | |
| `CAP_MEDIA_ENABLED` | `false` | registers media routes when true |
| `CAP_MEDIA_MAX_BYTES` | `2097152` | file limit; ≤2 MiB when media is enabled |
| `CAP_TEST_REFRESH_REUSE_GRACE` | empty | seconds; only `CAP_ENV=test` |
| `CAP_TEST_AUTH_RATE_LIMIT_PER_MIN` | empty | only `CAP_ENV=test` |
| `CAP_TEST_EXAM_MINUTE_SECONDS` | `60` | non-60 only `CAP_ENV=test` |
| `CAP_SMTP_*` | dev defaults | result-email relay; production requires `starttls`/`tls` |
| `CAP_ANALYTICS_DATABASE_URL` | empty | optional read replica for analytics |
| `CAP_HRIS_WEBHOOK_URL` | empty | HRIS webhook target; https in production |
| `CAP_HRIS_WEBHOOK_SECRET` | empty | required when the URL is set |
| `CAP_RUNNER_DRIVER` | `docker` | consumed by `app/runner`; only `docker` is supported |
| `CAP_RUNNER_DOCKER_HOST` | `tcp://dind:2376` | dind endpoint used by `app/runner` |
| `CAP_RUNNER_CONCURRENCY` | `2` | parallel submissions per runner replica |

## HTTP conventions

- Errors are RFC 9457 `application/problem+json`: `type=about:blank`, `code`,
  `request_id`, and `errors`/`offending_ids` only when non-empty. All 61
  catalog codes exist as constants (`internal/platform/problem/codes.go`).
- Every route is registered with an explicit access policy. Startup fails if a
  route lacks one (`httpapi.Registrar.Validate`). The route-inventory test
  proves this for all module routes.
- Middleware order: request ID → real IP → access log → recover → security
  headers → body limit → router → rate limit (auth only) → same origin
  (refresh/logout) → authenticate → permission.
- JSON bodies are capped at 1 MiB. Media file limit is 2 MiB; the multipart
  envelope gets an extra 1 MiB in the middleware while the handler enforces the
  2 MiB file limit.
- UUIDv7 primary keys are generated in Go. Timestamps are stored and returned
  in UTC (`Z`).
- Access JWT: HS256, `aud=assessmentlab`, `iss=CAP_APP_PUBLIC_ORIGIN`, 15 min,
  30-second leeway, never persisted. Refresh cookie: 32 random bytes, only its
  SHA-256 hash stored, 24 h idle / 7 d absolute, rotation with a 10 s grace and
  family revocation on reuse. Cookie names are `cap_oauth`/`cap_rt` locally and
  `__Secure-cap_oauth`/`__Secure-cap_rt` elsewhere.

## Endpoints

The server registers **78 active routes** including the two probes when media is
disabled; enabling media adds two routes. The main surfaces are:

- Auth/profile: login, callback, refresh, logout, `GET /api/v1/me`
- Users: list, invite, patch
- Divisions: list, create, patch
- Candidates: list, create, get, patch, deactivate, activate, anonymize
- Questions: list, create, get, put, deactivate, activate, delete
- Groups: list, create, get, patch, delete, publish, unpublish, close, archive;
  members list/add/remove; questions list/add/reorder/remove
- Categories/sections: category CRUD, ordered group sections
- Portal/exam engine: portal OIDC login/logout/me/exams, agreements, attempt
  start/questions/answers/submit/heartbeat/proctoring/code-runs
- Supervision/grading: attempt lists/detail, manual scoring, proctoring
  timeline, flags, time extensions, live monitor
- Analytics/export: group analytics, CSV export, HRIS webhook queue
- Audit logs: list (`SUPER_ADMIN` only)
- Probes: `/healthz`, `/readyz`

Permissions follow ERD §5.6.1 exactly; field permissions
(`candidates.read_pii`, `questions.read_answer_key`) are applied in the
serializer, so a Viewer never receives raw PII or answer keys.

## Database

`migrations/00001_init.sql` creates the 12 V1 tables, CHECK constraints,
partial unique indexes, `pg_trgm` indexes, `updated_at` triggers, deferrable
group-question positions, and the append-only `audit_logs` trigger that rejects
UPDATE/DELETE with SQLSTATE `55000`. The Down section drops everything it
created. Divisions are seeded by `cmd/api seed`, not by the migration;
categories are Phase 2.

`migrations/00002_phase2.sql` adds categories, ordered sections, candidate
attempts/answers, agreements, extensions, flags, and the outbox.
`migrations/00003_phase3.sql` adds test cases, code submissions, partitioned
proctoring/audit logs, and the monthly partition functions. Function bodies use
goose `StatementBegin/End` markers because goose splits on semicolons.

## Tests

```sh
cd app/backend
gofmt -l .
go vet ./...
go build ./...
go test ./...
```

Unit tests need no database: config validation/secret redaction, problem
format/catalog completeness, PII masking, JWT parsing and refresh-rotation
rules, the full group operation matrix, question option validation, exam rules,
outbox behavior, and the route-inventory policy audit. JSON contract tests
assert the analytics, CSV, portal `/me`, and portal `/exams` shapes. The API was
also exercised against a disposable PostgreSQL 16 instance, and the separate
`app/runner` was smoke-tested against dind with Python `RUN`/`SCORE`
submissions.

## Decisions where the docs are silent

- Access-token `iss` is `CAP_APP_PUBLIC_ORIGIN`; audience is fixed at
  `assessmentlab`.
- `GET /api/v1/divisions` returns `{data: [...]}` without pagination.
- Group question bulk-add applies one `points` value to every added question.
- A denied Google login redirects to `<app origin>/access-denied?code=...`
  (the callback contract), while malformed/expired OAuth state returns a 400
  Problem.
- Readiness always checks `HeadBucket`; without a reachable bucket `/readyz`
  returns 503 even when media routes are disabled, matching the documented
  probe responsibility.
- The audit list accepts `start_at`/`end_at` and the aliases `from`/`to`.

## Extension points

- **Routes:** add a module `Register(*httpapi.Registrar)` and call it from
  `internal/app/app.go` (`routeHandlers` + `registerModuleRoutes`). The policy
  audit fails startup if you forget an access kind.
- **Migrations:** drop `00004_*.sql` etc. into `migrations/`; `migrations.FS`
  embeds them automatically. The Phase 2/3 migrations are already landed.
- **Groups/sections:** `groups.Service` centralises `PhaseFor`, `CheckOperation`,
  section replacement, and publishing. Extend the lifecycle beside `Publish`
  rather than replacing it.
- **Questions:** add a new question type by extending
  `questions.ValidateOptions`, the `chk_questions_type` migration, and the
  snapshot serializer.
- **Media:** set `CAP_MEDIA_ENABLED=true`; `questions.MediaPort` is the only
  coupling, so presigning keeps working for existing rows.
- **Auth realms:** reuse `TokenManager` with a new audience and a separate
  cookie path; never accept a portal cookie on Back Office routes.
- **RBAC:** permissions (`attempts.*`, `analytics.read`, `exports.run`,
  `categories.manage`) are in the matrix.
- **Audit partitions:** monthly partitions are created by the partition worker;
  the append-only trigger and insert API stay unchanged.


## Phase 2/3 routes

Candidate portal (`cap_portal` cookie; every request re-reads eligibility):

| Method | Path |
| --- | --- |
| GET | `/api/v1/portal/auth/google/login` |
| GET | `/api/v1/portal/auth/google/callback` |
| POST | `/api/v1/portal/auth/logout` |
| GET | `/api/v1/portal/me` |
| GET | `/api/v1/portal/exams` |
| GET/POST | `/api/v1/portal/groups/{group_id}/agreement` |
| POST | `/api/v1/portal/sections/{section_id}/attempts` |
| GET | `/api/v1/portal/attempts/{attempt_id}/questions` |
| PUT | `/api/v1/portal/attempts/{attempt_id}/answers/{question_id}` |
| POST | `/api/v1/portal/attempts/{attempt_id}/submit` |
| PUT | `/api/v1/portal/attempts/{attempt_id}/heartbeat` |
| POST | `/api/v1/portal/attempts/{attempt_id}/proctoring-events` |
| POST/GET | `/api/v1/portal/attempts/{attempt_id}/questions/{question_id}/code-runs` |

Back office extensions:

| Method | Path | Permission |
| --- | --- | --- |
| GET/POST/PATCH | `/api/v1/categories[/{category_id}]` | `groups.read` / `categories.manage` |
| GET/PUT | `/api/v1/groups/{group_id}/sections` | `groups.read` / `groups.write` |
| GET/PUT | `/api/v1/questions/{question_id}/test-cases` | `questions.read_answer_key` / `questions.write` |
| GET | `/api/v1/groups/{group_id}/attempts` | `attempts.read` |
| GET | `/api/v1/attempts/{attempt_id}` | `attempts.read` |
| PUT | `/api/v1/attempts/{attempt_id}/answers/{question_id}/score` | `attempts.grade` |
| GET | `/api/v1/attempts/{attempt_id}/proctoring-events` | `attempts.read` |
| GET/POST | `/api/v1/attempts/{attempt_id}/flags` | `attempts.read` / `attempts.manage` |
| POST | `/api/v1/attempts/{attempt_id}/time-extensions` | `attempts.manage` |
| POST | `/api/v1/groups/{group_id}/time-extensions` | `attempts.manage` |
| GET | `/api/v1/groups/{group_id}/monitor` | `attempts.read` |
| GET | `/api/v1/groups/{group_id}/analytics` | `analytics.read` |
| GET | `/api/v1/groups/{group_id}/results/export` | `exports.run` |
| POST | `/api/v1/groups/{group_id}/results/webhook` | `exports.run` |

## Background workers

All workers run inside the API process and stop on graceful shutdown.

- **Attempt sweeper** (30s, advisory lock `748291039`): finalizes
  `IN_PROGRESS` attempts past `deadline_at + 10s`, applies completed `SCORE`
  results with `floor(points * passed / total)`, marks attempts `GRADED` when
  every answer has points, and queues result emails.
- **Outbox worker** (5s, batch 20, lease 2m, 8 attempts, 30s..1h backoff,
  `FOR UPDATE SKIP LOCKED`): sends `EXAM_RESULT_EMAIL` over SMTP and signed
  `HRIS_RESULTS_WEBHOOK` payloads (`X-CAP-Message-Id`, `X-CAP-Timestamp`,
  `X-CAP-Signature = HMAC-SHA256(secret, "<timestamp>.<body>")`), and deletes
  `SENT`/`DEAD` rows older than 30 days. When SMTP is unset the email row stays
  `PENDING` with a clear `last_error`.
- **Partition worker** (startup + 24h, advisory lock `748291040`): ensures the
  current and next two monthly partitions for `audit_logs` and
  `proctoring_events`, and drops proctoring partitions older than 12 months.

## Phase 2/3 configuration

| Variable | Purpose |
| --- | --- |
| `CAP_PORTAL_GOOGLE_REDIRECT_URL` | Second OAuth redirect URI for `/api/v1/portal/auth/google/callback` |
| `CAP_SMTP_HOST/PORT/TLS_MODE/USERNAME/AUTH_SECRET/FROM` | Result email relay. Host must be explicitly set for email sending; otherwise rows stay `PENDING` |
| `CAP_ANALYTICS_DATABASE_URL` | Optional read replica for analytics; empty uses the primary pool read-only |
| `CAP_HRIS_WEBHOOK_URL/SECRET` | HRIS webhook target and HMAC secret; empty disables the endpoint with `409 EXPORT_WEBHOOK_NOT_CONFIGURED` |
| `CAP_RUNNER_*` | Consumed by `app/runner` (dind endpoint, TLS, lease, concurrency); the API only queues `code_submissions` |
| `CAP_TEST_EXAM_MINUTE_SECONDS` | Test-only seconds-per-exam-minute (must be 60 outside `CAP_ENV=test`) |

Rules text/hash, deadlines, scoring, session takeover, violation counting, CSV
formula escaping, webhook signatures, and outbox backoff have unit tests; the
exam engine, supervision, sweeper, and webhook were also exercised against a
disposable PostgreSQL 16 and a local API.
