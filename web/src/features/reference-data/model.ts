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

export type CostRateDrafts = Record<string, CostRateDraft>
export type KeyAliasScope = "api-key" | "account"
export type KeyAliasMutationCommand =
  | { valid: true; scope: "api-key"; id: string; alias: string }
  | { valid: true; scope: "account"; id: number; alias: string }
  | { valid: false; reason: "empty" | "invalid-account-id" }
export type CostRateSaveCommand =
  | { valid: true; payload: PricingEntry }
  | { valid: false; reason: "missing" | "invalid" }

export const KEY_ALIAS_SCOPES: Array<{ value: KeyAliasScope; label: string; description: string }> = [
  { value: "api-key", label: "API Keys", description: "Labels for API keys" },
  { value: "account", label: "Accounts", description: "Labels for accounts" },
]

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

export function filterKeyAliasRows(rows: ReferenceKeyRow[], query: string): ReferenceKeyRow[] {
  const q = query.trim().toLowerCase()
  if (!q) return rows
  return rows.filter((key) =>
    [key.alias, key.displayName, key.name, key.identity, key.provider, key.type, key.auth_type_name]
      .some((value) => value?.toLowerCase().includes(q)),
  )
}

export function selectKeyAliasRows(
  scope: KeyAliasScope,
  apiKeyRows: ReferenceKeyRow[],
  accountRows: ReferenceKeyRow[],
): ReferenceKeyRow[] {
  return scope === "api-key" ? apiKeyRows : accountRows
}

export function keyAliasScopeDescription(scope: KeyAliasScope): string {
  return KEY_ALIAS_SCOPES.find((item) => item.value === scope)?.description ?? ""
}

export function beginKeyAliasDraft(row: ReferenceKeyRow): { editingId: string; draftAlias: string } {
  return { editingId: row.id, draftAlias: row.alias }
}

export function canSaveKeyAlias(alias: string): boolean {
  return alias.trim() !== ""
}

export function buildKeyAliasSaveCommand(
  scope: KeyAliasScope,
  row: ReferenceKeyRow,
  alias: string,
): KeyAliasMutationCommand {
  if (!canSaveKeyAlias(alias)) {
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

export function countMissingCostRates(models: string[], pricingMap: Map<string, PricingEntry>): number {
  return models.filter((model) => !pricingMap.has(model)).length
}

export function getCostRateDraft(
  model: string,
  pricingMap: Map<string, PricingEntry>,
  drafts: CostRateDrafts,
): CostRateDraft {
  const existing = pricingMap.get(model)
  return drafts[model] ?? {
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

export function nextCostRateDrafts(
  model: string,
  pricingMap: Map<string, PricingEntry>,
  drafts: CostRateDrafts,
  field: keyof CostRateDraft,
  value: string,
): CostRateDrafts {
  return {
    ...drafts,
    [model]: { ...getCostRateDraft(model, pricingMap, drafts), [field]: value },
  }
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
