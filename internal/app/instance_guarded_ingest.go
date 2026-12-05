package app

import (
	"context"
	"fmt"
	"time"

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

// instanceGuardedSubscriptionSink verifies the CPA server ID before every
// (re)subscribe on the CPA pub/sub channels and refuses pushed usage while a
// mismatch is latched, matching the LPOP pull's pause.
type instanceGuardedSubscriptionSink struct {
	poller.RedisUsageSubscriptionSink
	guard *cpa.InstanceGuard
}

func newInstanceGuardedSubscriptionSink(inner poller.RedisUsageSubscriptionSink, guard *cpa.InstanceGuard) poller.RedisUsageSubscriptionSink {
	if guard == nil {
		return inner
	}
	return &instanceGuardedSubscriptionSink{RedisUsageSubscriptionSink: inner, guard: guard}
}

func (s *instanceGuardedSubscriptionSink) AdmitCPASubscription(ctx context.Context) error {
	if err := s.guard.VerifyBeforeIngest(ctx); err != nil {
		return fmt.Errorf("cpa subscription refused: %w", err)
	}
	return s.RedisUsageSubscriptionSink.AdmitCPASubscription(ctx)
}

func (s *instanceGuardedSubscriptionSink) PersistSubscribedRedisUsage(ctx context.Context, messages []string, receivedAt time.Time) (*servicedto.RedisInboxPullResult, error) {
	if err := s.guard.Blocked(); err != nil {
		return nil, fmt.Errorf("subscribed redis usage refused: %w", err)
	}
	return s.RedisUsageSubscriptionSink.PersistSubscribedRedisUsage(ctx, messages, receivedAt)
}

// instanceGuardedCredentialErrorSink refuses CPA errors-channel events while a
// mismatch is latched, so another instance's credential state is not recorded.
type instanceGuardedCredentialErrorSink struct {
	poller.CredentialErrorEventSink
	guard *cpa.InstanceGuard
}

func newInstanceGuardedCredentialErrorSink(inner poller.CredentialErrorEventSink, guard *cpa.InstanceGuard) poller.CredentialErrorEventSink {
	if guard == nil {
		return inner
	}
	return &instanceGuardedCredentialErrorSink{CredentialErrorEventSink: inner, guard: guard}
}

func (s *instanceGuardedCredentialErrorSink) RecordCPACredentialErrorEvent(ctx context.Context, payload string, receivedAt time.Time) error {
	if err := s.guard.Blocked(); err != nil {
		return fmt.Errorf("cpa credential error event refused: %w", err)
	}
	return s.CredentialErrorEventSink.RecordCPACredentialErrorEvent(ctx, payload, receivedAt)
}
