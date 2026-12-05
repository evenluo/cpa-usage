package repository_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
	"cpa-usage/internal/repository/dto"
	"cpa-usage/internal/service"
)

func TestServiceTierPricingAgreesAcrossRawIncrementalAndRebuiltRollups(t *testing.T) {
	db, err := repository.OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "tier-pricing.db")})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	raw, err := os.ReadFile(filepath.Join("..", "cpa", "testdata", "usage", "v8.1.15-openrouter-cost.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := func(v string) *string { return &v }
	start := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	// Same rollup dimensions, three billed tiers: requested priority answered
	// as default (standard), priority, and flex.
	tiers := []struct {
		key      string
		upstream *string
		response *string
	}{
		{key: "downgraded", response: text("default")},
		{key: "priority", upstream: text("priority")},
		{key: "flex", upstream: text("flex")},
	}
	events := make([]entities.UsageEvent, 0, len(tiers))
	for i, tier := range tiers {
		at := start.Add(time.Duration(10+i) * time.Minute)
		event, _, err := service.DecodeRedisUsageMessage(string(raw), at)
		if err != nil {
			t.Fatal(err)
		}
		event.EventKey = "tier:" + tier.key
		event.Timestamp = at
		event.UpstreamServiceTier = tier.upstream
		event.ResponseServiceTier = tier.response
		events = append(events, event)
	}
	if _, _, err := repository.InsertUsageEvents(db, events); err != nil {
		t.Fatalf("insert events: %v", err)
	}
	var rollupRows int64
	if err := db.Model(&entities.UsageRollupHourly{}).Count(&rollupRows).Error; err != nil {
		t.Fatal(err)
	}
	if rollupRows != 3 {
		t.Fatalf("incremental rollups must keep one row per pricing tier, got %d", rollupRows)
	}

	rate := func(v float64) *float64 { return &v }
	if _, err := repository.UpsertModelPriceSetting(db, dto.ModelPriceSettingInput{
		Model: "fixture-model", PromptPricePer1M: 1, CompletionPricePer1M: 2, CachePricePer1M: 0.5,
		Priority: dto.ServiceTierPrices{PromptPricePer1M: rate(2), CompletionPricePer1M: rate(4), CachePricePer1M: rate(0.75)},
		Flex:     dto.ServiceTierPrices{PromptPricePer1M: rate(0.5), CompletionPricePer1M: rate(1)},
	}); err != nil {
		t.Fatalf("set cost rate: %v", err)
	}

	end := start.Add(time.Hour)
	filter := dto.AnalyticsFilter{
		UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end},
		Range:          "custom", Granularity: "hour", FixedWindowEnd: &end,
	}
	rawCore, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("raw summary: %v", err)
	}
	// Each attempt: 60 uncached, 40 cache read, 30 output (per 1M tokens).
	// standard 60+20+60=140; priority 120+30+120=270; flex 30+20+30=80.
	if math.Abs(rawCore.Summary.TotalCost-0.000490) > 1e-12 {
		t.Fatalf("tier-priced Cost: %v", rawCore.Summary.TotalCost)
	}
	// Savings: standard 40×0.5, priority 40×1.25, flex 40×0 (0.5-0.5).
	if savings := rawCore.Summary.EstimatedCacheSavings; savings == nil || math.Abs(*savings-0.00007) > 1e-12 {
		t.Fatalf("tier-priced cache savings: %v", savings)
	}
	covered := start
	if err := repository.SaveUsageRollupBackfillStatus(db, dto.RollupBackfillStatus{
		Status: dto.RollupBackfillStatusCompleted, TargetBucketStart: &covered, CoveredBucketStart: &covered,
	}); err != nil {
		t.Fatal(err)
	}
	rollupCore, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("rollup summary: %v", err)
	}
	if !reflect.DeepEqual(rawCore.Summary, rollupCore.Summary) {
		t.Fatalf("raw/rollup parity\nraw=%+v\nrollup=%+v", rawCore.Summary, rollupCore.Summary)
	}
	if err := repository.RebuildUsageRollupsForBucketRange(db, start, start); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if err := db.Model(&entities.UsageRollupHourly{}).Count(&rollupRows).Error; err != nil {
		t.Fatal(err)
	}
	if rollupRows != 3 {
		t.Fatalf("SQL rebuild must keep one row per pricing tier, got %d", rollupRows)
	}
	rebuiltCore, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("rebuilt summary: %v", err)
	}
	if !reflect.DeepEqual(rawCore.Summary, rebuiltCore.Summary) {
		t.Fatalf("raw/rebuilt parity\nraw=%+v\nrebuilt=%+v", rawCore.Summary, rebuiltCore.Summary)
	}
}
