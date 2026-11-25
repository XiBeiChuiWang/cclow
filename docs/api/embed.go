// Package api contains the contract served by the application.
package api

import _ "embed"

//go:embed openapi.json
var OpenAPI []byte
