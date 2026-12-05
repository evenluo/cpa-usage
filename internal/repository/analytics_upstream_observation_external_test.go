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

func TestV8FixturesPriceCacheWritesAndSumUpstreamCostAcrossRawAndRollup(t *testing.T) {
	db, err := repository.OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "v8-fixtures.db")})
	if err != nil {
		t.Fatalf("open fixture database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	start := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	fixtures := []struct {
		name string
		at   time.Time
	}{
		{name: "v8.1.15-claude-cache-ttl.json", at: start.Add(10 * time.Minute)},
		{name: "v8.1.15-openrouter-cost.json", at: start.Add(20 * time.Minute)},
		{name: "v8.1.15-xai-ticks.json", at: start.Add(time.Hour + 10*time.Minute)},
	}
	events := make([]entities.UsageEvent, 0, len(fixtures))
	for _, fixture := range fixtures {
		raw, err := os.ReadFile(filepath.Join("..", "cpa", "testdata", "usage", fixture.name))
		if err != nil {
			t.Fatal(err)
		}
		event, _, err := service.DecodeRedisUsageMessage(string(raw), fixture.at)
		if err != nil {
			t.Fatalf("decode %s: %v", fixture.name, err)
		}
		event.EventKey = "fixture:" + fixture.name
		event.Timestamp = fixture.at
		events = append(events, event)
	}
	if _, _, err := repository.InsertUsageEvents(db, events); err != nil {
		t.Fatalf("insert v8 fixtures: %v", err)
	}
	cacheWrite, cacheWrite1h := 1.25, 2.0
	if _, err := repository.UpsertModelPriceSetting(db, dto.ModelPriceSettingInput{
		Model: "fixture-model", PromptPricePer1M: 1, CompletionPricePer1M: 2, CachePricePer1M: 0.5,
		CacheWritePricePer1M: &cacheWrite, CacheWrite1hPricePer1M: &cacheWrite1h,
	}); err != nil {
		t.Fatalf("set fixture cost rate: %v", err)
	}

	end := start.Add(time.Hour + 30*time.Minute)
	filter := dto.AnalyticsFilter{
		UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end},
		Range:          "custom", Granularity: "hour", FixedWindowEnd: &end,
	}
	raw, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("build raw summary: %v", err)
	}
	covered := start
	if err := repository.SaveUsageRollupBackfillStatus(db, dto.RollupBackfillStatus{
		Status: dto.RollupBackfillStatusCompleted, TargetBucketStart: &covered, CoveredBucketStart: &covered,
	}); err != nil {
		t.Fatalf("mark first fixture hour covered: %v", err)
	}
	hybrid, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("build hybrid summary: %v", err)
	}
	if !reflect.DeepEqual(raw.Summary, hybrid.Summary) {
		t.Fatalf("raw/hybrid summary parity\nraw=%+v\nhybrid=%+v", raw.Summary, hybrid.Summary)
	}
	// The SQL range rebuild must reproduce the incrementally built rollup.
	if err := repository.RebuildUsageRollupsForBucketRange(db, start, start); err != nil {
		t.Fatalf("rebuild fixture rollups: %v", err)
	}
	rebuilt, err := repository.BuildAnalyticsCoreWithFilter(context.Background(), db, filter)
	if err != nil {
		t.Fatalf("build rebuilt summary: %v", err)
	}
	if !reflect.DeepEqual(raw.Summary, rebuilt.Summary) {
		t.Fatalf("raw/rebuilt summary parity\nraw=%+v\nrebuilt=%+v", raw.Summary, rebuilt.Summary)
	}
	// claude: 110 prompt + 60 output + 20 cache read + 10×0.25 cache write + 6×0.75 1h = 197
	// openrouter: 60 + 60 + 20 = 140; xai: 100 + 60 = 160 (all per 1M tokens).
	if math.Abs(hybrid.Summary.TotalCost-0.000497) > 1e-12 {
		t.Fatalf("cache-write pricing changed local Cost: %v", hybrid.Summary.TotalCost)
	}
	if hybrid.Summary.UpstreamCost.Attempts != 2 || math.Abs(hybrid.Summary.UpstreamCost.TotalUSD-0.00795) > 1e-12 {
		t.Fatalf("upstream-reported cost: %+v", hybrid.Summary.UpstreamCost)
	}

	page, err := repository.ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{
		UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end}, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("list v8 fixture evidence: %v", err)
	}
	byProvider := map[string]dto.UsageEventRecord{}
	for _, event := range page.Events {
		byProvider[event.Provider] = event
	}
	claude := byProvider["claude"].AttemptFacts
	if claude.ResponseModel == nil || *claude.ResponseModel != "fixture-model-20261101" || claude.Accounting.Input.CacheWrite1hTokens == nil || *claude.Accounting.Input.CacheWrite1hTokens != 6 {
		t.Fatalf("claude evidence: %+v", claude)
	}
	router := byProvider["openai-compatibility"].AttemptFacts
	if router.UpstreamCost == nil || router.UpstreamCost.IsBYOK == nil || !*router.UpstreamCost.IsBYOK || router.UpstreamServiceTier == nil || *router.UpstreamServiceTier != "flex" {
		t.Fatalf("openrouter evidence: %+v", router)
	}
}
