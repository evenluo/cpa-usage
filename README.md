# CPA Usage

[![Verify](https://github.com/evenluo/cpa-usage/actions/workflows/verify.yml/badge.svg)](https://github.com/evenluo/cpa-usage/actions/workflows/verify.yml)
[![Latest tag](https://img.shields.io/github/v/tag/evenluo/cpa-usage?sort=semver)](https://github.com/evenluo/cpa-usage/tags)
[![License: MIT](https://img.shields.io/github/license/evenluo/cpa-usage)](LICENSE)
[![Security](https://img.shields.io/badge/security-policy-2ea44f)](SECURITY.md)

Self-hosted usage intelligence dashboard for CPA usage data, with shared login for `/usage` deployments, human-readable key aliases, cost, token volume, request health, and pricing reference data.

![Usage Intelligence dashboard screenshot](docs/assets/github-homepage/usage-intelligence-dashboard.png)

CPA Usage turns CPA usage data into a human-readable operating workspace without becoming a general CPA administration console. It keeps the stable CPA usage keeper backend foundation for queue consumption, SQLite persistence, migrations, pricing semantics, auth/session, and Docker-friendly deployment, then adds a React analytics frontend for people who need to read usage patterns quickly.

The application owns one bounded shutdown path for HTTP and background work. Usage ingest subscribes to CPA's `usage` channel and drains the CPA queue as backfill; set CPA's `redis-usage-queue-retention-seconds` to 3600 so records CPA queues while CPA Usage is down survive a restart; records in flight at the moment of a disconnect can still be lost ([ADR 0010](docs/adr/0010-subscribe-first-usage-ingest.md)). Delivered records still have an explicit delivery-to-SQLite loss window; it does not guess at recovery after an ambiguous pop. See the [project contract](docs/project/contract.md) and [Redis inbox ADR](docs/adr/0008-redis-inbox-replay-and-loss-window.md) for the current operational boundaries.

## Highlights

- **Shared self-hosted login**: CPA Usage can share auth/session state with the CPA root service when deployed under `/usage`, so operators do not need a separate login loop for the usage dashboard.
- **Human-readable key aliases**: operators can label raw CPA keys with Key Aliases, read dashboards by those aliases, and still keep the masked CPA key available for traceability.

## What It Does

- **Usage Intelligence**: selected-window KPIs, hourly or daily trends, provider filters, key leaderboards, model distribution, deterministic insights, activity heatmap, request health, recent request evidence, and restricted Live Capacity with retained quota observations and explicit manual refresh.
- **Reference Data**: human-readable Key Aliases and Cost Rates that make raw CPA usage data understandable without writing alias data back to CPA.
- **Operations Console**: lightweight sync, runtime, shared-login access, and logout state for the usage dashboard.
- **Self-hosted persistence**: local SQLite data, migrations, and logs under the configured work directory.
- **Docker-friendly release path**: immutable GHCR version tags and deployment docs for Dokploy or other self-hosted environments.

## Quickstart

The dashboard requires Safari 16.4+, Chrome 111+, or Firefox 128+ (Tailwind CSS 4 browser requirements).

CPA Usage needs a reachable CPA service and a CPA management key. It does not ship a standalone demo backend. It attaches to an existing CPA service; it does not replace CPA or write CPA configuration. Details, queue ownership, and shared login are in [sidecar install](docs/deploy/sidecar-install.md).

### Existing CPA

```bash
set -a && source deploy/example/release-pins.env && set +a
export CPA_MANAGEMENT_KEY='<cpa-management-key>'
export CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP=1
./scripts/install-cpa-usage.sh
```

Or merge `deploy/example/release-pins.env` with `deploy/example/cpa-usage.sidecar.env.example`, then start [docker-compose.example.yml](docker-compose.example.yml). Open `http://127.0.0.1:8080/usage` for password login; same-origin sharing still needs a reverse proxy.

### CPA and Usage stack

Use [deploy/example/cpa-usage.stack.compose.yml](deploy/example/cpa-usage.stack.compose.yml) only when this compose file should create CPA. Keep `cpa-usage.service.yml` next to that file.

### Local development

```bash
cp .env.example .env
npm --prefix ./web ci
```

Edit `.env` and set at least:

```dotenv
CPA_BASE_URL=http://127.0.0.1:8317
CPA_MANAGEMENT_KEY=replace-with-your-management-key
```

```bash
make dev-app
```

`make dev-app` builds the frontend, then starts the Go application that serves both the embedded UI and `/api/v1` from one origin. It uses `.env` by default; set `ENV_FILE=/path/to/file` to select another environment file.

`make dev-frontend` runs isolated Vite HMR on port `5173`. It has no API proxy and is not an integrated UI/API or end-to-end entrypoint. Use it only for frontend-only iteration; rebuild with `make dev-app` to exercise the real embedded application path.

For self-hosted shared login between the CPA root service and this `/usage` service, see [self-hosted shared login](docs/deploy/self-hosted-shared-login.md).

## Architecture At A Glance

```mermaid
flowchart LR
  CPA[CPA service] --> Queue[CPA queue consumption]
  CPA --> API[CPA management API]
  Queue --> Store[(SQLite)]
  API --> Store
  Store --> Go[Go API]
  Go --> Web[React Usage Intelligence dashboard]
  Web --> Operator[Operator]
```

Repository boundaries are intentionally small:

- `cmd/server` and `internal/*` own the Go server, CPA clients, SQLite persistence, queue consumption, auth/session, and API contracts.
- `web/` owns the React, TypeScript, Vite, Tailwind, and shadcn-style analytics workspace.
- `docs/project/contract.md` and `docs/project/layout.md` are the current project-level source of truth for contribution rules and ownership boundaries.

## Deployment

Production images are published as immutable GHCR version tags. Do not deploy `latest`.

The public attach path is the sidecar installer or [docker-compose.example.yml](docker-compose.example.yml). Image pins live in [deploy/example/release-pins.env](deploy/example/release-pins.env).

For Dokploy, this repository owns only the independent `cpa-usage` Compose app. The release workflow renders `deploy/dokploy/cpa-usage.compose.yml`, updates the Dokploy app referenced by `DOKPLOY_CPA_USAGE_COMPOSE_ID`, and deploys that app only. Adjacent CPA infrastructure such as the root CPA service, its Postgres database, and other proxy services is outside the release blast radius.

Deployment docs:

- [Attach CPA Usage to CPA](docs/deploy/sidecar-install.md)
- [Dokploy release chain](docs/deploy/dokploy-release.md)
- [Self-hosted shared login](docs/deploy/self-hosted-shared-login.md)
- [Operations (pricing seed, cache-column recovery)](docs/deploy/operations.md)

For Dokploy, set environment-specific values in Dokploy, not in git:

```dotenv
PUBLIC_HOST=<your-cpa-host>
MANAGEMENT_PASSWORD=<existing CPA management password>
CPA_USAGE_LOGIN_PASSWORD=<usage-dashboard-login-password>
AUTH_SESSION_SECRET=<random-secret-with-at-least-32-characters>
AUTH_SESSION_COOKIE_DOMAIN=<your-cpa-host>
```

### CPA server ID

CPA Usage binds its database to the first CPA server ID (`server.server-id`, CPA v8.1.0+) it observes. If a different ID answers later, usage ingestion and CPA requests pause until an operator chooses on the Operations page, and usage CPA produces during the pause can be lost. See [CPA instance identity guard](docs/design/cpa-instance-identity.md).

CPA keeps its server ID across restarts only when it can persist it into its config file. If that file is read-only (for example a read-only mount or ConfigMap) or is not on persistent storage (for example baked into the image and lost when the container is recreated), CPA generates a new ID on every start, and each CPA restart pauses ingestion. For such deployments, set the ID explicitly in the CPA config:

```yaml
server:
  server-id: "<nonzero hyphenated UUID>"
```

For a CPA Usage database that is already bound, use the bound ID shown on the Operations page so the binding stays valid; otherwise generate one with `uuidgen`. Removing `server.server-id` through the CPA management API, or replacing the whole config without it, also gives CPA a new ID.

## Verification

Run local checks from the repository root:

```bash
make verify-backend
make verify-frontend
make verify-install
```

`make verify` runs backend, frontend, and public install checks. `make verify-backend` runs backend tests and `go vet`. `make verify-frontend` installs frontend dependencies with `npm ci`, then runs lint, typecheck, Vitest feature tests through `make test-frontend`, and mobile Playwright checks. `make verify-install` checks the sidecar/stack templates and image pins. `make verify-docker` builds the deployment image. GitHub Actions runs backend, frontend, and install verification for pull requests and pushes to `main`.

Common focused targets:

```bash
make test-backend
make fmt-backend
make vet-backend
make build-backend
make test-frontend
make lint-frontend
make typecheck-frontend
make build-frontend
```

The Makefile is the canonical repository-root entrypoint for common development and verification tasks. Targets intentionally stay as thin wrappers around Go and npm commands; use the underlying tools directly for focused package or file-level work.

Deployment verification has two distinct levels: `make verify-dokploy-compose` is the canonical fail-closed Compose gate and requires Docker Compose plus `jq`; `make verify-dokploy-compose-static` is a narrower static-only check and cannot satisfy the release gate. `make verify-dokploy-release` combines the canonical Compose gate with local release decision fixtures.

## Project Docs

- [Project contract](docs/project/contract.md): repository positioning, compatibility rules, naming rules, documentation rules, shared contribution invariants, and risk-matched verification policy.
- [Project layout](docs/project/layout.md): current backend package ownership, frontend ownership, and documentation source-of-truth boundaries.
- [CPA data contract](docs/design/cpa-data-contract.md): supported producer fields, canonical direct cut, SQLite upgrades, and release evidence boundaries.
- [Sidecar install](docs/deploy/sidecar-install.md): existing-CPA attach contract, stack template, and queue ownership.
- [Domain glossary](CONTEXT.md): product vocabulary for Usage Intelligence, Reference Data, Operations Console, Request Evidence, Cost Rates, and Key Aliases.
- [Architecture decisions](docs/adr/): accepted architecture decisions.
- [Contributing](CONTRIBUTING.md): local setup, development entrypoints, PR verification, and project boundaries.
- [Security policy](SECURITY.md): vulnerability reporting scope and private-data handling expectations.

## Non-Goals

CPA Usage is intentionally scoped to usage intelligence. Restricted Live Capacity does not make it a CPA admin console or native quota-management surface; it is also not a raw event audit log, backup browser, log inspector, or replacement for the CPA root service.
