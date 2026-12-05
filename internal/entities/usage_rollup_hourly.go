package entities

import "time"

// UsageRollupHourly stores hourly request aggregates keyed by stable raw-event dimensions.
type UsageRollupHourly struct {
	ID             uint      `gorm:"primaryKey"`
	BucketStart    time.Time `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:1;index:idx_usage_rollups_hourly_bucket_provider,priority:1"`
	Provider       string    `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:2;index:idx_usage_rollups_hourly_bucket_provider,priority:2"`
	Model          string    `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:3"`
	AuthType       string    `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:4"`
	AuthIndex      string    `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:5"`
	APIKeyIdentity string    `gorm:"not null;uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:6"`
	// PricingTier is the normalized billed service tier ("", "priority" or
	// "flex") so Cost reads can apply tier rates to rollups.
	PricingTier                         string `gorm:"column:pricing_tier;not null;default:'';uniqueIndex:uniq_usage_rollups_hourly_dimensions,priority:7"`
	RequestCount                        int64  `gorm:"not null"`
	SuccessCount                        int64  `gorm:"not null"`
	FailureCount                        int64  `gorm:"not null"`
	AccountingAbsentAttempts            int64  `gorm:"not null"`
	AccountingValidAttempts             int64  `gorm:"not null"`
	AccountingValidCompleteAttempts     int64  `gorm:"not null"`
	AccountingValidInconsistentAttempts int64  `gorm:"not null"`
	AccountingValidUnclassifiedAttempts int64  `gorm:"not null"`
	CanonicalCompleteZeroAttempts       int64  `gorm:"not null"`
	CanonicalCompletePromptTokens       int64  `gorm:"not null"`
	CanonicalCompleteCacheReadTokens    int64  `gorm:"not null"`
	CanonicalCompleteOutputTokens       int64  `gorm:"not null"`
	// CanonicalCompleteCacheWriteTokens is the cache-write share of
	// CanonicalCompletePromptTokens; the 1h share is a subset of it.
	CanonicalCompleteCacheWriteTokens   int64 `gorm:"column:canonical_complete_cache_write_tokens;not null;default:0"`
	CanonicalCompleteCacheWrite1hTokens int64 `gorm:"column:canonical_complete_cache_write_1h_tokens;not null;default:0"`
	CanonicalTotalTokens                int64 `gorm:"not null"`
	CanonicalInputTokens                int64 `gorm:"not null"`
	CanonicalUncachedTokens             int64 `gorm:"not null"`
	CanonicalCacheReadTokens            int64 `gorm:"not null"`
	CanonicalCacheWriteTokens           int64 `gorm:"not null"`
	CanonicalOutputTokens               int64 `gorm:"not null"`
	CanonicalNonReasoningTokens         int64 `gorm:"not null"`
	CanonicalReasoningTokens            int64 `gorm:"not null"`
	CanonicalUnclassifiedTokens         int64 `gorm:"not null"`
	// UpstreamCostUSD sums upstream-reported cost over UpstreamCostAttempts.
	UpstreamCostUSD      float64   `gorm:"not null;default:0"`
	UpstreamCostAttempts int64     `gorm:"not null;default:0"`
	TotalLatencyMS       int64     `gorm:"not null"`
	LatencySampleCount   int64     `gorm:"not null"`
	LastEventAt          time.Time `gorm:"not null"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func (UsageRollupHourly) TableName() string {
	return "usage_rollups_hourly"
}
