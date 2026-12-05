package repository

import (
	"strings"

	"cpa-usage/internal/entities"
)

// Normalized billed service tiers. PricingTierStandard covers every tier
// without its own rates (default, auto, scale, standard, unknown values and
// attempts that report no tier).
const (
	PricingTierStandard = ""
	PricingTierPriority = "priority"
	PricingTierFlex     = "flex"
)

// pricingTierTrimCharacters is the ASCII whitespace set both the Go and the
// SQL tier normalizers strip, so raw Go, raw SQL and rollup reads agree.
const pricingTierTrimCharacters = " \t\n\v\f\r"

// UsageEventPricingTier returns the tier an attempt is billed at. Upstream
// observations outrank what CPA sent: the first non-empty value among the
// upstream-usage tier, the response tier, the effective (sent) tier and the
// requested tier decides, because an upstream may downgrade a requested
// priority request and many upstreams do not echo a tier at all.
func UsageEventPricingTier(event entities.UsageEvent) string {
	candidates := []string{
		optionalStringValue(event.UpstreamServiceTier),
		optionalStringValue(event.ResponseServiceTier),
		optionalStringValue(event.EffectiveServiceTier),
		event.ServiceTier,
	}
	for _, candidate := range candidates {
		tier := strings.ToLower(strings.Trim(candidate, pricingTierTrimCharacters))
		if tier == "" {
			continue
		}
		return normalizePricingTier(tier)
	}
	return PricingTierStandard
}

func normalizePricingTier(tier string) string {
	switch tier {
	case "priority", "fast":
		return PricingTierPriority
	case "flex":
		return PricingTierFlex
	default:
		return PricingTierStandard
	}
}

// pricingTierSQLExpression mirrors UsageEventPricingTier over usage_events
// columns qualified by table (empty for unqualified columns).
func pricingTierSQLExpression(table string) string {
	prefix := ""
	if table != "" {
		prefix = table + "."
	}
	trimmed := func(column string) string {
		return "NULLIF(TRIM(" + prefix + column + ", char(32, 9, 10, 11, 12, 13)), '')"
	}
	return `(CASE LOWER(COALESCE(` +
		trimmed("upstream_service_tier") + `, ` +
		trimmed("response_service_tier") + `, ` +
		trimmed("effective_service_tier") + `, ` +
		trimmed("service_tier") + `, ''))
		WHEN 'priority' THEN 'priority'
		WHEN 'fast' THEN 'priority'
		WHEN 'flex' THEN 'flex'
		ELSE '' END)`
}

// pricingTierRates resolves the per-1M rates an attempt at tier uses.
type pricingTierRates struct {
	prompt       float64
	completion   float64
	cache        float64
	cacheWrite   float64
	cacheWrite1h float64
}

func resolvePricingTierRates(pricing entities.ModelPriceSetting, tier string) pricingTierRates {
	var tierPrompt, tierCompletion, tierCache, tierCacheWrite *float64
	switch tier {
	case PricingTierPriority:
		tierPrompt, tierCompletion, tierCache, tierCacheWrite = pricing.PriorityPromptPricePer1M, pricing.PriorityCompletionPricePer1M, pricing.PriorityCachePricePer1M, pricing.PriorityCacheWritePricePer1M
	case PricingTierFlex:
		tierPrompt, tierCompletion, tierCache, tierCacheWrite = pricing.FlexPromptPricePer1M, pricing.FlexCompletionPricePer1M, pricing.FlexCachePricePer1M, pricing.FlexCacheWritePricePer1M
	}
	rates := pricingTierRates{
		prompt:     firstPrice(tierPrompt, pricing.PromptPricePer1M),
		completion: firstPrice(tierCompletion, pricing.CompletionPricePer1M),
		cache:      firstPrice(tierCache, pricing.CachePricePer1M),
	}
	rates.cacheWrite = firstPrice(tierCacheWrite, firstPrice(pricing.CacheWritePricePer1M, rates.prompt))
	rates.cacheWrite1h = firstPrice(pricing.CacheWrite1hPricePer1M, rates.cacheWrite)
	return rates
}

func firstPrice(price *float64, fallback float64) float64 {
	if price != nil {
		return *price
	}
	return fallback
}

type pricingTierRateSQLs struct {
	prompt       string
	completion   string
	cache        string
	cacheWrite   string
	cacheWrite1h string
}

// pricingTierRateSQLForTier renders the rate columns of one fixed tier with
// the same fallbacks as resolvePricingTierRates. It contains no tier
// expression, so callers branch on the tier once per row.
func pricingTierRateSQLForTier(tier string) pricingTierRateSQLs {
	withTierRate := func(kind string, standardSQL string) string {
		if tier == PricingTierStandard {
			return standardSQL
		}
		return "COALESCE(model_price_settings." + tier + "_" + kind + "_price_per1_m, " + standardSQL + ")"
	}
	prompt := withTierRate("prompt", "model_price_settings.prompt_price_per1_m")
	cacheWrite := withTierRate("cache_write", "COALESCE(model_price_settings.cache_write_price_per1_m, "+prompt+")")
	return pricingTierRateSQLs{
		prompt:       prompt,
		completion:   withTierRate("completion", "model_price_settings.completion_price_per1_m"),
		cache:        withTierRate("cache", "model_price_settings.cache_price_per1_m"),
		cacheWrite:   cacheWrite,
		cacheWrite1h: "COALESCE(model_price_settings.cache_write_1h_price_per1_m, " + cacheWrite + ")",
	}
}

// pricingTierCaseSQL evaluates tierExpr once and renders render(rates) for
// the priority, flex and standard tiers.
func pricingTierCaseSQL(tierExpr string, render func(pricingTierRateSQLs) string) string {
	return `(CASE ` + tierExpr + `
		WHEN 'priority' THEN ` + render(pricingTierRateSQLForTier(PricingTierPriority)) + `
		WHEN 'flex' THEN ` + render(pricingTierRateSQLForTier(PricingTierFlex)) + `
		ELSE ` + render(pricingTierRateSQLForTier(PricingTierStandard)) + ` END)`
}
