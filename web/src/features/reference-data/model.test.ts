import { describe, expect, it } from "vitest"
import apiKeyAliasTargetsFixture from "@/test/contracts/api_key_alias_targets_page.json"
import usageIdentitiesFixture from "@/test/contracts/usage_identities_page.json"
import type { APIKeyAliasTarget, KeyIdentity, PricingEntry } from "@/types/api"
import {
  buildCostRateSaveCommand,
  buildCostRateModels,
  buildCostRateSavePayload,
  buildKeyAliasClearCommand,
  buildKeyAliasSaveCommand,
  buildPricingMap,
  countAliasedRows,
  countAliasUses,
  countMissingCostRates,
  filterKeyAliasRows,
  costRateDraftFromEntry,
  filterCostRateModels,
  isCostRateDraftChanged,
  resolveKeyAliasEdit,
  normalizeAccountKeyRows,
  normalizeAPIKeyRows,
  validateCostRateDraft,
  hasServiceTierRates,
} from "./model"

const emptyTierDrafts = { priorityPrompt: "", priorityCompletion: "", priorityCache: "", priorityCacheWrite: "", flexPrompt: "", flexCompletion: "", flexCache: "", flexCacheWrite: "" }

const apiKey: APIKeyAliasTarget = {
  id: "sk-alpha",
  identity: "sk-alpha-trace",
  displayName: "sk-alpha…trace",
  alias: "Alpha Alias",
  provider: "OpenAI",
  auth_type: 2,
  auth_type_name: "apikey",
  total_requests: 3,
  success_count: 2,
  failure_count: 1,
  input_tokens: 10,
  output_tokens: 5,
  reasoning_tokens: 0,
  cache_read_tokens: 2,
  total_tokens: 17,
  canonical_valid_attempts: 1,
  total_cost: 1.5,
  cost_available: true,
  cost_status: "available",
  first_used_at: null,
  last_used_at: null,
}

const accountKey: KeyIdentity = {
  id: 7,
  name: "Account Name",
  displayName: "Account Display",
  alias: "Account Alias",
  auth_type: 1,
  auth_type_name: "oauth",
  identity: "acct-trace",
  type: "claude",
  provider: "Anthropic",
  disabled: false,
  total_tokens: 25,
  canonical_valid_attempts: 1,
  total_cost: 2,
  cost_available: false,
  last_used_at: "2026-05-18T00:00:00Z",
}

const configuredPricing: PricingEntry = {
  model: "configured-model",
  prompt_price_per_1m: 1,
  completion_price_per_1m: 2,
  cache_price_per_1m: 0.5,
  cache_write_price_per_1m: 0.625,
  cache_write_1h_price_per_1m: null,
  priority: null,
  flex: null,
}

describe("Reference Data feature model", () => {
  it("normalizes API Key and account rows for Key Alias management", () => {
    expect(normalizeAPIKeyRows([apiKey])).toEqual([{
      id: "sk-alpha",
      alias: "Alpha Alias",
      displayName: "sk-alpha…trace",
      name: "",
      identity: "sk-alpha-trace",
      provider: "OpenAI",
      type: "api-key",
      auth_type_name: "apikey",
      total_tokens: 17,
      canonical_valid_attempts: 1,
      total_cost: 1.5,
      cost_available: true,
      last_used_at: null,
    }])
    expect(normalizeAccountKeyRows([accountKey])[0]).toMatchObject({
      id: "7",
      alias: "Account Alias",
      name: "Account Name",
      identity: "acct-trace",
      provider: "Anthropic",
      type: "claude",
      auth_type_name: "oauth",
    })
  })

  it("normalizes shared Reference Data HTTP contract fixtures", () => {
    const apiKeyFromContract = apiKeyAliasTargetsFixture.api_keys[0] as APIKeyAliasTarget
    const accountFromContract = usageIdentitiesFixture.identities[0] as KeyIdentity

    expect(normalizeAPIKeyRows([apiKeyFromContract])[0]).toMatchObject({
      id: "redacted_api_bca22c540d80",
      alias: "Agent API Key",
      displayName: "Agent API Key",
      type: "api-key",
      auth_type_name: "apikey",
      total_tokens: 17,
      canonical_valid_attempts: 0,
      cost_available: true,
    })
    expect(normalizeAccountKeyRows([accountFromContract])[0]).toMatchObject({
      id: "42",
      alias: "Agent Research",
      displayName: "Provider Name",
      identity: "sk-l************alue",
      provider: "OpenAI",
    })
  })

  it("searches Key Alias rows across alias, display, CPA Key traceability, provider, type, and auth type", () => {
    const rows = [...normalizeAPIKeyRows([apiKey]), ...normalizeAccountKeyRows([accountKey])]

    expect(filterKeyAliasRows(rows, "alpha alias")).toHaveLength(1)
    expect(filterKeyAliasRows(rows, "trace")).toHaveLength(2)
    expect(filterKeyAliasRows(rows, "anthropic")).toEqual([rows[1]])
    expect(filterKeyAliasRows(rows, "claude")).toEqual([rows[1]])
    expect(filterKeyAliasRows(rows, "oauth")).toEqual([rows[1]])
  })

  it("narrows Key Alias rows to unnamed ones before searching", () => {
    const rows = [...normalizeAPIKeyRows([apiKey, { ...apiKey, id: "sk-beta", identity: "sk-beta-trace", displayName: "sk-beta-trace", alias: "" }])]

    expect(filterKeyAliasRows(rows, "", "unnamed").map((row) => row.id)).toEqual(["sk-beta"])
    expect(filterKeyAliasRows(rows, "alpha", "unnamed")).toEqual([])
    expect(filterKeyAliasRows(rows, "", "all")).toHaveLength(2)
  })

  it("resolves an inline alias edit into save, clear, or no change", () => {
    expect(resolveKeyAliasEdit({ alias: "" }, "  Alpha Ops ")).toEqual({ kind: "save", alias: "Alpha Ops" })
    expect(resolveKeyAliasEdit({ alias: "Alpha" }, "Beta")).toEqual({ kind: "save", alias: "Beta" })
    expect(resolveKeyAliasEdit({ alias: "Alpha" }, " Alpha ")).toEqual({ kind: "unchanged" })
    expect(resolveKeyAliasEdit({ alias: "Alpha" }, "  ")).toEqual({ kind: "clear" })
    expect(resolveKeyAliasEdit({ alias: "" }, "  ")).toEqual({ kind: "unchanged" })
    expect(countAliasedRows([{ alias: "Alpha" }, { alias: "" }])).toBe(1)
  })

  it("counts alias uses case-insensitively, skipping unnamed rows", () => {
    const uses = countAliasUses([{ alias: "Cursor" }, { alias: " cursor" }, { alias: "Laptop" }, { alias: "" }])

    expect(uses.get("cursor")).toBe(2)
    expect(uses.get("laptop")).toBe(1)
    expect(uses.size).toBe(2)
  })

  it("builds Key Alias save and clear commands per scope", () => {
    const apiRows = normalizeAPIKeyRows([apiKey])
    const accountRows = normalizeAccountKeyRows([accountKey])

    expect(buildKeyAliasSaveCommand("api-key", apiRows[0], "New Alias")).toEqual({
      valid: true,
      scope: "api-key",
      id: "sk-alpha",
      alias: "New Alias",
    })
    expect(buildKeyAliasSaveCommand("account", accountRows[0], "Account Ops")).toEqual({
      valid: true,
      scope: "account",
      id: 7,
      alias: "Account Ops",
    })
    expect(buildKeyAliasSaveCommand("api-key", apiRows[0], "  ")).toEqual({ valid: false, reason: "empty" })
    expect(buildKeyAliasClearCommand("account", accountRows[0])).toEqual({
      valid: true,
      scope: "account",
      id: 7,
      alias: "",
    })
  })

  it("prioritizes missing Cost Rates and creates drafts from configured rates", () => {
    const models = buildCostRateModels(["missing-model", "configured-model"], [configuredPricing])
    const pricingMap = buildPricingMap([configuredPricing])

    expect(models).toEqual(["missing-model", "configured-model"])
    expect(countMissingCostRates(models, pricingMap)).toBe(1)
    expect(costRateDraftFromEntry(pricingMap.get("configured-model"))).toEqual({ prompt: "1", completion: "2", cache: "0.5", cacheWrite: "0.625", cacheWrite1h: "", ...emptyTierDrafts })
    expect(costRateDraftFromEntry(undefined)).toEqual({ prompt: "", completion: "", cache: "", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })
  })

  it("filters Cost Rate models by search and missing rate", () => {
    const models = buildCostRateModels(["missing-model", "configured-model"], [configuredPricing])
    const pricingMap = buildPricingMap([configuredPricing])

    expect(filterCostRateModels(models, pricingMap, "", "missing")).toEqual(["missing-model"])
    expect(filterCostRateModels(models, pricingMap, "CONFIG", "all")).toEqual(["configured-model"])
    expect(filterCostRateModels(models, pricingMap, "config", "missing")).toEqual([])
  })

  it("detects Cost Rate draft changes ignoring surrounding whitespace", () => {
    const baseline = costRateDraftFromEntry(configuredPricing)

    expect(isCostRateDraftChanged({ ...baseline, prompt: " 1 " }, baseline)).toBe(false)
    expect(isCostRateDraftChanged({ ...baseline, flexPrompt: "0.5" }, baseline)).toBe(true)
  })

  it("requires complete non-negative Cost Rate drafts before building save payloads", () => {
    expect(validateCostRateDraft({ prompt: "", completion: "1", cache: "0", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })).toEqual({ valid: false, reason: "missing" })
    expect(validateCostRateDraft({ prompt: "1", completion: "-1", cache: "0", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })).toEqual({ valid: false, reason: "invalid" })
    expect(validateCostRateDraft({ prompt: "1", completion: "1", cache: "0", cacheWrite: "-2", cacheWrite1h: "", ...emptyTierDrafts })).toEqual({ valid: false, reason: "invalid" })
    expect(validateCostRateDraft({ prompt: "1", completion: "1", cache: "0", cacheWrite: "", cacheWrite1h: "2", ...emptyTierDrafts })).toEqual({
      valid: true,
      prices: { prompt: 1, completion: 1, cache: 0, cacheWrite: null, cacheWrite1h: 2, priority: null, flex: null },
    })

    const result = validateCostRateDraft({ prompt: "1", completion: "2.5", cache: "0", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })
    expect(result).toEqual({ valid: true, prices: { prompt: 1, completion: 2.5, cache: 0, cacheWrite: null, cacheWrite1h: null, priority: null, flex: null } })
    if (result.valid) {
      expect(buildCostRateSavePayload("configured-model", result.prices)).toEqual({
        model: "configured-model",
        prompt_price_per_1m: 1,
        completion_price_per_1m: 2.5,
        cache_price_per_1m: 0,
        cache_write_price_per_1m: null,
        cache_write_1h_price_per_1m: null,
        priority: null,
        flex: null,
      })
    }
    expect(buildCostRateSaveCommand("configured-model", { prompt: "", completion: "1", cache: "0", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })).toEqual({ valid: false, reason: "missing" })
    expect(buildCostRateSaveCommand("configured-model", { prompt: "1", completion: "2.5", cache: "0", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })).toEqual({
      valid: true,
      payload: {
        model: "configured-model",
        prompt_price_per_1m: 1,
        completion_price_per_1m: 2.5,
        cache_price_per_1m: 0,
        cache_write_price_per_1m: null,
        cache_write_1h_price_per_1m: null,
        priority: null,
        flex: null,
      },
    })
  })
})

describe("Cost Rate service tiers", () => {
  const tieredPricing: PricingEntry = {
    model: "gpt-5",
    prompt_price_per_1m: 1.25,
    completion_price_per_1m: 10,
    cache_price_per_1m: 0.125,
    cache_write_price_per_1m: null,
    cache_write_1h_price_per_1m: null,
    priority: { prompt_price_per_1m: 2.5, completion_price_per_1m: 20, cache_price_per_1m: 0.25, cache_write_price_per_1m: null },
    flex: null,
  }

  it("drafts tier rates from stored pricing and reports whether any are set", () => {
    const draft = costRateDraftFromEntry(tieredPricing)
    expect(draft).toMatchObject({ priorityPrompt: "2.5", priorityCompletion: "20", priorityCache: "0.25", priorityCacheWrite: "", flexPrompt: "" })
    expect(hasServiceTierRates(draft)).toBe(true)
    expect(hasServiceTierRates(costRateDraftFromEntry(undefined))).toBe(false)
  })

  it("saves empty tiers as null and rejects negative tier rates", () => {
    const draft = costRateDraftFromEntry(tieredPricing)
    expect(buildCostRateSaveCommand("gpt-5", draft)).toEqual({
      valid: true,
      payload: { ...tieredPricing, flex: null },
    })
    expect(buildCostRateSaveCommand("gpt-5", { ...draft, flexCompletion: "5" })).toMatchObject({
      valid: true,
      payload: { flex: { prompt_price_per_1m: null, completion_price_per_1m: 5, cache_price_per_1m: null, cache_write_price_per_1m: null } },
    })
    expect(validateCostRateDraft({ ...draft, priorityCacheWrite: "-1" })).toEqual({ valid: false, reason: "invalid" })
  })
})
