import type { APIKeyAliasTarget, KeyIdentity, PricingEntry, ServiceTierPrices } from "@/types/api"

export interface CostRateDraft {
  prompt: string
  completion: string
  cache: string
  /** Optional; empty keeps cache writes at the prompt rate. */
  cacheWrite: string
  /** Optional; empty keeps 1h cache writes at the cache-write rate. */
  cacheWrite1h: string
  /** Optional service-tier rates; empty keeps the matching standard rate. */
  priorityPrompt: string
  priorityCompletion: string
  priorityCache: string
  priorityCacheWrite: string
  flexPrompt: string
  flexCompletion: string
  flexCache: string
  flexCacheWrite: string
}

export interface CostRatePrices {
  prompt: number
  completion: number
  cache: number
  cacheWrite: number | null
  cacheWrite1h: number | null
  /** Null when every rate of the tier is empty. */
  priority: ServiceTierPrices | null
  flex: ServiceTierPrices | null
}

export type ServiceTierName = "priority" | "flex"

export const SERVICE_TIERS: Array<{ value: ServiceTierName; label: string; description: string }> = [
  { value: "priority", label: "Priority", description: "Attempts billed at the priority tier (OpenAI Fast mode, Codex fast)." },
  { value: "flex", label: "Flex", description: "Attempts billed at the flex tier." },
]

type ServiceTierDraftField = `${ServiceTierName}${"Prompt" | "Completion" | "Cache" | "CacheWrite"}`

export const SERVICE_TIER_RATE_FIELDS: Array<{
  suffix: "Prompt" | "Completion" | "Cache" | "CacheWrite"
  label: string
  placeholder: string
  title: (tier: string) => string
}> = [
  { suffix: "Prompt", label: "Prompt", placeholder: "= Prompt", title: (tier) => `Optional ${tier} prompt rate. Empty keeps the standard prompt rate.` },
  { suffix: "Completion", label: "Completion", placeholder: "= Completion", title: (tier) => `Optional ${tier} completion rate. Empty keeps the standard completion rate.` },
  { suffix: "Cache", label: "Cache", placeholder: "= Cache", title: (tier) => `Optional ${tier} cache-read rate. Empty keeps the standard cache rate.` },
  {
    suffix: "CacheWrite",
    label: "Cache write",
    placeholder: "= Cache write",
    title: (tier) => `Optional ${tier} cache-write rate. Empty keeps the standard Cache write rate, or the ${tier} prompt rate when that is empty too. 1h writes always use the Cache write 1h rate when set.`,
  },
]

export function serviceTierDraftField(tier: ServiceTierName, suffix: (typeof SERVICE_TIER_RATE_FIELDS)[number]["suffix"]): ServiceTierDraftField {
  return `${tier}${suffix}`
}

export function hasStoredServiceTierRates(entry: PricingEntry | undefined): boolean {
  return [entry?.priority, entry?.flex].some((prices) => prices != null && Object.values(prices).some((price) => price != null))
}

export function hasServiceTierRates(draft: CostRateDraft): boolean {
  return SERVICE_TIERS.some(({ value }) =>
    SERVICE_TIER_RATE_FIELDS.some(({ suffix }) => draft[serviceTierDraftField(value, suffix)].trim() !== ""),
  )
}

export type KeyAliasScope = "api-key" | "account"
export type KeyAliasMutationCommand =
  | { valid: true; scope: "api-key"; id: string; alias: string }
  | { valid: true; scope: "account"; id: number; alias: string }
  | { valid: false; reason: "empty" | "invalid-account-id" }
export type CostRateSaveCommand =
  | { valid: true; payload: PricingEntry }
  | { valid: false; reason: "missing" | "invalid" }

export const KEY_ALIAS_SCOPES: Array<{ value: KeyAliasScope; label: string; description: string }> = [
  { value: "api-key", label: "Client keys", description: "API keys your apps and tools send to CPA. Name them after who or what uses them." },
  { value: "account", label: "Upstream accounts", description: "OAuth logins and provider keys that CPA routes requests to." },
]

export type KeyAliasFilter = "all" | "unnamed"

/** What committing the inline alias editor does: empty text removes a stored alias. */
export type KeyAliasEditIntent = { kind: "save"; alias: string } | { kind: "clear" } | { kind: "unchanged" }

export interface ReferenceKeyRow {
  id: string
  alias: string
  displayName: string
  name: string
  identity: string
  provider: string
  type: string
  auth_type_name: string
  total_tokens: number
  canonical_valid_attempts: number
  total_cost: number
  cost_available: boolean
  last_used_at: string | null
}

export type CostRateValidation =
  | { valid: true; prices: CostRatePrices }
  | { valid: false; reason: "missing" | "invalid" }

export function normalizeAPIKeyRows(apiKeys: APIKeyAliasTarget[] = []): ReferenceKeyRow[] {
  return apiKeys.map((key) => ({
    id: key.id,
    alias: key.alias,
    displayName: key.displayName,
    name: "",
    identity: key.identity,
    provider: key.provider,
    type: "api-key",
    auth_type_name: key.auth_type_name,
    total_tokens: key.total_tokens,
    canonical_valid_attempts: key.canonical_valid_attempts,
    total_cost: key.total_cost,
    cost_available: key.cost_available,
    last_used_at: key.last_used_at ?? null,
  }))
}

export function normalizeAccountKeyRows(keys: KeyIdentity[] = []): ReferenceKeyRow[] {
  return keys.map((key) => ({
    id: String(key.id),
    alias: key.alias,
    displayName: key.displayName,
    name: key.name,
    identity: key.identity,
    provider: key.provider,
    type: key.type,
    auth_type_name: key.auth_type_name,
    total_tokens: key.total_tokens,
    canonical_valid_attempts: key.canonical_valid_attempts,
    total_cost: key.total_cost,
    cost_available: key.cost_available,
    last_used_at: key.last_used_at,
  }))
}

export function filterKeyAliasRows(rows: ReferenceKeyRow[], query: string, filter: KeyAliasFilter = "all"): ReferenceKeyRow[] {
  const scoped = filter === "unnamed" ? rows.filter((row) => !row.alias) : rows
  const q = query.trim().toLowerCase()
  if (!q) return scoped
  return scoped.filter((key) =>
    [key.alias, key.displayName, key.name, key.identity, key.provider, key.type, key.auth_type_name]
      .some((value) => value?.toLowerCase().includes(q)),
  )
}

export function resolveKeyAliasEdit(row: Pick<ReferenceKeyRow, "alias">, draft: string): KeyAliasEditIntent {
  const alias = draft.trim()
  if (alias === row.alias.trim()) return { kind: "unchanged" }
  if (alias === "") return row.alias ? { kind: "clear" } : { kind: "unchanged" }
  return { kind: "save", alias }
}

/** Counts rows per alias (case-insensitive) so the table can flag aliases shared by several keys. */
export function countAliasUses(rows: Array<{ alias: string }>): Map<string, number> {
  const counts = new Map<string, number>()
  for (const row of rows) {
    const key = aliasUseKey(row.alias)
    if (key) counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return counts
}

export function aliasUseKey(alias: string): string {
  return alias.trim().toLowerCase()
}

export function buildKeyAliasSaveCommand(
  scope: KeyAliasScope,
  row: ReferenceKeyRow,
  alias: string,
): KeyAliasMutationCommand {
  if (alias.trim() === "") {
    return { valid: false, reason: "empty" }
  }
  if (scope === "api-key") {
    return { valid: true, scope, id: row.id, alias }
  }
  const id = Number(row.id)
  if (!Number.isFinite(id)) {
    return { valid: false, reason: "invalid-account-id" }
  }
  return { valid: true, scope, id, alias }
}

export function buildKeyAliasClearCommand(scope: KeyAliasScope, row: ReferenceKeyRow): KeyAliasMutationCommand {
  if (scope === "api-key") {
    return { valid: true, scope, id: row.id, alias: "" }
  }
  const id = Number(row.id)
  if (!Number.isFinite(id)) {
    return { valid: false, reason: "invalid-account-id" }
  }
  return { valid: true, scope, id, alias: "" }
}

export function countAliasedRows(rows: Array<{ alias: string }>): number {
  return rows.filter((row) => row.alias).length
}

export function buildPricingMap(pricing: PricingEntry[] = []): Map<string, PricingEntry> {
  return new Map(pricing.map((entry) => [entry.model, entry]))
}

export function buildCostRateModels(usedModels: string[] = [], pricing: PricingEntry[] = []): string[] {
  const pricingMap = buildPricingMap(pricing)
  return Array.from(new Set([...usedModels, ...pricing.map((entry) => entry.model)])).sort((a, b) => {
    const aMissing = pricingMap.has(a) ? 1 : 0
    const bMissing = pricingMap.has(b) ? 1 : 0
    return aMissing - bMissing || a.localeCompare(b)
  })
}

export type CostRateFilter = "all" | "missing"

export function filterCostRateModels(
  models: string[],
  pricingMap: Map<string, PricingEntry>,
  query: string,
  filter: CostRateFilter,
): string[] {
  const q = query.trim().toLowerCase()
  return models.filter((model) => (filter === "all" || !pricingMap.has(model)) && (!q || model.toLowerCase().includes(q)))
}

export function isCostRateDraftChanged(draft: CostRateDraft, baseline: CostRateDraft): boolean {
  return (Object.keys(draft) as Array<keyof CostRateDraft>).some((field) => draft[field].trim() !== baseline[field].trim())
}

export function countMissingCostRates(models: string[], pricingMap: Map<string, PricingEntry>): number {
  return models.filter((model) => !pricingMap.has(model)).length
}

export function costRateDraftFromEntry(existing: PricingEntry | undefined): CostRateDraft {
  return {
    prompt: existing ? String(existing.prompt_price_per_1m) : "",
    completion: existing ? String(existing.completion_price_per_1m) : "",
    cache: existing ? String(existing.cache_price_per_1m) : "",
    cacheWrite: existing?.cache_write_price_per_1m != null ? String(existing.cache_write_price_per_1m) : "",
    cacheWrite1h: existing?.cache_write_1h_price_per_1m != null ? String(existing.cache_write_1h_price_per_1m) : "",
    ...serviceTierDraft("priority", existing?.priority),
    ...serviceTierDraft("flex", existing?.flex),
  }
}

function optionalRateText(value: number | null | undefined): string {
  return value != null ? String(value) : ""
}

function serviceTierDraft(tier: ServiceTierName, prices: ServiceTierPrices | null | undefined): Record<ServiceTierDraftField, string> {
  return {
    [`${tier}Prompt`]: optionalRateText(prices?.prompt_price_per_1m),
    [`${tier}Completion`]: optionalRateText(prices?.completion_price_per_1m),
    [`${tier}Cache`]: optionalRateText(prices?.cache_price_per_1m),
    [`${tier}CacheWrite`]: optionalRateText(prices?.cache_write_price_per_1m),
  } as Record<ServiceTierDraftField, string>
}

function parseOptionalRate(value: string): number | null {
  return value.trim() === "" ? null : Number(value)
}

function serviceTierPricesFromDraft(draft: CostRateDraft, tier: ServiceTierName): ServiceTierPrices | null {
  const prices: ServiceTierPrices = {
    prompt_price_per_1m: parseOptionalRate(draft[`${tier}Prompt`]),
    completion_price_per_1m: parseOptionalRate(draft[`${tier}Completion`]),
    cache_price_per_1m: parseOptionalRate(draft[`${tier}Cache`]),
    cache_write_price_per_1m: parseOptionalRate(draft[`${tier}CacheWrite`]),
  }
  return Object.values(prices).every((price) => price === null) ? null : prices
}

export function validateCostRateDraft(draft: CostRateDraft): CostRateValidation {
  if ([draft.prompt, draft.completion, draft.cache].some((value) => value.trim() === "")) {
    return { valid: false, reason: "missing" }
  }
  const required = [draft.prompt, draft.completion, draft.cache].map(Number)
  const optional = [draft.cacheWrite, draft.cacheWrite1h].map(parseOptionalRate)
  const priority = serviceTierPricesFromDraft(draft, "priority")
  const flex = serviceTierPricesFromDraft(draft, "flex")
  const tierRates = [priority, flex].flatMap((prices) => (prices ? Object.values(prices) : []))
  if ([...required, ...optional, ...tierRates].some((price) => price !== null && (!Number.isFinite(price) || price < 0))) {
    return { valid: false, reason: "invalid" }
  }
  return {
    valid: true,
    prices: { prompt: required[0], completion: required[1], cache: required[2], cacheWrite: optional[0], cacheWrite1h: optional[1], priority, flex },
  }
}

export function buildCostRateSavePayload(model: string, prices: CostRatePrices): PricingEntry {
  return {
    model,
    prompt_price_per_1m: prices.prompt,
    completion_price_per_1m: prices.completion,
    cache_price_per_1m: prices.cache,
    cache_write_price_per_1m: prices.cacheWrite,
    cache_write_1h_price_per_1m: prices.cacheWrite1h,
    priority: prices.priority,
    flex: prices.flex,
  }
}

export function buildCostRateSaveCommand(model: string, draft: CostRateDraft): CostRateSaveCommand {
  const validation = validateCostRateDraft(draft)
  if (!validation.valid) {
    return validation
  }
  return { valid: true, payload: buildCostRateSavePayload(model, validation.prices) }
}
