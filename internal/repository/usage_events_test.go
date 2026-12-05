package repository

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository/dto"
)

func TestListUsageEventsWithFilterAppliesTimeBoundsAndPagination(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)

	events := []entities.UsageEvent{
		{EventKey: "event-1", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC), Source: "source-a", AuthIndex: "1", TotalTokens: 10},
		{EventKey: "event-2", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 10, 0, 0, 0, time.UTC), Source: "source-b", AuthIndex: "2", TotalTokens: 20},
		{EventKey: "event-3", APIGroupKey: "provider-b", Model: "claude-opus", Timestamp: time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC), Source: "source-c", AuthIndex: "3", TotalTokens: 30},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	start := time.Date(2026, 4, 16, 9, 30, 0, 0, time.UTC)
	end := time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC)
	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end}, Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if page.TotalCount != 2 || page.TotalPages != 2 || page.Page != 1 || page.PageSize != 1 {
		t.Fatalf("unexpected pagination metadata: %+v", page)
	}
	if len(page.Events) != 1 {
		t.Fatalf("expected one row after page size, got %d", len(page.Events))
	}
	if page.Events[0].Source != "source-c" {
		t.Fatalf("expected newest in-range row first, got %+v", page.Events[0])
	}
}

func TestListUsageEventsWithFilterNormalizesEmptyPageMetadata(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-empty.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)

	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{Page: 7, PageSize: 25})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if page.TotalCount != 0 || page.TotalPages != 1 || page.Page != 1 || page.PageSize != 25 || len(page.Events) != 0 {
		t.Fatalf("expected normalized empty page metadata, got %+v", page)
	}
}

func TestListUsageEventsWithFilterPagesByTimestampAndID(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-pages.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)
	timestamp := time.Date(2026, 4, 16, 12, 0, 0, 0, time.UTC)
	events := []entities.UsageEvent{
		{EventKey: "event-1", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: timestamp, Source: "source-a", AuthIndex: "1", TotalTokens: 10},
		{EventKey: "event-2", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: timestamp, Source: "source-b", AuthIndex: "2", TotalTokens: 20},
		{EventKey: "event-3", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: timestamp.Add(-time.Hour), Source: "source-c", AuthIndex: "3", TotalTokens: 30},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	firstPage, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	secondPage, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if firstPage.TotalCount != 3 || firstPage.TotalPages != 3 || secondPage.TotalCount != 3 || secondPage.TotalPages != 3 {
		t.Fatalf("unexpected page metadata: first=%+v second=%+v", firstPage, secondPage)
	}
	if len(firstPage.Events) != 1 || len(secondPage.Events) != 1 {
		t.Fatalf("expected one event on each page: first=%+v second=%+v", firstPage, secondPage)
	}
	if firstPage.Events[0].ID <= secondPage.Events[0].ID {
		t.Fatalf("expected id desc tie-breaker, first=%+v second=%+v", firstPage.Events[0], secondPage.Events[0])
	}
}

func TestListUsageEventsWithFilterKeepsDistinctCorrelatedAttemptsWithinProviderAndBounds(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-correlated.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)
	start := time.Date(2026, 9, 6, 12, 0, 0, 123456789, time.UTC)
	end := start.Add(24 * time.Hour)
	events := []entities.UsageEvent{
		{EventKey: "attempt-a1", RequestID: " request-42 ", Provider: "claude", Model: "sonnet-a", Timestamp: start, Failed: true},
		{EventKey: "attempt-a2", RequestID: "request-42", Provider: "claude", Model: "sonnet-b", Timestamp: end, Failed: false},
		{EventKey: "attempt-b1", RequestID: "request-42", Provider: "openai", Model: "gpt-5", Timestamp: end, Failed: true},
		{EventKey: "outside-lower", RequestID: "request-42", Provider: "claude", Timestamp: start.Add(-time.Nanosecond)},
		{EventKey: "missing-request", RequestID: "", Provider: "claude", Timestamp: end},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{
		UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end, Provider: "claude"},
		RequestID:      "request-42",
		Page:           1,
		PageSize:       20,
	})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if page.TotalCount != 2 || len(page.Events) != 2 {
		t.Fatalf("expected both distinct in-scope attempts, got %+v", page)
	}
	if page.Events[0].Timestamp.Before(page.Events[1].Timestamp) || (page.Events[0].Timestamp.Equal(page.Events[1].Timestamp) && page.Events[0].ID <= page.Events[1].ID) {
		t.Fatalf("expected deterministic timestamp/id descending order, got %+v", page.Events)
	}
	if page.Events[0].RequestID != "request-42" || page.Events[1].RequestID != "request-42" || page.Events[0].ID == page.Events[1].ID {
		t.Fatalf("request ID must correlate rather than deduplicate attempts, got %+v", page.Events)
	}

	allProviders, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{
		UsageTimeScope: dto.UsageTimeScope{StartTime: &start, EndTime: &end}, RequestID: "request-42", Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter across providers returned error: %v", err)
	}
	if allProviders.TotalCount != 3 {
		t.Fatalf("expected provider scope to be the only cross-provider limiter, got %+v", allProviders)
	}
}

func TestListUsageEventsWithFilterRejectsUnboundedRequestIDCorrelation(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-unbounded-correlation.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)

	if _, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{RequestID: "request-42", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("expected unbounded request ID correlation to be rejected")
	}
}

func TestListUsageEventsWithFilterAppliesModelSourceAndResultFilters(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-filtered.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)
	events := []entities.UsageEvent{
		{EventKey: "event-1", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC), Source: "source-a", Failed: false, TotalTokens: 10},
		{EventKey: "event-2", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 10, 0, 0, 0, time.UTC), Source: "source-a", Failed: true, TotalTokens: 20},
		{EventKey: "event-3", APIGroupKey: "provider-b", Model: "claude-opus", Timestamp: time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC), Source: "source-a", Failed: false, TotalTokens: 30},
		{EventKey: "event-4", APIGroupKey: "provider-c", Model: "gpt-5", Timestamp: time.Date(2026, 4, 16, 12, 0, 0, 0, time.UTC), Source: "source-b", Failed: false, TotalTokens: 40},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{Page: 1, PageSize: 20, Model: "claude-sonnet", Source: "source-a", Result: "success"})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if page.TotalCount != 1 || len(page.Events) != 1 {
		t.Fatalf("expected one matching event, got %+v", page)
	}
	if page.Events[0].Model != "claude-sonnet" || page.Events[0].Source != "source-a" || page.Events[0].Failed {
		t.Fatalf("unexpected filtered event: %+v", page.Events[0])
	}
}

func TestListUsageEventsWithFilterAppliesAuthIndexFilter(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-auth-filter.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)
	events := []entities.UsageEvent{
		{EventKey: "event-1", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC), Source: "auth-1", AuthIndex: "auth-1", TotalTokens: 10},
		{EventKey: "event-2", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 10, 0, 0, 0, time.UTC), Source: "source-alias", AuthIndex: "auth-1", TotalTokens: 20},
		{EventKey: "event-3", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC), Source: "other", AuthIndex: "other", TotalTokens: 30},
		{EventKey: "event-4", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 12, 0, 0, 0, time.UTC), Source: "auth-1", AuthIndex: "auth-1", Provider: "Provider A", TotalTokens: 40},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{Source: "auth-1", AuthIndex: "auth-1", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if page.TotalCount != 3 || len(page.Events) != 3 {
		t.Fatalf("expected three matching auth events, got %+v", page)
	}
	for _, event := range page.Events {
		if event.AuthIndex != "auth-1" {
			t.Fatalf("unexpected auth filtered event: %+v", event)
		}
	}
}

func TestListUsageEventsWithFilterReturnsModelsUnaffectedByListFilters(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "usage-events-filter-options.db")})
	if err != nil {
		t.Fatalf("OpenDatabase returned error: %v", err)
	}
	closeTestDatabase(t, db)
	events := []entities.UsageEvent{
		{EventKey: "event-1", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC), Source: "source-a", Failed: false, TotalTokens: 10},
		{EventKey: "event-2", APIGroupKey: "provider-a", Model: "claude-sonnet", Timestamp: time.Date(2026, 4, 16, 10, 0, 0, 0, time.UTC), Source: "source-b", Failed: true, TotalTokens: 20},
		{EventKey: "event-3", APIGroupKey: "provider-b", Model: "gpt-5", Timestamp: time.Date(2026, 4, 16, 11, 0, 0, 0, time.UTC), Source: "source-a", Failed: false, TotalTokens: 30},
	}
	if _, _, err := insertCanonicalUsageTestEvents(db, events); err != nil {
		t.Fatalf("InsertUsageEvents returned error: %v", err)
	}

	page, err := ListUsageEventsWithFilter(context.Background(), db, dto.UsageEventListFilter{
		Page: 1, PageSize: 20, Model: "claude-sonnet", Source: "source-a", Result: "success",
	})
	if err != nil {
		t.Fatalf("ListUsageEventsWithFilter returned error: %v", err)
	}
	if len(page.Models) != 2 || page.Models[0] != "claude-sonnet" || page.Models[1] != "gpt-5" {
		t.Fatalf("expected model options to ignore list filters, got %+v", page.Models)
	}
}
