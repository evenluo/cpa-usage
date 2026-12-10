# Make CPA usage SUBSCRIBE the primary ingest and keep LPOP as backfill

CPA's Redis-compatible management stream offers two ways to read usage records: the `LPOP usage` queue and the `usage` pub/sub channel. Since CPA v7.0.7 `redisqueue.Enqueue` publishes each record to subscribers and returns without appending it to the queue whenever at least one `SUBSCRIBE usage` connection exists (verified in CPA v8.1.15 `internal/redisqueue/queue.go`). An LPOP-only consumer therefore silently receives nothing as soon as any other tool subscribes. Queue items also expire after `redis-usage-queue-retention-seconds` (default 60, maximum 3600).

## Decision

- CPA Usage keeps one long-lived `SUBSCRIBE usage` connection as the primary ingest. Pushed records go through the same replay-safe projection as popped records (ADR 0008) and are written to `redis_usage_inboxes` in batches of at most `REDIS_QUEUE_BATCH_SIZE` records or 250 ms. The persisted `PoppedAt` is the receive time.
- The LPOP drain keeps running unchanged as the backfill path. CPA only queues records while no subscriber is attached, which covers CPA Usage startup, reconnect gaps and the case where CPA drops a slow subscriber (its per-subscriber buffer is 256 records). While the subscription is healthy LPOP returns empty batches.
- Subscribe and LPOP deliver mutually exclusive record sets, so no content deduplication is added. Each inbox row remains one attempt (ADR 0009); identical payloads stay separate attempts. Reprocessing remains idempotent through the existing `redis-inbox:<row-id>` event key.
- CPA's usage control frames, `{"support_refresh":true}` on subscribe and `{"refresh":true}` after credential changes, are not usage records and are skipped before inbox persistence.
- When SQLite falls behind, the bounded in-memory buffer blocks the subscription reader. CPA then drops the subscriber and queues later records for LPOP instead of growing memory. That drop is not lossless: CPA discards the record that found the subscriber buffer full (its `publishToSubscribers` still reports a delivery) and the records left in that buffer.
- On shutdown the session sends `UNSUBSCRIBE` and keeps persisting frames CPA already wrote until CPA confirms or `REQUEST_TIMEOUT` passes; everything handed over is flushed to SQLite before the process exits. Records still inside CPA's per-subscriber buffer at that moment are discarded by CPA.
- A subscription that ends reconnects with exponential backoff (1 s up to 6 × `REDIS_QUEUE_ERROR_BACKOFF`). A CPA that rejects `SUBSCRIBE` is treated like any other ended session (`disconnected`, then backoff); LPOP keeps draining meanwhile. The pinned CPA contract always supports both channels, so there is no separate `unsupported` state.
- Every (re)subscribe on either channel first calls `AdmitCPASubscription`, where the CPA instance guard (server-id check, delivered with the v8 management API migration) refuses a stream from the wrong CPA. Without that guard it only validates the service.
- An authentication failure backs off straight to the maximum interval, so a rotated management key does not hasten CPA's per-IP ban.
- The CPA `errors` channel is subscribed on its own connection. It has no queue, so events published while disconnected are gone; they are point-in-time evidence, not a ledger. See [credential error events](../design/cpa-data-contract.md#credential-error-events).
- `GET /api/v1/status` reports `ingestion.usage_subscription_state` and `ingestion.errors_subscription_state` (`connecting`, `subscribed`, `disconnected`, `refused`, `stopped`).

## Operator guidance

Set CPA's queue retention to its maximum so restarts and deploys of CPA Usage do not lose records queued while no subscriber is attached:

```yaml
# CPA v8 config
observability:
  usage:
    redis-usage-queue-retention-seconds: 3600
# Flat key accepted by earlier configs: redis-usage-queue-retention-seconds: 3600
```

Other tools may subscribe to `usage` alongside CPA Usage; every subscriber receives every record. A tool that only uses LPOP will see an empty queue while CPA Usage is subscribed.

## Consequences

- Ingest no longer depends on being the only consumer of the CPA queue, and new attempts reach the inbox within about 250 ms instead of the LPOP idle interval.
- The pop-to-SQLite loss window of ADR 0008 now also covers pushed records, and CPA's pub/sub adds windows LPOP did not have: records in CPA's per-subscriber buffer (up to 256) are lost when CPA drops a slow subscriber, when a connection breaks, and at shutdown; records buffered in this process are lost on a crash. These are bounded and logged on our side as reconnects, not counted. There is no CPA acknowledgement protocol.
- A gap longer than the CPA queue retention while no subscriber exists still loses records. 3600 seconds is the largest window CPA allows.

## Compatibility

No API, schema or event-identity change for usage ingest. CPA builds without pub/sub support keep working through LPOP. The first deployment changes CPA-side behaviour visible to other tools: while CPA Usage is subscribed, the CPA usage queue stays empty.
