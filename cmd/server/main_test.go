package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// oneConn hands the server a single in-memory connection. No real socket means
// synctest's fake clock covers the server's timeouts, so waiting costs nothing.
type oneConn chan net.Conn

func (l oneConn) Accept() (net.Conn, error) {
	if conn, ok := <-l; ok {
		return conn, nil
	}
	return nil, net.ErrClosed
}

func (l oneConn) Close() error { close(l); return nil }

func (l oneConn) Addr() net.Addr { return nil }

func dial(t *testing.T) net.Conn {
	readBody := func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }
	srv := newServer("", http.HandlerFunc(readBody))
	client, server := net.Pipe()
	conns := make(oneConn, 1)
	conns <- server
	go func() { _ = srv.Serve(conns) }()
	t.Cleanup(func() {
		_ = client.Close()
		_ = srv.Close()
	})
	return client
}

func TestAStalledRequestIsDropped(t *testing.T) {
	for name, sent := range map[string]string{
		"halfway through the headers": "POST / HTTP/1.1\r\nHost: bondcalc\r\n",
		"halfway through the body":    "POST / HTTP/1.1\r\nHost: bondcalc\r\nContent-Length: 100\r\n\r\n{",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := dial(t)
				_ = client.SetDeadline(time.Now().Add(time.Minute))
				if _, err := io.WriteString(client, sent); err != nil {
					t.Fatal(err)
				}
				if _, err := io.Copy(io.Discard, client); err != nil {
					t.Errorf("still open a minute later: %v", err)
				}
			})
		})
	}
}

func TestAHugeBodyIsNotReadToTheEnd(t *testing.T) {
	var got int64
	srv := newServer("", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got, _ = io.Copy(io.Discard, r.Body)
	}))
	body := strings.NewReader(strings.Repeat("a", 10<<20))
	srv.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", body))
	if got > maxBody {
		t.Errorf("read %d bytes of the body, want at most %d", got, maxBody)
	}
}

// Caddy reuses a connection for up to two minutes. If the server hangs up first,
// Caddy answers whoever sent the next POST with a 502.
func TestAnIdleConnectionOutlastsCaddys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := dial(t)
		replies := bufio.NewReader(client)
		for range 2 {
			if _, err := io.WriteString(client, "POST / HTTP/1.1\r\nHost: bondcalc\r\nContent-Length: 2\r\n\r\n{}"); err != nil {
				t.Fatalf("server hung up on an idle connection: %v", err)
			}
			res, err := http.ReadResponse(replies, nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			time.Sleep(2 * time.Minute)
		}
	})
}
