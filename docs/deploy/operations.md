# Operations

Recurring operator procedures for a running CPA Usage deployment. Release and deploy steps live in [Dokploy release chain](dokploy-release.md).

## Backups

CPA Usage has no built-in backup. Back up the data volume at the platform level, for example with a scheduled volume backup in Dokploy, or by copying the SQLite file while the container is stopped. Installations upgraded from a version that had the built-in backup still have a `backups/` folder in the data volume; nothing prunes it anymore and it can be deleted by hand. Leftover `BACKUP_*` environment variables are ignored.

## Schema baseline

The migrations written before 2026-12-05 were squashed into a schema baseline. A fresh database is created from the current entities; an existing database that applied every pre-baseline migration (its `schema_migrations` ledger holds `20261205_add_service_tier_pricing`) is adopted onto the baseline at startup. A database that never got that far fails to start with `database predates the 2026-12 schema baseline`. To upgrade it, start an image built from commit `382b9d1` (PR #197) through `703975a` once so the old migrations finish, then deploy the current image.

New schema changes go through `internal/repository/migration`. `TestFreshSchemaMatchesGolden` fails when the entity schema changes, as a reminder that existing databases need a migration (regenerating the golden file alone silences it), and `TestMigrationsApplyToEveryExistingShape` runs every migration against both the fresh and the upgraded schema shapes.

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

Added and verified on 2026-11-04 (USD per 1M tokens):

| Model | Input | Output | Cache read |
| --- | ---: | ---: | ---: |
| `gpt-6.1-terra` | 1.00 | 5.00 | 0.05 |

Source: [GPT-6.1 Terra](https://developers.openai.com/api/docs/models/gpt-6.1-terra). These rates use Standard pricing for at most 272K input tokens, with the same reference-rate limitations described above. Upstream cache-write pricing is $1.25 per 1M tokens for 30-minute retention and $2.50 for 12-hour retention; CPA's 30m/12h retention buckets are not separately modeled, so cache writes use the model's optional Cache write rate (or the input rate when empty). Long-context multipliers and Batch pricing are not represented.

Operator-approved local reference estimate on 2026-11-04 (USD per 1M tokens):

| Model | Input | Output | Cache read |
| --- | ---: | ---: | ---: |
| `kimi-k3-256k` | 3.00 | 15.00 | 0.30 |

The operator explicitly chose to reuse the existing `kimi-k3` reference rates for `kimi-k3-256k`. This is a local estimate, not an independently published official token price for the 256K variant. The [Kimi Code model guide](https://www.kimi.com/en/help/kimi-code/models) describes the variant and quota consumption; quota ratios do not establish USD token rates. The [Kimi API pricing guide](https://platform.kimi.ai/docs/pricing/chat) distinguishes API token billing from Kimi Code membership. Existing custom rates remain unchanged.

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
