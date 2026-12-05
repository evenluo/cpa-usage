package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
	repodto "cpa-usage/internal/repository/dto"
	servicedto "cpa-usage/internal/service/dto"
	"gorm.io/gorm"
)

const redisInboxProcessLimit = 1000

type redisUsageIntake struct {
	db       *gorm.DB
	queue    RedisQueue
	queueKey string
	now      func() time.Time
}

func newRedisUsageIntake(db *gorm.DB, queue RedisQueue, queueKey string, now func() time.Time) redisUsageIntake {
	return redisUsageIntake{db: db, queue: queue, queueKey: queueKey, now: now}
}

// pull 只 LPOP 队列消息并把 replay-safe 投影写入 redis_usage_inboxes。
func (i redisUsageIntake) pull(ctx context.Context) (*servicedto.RedisInboxPullResult, error) {
	if i.queue == nil {
		return nil, fmt.Errorf("sync service redis queue is nil")
	}

	fetchedAt := i.now().UTC()
	messages, err := i.queue.PopUsage(ctx)
	if err != nil {
		return &servicedto.RedisInboxPullResult{Status: "failed"}, fmt.Errorf("fetch redis usage: %w", err)
	}
	slog.Debug("redis usage batch popped", "queue_key", i.queueKey, "message_count", len(messages))
	if len(messages) == 0 {
		return &servicedto.RedisInboxPullResult{Empty: true, Status: "empty"}, nil
	}

	inboxRows, err := insertRedisInboxMessages(i.db, i.queueKey, messages, fetchedAt)
	if err != nil {
		slog.Error("redis usage messages lost after destructive queue pop",
			"queue_key", i.queueKey,
			"message_count", len(messages),
			"error", err,
		)
		return &servicedto.RedisInboxPullResult{Status: "failed"}, fmt.Errorf("redis usage messages lost after destructive queue pop: persist inbox: %w", err)
	}
	slog.Debug("redis usage inbox rows inserted", "queue_key", i.queueKey, "row_count", len(inboxRows))
	return &servicedto.RedisInboxPullResult{Status: "completed", InsertedRows: len(inboxRows)}, nil
}

// persistSubscribed 把 SUBSCRIBE 推送的 usage 消息写入 redis_usage_inboxes。
// CPA 在存在订阅者时不会把同一条记录再放进 LPOP 队列，所以订阅与 LPOP 两条路径
// 交付的是互斥的消息集合；每个 inbox 行仍然独立拥有一次 attempt（ADR 0009），
// 这里不做内容去重。CPA 的控制帧（support_refresh/refresh）不是 usage 记录，直接跳过。
func (i redisUsageIntake) persistSubscribed(messages []string, receivedAt time.Time) (*servicedto.RedisInboxPullResult, error) {
	usageMessages := make([]string, 0, len(messages))
	for _, message := range messages {
		if isCPAUsageChannelControlMessage(message) {
			continue
		}
		usageMessages = append(usageMessages, message)
	}
	if len(usageMessages) == 0 {
		return &servicedto.RedisInboxPullResult{Empty: true, Status: "empty"}, nil
	}
	inboxRows, err := insertRedisInboxMessages(i.db, i.queueKey, usageMessages, receivedAt.UTC())
	if err != nil {
		slog.Error("redis usage messages lost after subscription delivery",
			"queue_key", i.queueKey,
			"message_count", len(usageMessages),
			"error", err,
		)
		return &servicedto.RedisInboxPullResult{Status: "failed"}, fmt.Errorf("redis usage messages lost after subscription delivery: persist inbox: %w", err)
	}
	return &servicedto.RedisInboxPullResult{Status: "completed", InsertedRows: len(inboxRows)}, nil
}

// isCPAUsageChannelControlMessage recognizes CPA's usage-channel control frames:
// {"support_refresh":true} on subscribe and {"refresh":true} after credential
// changes. A JSON object whose keys are only these flags carries no usage record.
func isCPAUsageChannelControlMessage(message string) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(message), &fields); err != nil || len(fields) == 0 {
		return false
	}
	for key := range fields {
		if key != "refresh" && key != "support_refresh" {
			return false
		}
	}
	return true
}

// process 只读取 pending/process_failed inbox 行并写入 usage_events。
func (i redisUsageIntake) process(ctx context.Context) (*servicedto.RedisBatchSyncResult, error) {
	return newRedisUsageProcessor(i.db).process(ctx, i.now().UTC())
}

func insertRedisInboxMessages(db *gorm.DB, queueKey string, messages []string, poppedAt time.Time) ([]entities.RedisUsageInbox, error) {
	inputs := make([]repodto.RedisInboxInsert, 0, len(messages))
	for _, message := range messages {
		replaySafeMessage, err := replaySafeRedisUsageMessage(message)
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, repodto.RedisInboxInsert{
			QueueKey:   queueKey,
			RawMessage: replaySafeMessage,
			PoppedAt:   poppedAt,
		})
	}
	return repository.InsertRedisUsageInboxMessages(db, inputs)
}
