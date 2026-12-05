package dto

// ModelPriceSettingInput 是价格设置写入参数。
type ModelPriceSettingInput struct {
	Model                string
	PromptPricePer1M     float64
	CompletionPricePer1M float64
	CachePricePer1M      float64
	// Optional cache-write rates; nil keeps the prompt (or cache-write) rate.
	CacheWritePricePer1M   *float64
	CacheWrite1hPricePer1M *float64
}
