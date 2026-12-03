package httpapi

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const requestIDHeader = "X-Request-ID"

type requestMetadataKey struct{}

type Metadata struct {
	ID        string
	IP        string
	UserAgent string
}

func RequestMetadata(ctx context.Context) Metadata {
	metadata, _ := ctx.Value(requestMetadataKey{}).(Metadata)
	return metadata
}

func requestID(ctx context.Context) string {
	return RequestMetadata(ctx).ID
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return addr.WithZone("").Unmap().String()
}

func observeRequests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			id := rand.Text()
			agent := r.UserAgent()
			if len(agent) > 512 {
				agent = agent[:512]
			}
			ctx := context.WithValue(r.Context(), requestMetadataKey{}, Metadata{
				ID: id, IP: clientIP(r), UserAgent: strings.ToValidUTF8(agent, ""),
			})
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
