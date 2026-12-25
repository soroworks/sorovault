package api

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimitOptions configures the per-client limit on expensive API calls.
// Batch registration consumes one token per contract ID. Zero values disable
// the limit.
type RateLimitOptions struct {
	// PerMinute is how many request tokens one client may use per minute.
	PerMinute int
	// Burst is how many tokens may be used at once before the sustained rate
	// applies.
	Burst int
	// TrustXForwardedFor makes the right-most X-Forwarded-For address the
	// client key: the one the trusted proxy added from the TCP connection,
	// which the caller cannot forge. It must only be enabled behind a proxy
	// the operator controls; the address must parse as an IP or it is
	// ignored and the connection's remote address is used instead.
	TrustXForwardedFor bool
}

// SetRateLimit enables per-client limiting on expensive API calls. Batch
// registration consumes one token per contract ID. It must be called before
// Routes.
func (s *Server) SetRateLimit(opts RateLimitOptions) {
	if opts.PerMinute <= 0 {
		s.rateLimit = nil
		return
	}
	burst := opts.Burst
	if burst < 1 {
		burst = 1
	}
	s.rateLimit = newClientLimiter(rate.Limit(float64(opts.PerMinute)/60), burst, opts.TrustXForwardedFor)
}

// rateLimited wraps a handler with the client limit, when one is configured.
func (s *Server) rateLimited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.rateLimitRequest(w, r, 1) {
			next(w, r)
		}
	}
}

// rateLimitRequest charges cost tokens for a request. A cost larger than the
// configured burst can never fit in the bucket, so it is rejected explicitly.
func (s *Server) rateLimitRequest(w http.ResponseWriter, r *http.Request, cost int) bool {
	if s.rateLimit == nil {
		return true
	}
	if cost > s.rateLimit.burst {
		writeError(w, http.StatusTooManyRequests,
			"request exceeds the rate-limit burst; reduce batch size or increase RATE_LIMIT_BURST")
		return false
	}

	wait, ok := s.rateLimit.allowN(r, cost)
	if ok {
		return true
	}

	retryAfter := retryAfterSeconds(wait)
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	writeError(w, http.StatusTooManyRequests,
		"rate limit exceeded; try again in "+strconv.Itoa(retryAfter)+"s")
	return false
}

// clientLimiter keeps one token bucket per client.
//
// Buckets are evicted after a period of inactivity, so a stream of distinct
// addresses cannot grow the map without bound.
type clientLimiter struct {
	mu        sync.Mutex
	limit     rate.Limit
	burst     int
	trust     bool
	clients   map[string]*clientEntry
	lastSweep time.Time
	now       func() time.Time
}

type clientEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

const (
	// clientIdleTTL is how long an idle client's bucket is kept. It is much
	// longer than the time needed to refill a bucket, so eviction never
	// resets a limit that is still in force.
	clientIdleTTL = 10 * time.Minute
	// clientSweepInterval bounds how often the map is scanned.
	clientSweepInterval = time.Minute
)

func newClientLimiter(limit rate.Limit, burst int, trust bool) *clientLimiter {
	return &clientLimiter{
		limit:   limit,
		burst:   burst,
		trust:   trust,
		clients: make(map[string]*clientEntry),
		now:     time.Now,
	}
}

// allowN atomically consumes n tokens from the client's bucket, or returns
// how long the client should wait before retrying.
func (l *clientLimiter) allowN(r *http.Request, n int) (time.Duration, bool) {
	if n < 1 || n > l.burst {
		return 0, false
	}

	key := l.clientKey(r)

	l.mu.Lock()
	now := l.now()
	l.evictLocked(now)
	entry, ok := l.clients[key]
	if !ok {
		entry = &clientEntry{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.clients[key] = entry
	}
	entry.lastSeen = now
	limiter := entry.limiter
	l.mu.Unlock()

	now = time.Now()
	reservation := limiter.ReserveN(now, n)
	if !reservation.OK() {
		return 0, false
	}
	if delay := reservation.DelayFrom(now); delay > 0 {
		reservation.CancelAt(now)
		return delay, false
	}
	return 0, true
}

// evictLocked drops buckets that have been idle long enough. The caller
// holds l.mu.
func (l *clientLimiter) evictLocked(now time.Time) {
	if len(l.clients) == 0 {
		return
	}
	if l.lastSweep.IsZero() {
		l.lastSweep = now
		return
	}
	if now.Sub(l.lastSweep) < clientSweepInterval {
		return
	}
	l.lastSweep = now
	for key, entry := range l.clients {
		if now.Sub(entry.lastSeen) >= clientIdleTTL {
			delete(l.clients, key)
		}
	}
}

// clientKey identifies the caller. X-Forwarded-For is only consulted when
// the operator has said a trusted proxy sets it. The right-most entry is the
// one the proxy added from the TCP connection, so it is the only part the
// caller cannot forge; it must parse as an IP or it is ignored.
func (l *clientLimiter) clientKey(r *http.Request) string {
	if l.trust {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			last := strings.TrimSpace(parts[len(parts)-1])
			if last != "" && net.ParseIP(last) != nil {
				return last
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
