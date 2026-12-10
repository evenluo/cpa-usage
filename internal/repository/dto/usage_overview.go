package dto

import "time"

// UsageOverviewHealthBlockRecord 是 overview health 的单个时间块。
type UsageOverviewHealthBlockRecord struct {
	StartTime time.Time
	EndTime   time.Time
	Success   int64
	Failure   int64
	Rate      float64
}

// UsageOverviewHealthRecord 是 overview health 的聚合结果。
type UsageOverviewHealthRecord struct {
	TotalSuccess  int64
	TotalFailure  int64
	SuccessRate   float64
	Rows          int
	Columns       int
	BucketSeconds int64
	WindowStart   time.Time
	WindowEnd     time.Time
	BlockDetails  []UsageOverviewHealthBlockRecord
}
