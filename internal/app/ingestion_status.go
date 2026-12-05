package app

import (
	"context"
	"time"

	"cpa-usage/internal/api"
	"cpa-usage/internal/poller"
	"cpa-usage/internal/repository"
)

// IngestionStatus implements api.IngestionStatusProvider for the protected
// /status response: subscription states, inbox backlog and cumulative
// processing counters. The processing rate is the delta between adjacent reads.
func (a *App) IngestionStatus(ctx context.Context) api.IngestionStatus {
	now := time.Now()
	var status api.IngestionStatus
	if a.Subscriptions != nil {
		subscriptions := a.Subscriptions.Status()
		status.UsageSubscriptionState = subscriptions.Usage
		status.ErrorsSubscriptionState = subscriptions.Errors
	}
	if provider, ok := a.Poller.(poller.ProcessMetricsProvider); ok {
		metrics := provider.ProcessMetrics()
		status.EventsProcessedTotal = &metrics.EventsTotal
		status.EventsProcessedBatchesTotal = &metrics.BatchesTotal
		if !metrics.LastProcessedAt.IsZero() {
			lastProcessedAt := metrics.LastProcessedAt.UTC()
			status.EventsLastProcessedAt = &lastProcessedAt
		}
		a.ingestionMu.Lock()
		if rate, ok := eventsPerMinute(a.lastIngestionSampleAt, a.lastIngestionEventsTotal, now, metrics.EventsTotal); ok {
			status.EventsProcessingRatePerMinute = &rate
		}
		a.lastIngestionSampleAt = now
		a.lastIngestionEventsTotal = metrics.EventsTotal
		a.ingestionMu.Unlock()
	}
	if a.DB != nil {
		backlog, err := repository.ReadRedisUsageInboxBacklog(ctx, a.DB)
		if err != nil {
			status.DBUnavailable = true
		} else {
			status.InboxPending = &backlog.PendingCount
		}
	}
	return status
}

// eventsPerMinute 用两次读取的累计事件数增量除以间隔分钟计算处理速率。
// 首次读取、计数回退或无正间隔时没有可用速率；相邻读取可以产生真实的 0。
func eventsPerMinute(previousAt time.Time, previousTotal int64, now time.Time, currentTotal int64) (float64, bool) {
	if previousAt.IsZero() || currentTotal < previousTotal {
		return 0, false
	}
	elapsedMinutes := now.Sub(previousAt).Minutes()
	if elapsedMinutes <= 0 {
		return 0, false
	}
	return float64(currentTotal-previousTotal) / elapsedMinutes, true
}
