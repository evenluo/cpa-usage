package entities

import "time"

// ModelPriceSetting 是模型价格配置实体，用于按模型计算成本。
type ModelPriceSetting struct {
	ID                   uint   `gorm:"primaryKey"`
	Model                string `gorm:"uniqueIndex:uniq_model_price_settings_model"`
	PromptPricePer1M     float64
	CompletionPricePer1M float64
	CachePricePer1M      float64
	// CacheWritePricePer1M prices cache-write input; nil keeps the prompt rate.
	CacheWritePricePer1M *float64 `gorm:"column:cache_write_price_per1_m"`
	// CacheWrite1hPricePer1M prices 1h-TTL cache-write input; nil keeps the
	// cache-write rate.
	CacheWrite1hPricePer1M *float64 `gorm:"column:cache_write_1h_price_per1_m"`
	// Service-tier rates apply to attempts billed at the priority (OpenAI
	// "Fast") or flex tier. Each nil rate keeps the matching standard rate;
	// a nil tier cache-write rate keeps the standard cache-write rate, then
	// the tier prompt rate.
	PriorityPromptPricePer1M     *float64 `gorm:"column:priority_prompt_price_per1_m"`
	PriorityCompletionPricePer1M *float64 `gorm:"column:priority_completion_price_per1_m"`
	PriorityCachePricePer1M      *float64 `gorm:"column:priority_cache_price_per1_m"`
	PriorityCacheWritePricePer1M *float64 `gorm:"column:priority_cache_write_price_per1_m"`
	FlexPromptPricePer1M         *float64 `gorm:"column:flex_prompt_price_per1_m"`
	FlexCompletionPricePer1M     *float64 `gorm:"column:flex_completion_price_per1_m"`
	FlexCachePricePer1M          *float64 `gorm:"column:flex_cache_price_per1_m"`
	FlexCacheWritePricePer1M     *float64 `gorm:"column:flex_cache_write_price_per1_m"`
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
}
