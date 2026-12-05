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
	CreatedAt              time.Time
	UpdatedAt              time.Time
}
