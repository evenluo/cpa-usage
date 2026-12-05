package repository

import (
	"math"
	"testing"

	"cpa-usage/internal/entities"
)

func TestCalculateUsageEventCostPricesCacheWritesByTTL(t *testing.T) {
	quality := "complete"
	value := func(v int64) *int64 { return &v }
	event := entities.UsageEvent{UsageAccounting: entities.UsageAccounting{
		AccountingState: AccountingValid, TokenQuality: &quality,
		CanonicalTotalTokens: value(1_000_000), CanonicalInputTokens: value(1_000_000), CanonicalUncachedTokens: value(0),
		CanonicalCacheReadTokens: value(0), CanonicalCacheWriteTokens: value(1_000_000), CanonicalOutputTokens: value(0),
		CanonicalNonReasoningTokens: value(0), CanonicalReasoningTokens: value(0), CanonicalUnclassifiedTokens: value(0),
	}}
	event.CacheWrite1hTokens = value(400_000)
	rate := func(v float64) *float64 { return &v }
	for _, test := range []struct {
		name    string
		pricing entities.ModelPriceSetting
		want    float64
	}{
		{name: "no cache-write rates keep the prompt rate", pricing: entities.ModelPriceSetting{PromptPricePer1M: 3}, want: 3},
		{name: "cache-write rate covers 1h without its own rate", pricing: entities.ModelPriceSetting{PromptPricePer1M: 3, CacheWritePricePer1M: rate(3.75)}, want: 3.75},
		{name: "1h rate prices only the 1h subset", pricing: entities.ModelPriceSetting{PromptPricePer1M: 3, CacheWritePricePer1M: rate(3.75), CacheWrite1hPricePer1M: rate(6)}, want: 0.6*3.75 + 0.4*6},
		{name: "1h rate alone falls back to prompt for the rest", pricing: entities.ModelPriceSetting{PromptPricePer1M: 3, CacheWrite1hPricePer1M: rate(6)}, want: 0.6*3 + 0.4*6},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := calculateUsageEventCost(event, test.pricing); math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("cost=%v want %v", got, test.want)
			}
		})
	}
}
