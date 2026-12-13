package dto

import "time"

// UsageTimeScope 是 usage 读模型共享的时间与 provider 范围。
type UsageTimeScope struct {
	StartTime *time.Time
	EndTime   *time.Time
	Provider  string
}

// UsageOverviewFilter 是 overview 与 request health 共享的查询条件。
type UsageOverviewFilter struct {
	UsageTimeScope
	Range string
}

// AnalyticsFilter 是 analytics 读模型的查询条件。
type AnalyticsFilter struct {
	UsageTimeScope
	Range          string
	FixedWindowEnd *time.Time
	Granularity    string
}

// UsageFailureCodeNone is the selection and breakdown value for failed
// attempts stored with an empty CPA fail.code. CPA defines no code named
// "none" (v8.1.23 emits stream_truncated, request_scoped and force_cooldown).
const UsageFailureCodeNone = "none"

// UsageDiagnosticFilter is the shared fixed-window selection consumed by
// failure aggregation and Request Evidence. Status and request-ID correlation
// are canonicalized and bounded by the API layer before repository projection.
type UsageDiagnosticFilter struct {
	UsageTimeScope
	Model        string
	ModelAlias   string
	Account      string
	Endpoint     string
	Status       string
	FailureCode  string
	RequestID    string
	MinLatencyMS *int64
}

// UsageEventListFilter 是 Request Evidence 列表的查询条件。
type UsageEventListFilter struct {
	UsageTimeScope
	Page         int
	PageSize     int
	Offset       int
	Model        string
	ModelAlias   string
	Account      string
	Endpoint     string
	Status       string
	FailureCode  string
	RequestID    string
	MinLatencyMS *int64
	Source       string
	AuthIndex    string
	Result       string
}

func (f UsageEventListFilter) DiagnosticFilter() UsageDiagnosticFilter {
	return UsageDiagnosticFilter{
		UsageTimeScope: f.UsageTimeScope,
		Model:          f.Model,
		ModelAlias:     f.ModelAlias,
		Account:        f.Account,
		Endpoint:       f.Endpoint,
		Status:         f.Status,
		FailureCode:    f.FailureCode,
		RequestID:      f.RequestID,
		MinLatencyMS:   f.MinLatencyMS,
	}
}

const DefaultUsageEventsLimit = 100
