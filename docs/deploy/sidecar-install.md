# Attach CPA Usage to CPA

## Goal

Start CPA Usage next to an already running CPA service, or start a CPA and Usage stack. CPA Usage consumes the CPA usage queue. It does not replace CPA and does not write CPA configuration.

Image pins live in [`deploy/example/release-pins.env`](../../deploy/example/release-pins.env). The shared `cpa-usage` service lives in [`deploy/example/cpa-usage.service.yml`](../../deploy/example/cpa-usage.service.yml).

## Existing CPA

This is the supported path for an operator who already has CPA on the host.

CPA Usage needs:

- CPA v8, because the management surface it reads has no v0 fallback in this repository
- a host-reachable CPA URL, usually `http://127.0.0.1:8317`
- the CPA management key
- `observability.usage.usage-statistics-enabled: true` on that CPA instance
- a usage-queue RESP port that this host can reach
- confirmation that this is the only CPA Usage collector for that CPA instance

### Installer

Requires `curl`, `python3`, `openssl`, and Docker Compose (`docker compose` or standalone `docker-compose`).

From a repository checkout:

```bash
set -a && source deploy/example/release-pins.env && set +a
export CPA_MANAGEMENT_KEY='<cpa-management-key>'
export CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP=1
./scripts/install-cpa-usage.sh
```

`CPA_USAGE_IMAGE` comes from `CPA_USAGE_IMAGE`, then `HEAD`'s exact release tag, then `deploy/example/release-pins.env`. The installer:

1. Detects CPA at `http://127.0.0.1:8317` when `CPA_BASE_URL` is unset.
2. Validates the management key with `GET /v0/management/config`.
3. Fails if `GET /v0/management/usage-statistics-enabled` is not `true`.
4. Authenticates to the usage queue with Redis `AUTH` only. CPA RESP implements `AUTH`, `LPOP`, `RPOP`, and `SUBSCRIBE`; the installer does not `LPOP`.
5. Writes `$HOME/cpa-usage/docker-compose.yml`, `cpa-usage.service.yml`, and `.env`.
6. Starts the sidecar and runs `scripts/smoke-cpa-usage.sh` against `http://127.0.0.1:8080/usage`.

Steps 2 and 3 use `/v0/management`, which CPA v8 still serves. CPA Usage itself reads the v8 management surface only.

The installer does not change CPA configuration. If usage statistics are disabled, enable them in CPA and rerun. The stack Compose template does not run that check; keep `observability.usage.usage-statistics-enabled: true` in the mounted CPA config.

Set `CPA_BASE_URL` when CPA is not on `127.0.0.1:8317`. Set `REDIS_QUEUE_ADDR` when the usage-queue RESP port is not the CPA HTTP host and port. An `https://` `CPA_BASE_URL` cannot derive the queue address automatically; set `REDIS_QUEUE_ADDR` to the host-reachable RESP `host:port`, and set `REDIS_QUEUE_TLS=true` only when that RESP port itself uses TLS.

### Compose

From the repository root:

```bash
cat deploy/example/release-pins.env deploy/example/cpa-usage.sidecar.env.example > .env
docker compose --env-file .env -f docker-compose.example.yml up -d
```

The sidecar container reaches a host CPA process at `http://host.docker.internal:8317`. CPA must publish or bind port `8317` on the host. This template does not join an unpublished Docker network.

Open `http://127.0.0.1:8080/usage`. That published port uses password login. Same-origin sharing with CPA still needs a reverse proxy.

## CPA and Usage stack

Use this only when you want this compose file to create CPA. Keep `cpa-usage.service.yml` next to the stack compose file.

```bash
mkdir -p cliproxyapi
cp deploy/example/cpa-usage.service.yml .
cp deploy/example/cpa-usage.stack.compose.yml docker-compose.yml
cat deploy/example/release-pins.env deploy/example/cpa-usage.stack.env.example > .env
cp deploy/example/cliproxyapi.config.example.yaml cliproxyapi/config.yaml
```

Set `CPA_MANAGEMENT_KEY` in `.env` to the same value as `management.secret-key` in `cliproxyapi/config.yaml`. Leave `observability.usage.usage-statistics-enabled: true`. Then:

```bash
docker compose --env-file .env -f docker-compose.yml up -d
```

Published `http://127.0.0.1:8080/usage` uses password login. Same-origin sharing with CPA still needs a reverse proxy.

## Queue ownership

After start, CPA Usage subscribes to the CPA `usage` channel as primary ingest and drains `LPOP usage` as backfill. Every subscriber receives every record, so a second CPA Usage collector on the same CPA instance ingests every record twice. Keep a single CPA Usage collector for each CPA instance. Other tools may subscribe alongside it; a tool that only uses `LPOP` sees an empty queue while CPA Usage is subscribed. See [ADR 0010](../adr/0010-subscribe-first-usage-ingest.md).

## Shared login

Password login works on `http://127.0.0.1:8080/usage`. Same-origin shared login with CPA requires both services on one browser origin, with CPA Usage under `/usage`. See [self-hosted shared login](self-hosted-shared-login.md).

## Compatibility

This path is additive. Existing Dokploy and local `make dev-backend` workflows are unchanged.

`scripts/smoke-cpa-usage.sh` still checks the CPA root path by default. The sidecar installer sets `REQUIRE_CPA_ROOT=false` because the published dashboard port is not the CPA origin.

The public sidecar compose defaults changed:

- `APP_BASE_PATH=/usage`
- `AUTH_ENABLED=true`
- `CPA_USAGE_LOGIN_PASSWORD` and `AUTH_SESSION_SECRET` are required
- `AUTH_SESSION_COOKIE_PATH` defaults to `/`
- `WORK_DIR` is `/data` in the container
- `APP_PORT` is `8080` in the container; the host port is `CPA_USAGE_HOST_PORT`
- `extra_hosts` maps `host.docker.internal` for a host CPA process
- advanced poller settings such as `REDIS_QUEUE_BATCH_SIZE` and usage-rollup backfill intervals are no longer passed through; the process defaults apply

Operators who copied the previous root-path example must set those values explicitly if they want that layout.

The installer and `make verify-install` accept either `docker compose` or standalone `docker-compose`. `make verify-install` fails when neither CLI is present.
