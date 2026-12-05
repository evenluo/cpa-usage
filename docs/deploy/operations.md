# Operations

Recurring operator procedures for a running CPA Usage deployment. Release and deploy steps live in [Dokploy release chain](dokploy-release.md).

## Backups

CPA Usage has no built-in backup. Back up the data volume at the platform level, for example with a scheduled volume backup in Dokploy, or by copying the SQLite file while the container is stopped. Installations upgraded from a version that had the built-in backup still have a `backups/` folder in the data volume; nothing prunes it anymore and it can be deleted by hand. Leftover `BACKUP_*` environment variables are ignored.

## Correct existing cache-column constraints

Some existing installations have `usage_events.cache_read_tokens` and `cache_creation_tokens` declared `NOT NULL DEFAULT 0`. Accounting v2 intake leaves these archival scalar fields absent and writes canonical buckets instead. Such installations reject otherwise valid messages with `NOT NULL constraint failed: usage_events.cache_read_tokens` (or `cache_creation_tokens`), then mark them `discarded` after five processing failures. A healthy process does not establish successful ingestion.

The forward migration `20260907_make_usage_event_cache_columns_nullable` corrects these two columns to the existing nullable entity contract. It preserves historical values, event IDs, indexes, triggers, table constraints and the autoincrement high-water mark in the existing migration transaction. Already-nullable databases need no table rebuild. This is a compatible schema correction; it does not change canonical accounting, infer historical tokens, or upgrade CPA.

For an affected installation:

1. Take a coherent SQLite backup outside the live volume, restrict its permissions, and verify `PRAGMA integrity_check` before releasing the correction through the existing release chain.
2. Verify the exact deployed consumer image and migration ledger, check both columns have `notnull = 0` in `PRAGMA table_info(usage_events)`, and confirm new v2 attempts reach `usage_events` with valid canonical facts.
3. Before recovery, take another coherent backup and record the exact retained inbox IDs for this constraint failure. Confirm their persisted JSON still contains the supported v2 envelope. Do not reset unrelated `discarded` or `decode_failed` rows.
4. In one operator-controlled transaction, return only those identified constraint-failure rows that remain `discarded` to `pending`, reset their processing attempt count and error, and let the existing consumer process them. Preserve each row's ID, payload and `popped_at`; these own deterministic replay and the `redis-inbox:<id>` event key. No producer queue pop is needed for recovery.
5. Match every selected ID to its canonical usage event, check affected hourly aggregates and authenticated dashboard reads, and confirm fresh traffic continues to ingest without this failure. Failure rows are retained for only seven days; a deployment alone does not retry discarded rows. Records no longer present in the inbox or a verified backup cannot be reconstructed by this procedure.

## Seed Model Pricing

Seed model Cost Rates after the service has started and migrations have completed. The seed script is idempotent and only inserts missing rows in `model_price_settings`; existing prices (including custom values and explicit zero prices) are preserved. Run it explicitly against the deployed database: deploying an image does not seed prices.

Verify current pricing sources before changing values:

- `https://openai.com/api/pricing/`
- `https://developers.openai.com/api/docs/pricing`

New entries verified on 2026-09-06 (USD per 1M tokens):

| Model | Input | Output | Cache read |
| --- | ---: | ---: | ---: |
| `gpt-6-astra` | 10.00 | 50.00 | 1.00 |
| `kimi-k3` | 3.00 | 15.00 | 0.30 |

Sources: [GPT-6 Astra](https://developers.openai.com/api/docs/models/gpt-6-astra), [Kimi API](https://platform.kimi.ai/). These are reference token rates. GPT-6 uses Standard pricing for at most 272K input tokens; the rate schema does not represent long-context multipliers or Batch pricing; Fast (priority) and Flex rates are optional per-model Service tier rates. Cache-write input uses the optional Cache write rate (and Cache write 1h rate for 1h-TTL writes CPA reports); when empty it stays at the prompt rate.

Added and verified on 2026-09-30 (USD per 1M tokens):

| Model | Input | Output | Cache read |
| --- | ---: | ---: | ---: |
| `gpt-6.1-sol` | 2.00 | 10.00 | 0.10 |

Source: [GPT-6.1 Sol](https://developers.openai.com/api/docs/models/gpt-6.1-sol). These rates use Standard pricing for at most 272K input tokens, with the same three-rate estimate limitations described above. Cache writes cost $2.50 per 1M tokens upstream; set that as the model's Cache write rate, otherwise the local estimate applies the input rate to cache-write tokens.

On the deployment host:

```sh
scp scripts/seed-model-pricing.sh <deployment-host>:/tmp/seed-model-pricing.sh

ssh <deployment-host>
cd <compose-directory>
stamp=$(date -u +%Y%m%dT%H%M%SZ)
backup=<backup-directory>/pre-model-pricing-$stamp.tgz
data_dir=/var/lib/docker/volumes/<cpa-usage-data-volume>/_data
tar -C "$data_dir" -czf "$backup" .

docker run --rm \
  -v <cpa-usage-data-volume>:/data \
  -v /tmp/seed-model-pricing.sh:/seed-model-pricing.sh:ro \
  alpine:3.20 \
  sh -lc 'apk add --no-cache sqlite >/dev/null && sh /seed-model-pricing.sh /data/app.db'
```
