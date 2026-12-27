package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestInvalidPort(t *testing.T) {
	for _, port := range []string{"", "-1", "+42", "65536", "000000", "80 ", "canary-do-not-log"} {
		t.Run(port, func(t *testing.T) {
			t.Setenv("ROWCRAFT_API_PORT", port)
			ln, err := listen(t.Context())
			if ln != nil {
				ln.Close()
				t.Fatal("opened a listener for an invalid port")
			}
			if err == nil || err.Error() != "invalid ROWCRAFT_API_PORT: expected a decimal port from 0 to 65535" {
				t.Fatal("expected a fixed diagnostic without the supplied value")
			}
		})
	}
}

func TestPortInUse(t *testing.T) {
	t.Setenv("ROWCRAFT_API_PORT", "0")
	first, err := listen(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	_, port, err := net.SplitHostPort(first.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ROWCRAFT_API_PORT", port)
	ln, err := listen(t.Context())
	if ln != nil {
		ln.Close()
		t.Fatal("unexpected second listener")
	}
	if err == nil || strings.Contains(err.Error(), port) {
		t.Fatal("expected a redacted bind failure")
	}
}

func TestAPI(t *testing.T) {
	t.Setenv("ROWCRAFT_API_PORT", "0")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ln, err := listen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, nil) }()

	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	base := "http://" + ln.Addr().String()
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/healthz", http.StatusOK},
		{"GET", "/missing", http.StatusNotFound},
		{"POST", "/healthz", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), tc.method, base+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.status {
				t.Fatalf("got status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == http.StatusOK {
				checkHealth(t, res, body)
			}
		})
	}

	deadline := time.After(5 * time.Second)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline:
		t.Fatal("shutdown exceeded five seconds")
	}
	if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		conn.Close()
		t.Fatal("listener still accepts connections after shutdown")
	}
}
