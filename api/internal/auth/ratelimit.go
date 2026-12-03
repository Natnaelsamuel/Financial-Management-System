package auth

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const rateWindow = time.Minute

type ipWindow struct {
	expires time.Time
	count   int
}

func (h *Handler) rateLimit(maxRequests int) func(http.Handler) http.Handler {
	var mu sync.Mutex
	var nextCleanup time.Time
	windows := make(map[string]ipWindow)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := httpapi.RequestMetadata(r.Context()).IP
			now := h.service.now()
			mu.Lock()
			if !now.Before(nextCleanup) {
				for ip, window := range windows {
					if !now.Before(window.expires) {
						delete(windows, ip)
					}
				}
				nextCleanup = now.Add(rateWindow)
			}
			window := windows[ip]
			if !now.Before(window.expires) {
				window = ipWindow{expires: now.Add(rateWindow)}
			}
			allowed := window.count < maxRequests
			if allowed {
				window.count++
				windows[ip] = window
			}
			mu.Unlock()
			if !allowed {
				retryAfter := (window.expires.Sub(now) + time.Second - 1) / time.Second
				w.Header().Set("Retry-After", strconv.FormatInt(int64(retryAfter), 10))
				httpapi.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
