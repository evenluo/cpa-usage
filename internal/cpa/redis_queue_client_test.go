package cpa

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRedisQueueClientPopsBatch(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != cpaManagementRedisAuthCommand+" secret" {
			t.Fatalf("unexpected auth command: %v", got)
		}
		fmt.Fprint(conn, "+OK\r\n")
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != "LPOP usage 2" {
			t.Fatalf("unexpected pop command: %v", got)
		}
		fmt.Fprint(conn, "*2\r\n$7\r\n{\"a\":1}\r\n$7\r\n{\"b\":2}\r\n")
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second, QueueKey: ManagementUsageQueueKey, BatchSize: 2})
	messages, err := client.PopUsage(ctxWithTimeout(t))
	if err != nil {
		t.Fatalf("PopUsage returned error: %v", err)
	}

	if len(messages) != 2 || messages[0] != `{"a":1}` || messages[1] != `{"b":2}` {
		t.Fatalf("unexpected messages: %#v", messages)
	}
}

func TestRedisQueueClientReportsLPOPResponseLoss(t *testing.T) {
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		if got := readRESPCommand(t, reader); strings.Join(got, " ") != cpaManagementRedisPopCommand+" "+ManagementUsageQueueKey+" 1" {
			t.Fatalf("unexpected pop command: %v", got)
		}
		// Close without a response after the destructive command was received.
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	_, err := client.PopUsage(ctxWithTimeout(t))
	if err == nil || !strings.Contains(err.Error(), "read redis queue pop response (pop may have started)") {
		t.Fatalf("expected response-loss error, got %v", err)
	}
}

func TestRedisQueueClientTreatsPartialLPOPWriteAsAmbiguous(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		defer serverConn.Close()
		reader := bufio.NewReader(serverConn)
		readRESPCommand(t, reader)
		fmt.Fprint(serverConn, "+OK\r\n")
		_, _ = io.Copy(io.Discard, serverConn)
	}()
	t.Cleanup(func() {
		clientConn.Close()
		<-serverDone
	})

	var authCommand bytes.Buffer
	if err := writeRESPCommand(&authCommand, cpaManagementRedisAuthCommand, "secret"); err != nil {
		t.Fatalf("encode auth command: %v", err)
	}
	partialConn := &failAfterWriteConn{Conn: clientConn, remaining: authCommand.Len() + 2}

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     "redis.example.test:6379",
		ManagementKey: "secret",
		Timeout:       time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	client.dial = func(context.Context, string, string) (net.Conn, error) {
		return partialConn, nil
	}

	_, err := client.PopUsage(context.Background())
	if err == nil || !strings.Contains(err.Error(), "write redis queue pop command (pop may have started)") {
		t.Fatalf("expected partial-write error, got %v", err)
	}
}

func TestRedisQueueClientReportsLPOPErrorResponse(t *testing.T) {
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "-ERR queue unavailable\r\n")
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	_, err := client.PopUsage(context.Background())
	if err == nil || !strings.Contains(err.Error(), "redis queue pop failed") {
		t.Fatalf("expected Redis error response, got %v", err)
	}
}

func TestRedisQueueClientCancellationInterruptsLPOPResponseRead(t *testing.T) {
	lpopReceived := make(chan struct{})
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		close(lpopReceived)
		_, _ = io.Copy(io.Discard, conn)
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       2 * time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-lpopReceived
		cancel()
	}()

	startedAt := time.Now()
	_, err := client.PopUsage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("expected cancellation to interrupt RESP read promptly, took %s", elapsed)
	}
}

func TestRedisQueueClientCancellationInterruptsDial(t *testing.T) {
	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     "redis.example.test:6379",
		ManagementKey: "secret",
		Timeout:       2 * time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	dialStarted := make(chan struct{})
	client.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		close(dialStarted)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-dialStarted
		cancel()
	}()

	_, err := client.PopUsage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected dial cancellation, got %v", err)
	}
}

func TestRedisQueueClientCancellationInterruptsTLSHandshake(t *testing.T) {
	listener, err := net.Listen(cpaManagementRedisNetwork, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	accepted := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		close(accepted)
		_, _ = io.Copy(io.Discard, conn)
	}()
	t.Cleanup(func() {
		listener.Close()
		<-serverDone
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     listener.Addr().String(),
		ManagementKey: "secret",
		Timeout:       2 * time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
		TLS:           true,
		TLSSkipVerify: true,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-accepted
		cancel()
	}()

	startedAt := time.Now()
	_, err = client.PopUsage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected TLS handshake cancellation, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("expected cancellation to interrupt TLS handshake promptly, took %s", elapsed)
	}
}

func TestRedisQueueClientCancellationInterruptsAuthResponseRead(t *testing.T) {
	authReceived := make(chan struct{})
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		readRESPCommand(t, bufio.NewReader(conn))
		close(authReceived)
		_, _ = io.Copy(io.Discard, conn)
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       2 * time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-authReceived
		cancel()
	}()

	startedAt := time.Now()
	_, err := client.PopUsage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected auth read cancellation, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("expected cancellation to interrupt auth response read promptly, took %s", elapsed)
	}
}

func TestRedisQueueClientCancellationInterruptsLPOPCommandWrite(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	authAccepted := make(chan struct{})
	popFinished := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		defer serverConn.Close()
		readRESPCommand(t, bufio.NewReader(serverConn))
		fmt.Fprint(serverConn, "+OK\r\n")
		close(authAccepted)
		<-popFinished
	}()
	t.Cleanup(func() {
		clientConn.Close()
		<-serverDone
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     "redis.example.test:6379",
		ManagementKey: "secret",
		Timeout:       2 * time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	client.dial = func(context.Context, string, string) (net.Conn, error) {
		return clientConn, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-authAccepted
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	startedAt := time.Now()
	_, err := client.PopUsage(ctx)
	close(popFinished)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected command write cancellation, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("expected cancellation to interrupt command write promptly, took %s", elapsed)
	}
}

func TestRedisQueueClientTimeoutInterruptsLPOPResponseRead(t *testing.T) {
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		_, _ = io.Copy(io.Discard, conn)
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       50 * time.Millisecond,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1,
	})
	startedAt := time.Now()
	_, err := client.PopUsage(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected operation deadline, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("expected configured timeout to interrupt RESP read, took %s", elapsed)
	}
}

func TestRedisQueueClientRejectsNonPositiveTimeout(t *testing.T) {
	for _, timeout := range []time.Duration{0, -time.Second} {
		t.Run(timeout.String(), func(t *testing.T) {
			client := NewRedisQueueClientWithOptions(RedisQueueOptions{
				BaseURL:       "http://127.0.0.1:1",
				ManagementKey: "secret",
				Timeout:       timeout,
				QueueKey:      ManagementUsageQueueKey,
				BatchSize:     1,
			})
			_, err := client.PopUsage(context.Background())
			if err == nil || err.Error() != "redis queue timeout must be positive" {
				t.Fatalf("expected timeout validation error, got %v", err)
			}
		})
	}
}

func TestRedisQueueClientTreatsEmptyPopAsSuccess(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "*0\r\n")
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "secret", Timeout: time.Second, QueueKey: ManagementUsageQueueKey, BatchSize: 1000})
	messages, err := client.PopUsage(ctxWithTimeout(t))
	if err != nil {
		t.Fatalf("PopUsage returned error: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected empty messages, got %#v", messages)
	}
}

func TestRedisQueueClientClassifiesAuthErrors(t *testing.T) {
	server := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		readRESPCommand(t, bufio.NewReader(conn))
		fmt.Fprint(conn, "-ERR invalid password\r\n")
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{BaseURL: server.URL, ManagementKey: "wrong", Timeout: time.Second, QueueKey: ManagementUsageQueueKey, BatchSize: 1000})
	_, err := client.PopUsage(ctxWithTimeout(t))
	if err == nil {
		t.Fatal("expected auth error")
	}
	if !errors.Is(err, ErrRedisQueueAuth) {
		t.Fatalf("expected ErrRedisQueueAuth, got %v", err)
	}
}

func TestRedisQueueClientTLS(t *testing.T) {
	cases := []struct {
		name      string
		configure func(opts *RedisQueueOptions, server redisQueueTestServer)
		response  string
		expected  []string
	}{
		{
			name: "auto-detected from https base URL",
			configure: func(opts *RedisQueueOptions, server redisQueueTestServer) {
				opts.BaseURL = server.URL
			},
			response: "*1\r\n$5\r\nhello\r\n",
			expected: []string{"hello"},
		},
		{
			name: "explicit TLS option with redis addr",
			configure: func(opts *RedisQueueOptions, server redisQueueTestServer) {
				opts.RedisAddr = server.Addr
				opts.TLS = true
			},
			response: "*0\r\n",
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newRedisQueueTLSTestServer(t, func(t *testing.T, conn net.Conn) {
				reader := bufio.NewReader(conn)
				readRESPCommand(t, reader)
				fmt.Fprint(conn, "+OK\r\n")
				readRESPCommand(t, reader)
				fmt.Fprint(conn, tc.response)
			})

			opts := RedisQueueOptions{
				ManagementKey: "secret",
				Timeout:       time.Second,
				QueueKey:      ManagementUsageQueueKey,
				BatchSize:     1,
				TLSSkipVerify: true,
			}
			tc.configure(&opts, server)

			client := NewRedisQueueClientWithOptions(opts)
			messages, err := client.PopUsage(ctxWithTimeout(t))
			if err != nil {
				t.Fatalf("PopUsage over TLS returned error: %v", err)
			}
			if len(messages) != len(tc.expected) {
				t.Fatalf("expected %d messages, got %#v", len(tc.expected), messages)
			}
			for i, want := range tc.expected {
				if messages[i] != want {
					t.Fatalf("message[%d] = %q, want %q", i, messages[i], want)
				}
			}
		})
	}
}

func TestRedisQueueClientPrefersExplicitQueueAddr(t *testing.T) {
	if got, tls := redisQueueAddress("https://cpa.example.com", "redis-stream.example.com:6380"); got != "redis-stream.example.com:6380" || tls {
		t.Fatalf("expected explicit redis queue addr without TLS, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("https://cpa.example.com", "redis://redis-stream.example.com:6380"); got != "redis-stream.example.com:6380" || tls {
		t.Fatalf("expected redis scheme to be stripped without TLS, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("https://cpa.example.com", "rediss://redis-stream.example.com:6380"); got != "redis-stream.example.com:6380" || !tls {
		t.Fatalf("expected rediss scheme to enable TLS, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("https://cpa.example.com", "http://redis-stream.example.com:6380"); got != "redis-stream.example.com:6380" || tls {
		t.Fatalf("expected http scheme to be stripped without TLS, got %q tls=%v", got, tls)
	}
}

func TestRedisQueueClientDefaultsToManagementPortFromBaseURLHost(t *testing.T) {
	if got, tls := redisQueueAddress("https://cpa.example.com", ""); got != "cpa.example.com:"+ManagementRedisDefaultPort || !tls {
		t.Fatalf("expected default management port with TLS from https host, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("http://cpa.example.com", ""); got != "cpa.example.com:"+ManagementRedisDefaultPort || tls {
		t.Fatalf("expected default management port without TLS from http host, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("https://127.0.0.1:"+ManagementRedisDefaultPort, ""); got != "127.0.0.1:"+ManagementRedisDefaultPort || !tls {
		t.Fatalf("expected explicit port with TLS to be preserved, got %q tls=%v", got, tls)
	}
	if got, tls := redisQueueAddress("http://127.0.0.1:"+ManagementRedisDefaultPort, ""); got != "127.0.0.1:"+ManagementRedisDefaultPort || tls {
		t.Fatalf("expected explicit port without TLS to be preserved, got %q tls=%v", got, tls)
	}
}

func TestRedisQueueClientReportsMalformedRESP(t *testing.T) {
	redisServer := newRedisQueueTestServer(t, func(t *testing.T, conn net.Conn) {
		reader := bufio.NewReader(conn)
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "+OK\r\n")
		readRESPCommand(t, reader)
		fmt.Fprint(conn, "!not-resp\r\n")
	})

	client := NewRedisQueueClientWithOptions(RedisQueueOptions{
		RedisAddr:     redisServer.Addr,
		ManagementKey: "secret",
		Timeout:       time.Second,
		QueueKey:      ManagementUsageQueueKey,
		BatchSize:     1000,
	})
	_, err := client.PopUsage(ctxWithTimeout(t))
	if err == nil || !strings.Contains(err.Error(), "read redis queue pop response (pop may have started)") {
		t.Fatalf("expected malformed response error, got %v", err)
	}
}

type redisQueueTestServer struct {
	URL  string
	Addr string
}

type failAfterWriteConn struct {
	net.Conn
	remaining int
}

func (c *failAfterWriteConn) Write(p []byte) (int, error) {
	if c.remaining <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	if len(p) <= c.remaining {
		n, err := c.Conn.Write(p)
		c.remaining -= n
		return n, err
	}

	n, err := c.Conn.Write(p[:c.remaining])
	c.remaining -= n
	if err != nil {
		return n, err
	}
	return n, io.ErrUnexpectedEOF
}

func newRedisQueueTestServer(t *testing.T, handler func(*testing.T, net.Conn)) redisQueueTestServer {
	return startRedisQueueTestServer(t, false, handler)
}

func newRedisQueueTLSTestServer(t *testing.T, handler func(*testing.T, net.Conn)) redisQueueTestServer {
	return startRedisQueueTestServer(t, true, handler)
}

func startRedisQueueTestServer(t *testing.T, useTLS bool, handler func(*testing.T, net.Conn)) redisQueueTestServer {
	t.Helper()
	return startRedisQueueMultiTestServer(t, 1, useTLS, handler)
}

func startRedisQueueMultiTestServer(t *testing.T, connections int, useTLS bool, handler func(*testing.T, net.Conn)) redisQueueTestServer {
	t.Helper()
	var listener net.Listener
	var err error
	if useTLS {
		cert := generateSelfSignedCert(t)
		listener, err = tls.Listen(cpaManagementRedisNetwork, "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	} else {
		listener, err = net.Listen(cpaManagementRedisNetwork, "127.0.0.1:0")
	}
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range connections {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			handler(t, conn)
			conn.Close()
		}
	}()
	t.Cleanup(func() { <-done })

	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	addr := listener.Addr().String()
	return redisQueueTestServer{URL: scheme + "://" + addr, Addr: addr}
}

func generateSelfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  key,
	}
}

func readRESPCommand(t *testing.T, reader *bufio.Reader) []string {
	t.Helper()
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read command header: %v", err)
	}
	var count int
	if _, err := fmt.Sscanf(line, "*%d\r\n", &count); err != nil {
		t.Fatalf("parse command header %q: %v", line, err)
	}
	parts := make([]string, 0, count)
	for range count {
		bulkHeader, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read bulk header: %v", err)
		}
		var size int
		if _, err := fmt.Sscanf(bulkHeader, "$%d\r\n", &size); err != nil {
			t.Fatalf("parse bulk header %q: %v", bulkHeader, err)
		}
		buf := make([]byte, size+2)
		if _, err := reader.Read(buf); err != nil {
			t.Fatalf("read bulk body: %v", err)
		}
		parts = append(parts, string(buf[:size]))
	}
	return parts
}

func ctxWithTimeout(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	return ctx
}
