# CPA instance identity guard

Status: current
Authority: [CPA data contract](cpa-data-contract.md).

One CPA Usage database holds the usage and metadata of exactly one CPA instance. CPA >= v8.1.0 has a stable server ID (`server.server-id`, a UUID), returned by `GET /v8/management/server/server-id` and in the `X-CPA-SERVER-ID` header of every authenticated management response. CPA Usage uses it to refuse data from a different instance, for example after `CPA_BASE_URL` or `REDIS_QUEUE_ADDR` is pointed at another deployment, or when a load balancer alternates between instances.

## Binding

- The first server ID observed after start-up, from a management response or the probe, is persisted in the singleton `cpa_instance_bindings` row. An upgraded database binds on its first observation; history recorded before that is not attributed retroactively.
- Every successful response from the guarded CPA client is admitted before its body is decoded. A mismatching header makes the call fail with `cpa instance mismatch`, so metadata sync, account toggles, quota calls, model support and pricing reads never write another instance's data.
- The Redis data stream carries no identity. Before each queue pull the guard re-reads the server ID at most every 15 seconds and refuses the pull on a mismatch. Rows already in the local inbox were admitted when pulled and keep processing. A `REDIS_QUEUE_ADDR` that points somewhere other than `CPA_BASE_URL` can only be verified through the HTTP side; operators should keep both on the same instance.

## Evidence rules

- Only a positive mismatch blocks. A response without the header (CPA < v8.1.0, or `/v1/models`), a 404 from the server-ID route, or a failed probe is not evidence of a different instance. The page reports these as *Not verifiable* or *Checking*, and ingestion continues.
- A mismatch latches: even if the bound instance answers again, nothing is admitted until an operator decides. Alternating instances behind one address must not interleave into one database.
- In-flight counts are read through the same guarded client; they are a live observation and are not stored.

## Operator resolution

The Operations page shows the bound and observed IDs. `POST /api/v1/cpa/instance/binding` with `server_id`:

- the **bound** ID keeps the binding, clears the latch and resumes once that instance answers again;
- the **observed** ID rebinds this database to the new instance. Existing history stays; new usage from the new instance is recorded into the same database. Use this only when it is the same deployment with a new identity.

Any other ID returns 409, which protects against a stale page. CPA regenerates an ephemeral server ID on every restart when its config file cannot be written; such a deployment will show a mismatch after each CPA restart until its config is made writable or the operator rebinds.
