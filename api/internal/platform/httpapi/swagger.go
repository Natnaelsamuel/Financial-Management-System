package httpapi

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/swaggest/swgui/v5emb"

	"github.com/Natnaelsamuel/Financial-Management-System/api"
)

func registerSwagger(router chi.Router) {
	const specificationPath = "/openapi.yaml"
	const swaggerPath = "/swagger/"

	router.Get(specificationPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, api.OpenAPISpecification())
	})

	ui := v5emb.New("Financial Management System API", specificationPath, swaggerPath)
	router.Get("/swagger", ui.ServeHTTP)
	router.Get(swaggerPath, ui.ServeHTTP)
	for _, asset := range []string{
		"swagger-ui.css",
		"swagger-ui-bundle.js",
		"swagger-ui-standalone-preset.js",
		"favicon-16x16.png",
		"favicon-32x32.png",
	} {
		router.Get(swaggerPath+asset, ui.ServeHTTP)
	}
}
