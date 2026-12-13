package cpa

// UsageAccountingFields is the allowlisted queue contract pinned in
// docs/design/cpa-data-contract.md.
// Accounting v2 (accounting_version=2, token_breakdown schema 2) is unchanged
// since v7.2.152; the optional observation fields below were added by v8 and
// stay absent on producers that do not report them.
type UsageAccountingFields struct {
	AccountingVersion   *int64               `json:"accounting_version,omitempty"`
	TokenBreakdown      *UsageTokenBreakdown `json:"token_breakdown,omitempty"`
	Generate            *bool                `json:"generate,omitempty"`
	Stream              *bool                `json:"stream,omitempty"`
	ResponseServiceTier *string              `json:"response_service_tier,omitempty"`
	// EffectiveServiceTier is the tier in the final outbound request after
	// CPA protocol translation and payload defaults or overrides.
	EffectiveServiceTier *string `json:"effective_service_tier,omitempty"`
	// UpstreamServiceTier is the tier reported inside the upstream usage
	// object (for example OpenRouter attribution or Gemini traffic type).
	UpstreamServiceTier *string `json:"upstream_service_tier,omitempty"`
	// ResponseModel is the model name the upstream response reported.
	ResponseModel *string           `json:"response_model,omitempty"`
	Tokens        *UsageTokenTTLs   `json:"tokens,omitempty"`
	CostDetails   *UsageCostDetails `json:"cost_details,omitempty"`
}

// UsageTokenTTLs allowlists only the TTL-bucketed cache-write counters from
// CPA's tokens object. The remaining legacy scalars are archival and are not
// carried through the replay-safe projection.
type UsageTokenTTLs struct {
	CacheCreation5mTokens *int64 `json:"cache_creation_5m_tokens,omitempty"`
	CacheCreation1hTokens *int64 `json:"cache_creation_1h_tokens,omitempty"`
}

// UsageCostDetails is the upstream-reported cost (OpenRouter-style usage.cost
// and cost_details, or xAI cost_in_usd_ticks). Values are USD.
type UsageCostDetails struct {
	Cost                  *float64 `json:"cost,omitempty"`
	CostInUSDTicks        *int64   `json:"cost_in_usd_ticks,omitempty"`
	IsBYOK                *bool    `json:"is_byok,omitempty"`
	UpstreamInferenceCost *float64 `json:"upstream_inference_cost,omitempty"`
}

// USDTicksPerUSD is xAI's documented tick unit: 1 USD = 10^10 ticks.
const USDTicksPerUSD = 10_000_000_000

type UsageTokenBreakdown struct {
	SchemaVersion      *int64            `json:"schema_version,omitempty"`
	Quality            *string           `json:"quality,omitempty"`
	TotalTokens        *int64            `json:"total_tokens,omitempty"`
	Input              *UsageTokenInput  `json:"input,omitempty"`
	Output             *UsageTokenOutput `json:"output,omitempty"`
	UnclassifiedTokens *int64            `json:"unclassified_tokens,omitempty"`
}

type UsageTokenInput struct {
	TotalTokens      *int64 `json:"total_tokens,omitempty"`
	UncachedTokens   *int64 `json:"uncached_tokens,omitempty"`
	CacheReadTokens  *int64 `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens *int64 `json:"cache_write_tokens,omitempty"`
}

type UsageTokenOutput struct {
	TotalTokens        *int64 `json:"total_tokens,omitempty"`
	NonReasoningTokens *int64 `json:"non_reasoning_tokens,omitempty"`
	ReasoningTokens    *int64 `json:"reasoning_tokens,omitempty"`
}
