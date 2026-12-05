package cpa

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func writePubSubFrame(conn net.Conn, parts ...string) {
	fmt.Fprintf(conn, "*%d\r\n", len(parts))
	for _, part := range parts {
		fmt.Fprintf(conn, "$%d\r\n%s\r\n", len(part), part)
	}
}

func TestRedisSubscriptionStreamsMessagesUntilConnectionCloses(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != "AUTH secret" {
			t.Errorf("unexpected auth command: %v", got)
			return
		}
		fmt.Fprint(conn, "+OK\r\n")
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != "SUBSCRIBE usage" {
			t.Errorf("unexpected subscribe command: %v", got)
			return
		}
		fmt.Fprint(conn, "*3\r\n$9\r\nsubscribe\r\n$5\r\nusage\r\n:1\r\n")
		writePubSubFrame(conn, "message", "usage", `{"support_refresh":true}`)
		writePubSubFrame(conn, "pong", "")
		writePubSubFrame(conn, "message", "usage", `{"a":1}`)
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	subscribed := false
	var messages []string
	err := client.Subscribe(ctxWithTimeout(t), RedisSubscription{
		Channel:    ManagementUsageChannel,
		Subscribed: func() { subscribed = true },
		Message:    func(payload string) { messages = append(messages, payload) },
	})
	if err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("expected connection-closed error, got %v", err)
	}
	if !subscribed {
		t.Fatal("expected subscribed callback")
	}
	if len(messages) != 2 || messages[0] != `{"support_refresh":true}` || messages[1] != `{"a":1}` {
		t.Fatalf("unexpected messages: %#v", messages)
	}
}

func TestRedisSubscriptionClassifiesUnsupportedChannel(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "-ERR unknown command 'subscribe'\r\n")
	})
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	err := client.Subscribe(ctxWithTimeout(t), RedisSubscription{Channel: ManagementErrorsChannel, Message: func(string) {}})
	if !errors.Is(err, ErrRedisSubscriptionUnsupported) {
		t.Fatalf("expected unsupported error, got %v", err)
	}
}

func TestRedisSubscriptionClassifiesAuthFailure(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "-ERR invalid management key\r\n")
	})
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	err := client.Subscribe(ctxWithTimeout(t), RedisSubscription{Channel: ManagementUsageChannel, Message: func(string) {}})
	if !errors.Is(err, ErrRedisQueueAuth) {
		t.Fatalf("expected auth error, got %v", err)
	}
}

func TestRedisSubscriptionCancellationEndsIdleSession(t *testing.T) {
	release := make(chan struct{})
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "*3\r\n$9\r\nsubscribe\r\n$6\r\nerrors\r\n:1\r\n")
		<-release
	})
	defer close(release)
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- client.Subscribe(ctx, RedisSubscription{Channel: ManagementErrorsChannel, Subscribed: cancel, Message: func(string) {}})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("subscription did not stop after cancellation")
	}
}

func TestRedisSubscriptionCancellationDuringMessageHandlerEndsSession(t *testing.T) {
	release := make(chan struct{})
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "*3\r\n$9\r\nsubscribe\r\n$5\r\nusage\r\n:1\r\n")
		writePubSubFrame(conn, "message", "usage", `{"a":1}`)
		<-release
	})
	defer close(release)
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- client.Subscribe(ctx, RedisSubscription{Channel: ManagementUsageChannel, Message: func(string) {
			cancel()
			// Give the cancellation watcher time to act before the loop resumes.
			time.Sleep(50 * time.Millisecond)
		}})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("subscription kept reading after cancellation during a message handler")
	}
}

func TestRedisSubscriptionCancellationDrainsFramesUntilUnsubscribeConfirmed(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "*3\r\n$9\r\nsubscribe\r\n$5\r\nusage\r\n:1\r\n")
		writePubSubFrame(conn, "message", "usage", `{"first":1}`)
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != "UNSUBSCRIBE" {
			t.Errorf("expected UNSUBSCRIBE on cancellation, got %v", got)
			return
		}
		// Frames CPA wrote before handling UNSUBSCRIBE must still be delivered.
		writePubSubFrame(conn, "message", "usage", `{"in_flight":1}`)
		fmt.Fprint(conn, "*3\r\n$11\r\nunsubscribe\r\n$5\r\nusage\r\n:0\r\n")
	})
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	var messages []string
	err := client.Subscribe(ctx, RedisSubscription{Channel: ManagementUsageChannel, Message: func(payload string) {
		messages = append(messages, payload)
		if len(messages) == 1 {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if len(messages) != 2 || messages[1] != `{"in_flight":1}` {
		t.Fatalf("expected in-flight frame to be drained, got %#v", messages)
	}
}
