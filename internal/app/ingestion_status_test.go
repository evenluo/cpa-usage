package app

import (
	"context"
	"testing"
	"time"

	"path/filepath"

	"cpa-usage/internal/config"
	"cpa-usage/internal/poller"
	"cpa-usage/internal/repository"
	servicedto "cpa-usage/internal/service/dto"
)

func TestEventsPerMinuteComputesDeltaRateBetweenSamples(t *testing.T) {
	previousAt := time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC)
	now := previousAt.Add(2 * time.Minute)

	if rate, available := eventsPerMinute(previousAt, 100, now, 140); !available || rate != 20 {
		t.Fatalf("expected 20 events/min, got %v", rate)
	}
	if rate, available := eventsPerMinute(previousAt, 100, now, 100); !available || rate != 0 {
		t.Fatalf("expected an observed zero rate, got %v (available=%v)", rate, available)
	}
	if _, available := eventsPerMinute(previousAt, 100, previousAt, 100); available {
		t.Fatal("expected no rate when no time elapsed")
	}
	if _, available := eventsPerMinute(time.Time{}, 100, now, 140); available {
		t.Fatal("expected no rate on first sample")
	}
	if _, available := eventsPerMinute(previousAt, 100, now, 80); available {
		t.Fatal("expected no rate when the counter resets")
	}
}

func TestIngestionStatusReportsBacklogCountersAndRate(t *testing.T) {
	db, err := repository.OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "app.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeGormDB(db) })
	drain := poller.NewRedisDrain(idleSyncer{}, poller.RedisDrainConfig{IdleInterval: time.Hour, ErrorBackoff: time.Hour})
	app := &App{DB: db, Poller: drain}

	first := app.IngestionStatus(context.Background())
	if first.DBUnavailable || first.InboxPending == nil || *first.InboxPending != 0 {
		t.Fatalf("expected an empty readable inbox, got %+v", first)
	}
	if first.EventsProcessedTotal == nil || *first.EventsProcessedTotal != 0 || first.EventsProcessingRatePerMinute != nil {
		t.Fatalf("expected zero counters and no rate on the first read, got %+v", first)
	}

	app.lastIngestionSampleAt = time.Now().Add(-time.Minute)
	second := app.IngestionStatus(context.Background())
	if second.EventsProcessingRatePerMinute == nil {
		t.Fatalf("expected a rate on the second read, got %+v", second)
	}
}

type idleSyncer struct{}

func (idleSyncer) PullRedisUsageInbox(context.Context) (*servicedto.RedisInboxPullResult, error) {
	return &servicedto.RedisInboxPullResult{}, nil
}

func (idleSyncer) ProcessRedisUsageInbox(context.Context) (*servicedto.RedisBatchSyncResult, error) {
	return &servicedto.RedisBatchSyncResult{}, nil
}
