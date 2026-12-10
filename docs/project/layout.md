# CPA Usage Project Layout

Status: current
Layer: project-layout
Use for: locating code ownership boundaries before adding or moving files
Current SoT: this file

## Backend

The backend keeps a responsibility-based Go package layout. Choose an existing package by ownership before introducing a new package.

- `cmd/server`: executable entrypoint and SIGINT/SIGTERM signal boundary.
- `internal/app`: application wiring plus the single runtime lifecycle owner: admission closure, bounded HTTP drain, background-runner cancellation/wait, then database and log closure. Manual sync admission and manual-command `Last*` status also live here.
- `internal/api`: HTTP contracts, handlers, request parsing, response payloads, route-level API behavior, and the analytics/usage read-path provider seams consumed by handlers. Usage read-query normalization is API-owned and projects once into capability-specific repository filters.
- `internal/service`: write-path use cases and bounded upstream orchestration (usage intake, sync, reference data, account status toggles, explicit auth-file model-support loads, rollup backfill) that should not live in handlers or persistence code. Analytics and persisted usage read paths do not pass through this package; handlers call repository-backed readers through the seams defined in `internal/api`.
- `internal/repository`: SQLite/GORM persistence, migrations, analytics and usage read models, and SQL aggregation. It owns canonical identity, Cost completeness, API-key aggregate facts, and bounded raw attempt-performance percentiles and same-sample density histograms. Its Reader seams produce the read DTOs consumed by HTTP. Analytics source planning converges summary, trend, provider options, and snapshot assembly while retaining SQL-limited raw identity/API-key/model Adapters where [accepted parity and high-cardinality evidence](../design/analytics-raw-rollup-convergence.md) requires them.
- `internal/cpa`: CPA external API client boundaries and CPA DTOs, including the remote queue effect boundary that permits transport fallback only before a destructive command starts.
- Accounting-v2 queue DTOs live in `internal/cpa/usage_accounting.go`; `internal/service` projects their allowlisted facts, and `internal/repository/usage_accounting.go` owns canonical validation, per-attempt interpretation and the materialized valid/absent SQL availability state. The [accounting contract](../design/usage-accounting-contract.md) defines consumer and storage semantics.
- Selected-window canonical composition and state/quality counts use that materialized accounting state in the existing raw/hourly aggregation owner. `internal/api` projects summary accounting and per-attempt evidence; the existing Usage Intelligence view model and token/evidence presentation consume those facts without interpreting validity again.
- `internal/quota`: restricted auth-file capacity probes, successful-observation persistence orchestration and refresh-task lifecycle, plus the allowlisted pure normalizer for passive Claude/Codex quota observations used by **Live Capacity**. `internal/repository` owns the retained quota observations in SQLite. It is not CPA native quota administration.
- `internal/poller`: background queue consumption and polling execution.

Supporting backend packages keep focused ownership:

- `internal/auth`: session management and authentication primitives.
- `internal/backup`: SQLite backup and retention behavior.
- `internal/config`: environment loading and runtime configuration parsing.
- `internal/entities`: GORM persistence models and their small derived display helpers (for example `UsageIdentity.DisplayName`).
- `internal/logging`: process logging configuration.
- `internal/redact`: display-safe masking and stable redaction helpers.
- `internal/updatecheck`: release update checks.
- `internal/version`: build version metadata.

## Frontend

The current frontend lives in `web/` and uses React, TypeScript, Vite, Tailwind CSS 4, and shadcn-style UI primitives. `web/src/index.css` owns theme tokens, dark-mode styling, and custom animations; `web/vite.config.ts` integrates Tailwind through `@tailwindcss/vite`.

- `web/src/routes`: route files and route-level composition. Route files may own page-local React state, data fetching hooks, mutations, events, toasts, and layout composition.
- `web/src/features/usage-intelligence`: tested Usage Intelligence selected/fixed-window load planning and view-model derivation, including Model Mix, observed model mappings, deterministic Insights, and **Live Capacity** presentation facts.
- `web/src/features/reference-data`: tested Reference Data interaction, model logic, and page workbench state for Key Aliases and Cost Rates.
- `web/src/features/operations`: tested Operations Console presentation derivation for local runtime and ingestion observations, including explicit unavailable states.
- `web/src/hooks`: reusable API-facing hooks and query wrappers, including retained **Live Capacity** observation reads, manual refresh-task polling, and mutation-only **Registered Model Support** loads.
- `web/src/lib`: shared client utilities such as API access, formatting, and class-name helpers.
- `web/src/components/ui`: low-level reusable UI primitives.
- `web/src/components/charts`: chart components and chart-specific presentation helpers.
- `web/src/components/layout`: shared navigation and shell components.
- `web/src/components/intelligence`: Usage Intelligence presentation components that are narrower than a route but broader than a primitive.
- `web/src/components/reference`: Reference Data presentation components that are narrower than a route but broader than a primitive.
- `web/src/components/providers`: app-level React providers.
- `web/src/types`: shared frontend API and domain types.
- `web/src/test`: frontend test setup and contract fixtures.

Frontend feature behavior should live in `web/src/features/` when it is reusable, testable, or domain-specific. Route files should stay focused on page composition and interaction wiring.

## Documentation

Current SoT areas:

- `CONTEXT.md`: domain glossary, current product language, and product relationships.
- `docs/adr/`: accepted architecture decisions.
- `docs/project/`: repository-wide project contract and current layout ownership.
- `docs/deploy/`: deployment runbooks and current operational procedures, including the public sidecar install contract.
- `docs/agents/`: AI workflow, issue tracker, and agent documentation consumption rules.
- `docs/assets/`: public documentation image assets, including README and GitHub homepage screenshots.

## Public install

- `deploy/example/release-pins.env`: immutable image pins for the public attach path.
- `deploy/example/cpa-usage.service.yml`: shared `cpa-usage` Compose service.
- `docker-compose.example.yml`: existing-CPA sidecar Compose template. It extends the shared service.
- `deploy/example/`: stack Compose, sidecar/stack env examples, and the stack CPA config example.
- `scripts/install-cpa-usage.sh`: existing-CPA sidecar installer. It writes compose and env files; it does not change CPA configuration.
- `scripts/verify-install.sh`: structural checks for the public install files.

Historical or scoped evidence areas:

- `docs/design/`: product and implementation design documents. A design doc may be current for its scope, but dated verification and exploration notes are evidence rather than global project rules.
- `docs/prd/`: PRD artifacts and planning history.
- `docs/design/assets/`: supporting design images and artifacts.

When current behavior conflicts with older evidence, update the current SoT first and preserve historical documents as dated context unless the task explicitly asks to rewrite them.

Cross-cutting request demand, ingestion occupancy and maintenance budgets are documented in [performance governance](../design/performance-budget.md); they preserve these package owners.
