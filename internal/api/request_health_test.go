package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cpa-usage/internal/repository/dto"
)

type usageFilterStub struct {
	requestHealth      *dto.UsageOverviewHealthRecord
	err                error
	lastFilter         dto.UsageOverviewFilter
	overviewCalls      int
	requestHealthCalls int
}

func (s *usageFilterStub) GetRequestHealth(_ context.Context, filter dto.UsageOverviewFilter) (*dto.UsageOverviewHealthRecord, error) {
	s.lastFilter = filter
	s.requestHealthCalls++
	return s.requestHealth, s.err
}

func (s *usageFilterStub) ListUsageEvents(context.Context, dto.UsageEventListFilter) (*dto.UsageEventsPageRecord, error) {
	return nil, s.err
}

func (s *usageFilterStub) GetUsageFailureDistribution(context.Context, dto.UsageDiagnosticFilter) (*dto.UsageFailureDistributionRecord, error) {
	return &dto.UsageFailureDistributionRecord{}, nil
}

func (s *usageFilterStub) GetUsageModelMappings(context.Context, dto.UsageDiagnosticFilter) (*dto.UsageModelMappingDistributionRecord, error) {
	return &dto.UsageModelMappingDistributionRecord{}, nil
}

func (s *usageFilterStub) GetUsageModelMappingsSummary(context.Context, dto.UsageDiagnosticFilter) (*dto.UsageModelMappingSummaryRecord, error) {
	return &dto.UsageModelMappingSummaryRecord{}, nil
}

func (s *usageFilterStub) GetUsageAttemptPerformance(context.Context, dto.UsageDiagnosticFilter) (*dto.UsageAttemptPerformanceRecord, error) {
	return &dto.UsageAttemptPerformanceRecord{}, nil
}

func (s *usageFilterStub) ListUsagePerformanceProviders(context.Context, dto.UsageTimeScope) (*dto.UsagePerformanceProviderOptionsRecord, error) {
	return &dto.UsagePerformanceProviderOptionsRecord{}, nil
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("time.Parse returned error: %v", err)
	}
	return parsed
}

func TestUsageRequestHealthReturnsDedicatedHealthGrid(t *testing.T) {
	provider := &usageFilterStub{requestHealth: &dto.UsageOverviewHealthRecord{
		TotalSuccess:  2,
		TotalFailure:  1,
		SuccessRate:   100.0 * 2.0 / 3.0,
		Rows:          8,
		Columns:       60,
		BucketSeconds: 180,
		WindowStart:   mustParseTime(t, "2026-04-21T12:00:00Z"),
		WindowEnd:     mustParseTime(t, "2026-04-22T12:00:00Z"),
		BlockDetails: []dto.UsageOverviewHealthBlockRecord{{
			StartTime: mustParseTime(t, "2026-04-22T11:57:00Z"),
			EndTime:   mustParseTime(t, "2026-04-22T12:00:00Z"),
			Success:   2,
			Failure:   1,
			Rate:      2.0 / 3.0,
		}},
	}}
	router := NewRouter(nil, nil, provider, nil, AuthConfig{}, nil, "", OptionalProviders{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/usage/request-health?range=24h&provider=OpenAI", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}
	body := resp.Body.String()
	if !contains(body, `"service_health":{"total_success":2,"total_failure":1`) ||
		!contains(body, `"rows":8,"columns":60,"bucket_seconds":180`) ||
		!contains(body, `"block_details":[{"start_time":"2026-04-22T11:57:00Z","end_time":"2026-04-22T12:00:00Z","success":2,"failure":1`) {
		t.Fatalf("expected request health response body, got %s", body)
	}
	if contains(body, `"usage":`) || contains(body, `"summary":`) || contains(body, `"series":`) {
		t.Fatalf("expected request health response to omit full overview fields: %s", body)
	}
	if provider.requestHealthCalls != 1 {
		t.Fatalf("expected GetRequestHealth to be called once, got %d", provider.requestHealthCalls)
	}
	if provider.overviewCalls != 0 {
		t.Fatalf("expected request health route not to call full overview, got %d", provider.overviewCalls)
	}
	if provider.lastFilter.Range != "24h" || provider.lastFilter.Provider != "OpenAI" {
		t.Fatalf("expected range and provider to be passed through, got %+v", provider.lastFilter)
	}
	if provider.lastFilter.StartTime == nil || provider.lastFilter.EndTime == nil {
		t.Fatalf("expected resolved time bounds in filter, got %+v", provider.lastFilter)
	}
}
