package repository

// Test-only oracles. /analytics/summary was removed; these keep the raw
// builders and the previous-period summary composition that the repository
// tests use to check the production core and rollup paths against.

import (
	"context"
	"fmt"
	"time"

	"cpa-usage/internal/repository/dto"

	"gorm.io/gorm"
)

func BuildAnalyticsSummaryWithFilter(ctx context.Context, db *gorm.DB, filter dto.AnalyticsFilter) (*dto.AnalyticsSummarySnapshot, error) {
	if db == nil {
		return nil, fmt.Errorf("database is nil")
	}
	db = db.WithContext(ctx)

	core, err := BuildAnalyticsCoreWithFilter(ctx, db, filter)
	if err != nil {
		return nil, err
	}
	previousRangeStart, previousRangeEnd, comparison, err := buildAnalyticsSummaryComparison(ctx, db, filter, core.Summary)
	if err != nil {
		return nil, err
	}
	heatmap, err := BuildAnalyticsHeatmapWithFilter(ctx, db, filter)
	if err != nil {
		return nil, err
	}

	return &dto.AnalyticsSummarySnapshot{
		Summary:            core.Summary,
		Trend:              core.Trend,
		KeyAliasBreakdown:  core.KeyAliasBreakdown,
		APIKeyBreakdown:    core.APIKeyBreakdown,
		ModelBreakdown:     core.ModelBreakdown,
		TimeBreakdown:      core.Trend,
		Insights:           core.Insights,
		ProviderOptions:    core.ProviderOptions,
		PreviousRangeStart: previousRangeStart,
		PreviousRangeEnd:   previousRangeEnd,
		Comparison:         comparison,
		Heatmap:            heatmap,
	}, nil
}

func buildAnalyticsSummaryComparison(ctx context.Context, db *gorm.DB, filter dto.AnalyticsFilter, current dto.AnalyticsSummary) (*time.Time, *time.Time, dto.AnalyticsComparison, error) {
	previousFilter, ok := analyticsPreviousPeriodFilter(filter)
	if !ok {
		return nil, nil, dto.AnalyticsComparison{}, nil
	}
	previous, err := BuildAnalyticsCoreWithFilter(ctx, db, previousFilter)
	if err != nil {
		return nil, nil, dto.AnalyticsComparison{}, err
	}
	comparison := mapAnalyticsComparison(current, previous.Summary)
	return previousFilter.StartTime, previousFilter.EndTime, comparison, nil
}

func buildAnalyticsSummary(db *gorm.DB, filter dto.AnalyticsFilter) (dto.AnalyticsSummary, error) {
	row, err := buildAnalyticsAggregateRow(db, filter, analyticsEventsAggregateSource())
	if err != nil {
		return dto.AnalyticsSummary{}, err
	}

	return mapAnalyticsSummary(row), nil
}

func analyticsPreviousPeriodFilter(filter dto.AnalyticsFilter) (dto.AnalyticsFilter, bool) {
	if filter.StartTime == nil || filter.EndTime == nil {
		return dto.AnalyticsFilter{}, false
	}
	start := filter.StartTime.UTC()
	end := filter.EndTime.UTC()
	if !end.After(start) {
		return dto.AnalyticsFilter{}, false
	}
	duration := end.Sub(start) + time.Nanosecond
	previousStart := start.Add(-duration)
	previousEnd := start.Add(-time.Nanosecond)
	previousFilter := filter
	previousFilter.StartTime = &previousStart
	previousFilter.EndTime = &previousEnd
	return previousFilter, true
}

func mapAnalyticsComparison(current dto.AnalyticsSummary, previous dto.AnalyticsSummary) dto.AnalyticsComparison {
	if previous.RequestCount <= 0 {
		return dto.AnalyticsComparison{HasPreviousPeriod: false}
	}
	return dto.AnalyticsComparison{
		HasPreviousPeriod:     true,
		TotalCostChangePct:    analyticsCostPercentChange(current, previous),
		TotalTokensChangePct:  analyticsPercentChange(float64(current.TotalTokens), float64(previous.TotalTokens)),
		RequestCountChangePct: analyticsPercentChange(float64(current.RequestCount), float64(previous.RequestCount)),
		SuccessRateChangePP:   analyticsPointChange(current.SuccessRate, previous.SuccessRate),
	}
}

func analyticsCostPercentChange(current dto.AnalyticsSummary, previous dto.AnalyticsSummary) *float64 {
	if current.CostStatus != dto.CostStatusAvailable || previous.CostStatus != dto.CostStatusAvailable {
		return nil
	}
	return analyticsPercentChange(current.TotalCost, previous.TotalCost)
}

func analyticsPercentChange(current float64, previous float64) *float64 {
	if previous == 0 {
		return nil
	}
	change := ((current - previous) / previous) * 100
	return &change
}

func analyticsPointChange(current float64, previous float64) *float64 {
	change := current - previous
	return &change
}

func buildAnalyticsTrend(db *gorm.DB, filter dto.AnalyticsFilter) ([]dto.AnalyticsTrendPoint, error) {
	bucketByDay := analyticsTrendBucketsByDay(filter)
	rows, err := buildAnalyticsAggregateRowsByBucket(db, filter, analyticsEventsAggregateSource())
	if err != nil {
		return nil, err
	}

	trend := make([]dto.AnalyticsTrendPoint, 0, len(rows))
	for _, row := range rows {
		point, err := mapAnalyticsTrendPoint(row, bucketByDay)
		if err != nil {
			return nil, err
		}
		trend = append(trend, point)
	}
	return trend, nil
}
