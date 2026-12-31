package docs

import _ "embed"

// OpenAPISpecYAML is the OpenAPI 3 specification of the API, served at
// /api/v1/openapi.yaml and rendered by Scalar at /api/v1/docs.
//
//go:embed openapi.yaml
var OpenAPISpecYAML []byte
