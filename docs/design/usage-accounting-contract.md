# Canonical usage accounting

Status: current
Authority: [accepted Accounting v2 direct cut](accounting-v2-direct-cut.md), superseding the additive accounting design from Parent #140 r1.

## One metric source

CPA v8.1.23 (`60c4f9a7395c20c140d244740a766158137efbae`) supplies Accounting v2 on every queue message; the Accounting v2 schema is unchanged since v7.2.152 (`c76dfd4e0edabab9000628b1560ab8ab379eadb8`). The queue producer calls `EnsureTokenBreakdownForProvider` before serializing `accounting_version=2`, `token_breakdown`, `generate`, and `stream`.

The consumer admits that contract only. `internal/cpa` owns the typed external DTO; `internal/service` owns the replay-safe projection and admission; `internal/repository` owns canonical validation, per-attempt interpretation, metric reads and aggregation. All token consumers use canonical buckets, including selected-window KPI/trend/contributors, overview/analysis, mappings, Request Evidence and CSV. Stored historical scalar columns never supply an alternate metric.

Input = uncached + cache read + cache write. Output = non-reasoning + reasoning. Total = input + output + unclassified. All nine counters must be present, nonnegative int64 with overflow-safe consistent sums. Both versions must be 2 at intake; accepted versions are not persisted or repeated in read DTOs. Quality is `complete`, `inconsistent`, or `unclassified`; complete also requires zero unclassified tokens. Structural validity does not upgrade producer quality.

Cache Read Share is cache-read input divided by canonical input; its input coverage is scoped to canonical observations. Accounting attempt coverage separately identifies missing historical facts.

Historical events retain attempt counts, status and timing, with absent canonical facts. Malformed canonical facts are rejected before insertion. API/UI qualify these observations rather than converting absent tokens into a reported zero. A structurally valid observation reporting zero remains real zero. The repository's availability states are only `valid` and `absent`; detailed producer-version compatibility matrices are removed.

## Execution and Cost

Output TPS = canonical output total × 1000 / (latency_ms − ttft_ms). It requires zero canonical reasoning tokens, complete-quality canonical facts, `generate=true`, `stream=true`, positive output/TTFT, and latency greater than TTFT. CPA marks TTFT on the first client-visible token; when a provider hides or summarizes reasoning, generation starts before TTFT while the output total still counts reasoning, so the ratio overstates speed (observed above 1,000 tok/s). Usage records carry no generation-start time and CPA declined to add one ([router-for-me/CLIProxyAPI#6485](https://github.com/router-for-me/CLIProxyAPI/issues/6485)); whether reasoning was streamed is not observable, so no reasoning-attempt formula is valid for every request.

End-to-end Output TPS = canonical output total × 1000 / latency_ms. It includes reasoning tokens and requires complete-quality canonical facts, `generate=true`, `stream=true`, positive output and positive latency; it does not require TTFT. Its denominator includes queueing, prefill and reasoning, so it never exceeds generation speed and reads lowest for long-input, short-output attempts.

Unknown historical execution never supplies either rate. Both are token throughput observations; provider/model tokenization and workloads still affect comparisons.

Request Evidence exposes tokens, execution, Output TPS, End-to-end Output TPS, service tiers, response model and upstream-reported cost only under `attempt_facts`, with no duplicate top-level projections or client fallbacks. Requested, effective (sent), response and upstream-usage service tiers are distinct optional observations; together they decide the [pricing tier](#service-tier-pricing).

Local Cost uses complete canonical facts only: uncached input at the prompt rate, cache-read input at the cache rate, total canonical output at the completion rate, and cache-write input at the optional cache-write rate. When a model has no cache-write rate, cache writes stay at the prompt rate (the previous three-rate estimate). When CPA reports a 1h TTL split, those 1h tokens use the optional 1h cache-write rate, falling back to the cache-write rate. Existing operator rates and aliases remain untouched; the two new rates start empty. Missing pricing, unavailable accounting or non-complete quality must qualify Cost as incomplete/unavailable. This defined local estimate is not an upstream bill.

### Service tier pricing

Each attempt has one pricing tier: `priority`, `flex` or standard. The first non-empty tier among upstream-usage, response, effective (sent) and requested decides, because an upstream may downgrade a requested priority request and many upstreams echo no tier at all. After lowercasing and trimming ASCII whitespace, `priority` and `fast` (OpenAI renamed Priority processing to Fast mode on 2026-07-30) price as priority, `flex` as flex, and every other value (`default`, `auto`, `scale`, `standard`, unknown) as standard. A requested tier the upstream answered as `default` therefore prices as standard.

A Cost Rate may carry optional priority and flex rates for prompt, completion, cache read and cache write. Each empty tier rate keeps the matching standard rate; an empty tier cache-write rate keeps the standard cache-write rate, then the tier prompt rate (OpenAI charges no cache-write premium; Anthropic priority capacity is commitment-based and keeps standard rates). The 1h cache-write rate is not tiered. Tier multipliers are not uniform (OpenAI Fast is 1.75x to 2.5x Standard depending on the model), so the schema stores rates, not multipliers. Cache savings use the tier prompt and cache rates as well.

Hourly rollups carry the normalized pricing tier as a key dimension, so raw Go, raw SQL, incremental rollups and rebuilt rollups price each tier identically. The migration that introduced the dimension defaults existing rollup rows to standard and schedules a rebuild only for hours holding priority or flex attempts.

### Price catalog sync

Reference Data can preview Cost Rates from two public catalogs: LiteLLM's `model_prices_and_context_window.json` (per-token rates, including `*_priority`, `*_flex`, `cache_creation_input_token_cost` and `cache_creation_input_token_cost_above_1hr`) and `https://models.dev/api.json` (per-1M standard, cache-read and cache-write rates; no tiers or 1h rate). `GET /api/v1/pricing/sync/preview?source=litellm|models.dev` is read-only. It covers the used models a Cost Rate can be saved for and matches catalog entries by exact model id, then case-insensitively (noted on the row); it never strips suffixes or guesses families. LiteLLM entries with a provider prefix (`azure/…`, `openrouter/…`) and entries whose prompt and completion rates are both zero (catalog placeholders) are ignored. Rows whose LiteLLM entry also lists long-context (`*_above_*_tokens`) rates carry a note, because Cost Rates price every request at the base rate. Downloads are cached for five minutes per source. models.dev prefers the model maker's own provider listing and otherwise uses a model only when exactly one provider lists it.

Each preview row starts from the stored rates and replaces only rates the catalog states, so a manual rate the catalog omits is kept. A new Cost Rate whose catalog entry has no cache-read rate takes the prompt rate for cache reads and says so in the row notes. Statuses are `new`, `changed`, `unchanged` and `not_found`. The UI preselects only new rows without notes; changed rows and rows with notes start unchecked, so overwriting a stored rate is an explicit opt-in. A preview taken before the stored rates changed is discarded rather than applied, and switching the source clears it. Applying saves each checked row through `PUT /api/v1/pricing`, and nothing syncs automatically.

## Upstream observations

CPA v8 adds optional facts that never gate admission. The decoder allowlists exactly these and stores each as nullable, so absence never reads as zero or as "same as requested":

- `effective_service_tier` (tier CPA sent upstream after translation and payload overrides) and `upstream_service_tier` (tier inside the upstream usage object), next to the existing requested and response tiers.
- `response_model`: the model name the upstream response reported. Request Evidence shows it and marks a case-insensitive mismatch with the routed model as "differs"; dated snapshot names also differ, so a mismatch is an observation, not proof of substitution.
- `tokens.cache_creation_5m_tokens` / `tokens.cache_creation_1h_tokens`: the TTL split of canonical cache-write input. It is kept only when both values are nonnegative and their sum does not exceed `token_breakdown.input.cache_write_tokens`; otherwise the split is stored as absent and the attempt is still admitted. CPA v8.1.15 also sends `cache_creation_30m_tokens` and `cache_creation_12h_tokens` (OpenAI-style retention buckets); they are not allowlisted, so those writes stay inside the canonical cache-write bucket and use the cache-write rate, and Request Evidence shows no 5m/1h split for them.
- `cost_details.cost` (USD; OpenRouter-style `usage.cost`), or `cost_in_usd_ticks / 10^10` when only xAI ticks are reported, plus `is_byok` and `upstream_inference_cost`. Negative or non-finite values are stored as absent; a reported but unusable `cost` does not fall back to ticks. For BYOK attempts the provider's own charge is displayed beside the reported cost and never summed into it, because OpenRouter documents `cost` as the account charge without defining BYOK totals.

Upstream-reported cost is a separate metric from local Cost: the analytics summary carries `upstream_cost.total_usd` and `upstream_cost.attempts` over attempts that reported one, from raw events and rollups alike. It does not replace or complete the local estimate. For BYOK attempts the summed value is only the router's fee. Tool usage, modality counters, trace/selection ids and other v8 payload fields remain outside the allowlist.

## Intake and history

Malformed or unsupported incoming messages follow the existing explicit `decode_failed` inbox lifecycle. The consumer never admits them through a legacy decoder or encodes malformed fields into a secondary sentinel protocol. The allowlist excludes raw failure bodies, headers, credentials and client/session metadata even when admission fails. From `fail` it keeps `status_code` and `code`, CPA's failure classification (v8.1.23 emits `stream_truncated`, `request_scoped` and `force_cooldown`). The code is kept only as a machine token of at most 64 letters, digits, `_`, `-`, `.` or `:`; anything else is dropped as free text. Only failed attempts store a code, empty when CPA sent none; attempts ingested before codes were recorded stay unrecorded, because the inbox projection had already dropped the field. Inbox rows still pending when that upgrade started were compacted without the field too, so their failed attempts store an empty code.

The persisted inbox row and `PoppedAt` remain the owners of replay identity/time under ADR 0008/0009. Redis `LPOP` cannot reconstruct previously consumed history. Migration preserves historical raw rows and operator configuration; it does not infer their canonical values or consume the production queue.

## Aggregates and upgrade

Canonical sums and valid quality populations are projected into hourly rollups by the existing transactional rebuild owner. Complete-only prompt/cache-read/output/cache-write/1h-cache-write sums, upstream-cost sums and a complete-zero attempt count support the same Cost formula and known/unknown distinction for raw and covered rollup reads. A complete zero-token attempt has known zero Cost without pricing; mixed known and unknown costs are partial. Overview series carries Cost status for every observed bucket. No new worker, cache, version switch, or recovery owner exists.

For a first upgrade from published main, every pre-upgrade event is canonical-absent. The one-time rollup migration initializes `accounting_absent_attempts=request_count`, leaves all newly added canonical/quality sums zero and preserves every backfill checkpoint/lifecycle field. The same migration removes inactive scalar columns from the derived rollup table; only raw event scalars retain archival value. Subsequent incoming events rebuild only their affected hours. Unpublished intermediate binaries are not supported upgrade sources. Existing pending backfill work retains its original scope.

Required proof is strict v2 admission and malformed-input isolation, safe deterministic replay, historical absence versus actual zero, canonical parity across all read paths, Cost completeness, and upgrade initialization without checkpoint reset. See the PR for exact-head verification results.
