# Guidelines and Canonical Architecture of Radare

This file formally defines Radare's architecture, repo layout, dev workflow, database and docs conventions, and the operational gotchas that aren't obvious from just reading the code — so no AI assistant confuses documented intent (README, `docs/planning/`) with how the system actually behaves today.

---

## 1. What Radare Is

Industrial data reconciliation platform. It validates mass and energy balances across plant process nodes using **Lagrange Multipliers** (weighted least-squares adjustment under conservation constraints) and **chi-squared hypothesis testing** for statistical integrity/gross-error detection. See `docs/references/01-RECONCILIATION-THEORY.md` and `02-SOFTWARE-LOGIC.md` for the theory/implementation background.

It's multi-tenant (see §5) with an industrial asset hierarchy (Tenant → Site → Unit → Equipment), not just a single-plant tool — this isn't visible from the README/TODO but is core to the data model.

Two apps, one repo:
- `apps/backend` — Go API + reconciliation engine.
- `apps/webapp` — React SPA (graph/topology editor for plant process models).

---

## 2. Repository Map

| Path | Content |
| :--- | :--- |
| `apps/backend/` | Go API, GORM models, reconciliation solvers. |
| `apps/webapp/` | React + Vite SPA, TanStack Router/Query, React Flow. |
| `database/` | Shared Go module: CoreDB + LogDB connection setup, migration CLI (`database/cmd/migrate`), migrations, seeds. |
| `client-api/` | Bruno API collection (not Postman) — manual API testing. |
| `docs/` | Roadmap, architecture, planning history, theory references. |
| `scripts/` | `backup.sh`, `nuke-and-pave.sh` — operate on local compose volumes. |
| `.gitea/workflows/` | CI/CD pipeline definitions (Gitea Actions). |

---

## 3. Backend (`apps/backend`)

- Go module `radare-datarecon`. GORM for models, `gonum` for the numerical optimization (Lagrange solver).
- `internal/` packages: `cache`, `config`, `handlers`, `hub` (WebSocket hub for real-time dashboard notifications), `middleware`, `models`, `repositories`, `workers`, and `reconciliation/` (with sub-packages `heuristics` (genetic algorithm solver), `robust` (M-estimators), `drift` (CUSUM/EWMA), `sensornetwork`, `dynamic`).
- Entry point: `apps/backend/cmd/api/main.go`. All routing is plain `net/http` + manual middleware chaining (no router library) — every route is registered by hand in `main()`, wrapped in the order `OptionsHandler(LoggingMiddleware(AuthMiddleware(RoleMiddleware(ErrorHandler(handler)))))`. When adding an endpoint, follow that exact wrapping order or you'll get inconsistent CORS-preflight/logging/auth behavior relative to every other route.
- Hot reload via `air` (`apps/backend/.air.toml`), run with `make backend`.
- Swagger is real and wired up: `swaggo`-generated docs live in `apps/backend/docs/` (`docs.go`, `swagger.json`, `swagger.yaml`), imported for side effects in `main.go` (`_ "radare-datarecon/apps/backend/docs"`), served at `/swagger/`. Regenerate with `swag init` after changing handler annotations — don't hand-edit the generated files.
- Graceful shutdown: SIGINT/SIGTERM cancel the worker context *before* the HTTP server shuts down (30s timeout), so workers should treat context cancellation as their only stop signal.

### Route surface (as registered in `main.go`)

- `/api/*` — legacy flat endpoints: auth (`register`/`login`/`refresh`/`profile`), `tags`, `current-values`, `reconcile` (+`history`/`export`/`export/pdf`), `dashboard/stats`, `audit-logs`, `workspaces`.
- `/api/v2/*` — tenant-scoped industrial hierarchy: `sites`, `units`, `equipment` (CRUD, all under `operadorRole`). This is the actively-evolving API surface — prefer it over the v1 flat endpoints for anything hierarchy-related.
- `/api/ingest/*` — tag-value push + external "De-Para" tag mappings, authenticated via `JWTOrAPIKeyMiddleware` (see §5).
- `/api/api-keys/*` — operators manage their own ingest API keys.
- `/api/admin/*` — user management, admin-only role.
- `/api/ws` — WebSocket, **no auth middleware at all** (see §5's gotcha).
- `/healthz` — unauthenticated health check.

Solver packages that exist and have real tests but are **not** reachable from any HTTP handler yet: `internal/reconciliation/heuristics` (genetic algorithm, `Solve`/`Compare`) and `internal/reconciliation/robust` (Huber/Fair M-estimators, `Reconcile`). `/api/reconcile` only ever calls the Lagrange solver in `reconciliation.go`. This matches `docs/TODO.md`'s unchecked "Expose Advanced Solvers REST APIs" item — don't assume these are live just because the code and tests exist.

---

## 4. Webapp (`apps/webapp`)

- React 18 + Vite, TanStack Router/Query, `@xyflow/react` (React Flow) for the process-graph editor, Zustand for client state, Tailwind v4.
- Routes (`src/router.tsx`): `login`, and under the authenticated app layout — `index` (workspace canvas/editor), `dashboard`, `history`, `tags`, `profile`, `admin`, `connectivity`.
- JWT handling is client-side-only decoding: `src/lib/jwt.ts` base64-decodes the token payload (no signature verification) purely to read `role` for UI gating (e.g. hiding admin nav items). Actual authorization is enforced server-side by `RequireRole` — never treat the frontend role check as a security boundary when reasoning about access control.
- `npm run build` runs `typecheck` (tsc --noEmit) before `vite build` — a webapp build failure is frequently a type error, not a bundler error.
- `npm run check` = `lint` (`eslint . --max-warnings=0`, zero tolerance) + `test` (Vitest). Test coverage is thin — only `AboutModal.test.tsx` and `workspaceFlow.test.ts` exist as of this writing.
- `dist/` is a committed-looking build artifact directory present locally — never hand-edit it, it's regenerated by `vite build`.

---

## 5. Authentication, Authorization & Multi-Tenancy

- **Two auth mechanisms**, both injecting the same three context values (`userID`, `role`, `tenantID`) as plain string keys via `context.WithValue` (not typed keys — be careful introducing new context values elsewhere, string-key collisions are possible):
  - **JWT** (`NewAuthMiddleware`) — `Authorization: Bearer <token>` header, HMAC-signed, claims carry `user_id`/`role`/`tenant_id`. Used by the browser SPA.
  - **API key** (`NewAPIKeyMiddleware`) — `X-Radare-Api-Key` header, for external connectors calling the ingest endpoint without a session. Always resolves to `role="operador"` regardless of the key owner's actual role.
  - `/api/ingest/values` uses `JWTOrAPIKeyMiddleware`: tries JWT if an `Authorization` header is present, otherwise falls back to the API key. This is the *only* endpoint that accepts both.
- **API key format**: `rdre_` + 40 hex chars (45 chars total). Only the first 12 characters (the `prefix` column, indexed) are stored in plaintext for lookup; the full key is bcrypt-hashed (`key_hash`). Revocation is a soft `revoked_at` timestamp, not a delete.
- **Roles**: `admin`, `operador`, `auditor` (implied by comments — auditor is read-only, but there's no `RequireRole("auditor")` gate anywhere; it's enforced only by *not* granting write routes to it, not by an explicit auditor-specific check). `RequireRole` must be applied after the auth middleware in the chain, or `role` won't be in context yet.
- **Multi-tenancy**: `Tenant` → `Site` → `Unit` → `Equipment` (`internal/models/tenant.go`). `Workspace` (a saved React Flow topology) optionally scopes to `SiteID`/`UnitID`/`EquipmentID` in addition to the required `TenantID`. Almost every model carries `TenantID` — when adding a new model or query, scope it by tenant unless there's a specific reason not to (e.g. `Tenant` itself).
- **Gotcha — `/api/ws` has no authentication at all.** It's registered in `main.go` with no middleware wrapper, and the upgrader's `CheckOrigin` unconditionally returns `true` (comment: "In production, refine this to allowed origins" — not done). Anyone who can reach the port can open the socket and receive whatever the hub broadcasts. Don't assume WS traffic is tenant-scoped or authenticated when reasoning about data exposure.

---

## 6. Ingest, Connectivity & Background Workers

All of these are optional and independently feature-flagged by leaving their config env var empty — the app runs fine locally without MQTT/Influx/Redis configured, and `main.go` only logs a warning (or the worker no-ops), it never fails startup:

- **Redis** (`REDIS_URL`) — optional cache; empty disables it.
- **MQTT** (`MQTT_BROKER_URL` + related vars) — optional live tag ingestion worker.
- **InfluxDB** (`INFLUX_URL` + related vars) — optional time-series persistence worker, polls on `INFLUX_POLL_INTERVAL` (default 30s).
- **LogDB** (`LOG_DB_URL`) — optional second Postgres for audit logs / reconciliation snapshots; **if empty, `database.ConnectLogDB` aliases LogDB to the main CoreDB connection** rather than failing. Don't assume audit-log writes are isolated from CoreDB load unless `LOG_DB_URL` is actually set.

Other background workers started unconditionally in `main.go`:
- `StartPartitionWorker` — ensures reconciliation table partitions exist ahead of time.
- `StartPartitionPruningWorker` — drops CoreDB partitions older than `PARTITION_RETENTION_DAYS` (default 90).
- `StartLogDBRetentionWorker` — purges LogDB rows older than `LOG_RETENTION_DAYS` (default 180).
- `StartReconciliationWorker` — background pool (concurrency `5`, hardcoded in `main.go`) processing queued reconciliations.
- `StartSchedulerWorker` — polls `Workspace.ScheduleInterval` and triggers reconciliation runs automatically for workspaces that have one set.

**Gotcha:** `PARTITION_RETENTION_DAYS` and `LOG_RETENTION_DAYS` are read directly via `os.Getenv` inside the worker files (`partition_worker.go`, `logdb_retention_worker.go`), bypassing the central `config.Load()` pattern every other setting uses — and neither appears in `.env.example` (root or backend). If you're auditing "what env vars does this need," `config.go` alone won't tell you; grep for `os.Getenv` too.

Ingest also supports **External Tag Mappings** ("De-Para" mappings, `internal/models/external_tag_mapping.go`) — a translation layer between an external connector's own tag names and Radare's internal tags, managed via `/api/ingest/mappings*`.

---

## 7. Reconciliation Engine Internals (`internal/reconciliation/reconciliation.go`)

- The Lagrange solver (`Reconcile`) computes absolute deviations as `σ_i = measurement_i * tolerance_i` and uses `1/σ_i²` as the weight. **If any measurement is exactly `0`, `σ_i` is `0` regardless of tolerance and the function returns a hard error** ("tolerância absoluta ... causando divisão por zero") — a legitimate zero-value sensor reading (e.g. a closed valve reading 0 flow) will always fail reconciliation, not just a misconfigured tolerance. Same error if any per-row tolerance is `0`.
- Gross-error/outlier detection (`GlobalTest`) is **single-outlier, not iterative**: it picks whichever measurement has the single largest squared standardized residual (`OutlierIndex`/`OutlierContribution`) and reports it alongside the aggregate chi-square statistic. It does not remove that outlier and re-run to find a second one — if two measurements are simultaneously bad, only the larger one is reported.
- `ConfidenceScore` is the chi-square survival function (`1 − CDF`) at the observed statistic — i.e. "probability of seeing a statistic this large if the data were actually consistent," not a 0–1 "quality score" in the everyday sense. `StatisticalValidity` is just `statistic <= criticalValue` at `alpha=0.05` (hardcoded in the two call sites, not user-configurable per request).
- Comments in this file (and in `models/user.go`, `models/tag.go`, `models/reconciliation.go`) are in Portuguese — the "translate all docs to English" pass (`cc75c7c`) covered `docs/` and `README.md`, not Go source comments. Don't assume comment language is uniform when grepping the backend.

### Gotcha: scheduled reconciliation ignores the real workspace topology

`Workspace.ScheduleInterval` + `StartSchedulerWorker` (§6) look like "run reconciliation automatically on the graph the user built," but `runWorkspaceReconciliation` (`internal/workers/scheduler_worker.go`) does **not** read `Workspace.Data` (the saved React Flow topology) at all. It:
1. Pulls whatever tag values happen to be cached in Redis for the tenant's tags.
2. Uses a **hardcoded flat 5% tolerance** for every tag.
3. Builds a **single placeholder constraint row of all `1.0`s** ("sum of measurements == 0") instead of the real conservation equations implied by the graph.

Contrast with the interactive path: `POST /api/reconcile` (`handlers.ReconcileData`) requires the caller (the webapp) to send the actual `constraints` matrix in the request body — the frontend is what derives real constraints from the graph, not the backend. So today, **only manually-triggered reconciliations reflect the real topology; scheduled ones run a meaningless placeholder computation.** Don't tell a user "set a schedule interval and it'll reconcile your process model automatically" — it'll run, but not against their actual balance equations.

A second asymmetry: `notifyWebhookIfConfigured` (which POSTs to `Workspace.WebhookURL`) is only called from `handlers.ReconcileData`, never from `workers.processTask` (the path both the scheduler and any other background enqueue use). **Scheduled/background reconciliations never fire the workspace's configured webhook** — only synchronous, interactive ones do.

### Gotcha: background reconciliation has no panic recovery

`workers.processTask` (the goroutine pool started by `StartReconciliationWorker`) has no `defer/recover`, unlike every HTTP path (`middleware.ErrorHandler` recovers panics there). An unexpected panic inside the solver or matrix code permanently kills that worker goroutine — the pool silently shrinks from 5 to 4, 3, etc. over time with no restart logic. Also, `EnqueueReconciliation` writes to a buffered channel (`ReconciliationQueue`, size 100) with a non-blocking send — if it's full, the task is dropped and only a `slog.Warn` is emitted, not surfaced to any caller.

---

## 8. Database Conventions

- **Two independent Postgres targets**: CoreDB (port `5432`, db `radare`) for operational data, LogDB (port `5433`, db `radare_logs`) for audit/reconciliation logs — except LogDB silently falls back to CoreDB when `LOG_DB_URL` is unset (see §6). They have fully separate migration and seed pipelines — `make migrate`/`make seed` for CoreDB, `make migrate-log`/`make seed-log` for LogDB. Don't conflate the two when debugging or writing new migrations.
- Migrations are **plain versioned SQL pairs** (`NNN_description.up.sql` / `.down.sql` in `database/coredb_migrations/` and `database/logdb_migrations/`), applied via the `database/cmd/migrate` CLI (`database/migrator.go`) — **not** GORM `AutoMigrate`. `docs/planning/00-MASTER-TODO.md` describes "Configurar migrações automáticas (GORM)" as done; that's stale/historical phrasing from an earlier iteration and does not reflect current behavior. When adding a schema change, add a new numbered SQL migration pair, not a GORM struct-tag-only change.
- JSONB columns (`Workspace.Data`, `AuditLog.Details`) use GORM's `serializer:json` tag, not a raw `datatypes.JSON` type — keep that convention for new JSON columns.
- `make db-prune` calls two Postgres functions directly: `prune_old_reconciliation_partitions()` on CoreDB and `apply_log_retention()` on LogDB — these must exist as DB functions (created by a migration), not application code.
- `make nuke-and-pave` drops and recreates local DB volumes; it's guarded by `RADARE_CONFIRM_NUKE=yes` in `scripts/nuke-and-pave.sh` — local dev only, never point it at anything but the local compose stack.
- Integration tests (`internal/repositories/*_integration_test.go`) use `testcontainers-go` to spin up a real disposable Postgres (`testdb_test.go`) — they need a working Docker/Podman socket to run, they're not pure unit tests and will hang or fail in a sandbox without container access.

---

## 9. Local Dev Workflow

- Container runtime defaults to **Podman** (`COMPOSE ?= podman compose` in `Makefile`); override with `COMPOSE='docker compose' make <target>` if Podman isn't available.
- `make dev` = `make db-bootstrap` (start DBs, run migrations + seeds) then `backend` (air) and `webapp` (vite) in parallel via `make -j2`.
- Compose (`compose.local.yml`) also brings up `mqtt` and `influxdb` services alongside `db`/`logdb`/`redis` — these back the optional MQTT ingestion and Influx workers (§6); the app runs fine without them configured.
- Ports: webapp `5173`, backend `8080`, CoreDB `5432`, LogDB `5433`, Redis `6379` (see `README.md` for the full table).
- CORS is **not** handled in the Go app — `middleware.OptionsHandler` just short-circuits `OPTIONS` preflight with a bare 204; actual CORS headers are expected to come from a reverse proxy in front of it. Don't go looking for CORS config in the backend code.

---

## 10. Documentation Conventions

- `docs/TODO.md` — current top-level roadmap/status, English, checklist style. Treat this as the up-to-date source over anything in `docs/planning/`.
- `docs/ARCHITECTURE.md` — currently just a header stub with no content. Don't assume it documents the system; answer architecture questions from code + this file + `README.md` instead until it's filled in.
- `docs/planning/` — numbered historical phase docs (`00-MASTER-TODO.md` through `08-SYSTEM-AUDIT.md`). Mostly superseded by `docs/TODO.md`, kept for history. `00-MASTER-TODO.md` is still in Portuguese (pre-dates the English translation pass, see git history "docs: translate all documentations and READMEs to English") — don't assume it's current or in the same language as everything else.
- `docs/references/` — reconciliation theory and software-logic background docs, not status/roadmap.
- `client-api/` — Bruno (not Postman) collection; keep `environments/` and the `.bru` request files in sync with actual routes when adding backend endpoints. It doesn't yet cover `/api/v2/*` or `/api/ingest/*` as of this writing — check before assuming it's exhaustive.

---

## 11. CI/CD

- `.gitea/workflows/` is the active CI location — GitHub Actions workflows were migrated here in commit `1d96b56` ("ci: move GitHub Actions workflows to Gitea Actions"). There is no `.github/workflows/` to maintain.
- As of 2026-09-19, the working tree has an in-progress consolidation: the per-branch `dev.yaml`/`main.yaml` pipelines are being deleted in favor of a single `onmain.yml`, but that consolidation isn't committed yet. Run `git status`/`git log` before assuming which workflow file is authoritative — don't trust this note past the point it's committed.
- `changelog.yml` handles changelog generation as a separate workflow from the build/test pipeline.

---

## 12. Operational Gotchas

- `/api/ws` has no authentication and accepts connections from any origin — see §5. Treat it as a broadcast-only, unauthenticated channel when reasoning about data exposure.
- Scheduled reconciliation (`Workspace.ScheduleInterval`) uses a placeholder constraint and flat 5% tolerance, ignores the real graph topology, and never fires the workspace's webhook — see §7. Only interactive `POST /api/reconcile` reflects the real process model and triggers webhooks.
- Background reconciliation workers have no panic recovery and the task queue drops silently under load — see §7.
- A measurement value of exactly `0` always fails reconciliation with a divide-by-zero error, regardless of tolerance — see §7.
- `PARTITION_RETENTION_DAYS` / `LOG_RETENTION_DAYS` bypass `config.Load()` and aren't in `.env.example` — grep for `os.Getenv` directly when auditing backend env vars, don't rely on `config.go` alone.
- LogDB silently aliases to CoreDB when `LOG_DB_URL` is unset — audit-log write volume then lands on the operational database, not a separate one.
- The genetic-algorithm and robust M-estimator solver packages are implemented and tested but not wired to any API route — don't tell a user "you can already select a robust solver via the API," the code exists but the HTTP surface doesn't.
- Request-scoped auth data (`userID`, `role`, `tenantID`) lives in `context.Context` under plain string keys, not a typed/unexported key type — a new middleware using the same string key name for something else would silently collide.
- Redis is used narrowly: only "current tag value" (`tag:current:<id>`, 24h TTL) and "connector status" (2min TTL). Don't assume anything else (sessions, query results, etc.) is cached there — it isn't.
- The WebSocket hub (`internal/hub`) broadcasts through a single shared buffered channel (size 256) with a non-blocking send — if the buffer fills, the message is dropped for **every** connected client, not just a slow one.
- `WorkspaceVersion` rows are immutable snapshots created on every workspace save; `Reconciliation.WorkspaceVersionID` points at a specific snapshot, not the live `Workspace`, for traceability. Background reconciliation only resolves "latest version" when the task carries a `TenantID` — a nil tenant means the saved `Reconciliation` row has no linked version even if one exists.
- The frontend `apiClient` (`apps/webapp/src/lib/api-client.ts`) auto-logs-out and hard-redirects to `/login` on **any** `401` response unless the call explicitly passes `authRedirect: false` (as `useLogin` does for the login request itself). Any new fetch that might legitimately get a 401 without meaning "session expired" needs that flag, or it'll force-log-out the user.
- Don't take `docs/planning/00-MASTER-TODO.md` (or other `docs/planning/` phase docs) as a literal current spec when it conflicts with code — it accumulated across multiple documentation passes in different languages/eras. `docs/TODO.md` and the actual code win.
- `make` targets that touch the database always operate on the **local compose stack** (`compose.local.yml`) — there's no remote/staging Postgres wired into this Makefile; if a task requires a non-local DB, that's outside what's documented here and needs to be confirmed with the user first.
