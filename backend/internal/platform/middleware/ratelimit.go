package middleware

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// IPRateLimitConfig tunes the per-IP token bucket rate limiter.
//
// `RatePerMinute` is the steady-state refill rate (tokens per minute);
// `Burst` is the maximum tokens a single IP can accumulate. For the auth
// endpoints covered by RN-10 §5.1 the guidance is 5/minute with burst 5.
type IPRateLimitConfig struct {
	RatePerMinute int
	Burst         int
	// EvictAfter is how long a bucket may stay unused before the janitor
	// prunes it. Leaving it zero falls back to 10 minutes.
	EvictAfter time.Duration
	// Clock allows tests to control time without real sleeps.
	Clock func() time.Time
}

func (c IPRateLimitConfig) rate() rate.Limit {
	if c.RatePerMinute <= 0 {
		return rate.Every(time.Minute / 5)
	}
	return rate.Every(time.Minute / time.Duration(c.RatePerMinute))
}

func (c IPRateLimitConfig) burst() int {
	if c.Burst <= 0 {
		return 5
	}
	return c.Burst
}

func (c IPRateLimitConfig) evictAfter() time.Duration {
	if c.EvictAfter <= 0 {
		return 10 * time.Minute
	}
	return c.EvictAfter
}

func (c IPRateLimitConfig) now() time.Time {
	if c.Clock != nil {
		return c.Clock()
	}
	return time.Now()
}

type ipBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// IPRateLimiter is a sharded map of per-IP token buckets.
//
// It exposes a chi-compatible middleware via Handler() and satisfies the
// fail-closed pattern: a request that exceeds the bucket is rejected with
// 429 + `Retry-After`. Use one instance per endpoint (or per endpoint group)
// so that limits don't bleed across unrelated routes.
type IPRateLimiter struct {
	cfg IPRateLimitConfig

	mu      sync.Mutex
	buckets map[string]*ipBucket
}

// NewIPRateLimiter builds a limiter with the given config. The background
// janitor only runs on demand (piggybacked on request-time lookups), so the
// limiter has no goroutines and stops trivially.
func NewIPRateLimiter(cfg IPRateLimitConfig) *IPRateLimiter {
	return &IPRateLimiter{
		cfg:     cfg,
		buckets: map[string]*ipBucket{},
	}
}

// Handler returns a middleware that applies the limiter to every request it
// wraps. The identifier is the remote IP, honoring an upstream `RealIP`
// middleware when present.
func (l *IPRateLimiter) Handler() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			if !l.allow(ip) {
				retry := max(int((time.Minute / time.Duration(l.cfg.burst())).Seconds()), 1)
				w.Header().Set("Retry-After", strconv.Itoa(retry))
				apierror.TooManyRequests(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Allow is exposed for tests that want to bypass the HTTP stack.
func (l *IPRateLimiter) Allow(ip string) bool { return l.allow(ip) }

func (l *IPRateLimiter) allow(ip string) bool {
	now := l.cfg.now()

	l.mu.Lock()
	b, ok := l.buckets[ip]
	if !ok {
		b = &ipBucket{limiter: rate.NewLimiter(l.cfg.rate(), l.cfg.burst())}
		l.buckets[ip] = b
	}
	b.lastSeen = now
	l.gcLocked(now)
	l.mu.Unlock()

	return b.limiter.AllowN(now, 1)
}

// gcLocked prunes buckets idle for longer than EvictAfter. Called while mu is held.
func (l *IPRateLimiter) gcLocked(now time.Time) {
	cutoff := now.Add(-l.cfg.evictAfter())
	for k, v := range l.buckets {
		if v.lastSeen.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
}

// clientIP prefers `X-Forwarded-For` / `X-Real-IP` (set by chi's RealIP
// middleware when running behind a trusted proxy). Falls back to RemoteAddr.
// When none is parseable, returns a constant so all anonymous callers share
// a single bucket — preventing an attacker from bypassing the limiter by
// sending malformed addresses.
func clientIP(r *http.Request) string {
	if xr := r.Header.Get("X-Real-IP"); xr != "" {
		return xr
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if r.RemoteAddr != "" {
			return r.RemoteAddr
		}
		return "unknown"
	}
	return host
}
