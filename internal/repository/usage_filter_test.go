package repository

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository/dto"
)

func withRepositoryTestLocation(t *testing.T, name string) {
	t.Helper()
	previousLocal := time.Local
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load location %s: %v", name, err)
	}
	t.Setenv("TZ", name)
	t.Cleanup(func() { time.Local = previousLocal })
	time.Local = location
}

func TestListUsageEventsWithFilterAppliesProviderScope(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-provider.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)

	events := []entities.UsageEvent{
		{EventKey: "event-codex", APIGroupKey: "provider-a", Provider: "codex", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 17, 9, 31, 0, 0, time.UTC), TotalTokens: 10},
		{EventKey: "event-claude", APIGroupKey: "provider-b", Provider: "claude", Model: "claude-opus", Timestamp: time.Date(2026, 4, 17, 10, 31, 0, 0, time.UTC), TotalTokens: 20},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	start := time.Date(2026, 4, 17, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 4, 17, 23, 59, 59, 999000000, time.UTC)
	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end, Provider: "codex"}, Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}

	if page.TotalCount != 1 || len(page.Events) != 1 {
		t.Fatalf("expected one codex event, got %+v", page)
	}
	if page.Events[0].Provider != "codex" || page.Events[0].AttemptFacts.Accounting.TotalTokens == nil || *page.Events[0].AttemptFacts.Accounting.TotalTokens != 10 {
		t.Fatalf("unexpected provider-scoped event: %+v", page.Events[0])
	}
	if !reflect.DeepEqual(page.Models, []string{"claude-sonnet"}) {
		t.Fatalf("expected model options to follow provider scope, got %+v", page.Models)
	}
}
