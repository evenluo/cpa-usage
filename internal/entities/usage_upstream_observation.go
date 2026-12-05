package entities

// UsageUpstreamObservation stores optional CPA v8 per-attempt observations.
// Every field is nullable: absence means the producer or upstream did not
// report the fact, never zero or "same as requested".
type UsageUpstreamObservation struct {
	// EffectiveServiceTier is the tier CPA sent upstream after translation.
	EffectiveServiceTier *string `gorm:"column:effective_service_tier"`
	// UpstreamServiceTier is the tier reported inside the upstream usage object.
	UpstreamServiceTier *string `gorm:"column:upstream_service_tier"`
	// ResponseModel is the model name the upstream response reported.
	ResponseModel *string `gorm:"column:response_model"`
	// CacheWrite5mTokens and CacheWrite1hTokens split canonical cache-write
	// input by cache TTL. They are retained only when their sum does not exceed
	// the canonical cache-write bucket.
	CacheWrite5mTokens *int64 `gorm:"column:cache_write_5m_tokens"`
	CacheWrite1hTokens *int64 `gorm:"column:cache_write_1h_tokens"`
	// UpstreamCostUSD is the amount the upstream reported charging (usage.cost,
	// or cost_in_usd_ticks / 1e10 when only ticks are reported).
	UpstreamCostUSD *float64 `gorm:"column:upstream_cost_usd"`
	// UpstreamCostIsBYOK and UpstreamInferenceCostUSD qualify UpstreamCostUSD
	// for bring-your-own-key routing; they are shown, never summed into it.
	UpstreamCostIsBYOK       *bool    `gorm:"column:upstream_cost_is_byok"`
	UpstreamInferenceCostUSD *float64 `gorm:"column:upstream_inference_cost_usd"`
}
