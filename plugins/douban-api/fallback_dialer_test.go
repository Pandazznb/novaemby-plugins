package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCmliussssFallbackDialerPrefersNormalDNS(t *testing.T) {
	var dialed []string
	dialer := testCmliussssDialer(func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		return stubNetConn{}, nil
	})

	conn, err := dialer.DialContext(context.Background(), "tcp", "movie.douban.cmliussss.com:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	_ = conn.Close()
	want := []string{"movie.douban.cmliussss.com:443"}
	if fmt.Sprint(dialed) != fmt.Sprint(want) {
		t.Fatalf("dialed = %v, want %v", dialed, want)
	}
}

func TestCmliussssFallbackDialerFallsBackAfterNormalDialFailure(t *testing.T) {
	var dialed []string
	dialer := testCmliussssDialer(func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if address == "m.douban.cmliussss.com:443" {
			return nil, errors.New("connection refused")
		}
		return stubNetConn{}, nil
	})

	conn, err := dialer.DialContext(context.Background(), "tcp", "m.douban.cmliussss.com:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	_ = conn.Close()
	want := []string{"m.douban.cmliussss.com:443", "163.181.214.156:443"}
	if fmt.Sprint(dialed) != fmt.Sprint(want) {
		t.Fatalf("dialed = %v, want %v", dialed, want)
	}
}

func TestCmliussssFallbackDialerFallsBackAfterNormalDialTimeout(t *testing.T) {
	var dialed []string
	dialer := testCmliussssDialer(func(ctx context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if address == "m.douban.cmliussss.com:443" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return stubNetConn{}, nil
	})
	dialer.normalTimeout = 20 * time.Millisecond

	conn, err := dialer.DialContext(context.Background(), "tcp", "m.douban.cmliussss.com:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	_ = conn.Close()
	want := []string{"m.douban.cmliussss.com:443", "163.181.214.156:443"}
	if fmt.Sprint(dialed) != fmt.Sprint(want) {
		t.Fatalf("dialed = %v, want %v", dialed, want)
	}
}

func TestCmliussssFallbackDialerFallsBackWhenDNSFails(t *testing.T) {
	var dialed []string
	dialer := testCmliussssDialer(func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if address == "m.douban.cmliussss.com:443" {
			return nil, errors.New("no such host")
		}
		return stubNetConn{}, nil
	})

	conn, err := dialer.DialContext(context.Background(), "tcp", "m.douban.cmliussss.com:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	_ = conn.Close()
	want := []string{"m.douban.cmliussss.com:443", "163.181.214.156:443"}
	if fmt.Sprint(dialed) != fmt.Sprint(want) {
		t.Fatalf("dialed = %v, want %v", dialed, want)
	}
}

func TestCmliussssFallbackDialerLeavesOtherHostsUntouched(t *testing.T) {
	var dialed []string
	dialer := testCmliussssDialer(func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		return stubNetConn{}, nil
	})

	addresses := []string{
		"proxy.example:8080",
		"m.douban.com:443",
		"m.douban.cmliussss.net:443",
		"movie.douban.com:443",
	}
	for _, address := range addresses {
		conn, err := dialer.DialContext(context.Background(), "tcp", address)
		if err != nil {
			t.Fatalf("DialContext(%q) error = %v", address, err)
		}
		_ = conn.Close()
	}
	if fmt.Sprint(dialed) != fmt.Sprint(addresses) {
		t.Fatalf("dialed = %v, want %v", dialed, addresses)
	}
}

func TestCmliussssFallbackDialerStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dialer := testCmliussssDialer(func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("unexpected dial")
		return nil, nil
	})

	if _, err := dialer.DialContext(ctx, "tcp", "m.douban.cmliussss.com:443"); !errors.Is(err, context.Canceled) {
		t.Fatalf("DialContext() error = %v, want context.Canceled", err)
	}
}

func TestCmliussssFallbackDialerPreservesTLSHostname(t *testing.T) {
	var sni string
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	server.TLS = &tls.Config{
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			sni = hello.ServerName
			return nil, nil
		},
	}
	server.StartTLS()
	defer server.Close()

	port := server.Listener.Addr().(*net.TCPAddr).Port
	targetAddress := fmt.Sprintf("m.douban.cmliussss.com:%d", port)
	baseDialer := &net.Dialer{}
	dialer := testCmliussssDialer(func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == targetAddress {
			return nil, errors.New("simulated unreachable normal address")
		}
		return baseDialer.DialContext(ctx, network, address)
	})
	dialer.fallbackIP = net.ParseIP("127.0.0.1")

	client := &http.Client{Transport: &http.Transport{
		DialContext: dialer.DialContext,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}}
	defer client.CloseIdleConnections()

	resp, err := client.Get(fmt.Sprintf("https://m.douban.cmliussss.com:%d/", port))
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if sni != "m.douban.cmliussss.com" {
		t.Fatalf("TLS ServerName = %q, want m.douban.cmliussss.com", sni)
	}
}

func testCmliussssDialer(dial dialContextFunc) *cmliussssFallbackDialer {
	dialer := newCmliussssFallbackDialer(dial)
	dialer.normalTimeout = time.Second
	return dialer
}

type stubNetConn struct{}

func (stubNetConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (stubNetConn) Write(p []byte) (int, error)      { return len(p), nil }
func (stubNetConn) Close() error                     { return nil }
func (stubNetConn) LocalAddr() net.Addr              { return stubNetAddr("local") }
func (stubNetConn) RemoteAddr() net.Addr             { return stubNetAddr("remote") }
func (stubNetConn) SetDeadline(time.Time) error      { return nil }
func (stubNetConn) SetReadDeadline(time.Time) error  { return nil }
func (stubNetConn) SetWriteDeadline(time.Time) error { return nil }

type stubNetAddr string

func (a stubNetAddr) Network() string { return "tcp" }
func (a stubNetAddr) String() string  { return string(a) }
