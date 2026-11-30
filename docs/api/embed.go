// Package api publishes independently owned runtime and management contracts.
package api

import _ "embed"

//go:generate python3 ../../scripts/generate-api.py

//go:embed runtime.json
var OpenAPI []byte

//go:embed admin.json
var AdminOpenAPI []byte
