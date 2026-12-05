package app

import (
	"context"
	"errors"
	"testing"

	"cpa-usage/internal/cpa"
	servicedto "cpa-usage/internal/service/dto"
)

type countingRedisSyncer struct {
	pulls     int
	processes int
}

func (s *countingRedisSyncer) PullRedisUsageInbox(context.Context) (*servicedto.RedisInboxPullResult, error) {
	s.pulls++
	return &servicedto.RedisInboxPullResult{}, nil
}

func (s *countingRedisSyncer) ProcessRedisUsageInbox(context.Context) (*servicedto.RedisBatchSyncResult, error) {
	s.processes++
	return &servicedto.RedisBatchSyncResult{}, nil
}

type fixedBindingStore struct{ binding cpa.InstanceBinding }

func (s *fixedBindingStore) LoadCPAInstanceBinding(context.Context) (cpa.InstanceBinding, bool, error) {
	return s.binding, s.binding.ServerID != "", nil
}

func (s *fixedBindingStore) SaveCPAInstanceBinding(_ context.Context, binding cpa.InstanceBinding) error {
	s.binding = binding
	return nil
}

func TestInstanceGuardedRedisSyncerPausesPullButNotLocalProcessingOnMismatch(t *testing.T) {
	guard, err := cpa.NewInstanceGuard(context.Background(), &fixedBindingStore{binding: cpa.InstanceBinding{ServerID: "instance-a"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	inner := &countingRedisSyncer{}
	syncer := newInstanceGuardedRedisSyncer(inner, guard)

	if _, err := syncer.PullRedisUsageInbox(context.Background()); err != nil || inner.pulls != 1 {
		t.Fatalf("pull before any mismatch: err=%v pulls=%d", err, inner.pulls)
	}
	_ = guard.AdmitResponse(context.Background(), "instance-b")
	if _, err := syncer.PullRedisUsageInbox(context.Background()); !errors.Is(err, cpa.ErrInstanceMismatch) || inner.pulls != 1 {
		t.Fatalf("pull must pause on mismatch: err=%v pulls=%d", err, inner.pulls)
	}
	if _, err := syncer.ProcessRedisUsageInbox(context.Background()); err != nil || inner.processes != 1 {
		t.Fatalf("already admitted inbox rows keep processing: err=%v processes=%d", err, inner.processes)
	}
}
