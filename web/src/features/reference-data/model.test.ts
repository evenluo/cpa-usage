import { describe, expect, it } from "vitest"
import apiKeyAliasTargetsFixture from "@/test/contracts/api_key_alias_targets_page.json"
import usageIdentitiesFixture from "@/test/contracts/usage_identities_page.json"
import type { APIKeyAliasTarget, KeyIdentity, PricingEntry } from "@/types/api"
import {
  beginKeyAliasDraft,
  buildCostRateSaveCommand,
  buildCostRateModels,
  buildCostRateSavePayload,
  buildKeyAliasClearCommand,
  buildKeyAliasSaveCommand,
  buildPricingMap,
  canSaveKeyAlias,
  countAliasedRows,
  countMissingCostRates,
  filterKeyAliasRows,
  getCostRateDraft,
  keyAliasScopeDescription,
  nextCostRateDrafts,
  normalizeAccountKeyRows,
  normalizeAPIKeyRows,
  selectKeyAliasRows,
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

  it("rejects empty Key Alias saves while keeping clear as a separate action", () => {
    expect(canSaveKeyAlias("  ")).toBe(false)
    expect(canSaveKeyAlias("Alpha Ops")).toBe(true)
    expect(countAliasedRows([{ alias: "Alpha" }, { alias: "" }])).toBe(1)
  })

  it("builds Key Alias scope, draft, save, and clear commands", () => {
    const apiRows = normalizeAPIKeyRows([apiKey])
    const accountRows = normalizeAccountKeyRows([accountKey])

    expect(selectKeyAliasRows("api-key", apiRows, accountRows)).toBe(apiRows)
    expect(selectKeyAliasRows("account", apiRows, accountRows)).toBe(accountRows)
    expect(keyAliasScopeDescription("api-key")).toBe("Labels for API keys")
    expect(beginKeyAliasDraft(apiRows[0])).toEqual({ editingId: "sk-alpha", draftAlias: "Alpha Alias" })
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
    expect(getCostRateDraft("configured-model", pricingMap, {})).toEqual({ prompt: "1", completion: "2", cache: "0.5", cacheWrite: "0.625", cacheWrite1h: "", ...emptyTierDrafts })
    expect(getCostRateDraft("missing-model", pricingMap, {})).toEqual({ prompt: "", completion: "", cache: "", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })
    expect(getCostRateDraft("configured-model", pricingMap, { "configured-model": { prompt: "3", completion: "4", cache: "5", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts } })).toEqual({ prompt: "3", completion: "4", cache: "5", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })
    expect(nextCostRateDrafts("configured-model", pricingMap, {}, "prompt", "9")).toEqual({
      "configured-model": { prompt: "9", completion: "2", cache: "0.5", cacheWrite: "0.625", cacheWrite1h: "", ...emptyTierDrafts },
    })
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
    const draft = getCostRateDraft("gpt-5", buildPricingMap([tieredPricing]), {})
    expect(draft).toMatchObject({ priorityPrompt: "2.5", priorityCompletion: "20", priorityCache: "0.25", priorityCacheWrite: "", flexPrompt: "" })
    expect(hasServiceTierRates(draft)).toBe(true)
    expect(hasServiceTierRates(getCostRateDraft("other", buildPricingMap([tieredPricing]), {}))).toBe(false)
  })

  it("saves empty tiers as null and rejects negative tier rates", () => {
    const draft = getCostRateDraft("gpt-5", buildPricingMap([tieredPricing]), {})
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
