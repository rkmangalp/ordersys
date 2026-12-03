package auth

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"
)

type userKey struct{}

func CurrentUser(ctx context.Context) *User { u, _ := ctx.Value(userKey{}).(*User); return u }
func (h *Handler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		if err != nil {
			serviceError(w, ErrUnauthorized)
			return
		}
		u, err := h.service.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			serviceError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	})
}
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := CurrentUser(r.Context())
			if u == nil {
				serviceError(w, ErrUnauthorized)
				return
			}
			if u.Role != role {
				writeError(w, 403, "forbidden", "This action requires an administrator.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Require a custom header on every state-changing request. Cross-origin sites
// cannot set this header without a successful CORS preflight. This API deliberately
// grants no cross-origin CORS access. Check Origin as an additional boundary.
func ProtectRequests(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			switch r.Method {
			case "GET", "HEAD", "OPTIONS":
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get("X-Requested-With") != "OrderSys" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
				writeError(w, 403, "request_rejected", "Request origin or CSRF header is invalid.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type window struct {
	count int
	until time.Time
}
type Limiter struct {
	mu       sync.Mutex
	entries  map[string]window
	limit    int
	interval time.Duration
}

func NewLimiter(limit int, interval time.Duration) *Limiter {
	return &Limiter{entries: map[string]window{}, limit: limit, interval: interval}
}
func (l *Limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) >= 10000 {
		for k, v := range l.entries {
			if !now.Before(v.until) {
				delete(l.entries, k)
			}
		}
	}
	v, exists := l.entries[key]
	if !exists && len(l.entries) >= 10000 {
		return false
	}
	if !now.Before(v.until) {
		v = window{until: now.Add(l.interval)}
	}
	if v.count >= l.limit {
		return false
	}
	v.count++
	l.entries[key] = v
	return true
}
func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Use the network peer, never untrusted forwarding headers. Behind a proxy this
		// conservatively shares one bucket; distributed deployments need an edge limiter.
		key, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			key = r.RemoteAddr
		}
		if !l.allow(key, time.Now()) {
			w.Header().Set("Retry-After", "60")
			writeError(w, 429, "rate_limited", "Too many attempts. Try again in a minute.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
