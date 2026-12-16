# AGENTS.md

Guidelines for coding agents working in this repository.

## Overview

**ISPMan** is a multi-tenant ISP management platform and FreeRADIUS 3 provisioning service written in **Go 1.26**, backed by **PostgreSQL 16**, and deployed in layered **Docker Compose** containers (`postgres`, `ispman`, `freeradius`).

## Project Layout

- `go.mod` / `go.sum`: Go module (`github.com/carlosrabelo/ispman`) at repository root.
- `ispman/`: All Go source code (never place `.go` files at the repository root).
  - `ispman/cmd/ispman/main.go`: Thin entry point (`<= 50` lines; flag parsing, config loading, signal handling, and `web.Run` delegation only).
  - `ispman/internal/config/`: Environment configuration (`HTTP_ADDR`, `DATABASE_URL`, `SESSION_SECRET`, `AUTO_MIGRATE`, `SEED_DEMO`, `FREERADIUS_DEFAULT_SECRET`).
  - `ispman/internal/db/`: Embedded SQL migrations (`001_freeradius_schema.sql`, `002_ispman_schema.sql`) and idempotent seeder (`SeedDefaults`).
  - `ispman/internal/domain/`: Tenant, subscriber, plan, area, NAS, operator, and report models plus username/IP/contract normalization and RBAC helpers.
  - `ispman/internal/radius/`: Deterministic FreeRADIUS 3 sync engine (`BuildSyncPlan`, `SyncSubscriberTx`, `DeleteSubscriberTx`, `SyncPlanGroupTx`, `ResyncProvider`).
  - `ispman/internal/auth/`: Bcrypt password hashing and SHA-256 session token helpers.
  - `ispman/internal/store/`: Parameterized PostgreSQL queries (`$1, $2...`) and transactional mutations.
  - `ispman/internal/web/`: Go `http.ServeMux` server, embedded HTML templates, CSS/logos, session/API auth middleware, and REST JSON API under `/api/v1/`.
- `docker/freeradius/`: FreeRADIUS 3 PostgreSQL `sql` module configuration (`docker/freeradius/sql`) and `Dockerfile`.
- `Dockerfile` & `docker-compose.yml`: Layered runtime (`postgres` -> `ispman` -> `freeradius`).
- `.make/` & `Makefile`: Orchestration and shell scripts (`build.sh`, `test.sh`, `install.sh`, `uninstall.sh`, `package.sh`).

## Workflows

Use `Makefile` targets as the standard developer interface:

```bash
make quality       # go fmt ./... && go vet ./...
make test          # Run all Go unit tests (.make/test.sh)
make build         # Build binary into bin/ispman (.make/build.sh)
make package       # Build Debian .deb into dist/ (requires prior make build)
make docker-up     # Build and start postgres, ispman, and freeradius containers
make docker-down   # Stop Docker Compose stack
make radtest USER=<radius_user> PASS=<password>
```

## Engineering Invariants

1. **Dynamic Multi-Provider Tenancy**:
   - All tenant configuration (branding, connection sheet metadata, `radius_username_mode`: `plain` | `prefix` | `realm`, plans, areas/towers, NAS links) lives in PostgreSQL (`providers`, `plans`, `areas`, `provider_nas`). Never hardcode provider names, prefixes, domains, or NAS IPs in Go code.
   - Changing a provider's RADIUS identity mode, prefix, or realm requires calling `radius.ResyncProvider` (exposed in UI and `POST /api/v1/providers/{id}/resync`) to recompute `subscribers.radius_username` and resync RADIUS tables atomically.
2. **Atomic FreeRADIUS 3 Synchronization**:
   - Every subscriber mutation (`CreateSubscriber`, `UpdateSubscriber`, `SetSubscriberStatus`, `DeleteSubscriber`) MUST execute inside a PostgreSQL transaction alongside `radius.SyncSubscriberTx` or `radius.DeleteSubscriberTx`.
   - Active subscribers with `plan.SyncRadius == true` write `Cleartext-Password :=` to `radcheck`, group membership to `radusergroup`, and optional `Framed-IP-Address :=` to `radreply`. Blocked, canceled, or non-RADIUS plans remove all rows from `radcheck`, `radreply`, and `radusergroup`.
   - Plan changes sync `radgroupreply` via `radius.SyncPlanGroupTx`.
3. **Tenant-Scoped RADIUS & Reporting Queries**:
   - Online sessions (`radacct`) and static IP allocations (`radreply`) MUST join `subscribers` on `radius_username` and filter by `provider_id`.
   - All SQL queries MUST use `$1, $2...` placeholders; never concatenate user input into SQL strings.
4. **Authentication & RBAC**:
   - Operator passwords use `bcrypt` (`auth.HashPassword` / `auth.VerifyPassword`). Sessions store SHA-256 token hashes in `sessions` with `HttpOnly` cookies.
   - Enforce role checks (`domain.CanEditSubscribers`, `CanChangePlan`, `CanDeleteSubscribers`, `CanManageLifecycle`, `CanAssignStaticIP`, `CanViewReports`, `CanViewFinancialReports`, `CanManageProvider`, `CanManageAllProviders`) in both HTML and `/api/v1/` handlers.
5. **FreeRADIUS Docker Configuration**:
   - `docker/freeradius/sql` sets `read_clients = yes` (`client_table = "nas"`), which connects to PostgreSQL at daemon startup (`depends_on: ispman` healthy ensures migrations and `nas` seed already exist). Do not run `freeradius -XC` during `docker build` while `read_clients = yes` is enabled, because PostgreSQL is unavailable at image build time.
6. **Repository Hygiene**:
   - Keep `bin/.gitkeep` tracked and preserve `/ispman` + `!/ispman/` in `.gitignore` so the `ispman/` Go source tree is never ignored (`git check-ignore -v ispman/cmd/ispman/main.go` must output nothing).
   - Keep `README.md` and `README-PT.md` structurally synchronized (`diff <(grep "^#" README.md | sed "s/ .*//") <(grep "^#" README-PT.md | sed "s/ .*//")` must be empty).
