package repository_test

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
	"cpa-usage/internal/repository/dto"

	"gorm.io/gorm"
)

func openUsageReaderTestDatabase(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := repository.OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), name)})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err != nil {
			return
		}
		_ = sqlDB.Close()
	})
	return db
}

func TestUsageReaderListUsageEventsDerivesOutputTPSFromTTFT(t *testing.T) {
	db := openUsageReaderTestDatabase(t, "usage-reader-events.db")
	ttftMS := int64(1052)
	generate, stream := true, true
	if _, _, err := repository.InsertUsageEvents(db, []entities.UsageEvent{{
		EventKey:     "event-tps",
		Model:        "gpt-5.6-sol",
		Timestamp:    time.Date(2026, 7, 14, 9, 7, 50, 0, time.UTC),
		LatencyMS:    21245,
		TTFTMS:       &ttftMS,
		OutputTokens: 976,
		TotalTokens:  105091,
		Generate:     &generate,
		Stream:       &stream,
		UsageAccounting: completeUsageReaderTestAccounting(
			104115, 976, 0, 0,
		),
	}}); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	reader := repository.NewUsageReader(db)
	page, err := reader.ListUsageEvents(context.Background(), dto.UsageEventListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListUsageEvents returned error: %v", err)
	}
	if len(page.Events) != 1 {
		t.Fatalf("expected one usage event, got %+v", page.Events)
	}
	event := page.Events[0]
	if event.TTFTMS == nil || *event.TTFTMS != 1052 {
		t.Fatalf("expected ttft_ms 1052, got %+v", event.TTFTMS)
	}
	if event.AttemptFacts.OutputTPS == nil || math.Abs(*event.AttemptFacts.OutputTPS-48.33358094488189) > 0.000000001 {
		t.Fatalf("expected output TPS 48.33358094488189, got %+v", event.AttemptFacts.OutputTPS)
	}
}

func TestUsageReaderListUsageEventsLeavesInvalidOutputTPSUnavailable(t *testing.T) {
	db := openUsageReaderTestDatabase(t, "usage-reader-invalid-tps.db")
	zeroTTFT := int64(0)
	equalTTFT := int64(21245)
	validTTFT := int64(1052)
	generate, stream := true, true
	events := []entities.UsageEvent{
		{EventKey: "missing-ttft", Model: "missing-ttft", Timestamp: time.Date(2026, 7, 14, 9, 7, 50, 0, time.UTC), LatencyMS: 21245, OutputTokens: 976, Generate: &generate, Stream: &stream, UsageAccounting: completeUsageReaderTestAccounting(0, 976, 0, 0)},
		{EventKey: "zero-ttft", Model: "zero-ttft", Timestamp: time.Date(2026, 7, 14, 9, 7, 51, 0, time.UTC), LatencyMS: 21245, TTFTMS: &zeroTTFT, OutputTokens: 976, Generate: &generate, Stream: &stream, UsageAccounting: completeUsageReaderTestAccounting(0, 976, 0, 0)},
		{EventKey: "inconsistent-duration", Model: "inconsistent-duration", Timestamp: time.Date(2026, 7, 14, 9, 7, 52, 0, time.UTC), LatencyMS: 21245, TTFTMS: &equalTTFT, OutputTokens: 976, Generate: &generate, Stream: &stream, UsageAccounting: completeUsageReaderTestAccounting(0, 976, 0, 0)},
		{EventKey: "zero-output", Model: "zero-output", Timestamp: time.Date(2026, 7, 14, 9, 7, 53, 0, time.UTC), LatencyMS: 21245, TTFTMS: &validTTFT, Generate: &generate, Stream: &stream, UsageAccounting: completeUsageReaderTestAccounting(0, 0, 0, 0)},
		{EventKey: "failed-valid", Model: "failed-valid", Timestamp: time.Date(2026, 7, 14, 9, 7, 54, 0, time.UTC), Failed: true, LatencyMS: 21245, TTFTMS: &validTTFT, OutputTokens: 976, Generate: &generate, Stream: &stream, UsageAccounting: completeUsageReaderTestAccounting(0, 976, 0, 0)},
	}
	if _, _, err := repository.InsertUsageEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	reader := repository.NewUsageReader(db)
	page, err := reader.ListUsageEvents(context.Background(), dto.UsageEventListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListUsageEvents returned error: %v", err)
	}
	byModel := make(map[string]dto.UsageEventRecord, len(page.Events))
	for _, event := range page.Events {
		byModel[event.Model] = event
	}
	for _, model := range []string{"missing-ttft", "zero-ttft", "inconsistent-duration", "zero-output"} {
		if byModel[model].AttemptFacts.OutputTPS != nil {
			t.Fatalf("expected %s Output TPS to be unavailable, got %+v", model, byModel[model].AttemptFacts.OutputTPS)
		}
	}
	failedEvent := byModel["failed-valid"]
	if !failedEvent.Failed || failedEvent.AttemptFacts.OutputTPS == nil || math.Abs(*failedEvent.AttemptFacts.OutputTPS-48.33358094488189) > 0.000000001 {
		t.Fatalf("expected failed event with valid facts to retain Output TPS, got %+v", failedEvent)
	}
}

func completeUsageReaderTestAccounting(input int64, output int64, reasoning int64, cacheRead int64) entities.UsageAccounting {
	quality := "complete"
	uncached := input - cacheRead
	nonReasoning := output - reasoning
	total := input + output
	zero := int64(0)
	return entities.UsageAccounting{
		AccountingState:             repository.AccountingValid,
		TokenQuality:                &quality,
		CanonicalTotalTokens:        &total,
		CanonicalInputTokens:        &input,
		CanonicalUncachedTokens:     &uncached,
		CanonicalCacheReadTokens:    &cacheRead,
		CanonicalCacheWriteTokens:   &zero,
		CanonicalOutputTokens:       &output,
		CanonicalNonReasoningTokens: &nonReasoning,
		CanonicalReasoningTokens:    &reasoning,
		CanonicalUnclassifiedTokens: &zero,
	}
}

func TestUsageReaderGetRequestHealthBuildsFilteredProjection(t *testing.T) {
	db := openUsageReaderTestDatabase(t, "usage-reader-request-health.db")
	if _, _, err := repository.InsertUsageEvents(db, []entities.UsageEvent{
		{EventKey: "event-codex-success", Provider: "codex", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC), Failed: false, TotalTokens: 10},
		{EventKey: "event-codex-failed", Provider: "codex", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 10, 0, 0, 0, time.UTC), Failed: true, TotalTokens: 20},
		{EventKey: "event-other", Provider: "claude", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC), Failed: true, TotalTokens: 30},
	}); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	start := time.Date(2026, 4, 16, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 4, 17, 0, 0, 0, 0, time.UTC)
	reader := repository.NewUsageReader(db)
	health, err := reader.GetRequestHealth(context.Background(), dto.UsageOverviewFilter{UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end, Provider: "codex"}, Range: "24h"})
	if err != nil {
		t.Fatalf("GetRequestHealth returned error: %v", err)
	}

	if health.TotalSuccess != 1 || health.TotalFailure != 1 || health.SuccessRate != 50 {
		t.Fatalf("expected provider-scoped request health totals, got %+v", health)
	}
	if health.Rows != 8 || health.Columns != 60 || health.BucketSeconds != 180 {
		t.Fatalf("expected fixed 24h request health grid, got %+v", health)
	}
}
