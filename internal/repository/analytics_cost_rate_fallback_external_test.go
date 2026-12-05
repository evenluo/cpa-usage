package repository_test

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
	"cpa-usage/internal/repository/dto"
)

// TestCostRateFallbacksAgreeAcrossRawAndRollups pins the per-rate fallbacks
// of the SQL Cost path: cache-write TTL rates and service-tier rates. Each
// case prices one attempt and checks the raw and rollup reads agree.
func TestCostRateFallbacksAgreeAcrossRawAndRollups(t *testing.T) {
	rate := func(v float64) *float64 { return &v }
	value := func(v int64) *int64 { return &v }
	text := func(v string) *string { return &v }
	quality := "complete"

	// 1M uncached, 1M cache read, 1M cache write (0.4M of it 1h), 1M output.
	base := entities.UsageEvent{Model: "fixture-model", UsageAccounting: entities.UsageAccounting{
		AccountingState: repository.AccountingValid, TokenQuality: &quality,
		CanonicalTotalTokens: value(4_000_000), CanonicalInputTokens: value(3_000_000), CanonicalUncachedTokens: value(1_000_000),
		CanonicalCacheReadTokens: value(1_000_000), CanonicalCacheWriteTokens: value(1_000_000), CanonicalOutputTokens: value(1_000_000),
		CanonicalNonReasoningTokens: value(1_000_000), CanonicalReasoningTokens: value(0), CanonicalUnclassifiedTokens: value(0),
	}}
	base.CacheWrite1hTokens = value(400_000)

	standard := dto.ModelPriceSettingInput{Model: "fixture-model", PromptPricePer1M: 1, CompletionPricePer1M: 8, CachePricePer1M: 0.1}
	withCacheWrite := standard
	withCacheWrite.CacheWritePricePer1M = rate(1.25)
	withBothWriteRates := withCacheWrite
	withBothWriteRates.CacheWrite1hPricePer1M = rate(2)
	with1hOnly := standard
	with1hOnly.CacheWrite1hPricePer1M = rate(2)
	priced := standard
	priced.Priority = dto.ServiceTierPrices{PromptPricePer1M: rate(2), CompletionPricePer1M: rate(16), CachePricePer1M: rate(0.2)}
	priced.Flex = dto.ServiceTierPrices{PromptPricePer1M: rate(0.5), CompletionPricePer1M: rate(4)}
	pricedWithCacheWrite := priced
	pricedWithCacheWrite.CacheWritePricePer1M = rate(1.25)
	pricedWithTierCacheWrite := pricedWithCacheWrite
	pricedWithTierCacheWrite.Priority.CacheWritePricePer1M = rate(2.5)

	for _, test := range []struct {
		name    string
		tier    *string
		pricing dto.ModelPriceSettingInput
		want    float64
	}{
		{name: "no cache-write rates keep the prompt rate", pricing: standard, want: 1 + 0.1 + 1 + 8},
		{name: "cache-write rate covers 1h without its own rate", pricing: withCacheWrite, want: 1 + 0.1 + 1.25 + 8},
		{name: "1h rate prices only the 1h subset", pricing: withBothWriteRates, want: 1 + 0.1 + 0.6*1.25 + 0.4*2 + 8},
		{name: "1h rate alone falls back to prompt for the rest", pricing: with1hOnly, want: 1 + 0.1 + 0.6*1 + 0.4*2 + 8},
		{name: "priority without tier rates keeps standard", tier: text("priority"), pricing: standard, want: 1 + 0.1 + 1 + 8},
		{name: "priority rates; cache writes follow the tier prompt rate", tier: text("priority"), pricing: priced, want: 2 + 0.2 + 2 + 16},
		{name: "flex falls back per rate", tier: text("flex"), pricing: priced, want: 0.5 + 0.1 + 0.5 + 4},
		{name: "standard cache-write rate outranks the tier prompt rate", tier: text("priority"), pricing: pricedWithCacheWrite, want: 2 + 0.2 + 1.25 + 16},
		{name: "tier cache-write rate", tier: text("priority"), pricing: pricedWithTierCacheWrite, want: 2 + 0.2 + 2.5 + 16},
		{name: "standard tier ignores tier rates", tier: text("default"), pricing: pricedWithTierCacheWrite, want: 1 + 0.1 + 1.25 + 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, err := repository.OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "cost-rates.db")})
			if err != nil {
				t.Fatalf("open database: %v", err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })

			start := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
			event := base
			event.EventKey = "cost-rate"
			event.Timestamp = start.Add(10 * time.Minute)
			event.UpstreamServiceTier = test.tier
			if _, _, err := repository.InsertUsageEvents(db, []entities.UsageEvent{event}); err != nil {
				t.Fatalf("insert event: %v", err)
			}
			if _, err := repository.UpsertModelPriceSetting(db, test.pricing); err != nil {
				t.Fatalf("set cost rate: %v", err)
			}

			end := start.Add(time.Hour)
			filter := dto.AnalyticsFilter{
				UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end},
				Range:          "custom", Granularity: "hour", FixedWindowEnd: &end,
			}
			raw, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
			if err != nil {
				t.Fatalf("raw summary: %v", err)
			}
			if math.Abs(raw.Summary.TotalCost-test.want) > 1e-9 {
				t.Fatalf("raw Cost=%v want %v", raw.Summary.TotalCost, test.want)
			}
			covered := start
			if err := repository.SaveUsageRollupBackfillStatus(db, dto.RollupBackfillStatus{
				Status: dto.RollupBackfillStatusCompleted, TargetBucketStart: &covered, CoveredBucketStart: &covered,
			}); err != nil {
				t.Fatal(err)
			}
			rollup, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
			if err != nil {
				t.Fatalf("rollup summary: %v", err)
			}
			if !reflect.DeepEqual(raw.Summary, rollup.Summary) {
				t.Fatalf("raw/rollup parity\nraw=%+v\nrollup=%+v", raw.Summary, rollup.Summary)
			}
		})
	}
}
