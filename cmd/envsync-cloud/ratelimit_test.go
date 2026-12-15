package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCloudClientIPUsesProxyAppendedAddress(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/v1/store", nil)
	r.RemoteAddr = "10.0.0.3:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")
	if got := clientIP(r, true); got != "203.0.113.7" {
		t.Fatalf("got %q", got)
	}
	if got := clientIP(r, false); got != "10.0.0.3" {
		t.Fatalf("got %q", got)
	}
}

func TestCloudRateLimiterPrunesExpiredWindows(t *testing.T) {
	l := newRateLimiter(10, 1)
	l.clients["stale"] = &rateState{windowStart: time.Now().UTC().Add(-2 * time.Minute), count: 3}
	l.allow("fresh")
	if _, ok := l.clients["stale"]; ok {
		t.Fatal("expected expired window to be pruned")
	}
}
