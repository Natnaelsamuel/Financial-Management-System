package httpapi

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const requestIDHeader = "X-Request-ID"

type requestIDKey struct{}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func observeRequests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			id := rand.Text()
			ctx := context.WithValue(r.Context(), requestIDKey{}, id)
			w.Header().Set(requestIDHeader, id)
			response := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(response, r.WithContext(ctx))

			logger.InfoContext(ctx, "HTTP request",
				"request_id", id,
				"method", r.Method,
				"route", chi.RouteContext(ctx).RoutePattern(),
				"status", response.Status(),
				"duration_ms", time.Since(started).Milliseconds(),
			)
		})
	}
}
