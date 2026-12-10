package poller

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"cpa-usage/internal/cpa"
	servicedto "cpa-usage/internal/service/dto"
)

type scriptedSubscriber struct {
	mu       sync.Mutex
	sessions map[string][]func(cpa.RedisSubscription) error
	calls    map[string]int
}

func (s *scriptedSubscriber) Subscribe(ctx context.Context, subscription cpa.RedisSubscription) error {
	s.mu.Lock()
	index := s.calls[subscription.Channel]
	s.calls[subscription.Channel]++
	scripts := s.sessions[subscription.Channel]
	s.mu.Unlock()
	if index < len(scripts) {
		return scripts[index](subscription)
	}
	if subscription.Subscribed != nil {
		subscription.Subscribed()
	}
	<-ctx.Done()
	return ctx.Err()
}

func (s *scriptedSubscriber) callCount(channel string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[channel]
}

type recordingSubscriptionSink struct {
	mu        sync.Mutex
	admitErrs []error
	admits    int
	batches   [][]string
	errors    []string
}

func (s *recordingSubscriptionSink) AdmitCPASubscription(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.admits++
	if len(s.admitErrs) > 0 {
		err := s.admitErrs[0]
		s.admitErrs = s.admitErrs[1:]
		return err
	}
	return nil
}

func (s *recordingSubscriptionSink) PersistSubscribedRedisUsage(_ context.Context, messages []string, _ time.Time) (*servicedto.RedisInboxPullResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batches = append(s.batches, append([]string(nil), messages...))
	return &servicedto.RedisInboxPullResult{Status: "completed", InsertedRows: len(messages)}, nil
}

func (s *recordingSubscriptionSink) RecordCPACredentialErrorEvent(_ context.Context, payload string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors = append(s.errors, payload)
	return nil
}

func TestRedisSubscriptionsPersistUsageAndRecordErrorsAcrossReconnects(t *testing.T) {
	sink := &recordingSubscriptionSink{admitErrs: []error{errors.New("instance mismatch")}}
	subscriber := &scriptedSubscriber{
		calls: map[string]int{},
		sessions: map[string][]func(cpa.RedisSubscription) error{
			cpa.ManagementUsageChannel: {
				func(sub cpa.RedisSubscription) error {
					sub.Subscribed()
					sub.Message("u1")
					sub.Message("u2")
					return errors.New("dropped by CPA")
				},
				func(sub cpa.RedisSubscription) error {
					sub.Subscribed()
					sub.Message("u3")
					return errors.New("connection reset")
				},
			},
			cpa.ManagementErrorsChannel: {
				func(sub cpa.RedisSubscription) error {
					sub.Subscribed()
					sub.Message("e1")
					return errors.New("rejected by CPA")
				},
			},
		},
	}
	runner := NewRedisSubscriptions(subscriber, sink, sink, RedisSubscriptionsConfig{BatchSize: 10, RetryBackoff: time.Millisecond, MaxBackoff: 4 * time.Millisecond})
	var sleepMu sync.Mutex
	var sleeps []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	runner.sleep = func(ctx context.Context, d time.Duration) bool {
		sleepMu.Lock()
		sleeps = append(sleeps, d)
		sleepMu.Unlock()
		return ctx.Err() == nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run(ctx)
	}()

	deadline := time.After(3 * time.Second)
	for {
		sink.mu.Lock()
		persisted := 0
		for _, batch := range sink.batches {
			persisted += len(batch)
		}
		gotErrors := len(sink.errors)
		sink.mu.Unlock()
		status := runner.Status()
		if persisted == 3 && gotErrors == 1 && status.Errors == SubscriptionStateSubscribed && subscriber.callCount(cpa.ManagementErrorsChannel) >= 2 && status.Usage == SubscriptionStateSubscribed {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("timed out: persisted=%d errors=%d status=%+v", persisted, gotErrors, status)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	<-done
	if status := runner.Status(); status.Usage != SubscriptionStateStopped || status.Errors != SubscriptionStateStopped {
		t.Fatalf("expected stopped status, got %+v", status)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.admits < 3 {
		t.Fatalf("expected admission before every subscribe, got %d", sink.admits)
	}
	if len(sink.batches) == 0 || sink.batches[0][0] != "u1" {
		t.Fatalf("unexpected batches: %#v", sink.batches)
	}
}

func TestRedisSubscriptionsValidateConfig(t *testing.T) {
	sink := &recordingSubscriptionSink{}
	runner := NewRedisSubscriptions(&scriptedSubscriber{}, sink, sink, RedisSubscriptionsConfig{BatchSize: 0, RetryBackoff: time.Second, MaxBackoff: time.Second})
	if err := runner.Run(context.Background()); err == nil {
		t.Fatal("expected invalid batch size to fail")
	}
}
