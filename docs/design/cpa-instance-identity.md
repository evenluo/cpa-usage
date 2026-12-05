# CPA instance identity guard

Status: current
Authority: [CPA data contract](cpa-data-contract.md).

One CPA Usage database holds the usage and metadata of exactly one CPA instance. CPA >= v8.1.0 has a stable server ID (`server.server-id`, a UUID), returned by `GET /v8/management/server/server-id` and in the `X-CPA-SERVER-ID` header of every authenticated management response. CPA Usage uses it to refuse data from a different instance, for example after `CPA_BASE_URL` or `REDIS_QUEUE_ADDR` is pointed at another deployment, or when a load balancer alternates between instances.

## Binding

- The first server ID observed after start-up, from a management response or the probe, is persisted in the singleton `cpa_instance_bindings` row. An upgraded database binds on its first observation; history recorded before that is not attributed retroactively.
- Every response from the guarded CPA client, including error responses such as a "config node not set" 404, is admitted before its status or body is interpreted. A mismatching header makes the call fail with `cpa instance mismatch`, so metadata sync, quota, model support and pricing reads never store another instance's data, and another instance's empty config never replaces this database's identities.
- While a mismatch is latched the client sends no request at all, so writes such as account toggles and quota API calls cannot reach the other instance.
- The Redis data stream carries no identity. Because a pull is destructive, the guard re-reads the server ID before every queue pull and refuses the pull on a mismatch. When the queue falls back to HTTP, the queue response itself is admitted by its header before any popped record is used, so a load balancer alternating instances between the probe and the pop is still caught. A mismatch latched by any concurrent response during the probe also blocks the pull. Rows already in the local inbox were admitted when pulled and keep processing.
- Subscribe mode uses the same probe before every (re)subscribe on the usage and errors channels; while a mismatch is latched, pushed usage and errors-channel credential events are refused instead of stored. A `REDIS_QUEUE_ADDR` that points somewhere other than `CPA_BASE_URL` can only be verified through the HTTP side; operators should keep both on the same instance.

## Evidence rules

- Only a positive mismatch blocks. A response without the header (CPA < v8.1.0, or `/v1/models`) or a failed probe is not evidence of a different instance; the page reports *Checking* and ingestion continues.
- A database that is not yet bound accepts a CPA without server identity (*Not verifiable*). Once a binding exists, a CPA that has no server-ID route (gin's plain-text 404) is treated as a mismatch: the bound instance had an identity, so an unidentifiable instance answering cannot be shown to be the same deployment. A disabled management surface (CPA Home mode or management turned off) answers an empty 404 and is reported as an error, not as an older CPA.
- A mismatch latches: even if the bound instance answers again, nothing is admitted until an operator decides. Alternating instances behind one address must not interleave into one database.
- In-flight counts are read through the same guarded client; they are a live observation and are not stored.

## Operator resolution

The Operations page shows the bound and observed IDs. `POST /api/v1/cpa/instance/binding` with `server_id`:

- the **bound** ID keeps the binding, clears the latch and resumes once that instance answers again;
- the **observed** ID rebinds this database to the new instance. Existing history stays; new usage from the new instance is recorded into the same database. Use this only when it is the same deployment with a new identity.

Any other ID, or a request while no mismatch is latched, returns 409, which protects against a stale page. When the answering CPA has no identity, only keeping the binding is offered.

## Compatibility impact

- Pre-v8.1.0 CPA: unchanged behaviour until a binding exists; nothing is enforced.
- While a mismatch is latched, usage is not pulled. CPA expires queued usage after `redis-usage-queue-retention-seconds` (default 60 s), so records produced by the answering instance during the pause can be lost. That is intended for a genuinely different instance; for a legitimate identity change the operator should resolve the banner promptly. A latch is logged at error level. CPA regenerates an ephemeral server ID on every restart when its config file cannot be written (for example a read-only config mount); such a deployment will show a mismatch, and pause ingestion, after each CPA restart until its config is made writable, `server.server-id` is set explicitly, or the operator rebinds.
