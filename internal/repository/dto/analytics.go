package dto

import "time"

const (
	AnalyticsCacheReadShareStateAvailable     = "available"
	AnalyticsCacheReadShareStatePartial       = "partial"
	AnalyticsCacheReadShareStateNoCacheData   = "no_cache_data"
	AnalyticsCacheReadShareStateNoPromptInput = "no_prompt_input"
)

type AnalyticsSummary struct {
	TotalCost             float64
	TotalTokens           int64
	RequestCount          int64
	SuccessCount          int64
	FailureCount          int64
	InputTokens           int64
	OutputTokens          int64
	CachedTokens          int64
	CacheReadTokens       int64
	ReasoningTokens       int64
	SuccessRate           float64
	CostAvailable         bool
	CostStatus            string
	CacheReadShare        float64
	CacheReadCoverage     float64
	CacheReadShareState   string
	EstimatedCacheSavings *float64
	Accounting            AnalyticsAccountingSummary
	// UpstreamCost sums upstream-reported cost; it is never mixed into the
	// local TotalCost estimate.
	UpstreamCost AnalyticsUpstreamCost
}

type AnalyticsUpstreamCost struct {
	TotalUSD float64
	Attempts int64
}

type AnalyticsAccountingSummary struct {
	TotalAttempts int64
	ValidAttempts int64
	CoveragePct   *float64
	States        AnalyticsAccountingStates
	ValidQuality  AnalyticsAccountingValidQuality
	Composition   AnalyticsAccountingComposition
}

type AnalyticsAccountingStates struct {
	Absent int64
	Valid  int64
}

type AnalyticsAccountingValidQuality struct {
	Complete     int64
	Inconsistent int64
	Unclassified int64
}

type AnalyticsAccountingComposition struct {
	TotalTokens        int64
	Input              AnalyticsAccountingInputComposition
	Output             AnalyticsAccountingOutputComposition
	UnclassifiedTokens int64
}

type AnalyticsAccountingInputComposition struct {
	TotalTokens      int64
	UncachedTokens   int64
	CacheReadTokens  int64
	CacheWriteTokens int64
}

type AnalyticsAccountingOutputComposition struct {
	TotalTokens        int64
	NonReasoningTokens int64
	ReasoningTokens    int64
}

type AnalyticsTrendPoint struct {
	Label                  string
	BucketStart            time.Time
	BucketEnd              time.Time
	TotalCost              float64
	TotalTokens            int64
	InputTokens            int64
	OutputTokens           int64
	ReasoningTokens        int64
	CachedTokens           int64
	RequestCount           int64
	SuccessCount           int64
	FailureCount           int64
	CanonicalValidAttempts int64
	CostAvailable          bool
	CostStatus             string
}

type AnalyticsKeyAliasTrendPoint struct {
	Label                  string
	TotalCost              float64
	TotalTokens            int64
	CanonicalValidAttempts int64
	CostAvailable          bool
	CostStatus             string
}

type AnalyticsKeyAliasBreakdown struct {
	Label                  string
	Traceability           string
	MaskedIdentity         string
	AuthType               int
	Identity               string
	Alias                  string
	Name                   string
	AuthTypeName           string
	Type                   string
	Provider               string
	Prefix                 string
	BaseURL                string
	IsDeleted              bool
	TotalCost              float64
	TotalTokens            int64
	RequestCount           int64
	SuccessCount           int64
	FailureCount           int64
	CanonicalValidAttempts int64
	SuccessRate            float64
	LastUsedAt             *time.Time
	CostAvailable          bool
	CostStatus             string
	Trend                  []AnalyticsKeyAliasTrendPoint
}

type AnalyticsModelBreakdown struct {
	Model                  string
	Provider               string
	TotalCost              float64
	TotalTokens            int64
	RequestCount           int64
	SuccessCount           int64
	FailureCount           int64
	InputTokens            int64
	OutputTokens           int64
	ReasoningTokens        int64
	CachedTokens           int64
	CacheReadTokens        int64
	CanonicalValidAttempts int64
	SuccessRate            float64
	TotalLatencyMS         int64
	LatencySampleCount     int64
	AverageLatencyMS       float64
	CostAvailable          bool
	CostStatus             string
	CacheReadShare         float64
	CacheReadCoverage      float64
	CacheReadShareState    string
	EstimatedCacheSavings  *float64
}

type AnalyticsInsight struct {
	Type        string
	Severity    string
	Title       string
	Detail      string
	Subject     string
	MetricLabel string
	MetricValue float64
	Count       int64
	CostStatus  string
}

type AnalyticsProviderOption struct {
	Provider               string
	RequestCount           int64
	TotalTokens            int64
	CanonicalValidAttempts int64
	TotalCost              float64
	CostAvailable          bool
	CostStatus             string
}

type AnalyticsComparison struct {
	HasPreviousPeriod     bool
	TotalCostChangePct    *float64
	TotalTokensChangePct  *float64
	RequestCountChangePct *float64
	SuccessRateChangePP   *float64
}

type AnalyticsHeatmapCell struct {
	Hour                   int
	InRange                bool
	BucketStart            time.Time
	BucketEnd              time.Time
	TotalTokens            int64
	TotalCost              float64
	RequestCount           int64
	FailureCount           int64
	CanonicalValidAttempts int64
	CostAvailable          bool
	CostStatus             string
}

type AnalyticsHeatmapRow struct {
	Date  string
	Label string
	Cells []AnalyticsHeatmapCell
}

type AnalyticsHeatmap struct {
	Measure     string
	MaxTokens   int64
	MaxCost     float64
	MaxRequests int64
	MaxFailures int64
	Rows        []AnalyticsHeatmapRow
}

type AnalyticsSummarySnapshot struct {
	Summary            AnalyticsSummary
	Trend              []AnalyticsTrendPoint
	KeyAliasBreakdown  []AnalyticsKeyAliasBreakdown
	APIKeyBreakdown    []AnalyticsKeyAliasBreakdown
	ModelBreakdown     []AnalyticsModelBreakdown
	TimeBreakdown      []AnalyticsTrendPoint
	Insights           []AnalyticsInsight
	ProviderOptions    []AnalyticsProviderOption
	PreviousRangeStart *time.Time
	PreviousRangeEnd   *time.Time
	Comparison         AnalyticsComparison
	Heatmap            AnalyticsHeatmap
}
