# radare

Industrial data reconciliation platform using Lagrange Multipliers and chi-squared validation for mass and energy balance integrity.

## Architecture

```
apps/
  backend/            Go API and reconciliation engine (Port 8080)
  webapp/             React SPA (Port 5173 dev / 80 prod)
database/
  coredb_migrations/  Core database SQL migrations
  logdb_migrations/   Audit log database SQL migrations
  coredb_seeds/       Initial seed data
  cmd/migrate/        Database migration CLI
client-api/           Bruno API collection
.gitea/workflows/     CI/CD pipeline definitions
```

### Components

- `apps/backend`: Go backend utilizing GORM and `gonum` for mathematical optimization and balance solving.
- `apps/webapp`: React frontend built with Vite, TanStack Router/Query, and React Flow.

### Reconciliation Engine

Process nodes contain measured streams and tags. The reconciliation algorithm applies Lagrange Multipliers to minimize weighted squared deviations while satisfying conservation constraints. Statistical integrity is evaluated via $\chi^2$ hypothesis testing.

## Getting Started

### Prerequisites

- Go 1.25+
- Node.js 20+
- Docker / Podman (Podman is the default; override with `COMPOSE='docker compose'`)

### 1. Clone and configure environment

```bash
git clone <repo-url> radare
cd radare
cp .env.example .env
```

Edit `.env` and at minimum set `JWT_SECRET` to a real secret for anything beyond local experimentation. Everything else has a working local default:

| Variable | Purpose | Default / notes |
|---|---|---|
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | CoreDB (operational data) connection | `localhost:5432/radare` |
| `JWT_SECRET` | Signs session JWTs | **change this** — defaults to a placeholder |
| `PORT` | Backend HTTP port | `8080` |
| `VITE_API_URL` | Webapp's target API base URL | `http://localhost:8080/api` |
| `LOG_DB_URL` | Separate Postgres for audit logs / reconciliation snapshots | optional — if empty, audit logs are written to the main DB instead |
| `REDIS_URL` | Cache for current tag values | optional — caching is simply disabled if unset |
| `MQTT_BROKER_URL` / `MQTT_*` | Live tag ingestion over MQTT | optional — worker no-ops if unset |
| `INFLUX_URL` / `INFLUX_*` | Time-series persistence | optional — worker no-ops if unset |

`apps/backend/.env.example` has the backend-only subset if you're running the Go API outside of `make dev`/compose.

### 2. Start the stack

Initialize databases, run migrations, and apply seeds (creates a default admin user — see `database/coredb_seeds/002_bootstrap_admin.seed.sql` for the seeded login):

```bash
make db-bootstrap
```

Start the full development environment (DBs + backend with hot reload + webapp dev server):

```bash
make dev
```

### 3. Verify it's running

- Webapp: http://localhost:5173
- API health check: http://localhost:8080/healthz
- Swagger UI: http://localhost:8080/swagger/index.html

### Running Services Individually

```bash
make backend   # Go API only, hot reload via air (expects DBs already up)
make webapp    # Vite dev server only
```

### Running Tests

```bash
cd apps/backend && go test ./...      # Go unit + integration tests (integration tests need a Docker/Podman socket for testcontainers)
cd apps/webapp && npm run check       # ESLint (zero warnings) + Vitest
```

### Database Management

```bash
make migrate        # Run coredb migrations
make seed           # Apply coredb seeds
make migrate-log    # Run logdb migrations
make seed-log       # Apply logdb seeds
make nuke-and-pave  # Reset database volumes and reapply migrations/seeds (local only, destructive)
make db-prune       # Run partition pruning + log retention against local DBs
```

### Building for Production

Each app has its own multi-stage `Dockerfile` (`apps/backend/Dockerfile`, `apps/webapp/Dockerfile`, `database/Dockerfile`) and there's a separate `compose.yml` (as opposed to `compose.local.yml`) for a production-shaped stack:

```bash
podman compose -f compose.yml build
podman compose -f compose.yml up -d
```

The webapp image is a static build served by nginx (`apps/webapp/nginx.conf`); the backend image is a scratch-like Alpine binary that also bundles the `migrate` CLI for running migrations against a production database.

### Service Endpoints

| Service | Type | Port | Endpoint |
|---------|------|------|----------|
| Web App | Frontend | `5173` | http://localhost:5173 |
| HTTP API | Backend | `8080` | http://localhost:8080 |
| PostgreSQL Core | Database | `5432` | localhost:5432/radare |
| PostgreSQL Logs | Database | `5433` | localhost:5433/radare_logs |
| Redis | Cache | `6379` | localhost:6379 |

## Documentation

- [📋 Roadmap & TODOs](docs/TODO.md) - Planned features and project roadmap
- [📐 Architecture](docs/ARCHITECTURE.md) - System architecture and components
- [📄 License](LICENSE) - GNU General Public License v3.0
