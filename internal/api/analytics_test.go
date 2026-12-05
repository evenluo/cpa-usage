package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cpa-usage/internal/entities"
	repodto "cpa-usage/internal/repository/dto"

	"github.com/gin-gonic/gin"
)

type analyticsStub struct {
	snapshot     *repodto.AnalyticsSummarySnapshot
	core         *repodto.AnalyticsSummarySnapshot
	heatmap      repodto.AnalyticsHeatmap
	filter       repodto.AnalyticsFilter
	coreCalls    int
	heatmapCalls int
}

func (s *analyticsStub) GetAnalyticsCore(_ context.Context, filter repodto.AnalyticsFilter) (*repodto.AnalyticsSummarySnapshot, error) {
	s.coreCalls++
	s.filter = filter
	if s.core != nil {
		return s.core, nil
	}
	return s.snapshot, nil
}

func (s *analyticsStub) GetAnalyticsHeatmap(_ context.Context, filter repodto.AnalyticsFilter) (repodto.AnalyticsHeatmap, error) {
	s.heatmapCalls++
	s.filter = filter
	return s.heatmap, nil
}

// analyticsDashboardContract is what the Usage dashboard reads: the core
// response plus the heatmap it loads from /analytics/heatmap.
type analyticsDashboardContract struct {
	analyticsCoreResponse
	Heatmap analyticsHeatmapPayload `json:"heatmap"`
}

func TestAnalyticsDashboardResponsesMatchContractFixture(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = previousLocal })

	start := time.Date(2026, 5, 11, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC)
	filter := analyticsFilter{
		usageTimeFilter: usageTimeFilter{
			usageWindow: usageWindow{Range: "7d", StartTime: &start, EndTime: &end},
			Provider:    "OpenAI",
		},
		Granularity: "day",
	}
	snapshot := analyticsSummaryContractSnapshot(start)
	response := analyticsDashboardContract{
		analyticsCoreResponse: buildAnalyticsCoreResponse(filter, snapshot),
		Heatmap:               mapAnalyticsHeatmap(snapshot.Heatmap),
	}
	actual, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal analytics dashboard response: %v", err)
	}
	assertJSONMatchesContractFixture(t, actual, "analytics_dashboard.json")
}

func analyticsSummaryContractSnapshot(start time.Time) *repodto.AnalyticsSummarySnapshot {
	bucketEnd := start.Add(24 * time.Hour)
	coverage := float64(100)
	return &repodto.AnalyticsSummarySnapshot{
		Summary: repodto.AnalyticsSummary{
			TotalCost:           2.45,
			TotalTokens:         2_100_100,
			RequestCount:        3,
			SuccessCount:        2,
			FailureCount:        1,
			InputTokens:         1_500_100,
			OutputTokens:        600_000,
			ReasoningTokens:     100_000,
			CachedTokens:        100_000,
			CacheReadTokens:     100_000,
			SuccessRate:         66.6666666667,
			CostAvailable:       false,
			CostStatus:          "partial",
			CacheReadShare:      6.666222251849877,
			CacheReadCoverage:   100,
			CacheReadShareState: "available",
			Accounting: repodto.AnalyticsAccountingSummary{
				TotalAttempts: 3, ValidAttempts: 3, CoveragePct: &coverage,
				States:       repodto.AnalyticsAccountingStates{Valid: 3},
				ValidQuality: repodto.AnalyticsAccountingValidQuality{Complete: 3},
				Composition: repodto.AnalyticsAccountingComposition{
					TotalTokens: 2_100_100,
					Input:       repodto.AnalyticsAccountingInputComposition{TotalTokens: 1_500_100, UncachedTokens: 1_400_100, CacheReadTokens: 100_000},
					Output:      repodto.AnalyticsAccountingOutputComposition{TotalTokens: 600_000, NonReasoningTokens: 500_000, ReasoningTokens: 100_000},
				},
			},
		},
		Trend: []repodto.AnalyticsTrendPoint{{
			Label:           "2026-05-11",
			BucketStart:     start,
			BucketEnd:       bucketEnd,
			TotalCost:       1.95,
			TotalTokens:     1_600_000,
			InputTokens:     1_000_000,
			OutputTokens:    600_000,
			ReasoningTokens: 100_000,
			CachedTokens:    100_000,
			RequestCount:    1, CanonicalValidAttempts: 1,
			SuccessCount:  1,
			FailureCount:  0,
			CostAvailable: true,
			CostStatus:    "available",
		}},
		KeyAliasBreakdown: []repodto.AnalyticsKeyAliasBreakdown{{
			Label:          "Shared Alias",
			Traceability:   "sk-a*******3456 · OpenAI",
			MaskedIdentity: "sk-a*******3456",
			AuthType:       int(entities.UsageIdentityAuthTypeAIProvider),
			Identity:       "sk-alpha-123456",
			Alias:          "Shared Alias",
			AuthTypeName:   "apikey",
			Type:           "openai",
			Provider:       "OpenAI",
			TotalCost:      2.45,
			TotalTokens:    2_100_100,
			RequestCount:   3, CanonicalValidAttempts: 3,
			SuccessCount:  2,
			FailureCount:  1,
			SuccessRate:   66.6666666667,
			LastUsedAt:    &bucketEnd,
			CostAvailable: false,
			CostStatus:    "partial",
			Trend: []repodto.AnalyticsKeyAliasTrendPoint{{
				Label:                  "2026-05-11",
				CanonicalValidAttempts: 3,
				TotalCost:              2.45,
				TotalTokens:            2_100_100,
				CostAvailable:          false,
				CostStatus:             "partial",
			}},
		}},
		APIKeyBreakdown: []repodto.AnalyticsKeyAliasBreakdown{{
			Label:          "Raw API Key",
			Traceability:   "sk-a*****3456 · OpenAI",
			MaskedIdentity: "sk-a*****3456",
			AuthType:       int(entities.UsageIdentityAuthTypeAIProvider),
			Identity:       "sk-api-123456",
			Alias:          "Raw API Key",
			AuthTypeName:   "apikey",
			Provider:       "OpenAI",
			TotalCost:      1.25,
			TotalTokens:    1_000_000,
			RequestCount:   1, CanonicalValidAttempts: 1,
			SuccessCount:  1,
			SuccessRate:   100,
			LastUsedAt:    &bucketEnd,
			CostAvailable: true,
			CostStatus:    "available",
			Trend:         []repodto.AnalyticsKeyAliasTrendPoint{},
		}},
		ModelBreakdown: []repodto.AnalyticsModelBreakdown{{
			Model:                  "priced-model",
			CanonicalValidAttempts: 3,
			Provider:               "OpenAI",
			TotalCost:              2.45,
			TotalTokens:            2_100_100,
			RequestCount:           3,
			SuccessCount:           2,
			FailureCount:           1,
			InputTokens:            1_500_100,
			OutputTokens:           600_000,
			ReasoningTokens:        100_000,
			CachedTokens:           100_000,
			CacheReadTokens:        100_000,
			SuccessRate:            66.6666666667,
			TotalLatencyMS:         600,
			LatencySampleCount:     3,
			AverageLatencyMS:       200,
			CostAvailable:          false,
			CostStatus:             "partial",
			CacheReadShare:         6.666222251849877,
			CacheReadCoverage:      100,
			CacheReadShareState:    "available",
		}},
		TimeBreakdown: []repodto.AnalyticsTrendPoint{{
			Label:           "2026-05-11",
			BucketStart:     start,
			BucketEnd:       bucketEnd,
			TotalCost:       1.95,
			TotalTokens:     1_600_000,
			InputTokens:     1_000_000,
			OutputTokens:    600_000,
			ReasoningTokens: 100_000,
			CachedTokens:    100_000,
			RequestCount:    1, CanonicalValidAttempts: 1,
			SuccessCount:  1,
			FailureCount:  0,
			CostAvailable: true,
			CostStatus:    "available",
		}},
		Insights: []repodto.AnalyticsInsight{{
			Type:        "pricing_missing",
			Severity:    "amber",
			Title:       "Pricing Missing",
			Detail:      "Some Cost values are partial.",
			Subject:     "1 model",
			MetricLabel: "Cost status",
			MetricValue: 1,
			Count:       1,
			CostStatus:  "partial",
		}},
		ProviderOptions: []repodto.AnalyticsProviderOption{{
			Provider:     "OpenAI",
			RequestCount: 3, CanonicalValidAttempts: 3,
			TotalTokens:   2_100_100,
			TotalCost:     2.45,
			CostAvailable: false,
			CostStatus:    "partial",
		}},
		Comparison: repodto.AnalyticsComparison{HasPreviousPeriod: false},
		Heatmap: repodto.AnalyticsHeatmap{
			Measure:     "tokens",
			MaxTokens:   1_600_000,
			MaxCost:     1.95,
			MaxRequests: 1,
			Rows: []repodto.AnalyticsHeatmapRow{{
				Date:  "2026-05-11",
				Label: "05/11 Mon",
				Cells: []repodto.AnalyticsHeatmapCell{},
			}},
		},
	}
}

func TestAnalyticsCoreRouteReturnsSummaryAndTrendWithoutHeatmap(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = previousLocal })

	start := time.Date(2026, 5, 11, 0, 0, 0, 0, time.UTC)
	provider := &analyticsStub{core: &repodto.AnalyticsSummarySnapshot{
		Summary: repodto.AnalyticsSummary{
			TotalTokens:         100,
			RequestCount:        2,
			SuccessCount:        1,
			FailureCount:        1,
			CostAvailable:       true,
			CostStatus:          repodto.CostStatusAvailable,
			CacheReadShareState: repodto.AnalyticsCacheReadShareStateNoPromptInput,
		},
		Trend: []repodto.AnalyticsTrendPoint{{
			Label:         "2026-05-11 00:00 +0000",
			BucketStart:   start,
			BucketEnd:     start.Add(time.Hour),
			TotalTokens:   100,
			RequestCount:  2,
			SuccessCount:  1,
			FailureCount:  1,
			CostAvailable: true,
			CostStatus:    repodto.CostStatusAvailable,
		}},
		ProviderOptions: []repodto.AnalyticsProviderOption{{
			Provider:      "OpenAI",
			RequestCount:  2,
			TotalTokens:   100,
			CostAvailable: true,
			CostStatus:    repodto.CostStatusAvailable,
		}},
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Analytics: provider})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/core?range=7d&granularity=hour&provider=OpenAI", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if provider.coreCalls != 1 {
		t.Fatalf("expected core provider to be called once, got %d", provider.coreCalls)
	}
	if provider.filter.Provider != "OpenAI" || provider.filter.Granularity != "hour" {
		t.Fatalf("unexpected core filter: %+v", provider.filter)
	}
	body := resp.Body.String()
	if !contains(body, `"summary":`) || !contains(body, `"trend":[`) || !contains(body, `"provider_options":[`) || contains(body, `"heatmap"`) {
		t.Fatalf("expected core response with summary/trend and no heatmap, got %s", body)
	}
}

func TestAnalyticsHeatmapRouteReturnsDedicatedHeatmap(t *testing.T) {
	start := time.Date(2026, 5, 11, 9, 0, 0, 0, time.UTC)
	provider := &analyticsStub{heatmap: repodto.AnalyticsHeatmap{
		Measure:     "tokens",
		MaxTokens:   100,
		MaxRequests: 1,
		Rows: []repodto.AnalyticsHeatmapRow{{
			Date:  "2026-05-11",
			Label: "05/11 Mon",
			Cells: []repodto.AnalyticsHeatmapCell{{
				Hour:          9,
				InRange:       true,
				BucketStart:   start,
				BucketEnd:     start.Add(time.Hour),
				TotalTokens:   100,
				RequestCount:  1,
				CostAvailable: true,
				CostStatus:    repodto.CostStatusAvailable,
			}},
		}},
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Analytics: provider})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/heatmap?range=30d&granularity=day&provider=OpenAI", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if provider.heatmapCalls != 1 {
		t.Fatalf("expected heatmap provider to be called once, got %d", provider.heatmapCalls)
	}
	if provider.filter.Range != "30d" || provider.filter.Granularity != "day" || provider.filter.Provider != "OpenAI" {
		t.Fatalf("unexpected heatmap filter: %+v", provider.filter)
	}
	body := resp.Body.String()
	if !contains(body, `"heatmap":{`) || !contains(body, `"date":"2026-05-11"`) || contains(body, `"summary":`) || contains(body, `"trend":`) {
		t.Fatalf("expected dedicated heatmap response only, got %s", body)
	}
}

func TestAnalyticsSummaryFilterUsesRequestAnchorForFixedOperationalWindow(t *testing.T) {
	anchor := time.Date(2026, 5, 18, 14, 30, 0, 0, time.UTC)
	req := httptest.NewRequest(http.MethodGet, "/analytics/summary?range=custom&start=2026-05-01&end=2026-05-02", nil)

	filter, err := parseAnalyticsSummaryFilterQuery(req, anchor)
	if err != nil {
		t.Fatalf("parseAnalyticsSummaryFilterQuery returned error: %v", err)
	}

	if filter.FixedWindowEnd == nil || !filter.FixedWindowEnd.Equal(anchor) {
		t.Fatalf("expected fixed operational window to use request anchor, got %+v", filter)
	}
	if filter.EndTime == nil || filter.EndTime.Equal(anchor) {
		t.Fatalf("expected selected analysis window end to remain independent, got %+v", filter)
	}
}

func TestAnalyticsCoreRouteRejectsUnsupportedGranularity(t *testing.T) {
	provider := &analyticsStub{snapshot: &repodto.AnalyticsSummarySnapshot{}}
	router := gin.New()
	registerAnalyticsRoutes(router, provider)

	req := httptest.NewRequest(http.MethodGet, "/analytics/core?range=7d&granularity=week", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !contains(rec.Body.String(), `unsupported granularity \"week\"`) {
		t.Fatalf("expected unsupported granularity error, got %s", rec.Body.String())
	}
	if provider.coreCalls != 0 {
		t.Fatalf("expected provider not to be called, got %d calls", provider.coreCalls)
	}
}
