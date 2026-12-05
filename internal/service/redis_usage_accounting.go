package service

import (
	"fmt"
	"math"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
)

func validateQueuedAccounting(d cpa.UsageAccountingFields) error {
	if d.Generate == nil || d.Stream == nil || d.TokenBreakdown == nil || d.TokenBreakdown.Input == nil || d.TokenBreakdown.Output == nil {
		return fmt.Errorf("complete Accounting v2 envelope is required")
	}
	if d.AccountingVersion == nil || *d.AccountingVersion != 2 || d.TokenBreakdown.SchemaVersion == nil || *d.TokenBreakdown.SchemaVersion != 2 {
		return fmt.Errorf("Accounting and token schema versions must both be 2")
	}
	if err := repository.ValidateUsageAccounting(queuedAccountingFacts(d)); err != nil {
		return fmt.Errorf("canonical Accounting v2 facts are invalid")
	}
	return nil
}

// queuedAccountingFacts projects a structurally complete Accounting v2 envelope
// for canonical validation or persistence.
func queuedAccountingFacts(d cpa.UsageAccountingFields) entities.UsageAccounting {
	b := d.TokenBreakdown
	return entities.UsageAccounting{
		TokenQuality:                b.Quality,
		CanonicalTotalTokens:        b.TotalTokens,
		CanonicalInputTokens:        b.Input.TotalTokens,
		CanonicalUncachedTokens:     b.Input.UncachedTokens,
		CanonicalCacheReadTokens:    b.Input.CacheReadTokens,
		CanonicalCacheWriteTokens:   b.Input.CacheWriteTokens,
		CanonicalOutputTokens:       b.Output.TotalTokens,
		CanonicalNonReasoningTokens: b.Output.NonReasoningTokens,
		CanonicalReasoningTokens:    b.Output.ReasoningTokens,
		CanonicalUnclassifiedTokens: b.UnclassifiedTokens,
	}
}

// queuedUpstreamObservation projects the optional CPA v8 observations. These
// facts never gate admission: a value that contradicts canonical accounting
// or is negative is an unusable observation and is stored as absent.
func queuedUpstreamObservation(d cpa.UsageAccountingFields) entities.UsageUpstreamObservation {
	observation := entities.UsageUpstreamObservation{
		EffectiveServiceTier: trimRedisOptionalString(d.EffectiveServiceTier),
		UpstreamServiceTier:  trimRedisOptionalString(d.UpstreamServiceTier),
		ResponseModel:        trimRedisOptionalString(d.ResponseModel),
	}
	observation.CacheWrite5mTokens, observation.CacheWrite1hTokens = queuedCacheWriteTTLs(d)
	if cost := d.CostDetails; cost != nil {
		switch {
		case cost.Cost != nil:
			observation.UpstreamCostUSD = nonnegativeFinite(*cost.Cost)
		case cost.CostInUSDTicks != nil && *cost.CostInUSDTicks >= 0:
			usd := float64(*cost.CostInUSDTicks) / cpa.USDTicksPerUSD
			observation.UpstreamCostUSD = &usd
		}
		observation.UpstreamCostIsBYOK = cost.IsBYOK
		if cost.UpstreamInferenceCost != nil {
			observation.UpstreamInferenceCostUSD = nonnegativeFinite(*cost.UpstreamInferenceCost)
		}
	}
	return observation
}

// queuedCacheWriteTTLs keeps the TTL split only when it is a nonnegative
// subset of the canonical cache-write bucket the split describes.
func queuedCacheWriteTTLs(d cpa.UsageAccountingFields) (*int64, *int64) {
	if d.Tokens == nil || d.TokenBreakdown == nil || d.TokenBreakdown.Input == nil || d.TokenBreakdown.Input.CacheWriteTokens == nil {
		return nil, nil
	}
	fiveMinute, oneHour := d.Tokens.CacheCreation5mTokens, d.Tokens.CacheCreation1hTokens
	if fiveMinute == nil && oneHour == nil {
		return nil, nil
	}
	var sum int64
	for _, value := range []*int64{fiveMinute, oneHour} {
		if value == nil {
			continue
		}
		if *value < 0 || sum > math.MaxInt64-*value {
			return nil, nil
		}
		sum += *value
	}
	if sum > *d.TokenBreakdown.Input.CacheWriteTokens {
		return nil, nil
	}
	return cloneInt64(fiveMinute), cloneInt64(oneHour)
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func nonnegativeFinite(value float64) *float64 {
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}
