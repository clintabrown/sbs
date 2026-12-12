// Package api holds the OpenAPI contract of the service.
package api

import _ "embed"

// OpenAPI is the OpenAPI 3.1 document of the service.
//
//go:embed openapi.yaml
var OpenAPI []byte
