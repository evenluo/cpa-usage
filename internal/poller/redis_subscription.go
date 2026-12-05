package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"cpa-usage/internal/cpa"
	servicedto "cpa-usage/internal/service/dto"
)

const (
	// redisSubscriptionFlushInterval bounds how long a pushed usage record waits
	// in memory before it is persisted as an inbox row.
	redisSubscriptionFlushInterval = 250 * time.Millisecond
	// redisSubscriptionUnsupportedBackoff re-checks a CPA that rejected SUBSCRIBE
	// slowly, so an in-place CPA upgrade is picked up without a restart.
	redisSubscriptionUnsupportedBackoff = 10 * time.Minute

	SubscriptionStateConnecting   = "connecting"
	SubscriptionStateSubscribed   = "subscribed"
	SubscriptionStateDisconnected = "disconnected"
	SubscriptionStateRefused      = "refused"
	SubscriptionStateUnsupported  = "unsupported"
	SubscriptionStateStopped      = "stopped"
)

// RedisChannelSubscriber opens one CPA pub/sub session and blocks until it ends.
type RedisChannelSubscriber interface {
	Subscribe(ctx context.Context, subscription cpa.RedisSubscription) error
}

// RedisUsageSubscriptionSink owns admission and persistence for pushed usage.
// AdmitCPASubscription runs before every (re)subscribe on either CPA channel;
// it is where the CPA instance guard refuses a stream from the wrong CPA.
type RedisUsageSubscriptionSink interface {
	AdmitCPASubscription(ctx context.Context) error
	PersistSubscribedRedisUsage(ctx context.Context, messages []string, receivedAt time.Time) (*servicedto.RedisInboxPullResult, error)
}

// CredentialErrorEventSink records one CPA errors-channel event.
type CredentialErrorEventSink interface {
	RecordCPACredentialErrorEvent(ctx context.Context, payload string, receivedAt time.Time) error
}

type RedisSubscriptionsConfig struct {
	BatchSize    int
	RetryBackoff time.Duration
	MaxBackoff   time.Duration
}

// SubscriptionStatus is the public runtime state of both CPA subscriptions.
type SubscriptionStatus struct {
	Usage  string
	Errors string
}

// RedisSubscriptions keeps the CPA usage and errors channels subscribed.
// Usage SUBSCRIBE is the primary ingest; RedisDrain's LPOP loop keeps draining
// whatever CPA queued while no subscriber was attached (startup, reconnects,
// or after CPA dropped a slow subscriber).
type RedisSubscriptions struct {
	subscriber RedisChannelSubscriber
	usageSink  RedisUsageSubscriptionSink
	errorSink  CredentialErrorEventSink
	config     RedisSubscriptionsConfig
	now        func() time.Time
	sleep      func(context.Context, time.Duration) bool

	mu     sync.Mutex
	status SubscriptionStatus
}

func NewRedisSubscriptions(subscriber RedisChannelSubscriber, usageSink RedisUsageSubscriptionSink, errorSink CredentialErrorEventSink, cfg RedisSubscriptionsConfig) *RedisSubscriptions {
	return &RedisSubscriptions{
		subscriber: subscriber,
		usageSink:  usageSink,
		errorSink:  errorSink,
		config:     cfg,
		now:        time.Now,
		sleep:      sleepContext,
		status:     SubscriptionStatus{Usage: SubscriptionStateStopped, Errors: SubscriptionStateStopped},
	}
}

func (s *RedisSubscriptions) Run(ctx context.Context) error {
	if err := s.validate(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.runChannel(ctx, cpa.ManagementUsageChannel, s.runUsageSession)
	}()
	go func() {
		defer wg.Done()
		s.runChannel(ctx, cpa.ManagementErrorsChannel, s.runErrorsSession)
	}()
	wg.Wait()
	return nil
}

func (s *RedisSubscriptions) Status() SubscriptionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *RedisSubscriptions) setState(channel, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel == cpa.ManagementUsageChannel {
		s.status.Usage = state
	} else {
		s.status.Errors = state
	}
}

type subscriptionSession func(ctx context.Context, subscribed func()) error

// runChannel reconnects one channel with exponential backoff. The backoff
// resets once CPA confirms a subscription.
func (s *RedisSubscriptions) runChannel(ctx context.Context, channel string, session subscriptionSession) {
	defer s.setState(channel, SubscriptionStateStopped)
	backoff := s.config.RetryBackoff
	for ctx.Err() == nil {
		s.setState(channel, SubscriptionStateConnecting)
		if err := s.usageSink.AdmitCPASubscription(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setState(channel, SubscriptionStateRefused)
			slog.Error("cpa redis subscription refused before connect", "channel", channel, "error", err, "retry_in", backoff.String())
			if !s.sleep(ctx, backoff) {
				return
			}
			backoff = s.nextBackoff(backoff)
			continue
		}
		err := session(ctx, func() {
			s.setState(channel, SubscriptionStateSubscribed)
			backoff = s.config.RetryBackoff
			slog.Info("cpa redis subscription established", "channel", channel)
		})
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, cpa.ErrRedisSubscriptionUnsupported) {
			s.setState(channel, SubscriptionStateUnsupported)
			consequence := "usage ingest relies on LPOP only"
			if channel == cpa.ManagementErrorsChannel {
				consequence = "credential error events are not received"
			}
			slog.Warn("cpa does not support redis subscription; "+consequence, "channel", channel, "error", err, "recheck_in", redisSubscriptionUnsupportedBackoff.String())
			if !s.sleep(ctx, redisSubscriptionUnsupportedBackoff) {
				return
			}
			continue
		}
		s.setState(channel, SubscriptionStateDisconnected)
		if errors.Is(err, cpa.ErrRedisQueueAuth) {
			// Repeated AUTH failures count toward CPA's per-IP ban; retry slowly.
			backoff = s.config.MaxBackoff
		}
		slog.Warn("cpa redis subscription ended", "channel", channel, "error", err, "retry_in", backoff.String())
		if !s.sleep(ctx, backoff) {
			return
		}
		backoff = s.nextBackoff(backoff)
	}
}

func (s *RedisSubscriptions) nextBackoff(current time.Duration) time.Duration {
	return min(current*2, s.config.MaxBackoff)
}

type receivedUsageMessage struct {
	payload    string
	receivedAt time.Time
}

// runUsageSession reads pushed usage into a bounded buffer and persists it in
// batches. When SQLite falls behind, the full buffer blocks the reader; CPA then
// drops this subscriber, discarding the record that found its buffer full and
// the records still in that buffer, and queues later records for LPOP backfill.
func (s *RedisSubscriptions) runUsageSession(ctx context.Context, subscribed func()) error {
	buffer := make(chan receivedUsageMessage, s.config.BatchSize*4)
	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		s.persistUsageBatches(buffer)
	}()
	err := s.subscriber.Subscribe(ctx, cpa.RedisSubscription{
		Channel:    cpa.ManagementUsageChannel,
		Subscribed: subscribed,
		Message: func(payload string) {
			// CPA already removed this record from its queue path; it is handed
			// to the flusher even during shutdown so the final flush keeps it.
			buffer <- receivedUsageMessage{payload: payload, receivedAt: s.now().UTC()}
		},
	})
	close(buffer)
	<-flushed
	return err
}

func (s *RedisSubscriptions) persistUsageBatches(buffer <-chan receivedUsageMessage) {
	// Delivered records are no longer recoverable from CPA, so persistence is
	// not bound to the subscription lifetime and finishes during shutdown.
	persistCtx := context.Background()
	for first := range buffer {
		batch := []string{first.payload}
		timer := time.NewTimer(redisSubscriptionFlushInterval)
	collect:
		for len(batch) < s.config.BatchSize {
			select {
			case next, ok := <-buffer:
				if !ok {
					break collect
				}
				batch = append(batch, next.payload)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		if _, err := s.usageSink.PersistSubscribedRedisUsage(persistCtx, batch, first.receivedAt); err != nil {
			slog.Error("persist subscribed redis usage failed", "message_count", len(batch), "error", err)
		}
	}
}

func (s *RedisSubscriptions) runErrorsSession(ctx context.Context, subscribed func()) error {
	// Events handed over while the session drains at shutdown are still recorded.
	recordCtx := context.WithoutCancel(ctx)
	return s.subscriber.Subscribe(ctx, cpa.RedisSubscription{
		Channel:    cpa.ManagementErrorsChannel,
		Subscribed: subscribed,
		Message: func(payload string) {
			if err := s.errorSink.RecordCPACredentialErrorEvent(recordCtx, payload, s.now().UTC()); err != nil {
				slog.Warn("record cpa credential error event failed", "error", err)
			}
		},
	})
}

func (s *RedisSubscriptions) validate() error {
	if s == nil {
		return fmt.Errorf("redis subscriptions runner is nil")
	}
	if s.subscriber == nil || s.usageSink == nil || s.errorSink == nil {
		return fmt.Errorf("redis subscriptions runner is not configured")
	}
	if s.config.BatchSize <= 0 {
		return fmt.Errorf("redis subscription batch size must be positive")
	}
	if s.config.RetryBackoff <= 0 || s.config.MaxBackoff < s.config.RetryBackoff {
		return fmt.Errorf("redis subscription backoff is invalid")
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.sleep == nil {
		s.sleep = sleepContext
	}
	return nil
}
