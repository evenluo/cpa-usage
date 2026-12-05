package app

import (
	"context"
	"errors"
	"testing"
	"time"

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

type countingSubscriptionSink struct {
	admits   int
	persists int
	events   int
}

func (s *countingSubscriptionSink) AdmitCPASubscription(context.Context) error {
	s.admits++
	return nil
}

func (s *countingSubscriptionSink) PersistSubscribedRedisUsage(context.Context, []string, time.Time) (*servicedto.RedisInboxPullResult, error) {
	s.persists++
	return &servicedto.RedisInboxPullResult{}, nil
}

func (s *countingSubscriptionSink) RecordCPACredentialErrorEvent(context.Context, string, time.Time) error {
	s.events++
	return nil
}

type fixedServerIDProber struct{ serverID string }

func (p fixedServerIDProber) FetchServerID(context.Context) (string, bool, error) {
	return p.serverID, true, nil
}

func TestInstanceGuardedSubscriptionRefusesAnotherInstance(t *testing.T) {
	guard, err := cpa.NewInstanceGuard(context.Background(), &fixedBindingStore{binding: cpa.InstanceBinding{ServerID: "instance-a"}}, fixedServerIDProber{serverID: "instance-b"})
	if err != nil {
		t.Fatal(err)
	}
	inner := &countingSubscriptionSink{}
	usage := newInstanceGuardedSubscriptionSink(inner, guard)
	errorsSink := newInstanceGuardedCredentialErrorSink(inner, guard)

	if err := usage.AdmitCPASubscription(context.Background()); !errors.Is(err, cpa.ErrInstanceMismatch) || inner.admits != 0 {
		t.Fatalf("subscribe to another instance must be refused: err=%v admits=%d", err, inner.admits)
	}
	if _, err := usage.PersistSubscribedRedisUsage(context.Background(), []string{"{}"}, time.Now()); !errors.Is(err, cpa.ErrInstanceMismatch) || inner.persists != 0 {
		t.Fatalf("pushed usage must be refused while latched: err=%v persists=%d", err, inner.persists)
	}
	if err := errorsSink.RecordCPACredentialErrorEvent(context.Background(), "{}", time.Now()); !errors.Is(err, cpa.ErrInstanceMismatch) || inner.events != 0 {
		t.Fatalf("errors-channel events must be refused while latched: err=%v events=%d", err, inner.events)
	}
}
