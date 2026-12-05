package api

import (
	"net/http"
	"time"

	repodto "cpa-usage/internal/repository/dto"
	"github.com/gin-gonic/gin"
)

type usageRequestHealthResponse struct {
	ServiceHealth usageOverviewServiceHealth `json:"service_health"`
	Timezone      string                     `json:"timezone"`
	RangeStart    *time.Time                 `json:"range_start,omitempty"`
	RangeEnd      *time.Time                 `json:"range_end,omitempty"`
}

type usageOverviewServiceHealth struct {
	TotalSuccess  int64                             `json:"total_success"`
	TotalFailure  int64                             `json:"total_failure"`
	SuccessRate   float64                           `json:"success_rate"`
	Rows          int                               `json:"rows"`
	Columns       int                               `json:"columns"`
	BucketSeconds int64                             `json:"bucket_seconds"`
	WindowStart   time.Time                         `json:"window_start"`
	WindowEnd     time.Time                         `json:"window_end"`
	BlockDetails  []usageOverviewServiceHealthBlock `json:"block_details"`
}

type usageOverviewServiceHealthBlock struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Success   int64     `json:"success"`
	Failure   int64     `json:"failure"`
	Rate      float64   `json:"rate"`
}

func registerRequestHealthRoute(router gin.IRoutes, usageProvider UsageProvider) {
	router.GET("/usage/request-health", func(c *gin.Context) {
		if usageProvider == nil {
			c.JSON(http.StatusOK, usageRequestHealthResponse{
				ServiceHealth: usageOverviewServiceHealth{BlockDetails: []usageOverviewServiceHealthBlock{}},
				Timezone:      time.Local.String(),
			})
			return
		}

		filter, err := parseUsageTimeFilterQuery(c.Request, time.Now().UTC())
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		health, err := usageProvider.GetRequestHealth(c.Request.Context(), filter.repositoryOverviewFilter())
		if err != nil {
			writeInternalError(c, "get request health failed", err)
			return
		}

		c.JSON(http.StatusOK, usageRequestHealthResponse{
			ServiceHealth: buildUsageOverviewHealthPayload(health),
			Timezone:      time.Local.String(),
			RangeStart:    filter.StartTime,
			RangeEnd:      filter.EndTime,
		})
	})
}

func buildUsageOverviewHealthPayload(health *repodto.UsageOverviewHealthRecord) usageOverviewServiceHealth {
	if health == nil {
		return usageOverviewServiceHealth{BlockDetails: []usageOverviewServiceHealthBlock{}}
	}
	blocks := make([]usageOverviewServiceHealthBlock, 0, len(health.BlockDetails))
	for _, block := range health.BlockDetails {
		blocks = append(blocks, usageOverviewServiceHealthBlock{
			StartTime: block.StartTime,
			EndTime:   block.EndTime,
			Success:   block.Success,
			Failure:   block.Failure,
			Rate:      block.Rate,
		})
	}
	return usageOverviewServiceHealth{
		TotalSuccess:  health.TotalSuccess,
		TotalFailure:  health.TotalFailure,
		SuccessRate:   health.SuccessRate,
		Rows:          health.Rows,
		Columns:       health.Columns,
		BucketSeconds: health.BucketSeconds,
		WindowStart:   health.WindowStart,
		WindowEnd:     health.WindowEnd,
		BlockDetails:  blocks,
	}
}
