package api

import _ "embed"

//go:embed openapi.yaml
var openAPISpecification string

// OpenAPISpecification returns the API contract embedded in the binary.
func OpenAPISpecification() string {
	return openAPISpecification
}
