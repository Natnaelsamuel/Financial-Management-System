package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Natnaelsamuel/Financial-Management-System/api"
)

func TestSwaggerRoutes(t *testing.T) {
	handler := New(slog.New(slog.DiscardHandler), nil)
	for _, test := range []struct {
		path        string
		contentType string
		wantBody    string
	}{
		{"/swagger", "text/html", "/openapi.yaml"},
		{"/swagger/", "text/html", "/swagger/swagger-ui-bundle.js"},
		{"/swagger/swagger-ui.css", "text/css", "swagger-ui"},
		{"/openapi.yaml", "application/yaml", api.OpenAPISpecification()},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, test.contentType) {
				t.Errorf("Content-Type = %q, want %q", got, test.contentType)
			}
			if response.Header().Get(requestIDHeader) == "" {
				t.Error("missing request ID")
			}
			if !strings.Contains(response.Body.String(), test.wantBody) {
				t.Error("response did not contain expected content")
			}
		})
	}
}
