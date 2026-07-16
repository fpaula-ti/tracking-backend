package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestIPRateLimiter_AllowsUpToBurst(t *testing.T) {
	l := NewIPRateLimiter(IPRateLimitConfig{RatePerMinute: 5, Burst: 5})
	h := l.Handler()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 1; i <= 5; i++ {
		rr := doReq(h, "1.1.1.1")
		if rr.Code != http.StatusOK {
			t.Fatalf("req %d: expected 200, got %d", i, rr.Code)
		}
	}
}

func TestIPRateLimiter_BlocksAfterBurst(t *testing.T) {
	l := NewIPRateLimiter(IPRateLimitConfig{RatePerMinute: 5, Burst: 5})
	h := l.Handler()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for range 5 {
		_ = doReq(h, "2.2.2.2")
	}

	rr := doReq(h, "2.2.2.2")
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rr.Code)
	}
	if ra := rr.Header().Get("Retry-After"); ra == "" {
		t.Fatalf("Retry-After header missing")
	} else if secs, err := strconv.Atoi(ra); err != nil || secs < 1 {
		t.Fatalf("invalid Retry-After %q", ra)
	}

	var body map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	errBody, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error envelope: %v", body)
	}
	if errBody["code"] != "RATE_LIMIT_EXCEEDED" {
		t.Fatalf("unexpected error code: %v", errBody["code"])
	}
}

func TestIPRateLimiter_PerIPIsolation(t *testing.T) {
	l := NewIPRateLimiter(IPRateLimitConfig{RatePerMinute: 5, Burst: 2})
	h := l.Handler()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// IP A burns through its bucket.
	_ = doReq(h, "10.0.0.1")
	_ = doReq(h, "10.0.0.1")
	aBlocked := doReq(h, "10.0.0.1")
	if aBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("IP A should be blocked, got %d", aBlocked.Code)
	}

	// IP B still has its own bucket.
	bOK := doReq(h, "10.0.0.2")
	if bOK.Code != http.StatusOK {
		t.Fatalf("IP B should be allowed, got %d", bOK.Code)
	}
}

func TestIPRateLimiter_RefillsOverTime(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewIPRateLimiter(IPRateLimitConfig{
		RatePerMinute: 60, // one token per second
		Burst:         1,
		Clock:         func() time.Time { return now },
	})

	if !l.Allow("3.3.3.3") {
		t.Fatal("first call should pass")
	}
	if l.Allow("3.3.3.3") {
		t.Fatal("second call at same instant must be blocked")
	}

	// Advance the clock past one refill interval.
	now = now.Add(2 * time.Second)
	if !l.Allow("3.3.3.3") {
		t.Fatal("after refill the bucket should allow another call")
	}
}

func TestIPRateLimiter_EvictsIdleBuckets(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewIPRateLimiter(IPRateLimitConfig{
		RatePerMinute: 5,
		Burst:         5,
		EvictAfter:    time.Minute,
		Clock:         func() time.Time { return now },
	})

	l.Allow("4.4.4.4")
	if got := bucketCount(l); got != 1 {
		t.Fatalf("expected 1 bucket, got %d", got)
	}

	// Advance the clock past eviction; another request from a different IP
	// triggers the piggyback GC and should prune the stale entry.
	now = now.Add(2 * time.Minute)
	l.Allow("5.5.5.5")
	if got := bucketCount(l); got != 1 {
		t.Fatalf("stale bucket not evicted: have %d", got)
	}
}

func TestClientIP_PrefersXRealIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Real-IP", "1.2.3.4")
	req.RemoteAddr = "10.0.0.1:5555"
	if got := clientIP(req); got != "1.2.3.4" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_FallsBackToRemoteAddrHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:5555"
	if got := clientIP(req); got != "10.0.0.1" {
		t.Fatalf("got %q", got)
	}
}

func doReq(h http.Handler, xRealIP string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("X-Real-IP", xRealIP)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func bucketCount(l *IPRateLimiter) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
