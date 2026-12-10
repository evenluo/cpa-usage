package repository

import (
	"strings"

	"cpa-usage/internal/repository/dto"

	"gorm.io/gorm"
)

func applyUsageQueryWindow(query *gorm.DB, filter dto.UsageTimeScope) *gorm.DB {
	if filter.StartTime != nil {
		query = query.Where("timestamp >= ?", filter.StartTime.UTC())
	}
	if filter.EndTime != nil {
		query = query.Where("timestamp <= ?", filter.EndTime.UTC())
	}
	return query
}

func applyUsageProviderFilter(query *gorm.DB, filter dto.UsageTimeScope) *gorm.DB {
	if provider := strings.TrimSpace(filter.Provider); provider != "" {
		query = query.Where("TRIM(provider) = ?", provider)
	}
	return query
}

// Overview Tab 第一步：应用时间窗口和 provider scope，后续 Overview 专属条件也从这里加。
func applyUsageOverviewQuery(query *gorm.DB, filter dto.UsageTimeScope) *gorm.DB {
	return applyUsageProviderFilter(applyUsageQueryWindow(query, filter), filter)
}
