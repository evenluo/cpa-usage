package repository

import (
	"fmt"
	"strings"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository/dto"
)

// analyticsCostSQLExpression prices complete canonical tokens at the rates of
// the row's billed service tier (tierExpr). Prompt tokens include cache writes
// at the prompt rate; the cache-write terms then move cache-write tokens to
// their configured rate (unset rates add zero), and the 1h-TTL subset from the
// cache-write rate to the 1h rate.
func analyticsCostSQLExpression(tierExpr string, promptTokens string, outputTokens string, cachedTokens string, cacheWriteTokens string, cacheWrite1hTokens string) string {
	return `CASE
		WHEN model_price_settings.id IS NULL THEN 0
		ELSE ` + pricingTierCaseSQL(tierExpr, func(rates pricingTierRateSQLs) string {
		return `(
			(` + promptTokens + ` / 1000000.0) * ` + rates.prompt + ` +
			(` + outputTokens + ` / 1000000.0) * ` + rates.completion + ` +
			(` + cachedTokens + ` / 1000000.0) * ` + rates.cache + ` +
			(` + cacheWriteTokens + ` / 1000000.0) * (` + rates.cacheWrite + ` - ` + rates.prompt + `) +
			(` + cacheWrite1hTokens + ` / 1000000.0) * (` + rates.cacheWrite1h + ` - ` + rates.cacheWrite + `))`
	}) + `
	END`
}

// analyticsCacheSavingsSQLExpressionFor estimates savings at the row's tier
// prompt and cache rates.
func analyticsCacheSavingsSQLExpressionFor(tierExpr string, cachedColumn string) string {
	cachedTokens := analyticsPositiveTokenSQLExpression(cachedColumn)
	return `CASE
		WHEN ` + cachedTokens + ` > 0 AND model_price_settings.id IS NOT NULL
		THEN ` + pricingTierCaseSQL(tierExpr, func(rates pricingTierRateSQLs) string {
		return `(CASE WHEN ` + rates.prompt + ` >= ` + rates.cache + `
			THEN (` + cachedTokens + ` / 1000000.0) * (` + rates.prompt + ` - ` + rates.cache + `)
			ELSE 0 END)`
	}) + `
		ELSE 0
	END`
}

func analyticsCacheSavingsEligibleSQLExpressionFor(tierExpr string, cachedColumn string, countExpression string) string {
	cachedTokens := analyticsPositiveTokenSQLExpression(cachedColumn)
	return `CASE
		WHEN ` + cachedTokens + ` > 0 AND model_price_settings.id IS NOT NULL
		THEN ` + pricingTierCaseSQL(tierExpr, func(rates pricingTierRateSQLs) string {
		return `(CASE WHEN ` + rates.prompt + ` >= ` + rates.cache + ` THEN ` + countExpression + ` ELSE 0 END)`
	}) + `
		ELSE 0
	END`
}

func analyticsCacheSavingsIneligibleSQLExpressionFor(tierExpr string, cachedColumn string, countExpression string) string {
	cachedTokens := analyticsPositiveTokenSQLExpression(cachedColumn)
	return `CASE
		WHEN ` + cachedTokens + ` > 0 AND model_price_settings.id IS NULL THEN ` + countExpression + `
		WHEN ` + cachedTokens + ` > 0
		THEN ` + pricingTierCaseSQL(tierExpr, func(rates pricingTierRateSQLs) string {
		return `(CASE WHEN ` + rates.prompt + ` < ` + rates.cache + ` THEN ` + countExpression + ` ELSE 0 END)`
	}) + `
		ELSE 0
	END`
}

func analyticsPositiveTokenSQLExpression(column string) string {
	return "(CASE WHEN " + column + " > 0 THEN " + column + " ELSE 0 END)"
}

func analyticsMissingPricingSQLExpressionFor(countExpression string, completeCountExpression string, completeZeroCountExpression string) string {
	return `(` + countExpression + ` - CASE
		WHEN model_price_settings.id IS NOT NULL THEN ` + completeCountExpression + `
		ELSE ` + completeZeroCountExpression + `
	END)`
}

func analyticsPricedBillableSQLExpressionFor(completeCountExpression string, completeZeroCountExpression string) string {
	return `CASE
		WHEN model_price_settings.id IS NOT NULL THEN ` + completeCountExpression + `
		ELSE ` + completeZeroCountExpression + `
	END`
}

func analyticsBucketSQLExpression(bucketByDay bool) string {
	if bucketByDay {
		return "strftime('%Y-%m-%d', usage_events.timestamp, 'localtime')"
	}
	return "strftime('%Y-%m-%dT%H:00:00Z', usage_events.timestamp)"
}

func analyticsRollupBucketSQLExpression(bucketByDay bool) string {
	if bucketByDay {
		return "strftime('%Y-%m-%d', usage_rollups_hourly.bucket_start, 'localtime')"
	}
	return "strftime('%Y-%m-%dT%H:00:00Z', usage_rollups_hourly.bucket_start)"
}

func analyticsRollupUsageIdentityAuthTypeSQLExpression() string {
	return usageIdentityAuthTypeSQLExpression("usage_rollups_hourly.auth_type")
}

func analyticsRollupUsageIdentitySQLExpression() string {
	return "TRIM(usage_rollups_hourly.auth_index)"
}

func analyticsRollupAPIKeyIdentitySQLExpression() string {
	return "TRIM(usage_rollups_hourly.api_key_identity)"
}

func analyticsTrendBucketsByDay(filter dto.AnalyticsFilter) bool {
	return strings.TrimSpace(filter.Granularity) == "day"
}

func analyticsUsageIdentityAuthTypeSQLExpression() string {
	return usageIdentityAuthTypeSQLExpression("usage_events.auth_type")
}

func analyticsUsageIdentitySQLExpression() string {
	return "TRIM(usage_events.auth_index)"
}

func analyticsAPIKeyAuthTypeSQLExpression() string {
	return fmt.Sprintf("%d", entities.UsageIdentityAuthTypeAIProvider)
}

func analyticsAPIKeyIdentitySQLExpression() string {
	apiKeyName, _ := entities.UsageIdentityAuthTypeAIProvider.CanonicalName()
	return `(CASE
		WHEN TRIM(usage_events.api_group_key) LIKE 'sk-%' THEN TRIM(usage_events.api_group_key)
		WHEN TRIM(usage_events.auth_type) = '` + apiKeyName + `' AND TRIM(usage_events.source) LIKE 'sk-%' THEN TRIM(usage_events.source)
		ELSE ''
	END)`
}

func usageIdentityAuthTypeSQLExpression(column string) string {
	authFileName, _ := entities.UsageIdentityAuthTypeAuthFile.CanonicalName()
	apiKeyName, _ := entities.UsageIdentityAuthTypeAIProvider.CanonicalName()
	return fmt.Sprintf(`(CASE
		WHEN TRIM(%s) = '%s' THEN %d
		WHEN TRIM(%s) = '%s' THEN %d
		ELSE 0
	END)`,
		column, authFileName, entities.UsageIdentityAuthTypeAuthFile,
		column, apiKeyName, entities.UsageIdentityAuthTypeAIProvider,
	)
}
