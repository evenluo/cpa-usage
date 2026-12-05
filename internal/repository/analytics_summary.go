package repository

import (
	"cpa-usage/internal/repository/dto"
)

func mapAnalyticsSummary(row analyticsAggregateRow) dto.AnalyticsSummary {
	summary := dto.AnalyticsSummary{
		TotalCost:       row.TotalCost,
		TotalTokens:     row.TotalTokens,
		RequestCount:    row.RequestCount,
		SuccessCount:    row.SuccessCount,
		FailureCount:    row.FailureCount,
		InputTokens:     row.InputTokens,
		OutputTokens:    row.OutputTokens,
		CachedTokens:    row.CachedTokens,
		CacheReadTokens: row.CacheReadTokens,
		ReasoningTokens: row.ReasoningTokens,
	}
	if row.RequestCount > 0 {
		summary.SuccessRate = (float64(row.SuccessCount) / float64(row.RequestCount)) * 100
	}
	cost := assessCostCompleteness(row.MissingPricingEvents, row.PricedBillableEvents)
	if row.RequestCount == 0 {
		cost = costCompletenessAssessment{Status: dto.CostStatusUnavailable}
	}
	summary.CostAvailable, summary.CostStatus = cost.Available, cost.Status
	summary.CacheReadShare, summary.CacheReadCoverage, summary.CacheReadShareState, summary.EstimatedCacheSavings = analyticsCacheEfficiency(
		row.InputTokens,
		row.CacheReadObservedInputTokens,
		row.CacheReadTokens,
		row.CacheSavings,
		row.CacheSavingsEligibleRows,
		row.CacheSavingsIneligibleRows,
		summary.CostStatus == dto.CostStatusAvailable,
	)
	summary.Accounting = mapAnalyticsAccountingSummary(row)
	summary.UpstreamCost = dto.AnalyticsUpstreamCost{TotalUSD: row.UpstreamCostUSD, Attempts: row.UpstreamCostAttempts}
	return summary
}

func mapAnalyticsAccountingSummary(row analyticsAggregateRow) dto.AnalyticsAccountingSummary {
	accounting := dto.AnalyticsAccountingSummary{
		TotalAttempts: row.RequestCount,
		ValidAttempts: row.AccountingValidAttempts,
		States: dto.AnalyticsAccountingStates{
			Absent: row.AccountingAbsentAttempts,
			Valid:  row.AccountingValidAttempts,
		},
		ValidQuality: dto.AnalyticsAccountingValidQuality{
			Complete:     row.AccountingValidCompleteAttempts,
			Inconsistent: row.AccountingValidInconsistentAttempts,
			Unclassified: row.AccountingValidUnclassifiedAttempts,
		},
		Composition: dto.AnalyticsAccountingComposition{
			TotalTokens: row.CanonicalTotalTokens,
			Input: dto.AnalyticsAccountingInputComposition{
				TotalTokens:      row.CanonicalInputTokens,
				UncachedTokens:   row.CanonicalUncachedTokens,
				CacheReadTokens:  row.CanonicalCacheReadTokens,
				CacheWriteTokens: row.CanonicalCacheWriteTokens,
			},
			Output: dto.AnalyticsAccountingOutputComposition{
				TotalTokens:        row.CanonicalOutputTokens,
				NonReasoningTokens: row.CanonicalNonReasoningTokens,
				ReasoningTokens:    row.CanonicalReasoningTokens,
			},
			UnclassifiedTokens: row.CanonicalUnclassifiedTokens,
		},
	}
	if row.RequestCount > 0 {
		coverage := (float64(row.AccountingValidAttempts) / float64(row.RequestCount)) * 100
		accounting.CoveragePct = &coverage
	}
	return accounting
}
func analyticsCacheReadMetrics(inputTokens int64, observedInputTokens int64, cacheReadTokens int64) (float64, float64, string) {
	if inputTokens <= 0 {
		return 0, 0, dto.AnalyticsCacheReadShareStateNoPromptInput
	}
	if observedInputTokens <= 0 {
		return 0, 0, dto.AnalyticsCacheReadShareStateNoCacheData
	}
	share := (float64(cacheReadTokens) / float64(observedInputTokens)) * 100
	coverage := (float64(observedInputTokens) / float64(inputTokens)) * 100
	if coverage >= 100 {
		return share, 100, dto.AnalyticsCacheReadShareStateAvailable
	}
	return share, coverage, dto.AnalyticsCacheReadShareStatePartial
}

func analyticsCacheEfficiency(inputTokens int64, observedInputTokens int64, cacheReadTokens int64, cacheSavings float64, eligibleRows int64, ineligibleRows int64, pricingComplete bool) (float64, float64, string, *float64) {
	share, coverage, state := analyticsCacheReadMetrics(inputTokens, observedInputTokens, cacheReadTokens)
	if state != dto.AnalyticsCacheReadShareStateAvailable || !pricingComplete || eligibleRows == 0 || ineligibleRows > 0 {
		return share, coverage, state, nil
	}
	return share, coverage, state, &cacheSavings
}
