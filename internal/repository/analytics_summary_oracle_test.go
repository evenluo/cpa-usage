package repository

// Test-only oracles. /analytics/summary was removed; these keep the raw
// builders and the summary composition that the repository
// tests use to check the production core and rollup paths against.

import (
	"context"
	"fmt"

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
	heatmap, err := BuildAnalyticsHeatmapWithFilter(ctx, db, filter)
	if err != nil {
		return nil, err
	}

	return &dto.AnalyticsSummarySnapshot{
		Summary:           core.Summary,
		Trend:             core.Trend,
		KeyAliasBreakdown: core.KeyAliasBreakdown,
		APIKeyBreakdown:   core.APIKeyBreakdown,
		ModelBreakdown:    core.ModelBreakdown,
		TimeBreakdown:     core.Trend,
		Insights:          core.Insights,
		ProviderOptions:   core.ProviderOptions,
		Heatmap:           heatmap,
	}, nil
}

func buildAnalyticsSummary(db *gorm.DB, filter dto.AnalyticsFilter) (dto.AnalyticsSummary, error) {
	row, err := buildAnalyticsAggregateRow(db, filter, analyticsEventsAggregateSource())
	if err != nil {
		return dto.AnalyticsSummary{}, err
	}

	return mapAnalyticsSummary(row), nil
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
