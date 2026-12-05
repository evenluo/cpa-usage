# CPA data contract

Status: current
Authority: [Accounting v2 direct cut](accounting-v2-direct-cut.md), ADR 0008 and ADR 0009.

CPA Usage supports the Accounting v2 queue contract pinned to CPA v8.1.15 at `720de54a1f26acd9dc50b08ae7132ba5ba2fbc80`. Accounting v2 itself (`accounting_version=2`, `token_breakdown` schema 2) is unchanged since v7.2.152 (`c76dfd4e0edabab9000628b1560ab8ab379eadb8`), so v7.2.152 producers remain admissible; v8 adds optional per-attempt observations (service tiers, response model, cache-write TTL split, upstream-reported cost) that stay absent when a producer or upstream does not report them. See [Canonical usage accounting](usage-accounting-contract.md#upstream-observations). It has no old-producer mode, mixed-version decoder, legacy metric fallback or feature switch. [Canonical usage accounting](usage-accounting-contract.md) defines admission, metric units, quality, estimates and raw/rollup ownership.

Account availability, auth renewal, passive quota and model definitions are observations from CPA management responses. Missing quota, renewal or capability facts remain unknown even on a supported producer; they are not healthy/zero values. Retry eligibility is not a recovery guarantee. Registered model support does not prove current routing availability. Source timestamps and truthful partial reads remain necessary runtime semantics.

Auth-file metadata uses the CPA v8 credentials contract verified against v8.0.53: `/v8/management/credentials`, `/v8/management/credentials/models` and `/v8/management/credentials/status`. There is no v0 metadata fallback, so these reads and account toggles require CPA v8. The usage queue, provider configuration, generic API-call and model-definition endpoints retain their existing contracts.

The nullable `auth_renewal` SQLite JSON snapshot and additive API field preserve CPA's `requires_sign_in`, `renewal_state`, `recovery_stage`, access-token expiry, next refresh, next action, recovery hint, and structured refresh-error code/HTTP status. The upstream refresh-error message is not retained. Live Capacity presents `awaiting_first_renewal` in Account details as “Renewal not yet verified”: it reports missing renewal verification, not an active task or an account failure. The record changes when CPA reports a different state; elapsed time and successful usage do not establish renewal verification. Each successful metadata sync or account-toggle readback replaces the complete snapshot, clearing facts omitted by the newer response; a failed fetch does not fabricate a new observation. Existing rows and pre-v8 API consumers remain compatible, while the CPA metadata source requirement is intentionally incompatible with pre-v8 CPA.

Passive quota uses the existing successful auth-file snapshot, preserves its original observation time and never merges into manual probe evidence. Registered Model Support stays an explicit bounded selected-scope request: 12 accounts, concurrency 4, 15 seconds, at most 36 upstream GETs. It adds no persisted catalog, worker or automatic retry.

## Upgrade and release

The supported upgrade source is published main, not an unpublished intermediate branch. Raw historical usage and local rates/aliases are retained. Schema migration precedes ingestion startup, initializes historical accounting absence in existing rollups and leaves existing coverage checkpoints unchanged. Old raw event token fields are archival only; inactive derived rollup scalar columns are removed. No history-wide accounting reconstruction is scheduled.

Prepare an explicit verified Accounting v2 image for the independently managed CPA application; confirm its queue contract against that version's offline fixture or a non-production capture. Before restarting the in-memory producer, pause requests and let the published consumer drain the upstream queue and local pending/process_failed inbox. Stop the consumer and take a verified pre-upgrade SQLite copy, upgrade CPA first, then deploy the integrated consumer and verify a controlled attempt before resuming requests. See [Accounting v2 cutover steps](../deploy/self-hosted-cutover-runbook.md#accounting-v2-cutover). The accounting migration checks this condition and fails without deleting rows if processing is incomplete. This replaces the historical queue-key identity adapter with one pre-upgrade boundary. Future unsupported producer messages are isolated as `decode_failed`. Do not infer that an image tag or anonymous health establishes payload compatibility. No production queue should be popped merely for validation.

SQLite opens/migrates before scheduled backup startup, so scheduled backups cannot supply a pre-migration copy. Transactional migration and its ledger establish forward application/idempotence, not old-binary rollback compatibility or restoration of omitted upstream facts.

The existing `.github/workflows/release.yml` remains the sole production release owner. This implementation neither deploys nor mutates provider/production database state. Any actual deployment must verify exact artifact identity, terminal deployment result, health, and authenticated behavior separately.

## Usage stream transport

Usage records arrive primarily over `SUBSCRIBE usage` and are backfilled with `LPOP usage` from whatever CPA queued while no subscriber was attached; both paths share the inbox projection and identity rules. [ADR 0010](../adr/0010-subscribe-first-usage-ingest.md) owns the transport decision and the recommended CPA setting `observability.usage.redis-usage-queue-retention-seconds: 3600` (verified against CPA v8.1.15).

## Credential error events

CPA publishes one JSON event on the `errors` pub/sub channel for each failed upstream attempt (CPA v7.1.44+, verified against v8.1.15 `sdk/cliproxy/auth/error_events.go`). CPA Usage stores the latest event per `auth_index` as the nullable `usage_identities.credential_error` JSON snapshot and returns it as the additive `credential_error` field of usage identities:

- Kept: event `timestamp` (as `occurred_at`), receive time, provider, model, HTTP status, `code`, `retryable`, bounded `auth_status.status`, `disabled`, `unavailable`, `next_retry_after`, and `quota` (`exceeded`, `reason`, `next_recover_at`, `backoff_level`) for the credential and for the failed model.
- Dropped: `body`, `status_message` and `auth_id`. `code` and quota `reason` are kept only as machine tokens (letters, digits, `_ - . :`, at most 64 characters); free text is dropped because it can carry upstream response content.
- An older event never replaces a newer one. Metadata sync never overwrites the snapshot, and events for an `auth_index` that metadata sync has not seen are skipped.
- CPA publishes no success events, so recovery is only observed through metadata sync. Live Capacity treats the event as the current account state only while it is newer than the latest metadata snapshot (shown as a "Quota cooldown" notice when quota is exceeded); it always remains visible as "Latest CPA error event" in Account details. `next_recover_at` is CPA's earliest re-admission time, not a provider reset or recovery guarantee.
- The channel has no queue: events published while CPA Usage is disconnected are not recovered.
