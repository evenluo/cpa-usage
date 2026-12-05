package dto

// UsageAttemptFacts is the repository-owned interpretation consumed by evidence,
// distributions, and accounting analytics. Nil flags mean unknown, never false.
type UsageAttemptFacts struct {
	Accounting          UsageAccountingRecord
	Generate            *bool
	Stream              *bool
	RequestServiceTier  *string
	ResponseServiceTier *string
	// EffectiveServiceTier is what CPA sent upstream; UpstreamServiceTier is
	// what the upstream usage object reported.
	EffectiveServiceTier *string
	UpstreamServiceTier  *string
	// ResponseModel is the model name the upstream response reported.
	ResponseModel     *string
	UpstreamCost      *UsageUpstreamCost
	OutputTPS         *float64
	EndToEndOutputTPS *float64
}

// UsageAccountingRecord is either a valid canonical observation or historical
// absence. Admission rejects malformed canonical facts before persistence.
type UsageAccountingRecord struct {
	State              string
	Quality            *string
	TotalTokens        *int64
	Input              UsageTokenInput
	Output             UsageTokenOutput
	UnclassifiedTokens *int64
}

type UsageTokenInput struct {
	TotalTokens      *int64
	UncachedTokens   *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
	// CacheWrite5mTokens/CacheWrite1hTokens are the optional TTL split of
	// CacheWriteTokens; nil means CPA or the upstream reported no split.
	CacheWrite5mTokens *int64
	CacheWrite1hTokens *int64
}

type UsageTokenOutput struct {
	TotalTokens        *int64
	NonReasoningTokens *int64
	ReasoningTokens    *int64
}

// UsageUpstreamCost is the cost the upstream reported for one attempt.
type UsageUpstreamCost struct {
	CostUSD                  *float64
	IsBYOK                   *bool
	UpstreamInferenceCostUSD *float64
}
