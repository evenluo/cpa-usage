package app

import (
	"context"
	"fmt"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/poller"
	servicedto "cpa-usage/internal/service/dto"
)

// instanceGuardedRedisSyncer verifies the CPA server ID before each pull from
// the Redis data stream, which itself carries no instance identity. Processing
// the local inbox is not guarded: those rows were admitted when pulled.
type instanceGuardedRedisSyncer struct {
	poller.RedisBatchSyncer
	guard *cpa.InstanceGuard
}

func newInstanceGuardedRedisSyncer(inner poller.RedisBatchSyncer, guard *cpa.InstanceGuard) poller.RedisBatchSyncer {
	if guard == nil {
		return inner
	}
	return &instanceGuardedRedisSyncer{RedisBatchSyncer: inner, guard: guard}
}

func (s *instanceGuardedRedisSyncer) PullRedisUsageInbox(ctx context.Context) (*servicedto.RedisInboxPullResult, error) {
	if err := s.guard.VerifyBeforeIngest(ctx); err != nil {
		return nil, fmt.Errorf("redis usage pull paused: %w", err)
	}
	return s.RedisBatchSyncer.PullRedisUsageInbox(ctx)
}
