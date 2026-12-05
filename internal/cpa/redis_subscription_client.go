package cpa

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	cpaManagementRedisSubscribeCommand   = "SUBSCRIBE"
	cpaManagementRedisPingCommand        = "PING"
	cpaManagementRedisUnsubscribeCommand = "UNSUBSCRIBE"

	// ManagementUsageChannel is CPA's usage pub/sub channel. Since CPA v7.0.7 a
	// usage record published to any subscriber is not appended to the LPOP queue.
	ManagementUsageChannel = "usage"
	// ManagementErrorsChannel is CPA's credential error pub/sub channel (v7.1.44+).
	// It has no queue: events published while nobody is subscribed are gone.
	ManagementErrorsChannel = "errors"

	// redisSubscriptionKeepaliveInterval bounds how long a silently dead TCP
	// connection can look subscribed. CPA answers PING inside a subscription.
	redisSubscriptionKeepaliveInterval = 30 * time.Second
)

// ErrRedisSubscriptionUnsupported means CPA rejected SUBSCRIBE for the channel,
// either because the CPA build predates pub/sub or the channel is unknown. It is
// a definitive answer, not a transient transport failure.
var ErrRedisSubscriptionUnsupported = errors.New("redis subscription unsupported by CPA")

// RedisSubscription is one SUBSCRIBE session. Subscribed is called once CPA has
// confirmed the subscription; Message is called synchronously for each pub/sub
// payload in arrival order. A slow Message handler applies backpressure to CPA,
// which drops the subscriber once its own buffer is full.
type RedisSubscription struct {
	Channel    string
	Subscribed func()
	Message    func(payload string)
}

// Subscribe opens a dedicated authenticated connection, subscribes to one CPA
// channel, and streams messages until ctx ends or the connection fails. It
// always returns a non-nil error: ctx.Err() after cancellation, otherwise the
// failure that ended the session.
func (c *RedisQueueClient) Subscribe(ctx context.Context, subscription RedisSubscription) error {
	if c == nil {
		return fmt.Errorf("redis queue client is nil")
	}
	channel := strings.TrimSpace(subscription.Channel)
	if channel == "" {
		return fmt.Errorf("redis subscription channel is required")
	}
	if subscription.Message == nil {
		return fmt.Errorf("redis subscription message handler is required")
	}
	if c.timeout <= 0 {
		return fmt.Errorf("redis queue timeout must be positive")
	}

	conn, reader, err := c.openSubscriptionConnection(ctx, channel)
	if err != nil {
		return err
	}
	defer conn.Close()
	if subscription.Subscribed != nil {
		subscription.Subscribed()
	}

	session := &redisSubscriptionSession{conn: conn, timeout: c.timeout}
	// Graceful stop: ask CPA to UNSUBSCRIBE and keep handing over frames CPA
	// already wrote until it confirms, instead of dropping them with the socket.
	// CPA still discards records left in its own per-subscriber buffer.
	stopDrainWatch := context.AfterFunc(ctx, session.beginDrain)
	defer stopDrainWatch()

	keepaliveDone := make(chan struct{})
	defer close(keepaliveDone)
	go session.keepAlive(keepaliveDone)

	for {
		if !session.isDraining() {
			// A pong arrives at least once per keepalive interval while healthy.
			_ = conn.SetReadDeadline(time.Now().Add(2*redisSubscriptionKeepaliveInterval + c.timeout))
		}
		value, err := readRESPValue(reader)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("read redis subscription %q: %w", channel, err)
		}
		if value.err != "" {
			return fmt.Errorf("redis subscription %q failed: %s", channel, value.err)
		}
		kind, payload, ok := redisPubSubFrame(value)
		if !ok {
			return fmt.Errorf("redis subscription %q: unexpected frame", channel)
		}
		switch kind {
		case "message":
			subscription.Message(payload)
		case "pong":
		case "unsubscribe":
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("redis subscription %q: unsubscribed by CPA", channel)
		default:
			return fmt.Errorf("redis subscription %q: unexpected %q frame", channel, kind)
		}
	}
}

// redisSubscriptionSession serializes writes after the handshake: the
// keepalive PING and the shutdown UNSUBSCRIBE share one connection.
type redisSubscriptionSession struct {
	conn     net.Conn
	timeout  time.Duration
	writeMu  sync.Mutex
	draining atomic.Bool
}

func (s *redisSubscriptionSession) write(parts ...string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(s.timeout))
	return writeRESPCommand(s.conn, parts...)
}

func (s *redisSubscriptionSession) isDraining() bool {
	return s.draining.Load()
}

// beginDrain bounds the remaining read by the request timeout. A failed
// UNSUBSCRIBE write closes the connection so the read loop ends at once.
func (s *redisSubscriptionSession) beginDrain() {
	s.draining.Store(true)
	_ = s.conn.SetReadDeadline(time.Now().Add(s.timeout))
	if err := s.write(cpaManagementRedisUnsubscribeCommand); err != nil {
		_ = s.conn.Close()
	}
}

func (s *redisSubscriptionSession) keepAlive(done <-chan struct{}) {
	ticker := time.NewTicker(redisSubscriptionKeepaliveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if s.isDraining() {
				return
			}
			if err := s.write(cpaManagementRedisPingCommand); err != nil {
				// The read loop observes the broken connection and ends the session.
				_ = s.conn.SetReadDeadline(time.Now())
				return
			}
		}
	}
}

func (c *RedisQueueClient) openSubscriptionConnection(ctx context.Context, channel string) (net.Conn, *bufio.Reader, error) {
	if c.address == "" {
		return nil, nil, fmt.Errorf("redis queue address is required")
	}
	if c.managementKey == "" {
		return nil, nil, fmt.Errorf("redis queue management key is required")
	}

	dialCtx, cancelDial := context.WithTimeout(ctx, c.timeout)
	conn, err := c.dial(dialCtx, cpaManagementRedisNetwork, c.address)
	cancelDial()
	if err != nil {
		return nil, nil, fmt.Errorf("connect redis subscription: %w", connectionContextError(ctx, err))
	}
	// Cancellation during the handshake closes the connection; once subscribed,
	// Subscribe owns cancellation and drains instead.
	stopHandshakeWatch := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	fail := func(err error) (net.Conn, *bufio.Reader, error) {
		stopHandshakeWatch()
		_ = conn.Close()
		return nil, nil, err
	}

	_ = conn.SetDeadline(time.Now().Add(c.timeout))
	reader := bufio.NewReader(conn)
	if err := writeRESPCommand(conn, cpaManagementRedisAuthCommand, c.managementKey); err != nil {
		return fail(fmt.Errorf("write redis subscription auth command: %w", connectionContextError(ctx, err)))
	}
	authResponse, err := readRESPValue(reader)
	if err != nil {
		return fail(fmt.Errorf("read redis subscription auth response: %w", connectionContextError(ctx, err)))
	}
	if authResponse.err != "" {
		return fail(fmt.Errorf("%w: %s", ErrRedisQueueAuth, authResponse.err))
	}
	if err := writeRESPCommand(conn, cpaManagementRedisSubscribeCommand, channel); err != nil {
		return fail(fmt.Errorf("write redis subscribe command: %w", connectionContextError(ctx, err)))
	}
	subscribeResponse, err := readRESPValue(reader)
	if err != nil {
		return fail(fmt.Errorf("read redis subscribe response: %w", connectionContextError(ctx, err)))
	}
	if subscribeResponse.err != "" {
		if isRedisSubscribeUnsupported(subscribeResponse.err) {
			return fail(fmt.Errorf("%w: channel %q: %s", ErrRedisSubscriptionUnsupported, channel, subscribeResponse.err))
		}
		return fail(fmt.Errorf("redis subscribe %q failed: %s", channel, subscribeResponse.err))
	}
	kind, confirmedChannel, ok := redisPubSubFrame(subscribeResponse)
	if !ok || kind != "subscribe" || !strings.EqualFold(confirmedChannel, channel) {
		return fail(fmt.Errorf("redis subscribe %q: unexpected confirmation", channel))
	}
	if !stopHandshakeWatch() {
		return fail(fmt.Errorf("redis subscribe %q: %w", channel, ctx.Err()))
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, reader, nil
}

// redisPubSubFrame reads CPA pub/sub frames: subscribe/unsubscribe/message
// arrive as three-element arrays and pong as a two-element array.
func redisPubSubFrame(value respValue) (string, string, bool) {
	if len(value.array) < 2 || value.array[0].bulk == nil {
		return "", "", false
	}
	kind := strings.ToLower(*value.array[0].bulk)
	switch kind {
	case "pong":
		if value.array[1].bulk != nil {
			return kind, *value.array[1].bulk, true
		}
		return kind, "", value.array[1].nil
	case "subscribe", "unsubscribe":
		if len(value.array) != 3 || value.array[1].bulk == nil {
			return "", "", false
		}
		return kind, *value.array[1].bulk, true
	case "message":
		if len(value.array) != 3 || value.array[2].bulk == nil {
			return "", "", false
		}
		return kind, *value.array[2].bulk, true
	default:
		return kind, "", true
	}
}

func isRedisSubscribeUnsupported(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "unknown command") || strings.Contains(lower, "unsupported channel")
}
