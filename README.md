# ISPMan

Multi-tenant ISP management platform and FreeRADIUS 3 provisioning service written in Go and backed by PostgreSQL.

## Highlights

- Dynamic database-driven multi-provider tenancy replacing hardcoded PHP configuration files and separate tables
- Configurable RADIUS username formatting per provider (`plain`, `prefix`, or `realm`) with one-click full provider resync
- Atomic PostgreSQL transactions keeping subscriber lifecycle (`active`, `blocked`, `canceled`) and `radcheck`/`radreply`/`radusergroup` synchronized
- Static IP (`Framed-IP-Address`) and bandwidth group (`radgroupreply`) management synchronized directly to FreeRADIUS 3
- Twelve management reports with drill-down filtering, printable per-provider connection sheets, and live `radacct` online session views
- Role-based access control (`viewer`, `attendant`, `manager`, `admin`, `superadmin`) with bcrypt password hashing and server-side sessions
- Ready-to-run layered Docker Compose stack (`postgres`, `ispman`, `freeradius`)

## Prerequisites

- **Go 1.26+** — required to build from source without Docker
- **Docker & Docker Compose** — required to run the full PostgreSQL + ISPMan + FreeRADIUS 3 stack

## Installation

### Build from Source

```bash
git clone https://github.com/carlosrabelo/ispman.git
cd ispman
make build
```

Install to `~/.local/bin` (default), or set `PREFIX` for a custom prefix. System-wide install is via a `.deb`:

```bash
make install
make uninstall
make package
sudo dpkg -i dist/*.deb
```

### Run with Docker Compose

```bash
cp .env.example .env
make docker-up
```

## Quick Start

```bash
make docker-up
# Open http://localhost:8080 and sign in with admin / admin123
make radtest USER=joao PASS=secret
```

## Usage

### Start the stack and verify health

```bash
make docker-up
curl -sf http://localhost:8080/healthz
```

### Test FreeRADIUS authentication

```bash
make radtest USER=pn.maria PASS=12345678
```

### Use the REST JSON API

```bash
curl -u admin:admin123 http://localhost:8080/api/v1/providers
curl -u admin:admin123 -H "X-Provider-ID: 1" http://localhost:8080/api/v1/subscribers
```

## Configuration

Copy `.env.example` to `.env` and adjust as needed:

```dotenv
HTTP_ADDR=:8080
POSTGRES_USER=ispman
POSTGRES_PASSWORD=ispman_secret
POSTGRES_DB=ispman
DATABASE_URL=postgres://ispman:ispman_secret@localhost:5432/ispman?sslmode=disable
SESSION_SECRET=change-me-in-production-use-random-32-bytes
AUTO_MIGRATE=true
SEED_DEMO=true
FREERADIUS_DEFAULT_SECRET=testing123
```

## Project Layout

```text
ispman/
├── cmd/ispman/      # Thin Go entry point
├── internal/
│   ├── auth/        # Bcrypt password hashing and session token helpers
│   ├── config/      # Environment configuration loader
│   ├── db/          # Embedded PostgreSQL + FreeRADIUS 3 migrations and seeder
│   ├── domain/      # Multi-provider models, identity rules, and RBAC helpers
│   ├── radius/      # FreeRADIUS 3 sync engine (radcheck/radreply/radusergroup)
│   ├── store/       # Parameterized PostgreSQL queries and transactions
│   └── web/         # HTTP server, HTML templates, static assets, and REST API
docker/freeradius/   # FreeRADIUS 3 SQL PostgreSQL configuration and Dockerfile
bin/                 # Compiled binaries (git-ignored)
.make/               # Build, test, install, and packaging scripts
```

## Development

```bash
make build           # Compile binary to bin/ispman
make test            # Run all unit tests
make quality         # Format and vet Go source
make install         # Install binary to ~/.local/bin
make uninstall       # Remove from ~/.local/bin
make package         # Build .deb into dist/ (binary at /usr/bin)
make deb             # Alias for package
make docker-up       # Start PostgreSQL, ISPMan, and FreeRADIUS 3 stack
```

## License

This project is licensed under the MIT License — see [LICENSE](LICENSE) for details.
